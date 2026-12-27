package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-sql-driver/mysql"
	"io"
	"net/http"
	"regexp"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"strings"
	"time"
)

// The public response must never embed a ledger object or an appointment.
type publicListing struct {
	Title, District, Description string
	Rent                         int64
}
type listing struct {
	publicListing
	Token, Room string
}
type viewing struct{ ID, Room, Visitor, Phone, Day, Slot, Status string }
type listingCommand struct {
	listing
	Op, ID, Status string
}

func (a *account) listingState(res *workspace) {
	res.Listings = scan(a.tx, "SELECT token,room_id,title,district,description,rent FROM rental_listings WHERE organization_id=? AND published=1", func(r *sql.Rows) (x listing) {
		must(r.Scan(&x.Token, &x.Room, &x.Title, &x.District, &x.Description, &x.Rent))
		return
	}, a.org)
	res.Viewings = scan(a.tx, "SELECT v.id,l.room_id,v.visitor,v.phone,CAST(v.visit_day AS CHAR),v.slot,v.status FROM viewing_requests v JOIN rental_listings l ON l.token=v.token WHERE l.organization_id=? AND l.published=1 AND v.status<>'已取消' AND v.visit_day>=DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)-INTERVAL 7 DAY ORDER BY (v.status='待联系') DESC,v.created DESC", func(r *sql.Rows) (x viewing) {
		must(r.Scan(&x.ID, &x.Room, &x.Visitor, &x.Phone, &x.Day, &x.Slot, &x.Status))
		return
	}, a.org)
}
func (a *account) purgeClosedViewings() {
	a.exec("DELETE v FROM rental_listings l JOIN viewing_requests v ON v.token=l.token JOIN viewing_receipts p ON p.request_id=v.id WHERE l.organization_id=? AND (l.published=0 OR v.status='已取消')", a.org)
}
func (a *account) retireListings() {
	if a.exec("UPDATE rental_listings l JOIN rooms r ON r.organization_id=l.organization_id AND r.id=l.room_id SET l.published=0 WHERE l.organization_id=? AND l.published=1 AND (r.archived_value='true' OR EXISTS(SELECT 1 FROM leases t WHERE t.organization_id=l.organization_id AND t.room_value=l.room_id AND t.closed_value=''))", a.org) > 0 {
		a.purgeClosedViewings()
	}
}
func (a *account) changeListing(h *model.Home, c listingCommand) {
	switch c.Op {
	case "发布":
		available := false
		for _, r := range h.Rooms {
			if r.ID == c.Room && !r.Archived {
				available = true
			}
		}
		for _, l := range h.Leases {
			if l.Room == c.Room && l.Closed == "" {
				available = false
			}
		}
		check(available, "只能发布当前空置房间")
		check(validText(c.Title, 60) && validText(c.District, 80) && len([]rune(c.Description)) <= 600 && c.Rent > 0 && c.Rent <= 100000000, "请核对公开标题、位置、说明和月租")
		a.exec("INSERT INTO rental_listings(token,organization_id,room_id,title,district,description,rent) VALUES(?,?,?,?,?,?,?)", model.Uid(), a.org, c.Room, strings.TrimSpace(c.Title), strings.TrimSpace(c.District), strings.TrimSpace(c.Description), c.Rent)
		a.log("发布招租", c.Room)
	case "撤回":
		check(a.exec("UPDATE rental_listings SET published=0 WHERE organization_id=? AND token=? AND published=1", a.org, c.Token) == 1, "房源已撤回或不存在")
		a.purgeClosedViewings()
		a.log("撤回招租", "")
	case "处理预约":
		check(c.Status == "已联系" || c.Status == "已取消", "处理状态无效")
		check(a.exec("UPDATE viewing_requests v JOIN rental_listings l ON l.token=v.token SET v.status=? WHERE l.organization_id=? AND l.published=1 AND v.id=? AND v.visit_day>=DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)-INTERVAL 7 DAY AND (v.status='待联系' OR (v.status='已联系' AND ?='已取消'))", c.Status, a.org, c.ID, c.Status) == 1, "预约已处理或不存在")
		if c.Status == "已取消" {
			a.purgeClosedViewings()
		}
		a.log("预约"+c.Status, c.ID)
	default:
		panic(model.Invalid("未知招租操作"))
	}
}

var contactNumber = regexp.MustCompile("^[0-9]{7,15}$")
var listingToken = regexp.MustCompile("^[a-f0-9]{32}$")

func PublicListing(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v2/listing-public/")
		w.Header().Set("Cache-Control", "no-store")
		check(r.Method == "POST" && (path == "show" || path == "book" || path == "cancel"), "无效请求")
		var c struct {
			Token, Visitor, Phone, Day, Slot string
			Consent                          bool
			Receipt                          string
		}
		check(json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&c) == nil, "提交内容无效")
		missing := func() { middleware.Fail(w, 404, "UNAVAILABLE", "房源未发布或已下架") }
		if !listingToken.MatchString(c.Token) {
			missing()
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		must(err)
		defer tx.Rollback()
		if path == "cancel" {
			check(listingToken.MatchString(c.Receipt), "请提供预约回执")
			_, err = tx.Exec("DELETE v FROM viewing_requests v JOIN viewing_receipts p ON p.request_id=v.id WHERE p.receipt_digest=? AND v.token=?", digest(c.Receipt), c.Token)
			must(err)
			must(tx.Commit())
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, "{}")
			return
		}
		var x publicListing
		err = tx.QueryRow("SELECT l.title,l.district,l.description,l.rent FROM rental_listings l JOIN organizations o ON o.id=l.organization_id JOIN rooms r ON r.organization_id=l.organization_id AND r.id=l.room_id WHERE l.token=? AND l.published=1 AND o.enabled=1 AND r.archived_value='false' AND NOT EXISTS(SELECT 1 FROM leases t WHERE t.organization_id=l.organization_id AND t.room_value=l.room_id AND t.closed_value='') FOR SHARE", c.Token).Scan(&x.Title, &x.District, &x.Description, &x.Rent)
		if errors.Is(err, sql.ErrNoRows) {
			missing()
			return
		}
		must(err)
		w.Header().Set("Content-Type", "application/json")
		if path == "book" {
			c.Visitor = strings.TrimSpace(c.Visitor)
			check(c.Consent && validText(c.Visitor, 40) && contactNumber.MatchString(c.Phone), "请填写称呼、联系电话并同意用于本次预约")
			now := time.Now().UTC().Add(8 * time.Hour)
			_, err = time.Parse(time.DateOnly, c.Day)
			check(err == nil && c.Day >= now.Format(time.DateOnly) && c.Day <= now.AddDate(0, 0, 30).Format(time.DateOnly), "请选择未来30天内的日期")
			end, ok := map[string]int{"上午": 12, "下午": 18, "晚上": 21}[c.Slot]
			check(ok && (c.Day != now.Format(time.DateOnly) || now.Hour() < end), "请选择尚未结束的看房时段")
			id, receipt := model.Uid(), model.Uid()
			_, err = tx.Exec("INSERT INTO viewing_requests(id,token,visitor,phone,visit_day,slot) VALUES(?,?,?,?,?,?)", id, c.Token, c.Visitor, c.Phone, c.Day, c.Slot)
			var duplicate *mysql.MySQLError
			if err == nil {
				_, err = tx.Exec("INSERT INTO viewing_receipts(request_id,receipt_digest) VALUES(?,?)", id, digest(receipt))
				must(err)
			} else if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
				must(err)
			}
			must(tx.Commit())
			// An indistinguishable unused receipt cannot cancel a previous visitor's booking.
			must(json.NewEncoder(w).Encode(map[string]string{"Receipt": receipt}))
			return
		}
		must(tx.Commit())
		must(json.NewEncoder(w).Encode(x))
	})
}
