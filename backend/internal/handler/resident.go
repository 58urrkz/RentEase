package handler

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"rentease/internal/repository"
	"strings"
)

type residentInput struct {
	ID                                                              string
	Confirm                                                         string
	Current, Recovery                                               string
	Name, Password, Code, Org, Lease, Tenant, Kind, Note, Bill, Key string
	Amount                                                          int64
	Proof                                                           []byte
}
type residentLink struct{ Org, Lease, Tenant, Label string }
type residentRequest struct {
	ID, Lease, Tenant, Kind, Note, Bill, Status, Reply, Created string
	Amount                                                      int64
}

func requestRow(r *sql.Rows) (x residentRequest) {
	must(r.Scan(&x.ID, &x.Lease, &x.Tenant, &x.Kind, &x.Note, &x.Bill, &x.Status, &x.Reply, &x.Created, &x.Amount))
	return
}

const requestSQL = "SELECT id,lease_id,tenant_id,kind,note,COALESCE(bill_id,''),status,reply,CAST(created AS CHAR),amount FROM resident_requests WHERE organization_id=?"

func (a *account) residentLogin(c residentInput) string {
	c.Name = strings.TrimSpace(c.Name)
	check(len(c.Name) > 0 && len(c.Name) <= 64 && len(c.Password) >= 10 && len(c.Password) <= 256, "请填写账号，密码至少10字节")
	var salt string
	var saved []byte
	err := a.tx.QueryRow("SELECT id,salt,password_hash FROM residents WHERE name=? FOR UPDATE", c.Name).Scan(&a.uid, &salt, &saved)
	if errors.Is(err, sql.ErrNoRows) {
		check(c.Code != "", "请先使用房东提供的邀请")
		salt = model.Uid()
		a.uid = model.Uid()
		a.exec("INSERT INTO residents VALUES(?,?,?,?)", a.uid, c.Name, salt, hash(c.Password, salt))
	} else {
		must(err)
		check(subtle.ConstantTimeCompare(hash(c.Password, salt), saved) == 1, "账号或密码错误")
	}
	if c.Code != "" {
		n := a.exec("UPDATE resident_links x JOIN leases l ON x.organization_id=l.organization_id AND x.lease_id=l.id JOIN organizations o ON o.id=l.organization_id SET x.resident_id=?,x.invite=NULL,x.expires=NULL WHERE x.invite=? AND x.resident_id IS NULL AND x.expires>NOW() AND l.closed_value='' AND o.enabled=1", a.uid, digest(c.Code))
		check(n == 1, "邀请无效、已使用或租约已结束")
	}
	raw := model.Uid() + model.Uid()
	a.exec("INSERT INTO resident_sessions VALUES(?,?,NOW()+INTERVAL 12 HOUR)", digest(raw), a.uid)
	return raw
}

func Resident(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		check(r.Method == "POST", "请求方式无效")
		path := strings.TrimPrefix(r.URL.Path, "/api/v2/resident/")
		var c residentInput
		check(json.NewDecoder(r.Body).Decode(&c) == nil, "请求内容无效")
		tx, err := db.BeginTx(r.Context(), nil)
		must(err)
		defer tx.Rollback()
		a := account{tx: tx}
		if path == "recover" {
			a.recoverPassword(true, recoveryInput{Name: c.Name, Password: c.Password, Recovery: c.Recovery})
			must(tx.Commit())
			w.Header().Set("Content-Type", "application/json")
			must(json.NewEncoder(w).Encode(struct{}{}))
			return
		}
		cookie := http.Cookie{Name: "rent_resident", Path: "/api/v2/resident", HttpOnly: true, Secure: os.Getenv("SECURE") == "1", SameSite: http.SameSiteStrictMode}
		if path == "login" {
			cookie.Value = a.residentLogin(c)
		} else {
			if s, e := r.Cookie(cookie.Name); e == nil {
				a.token = digest(s.Value)
			}
			err = tx.QueryRow("SELECT resident_id FROM resident_sessions WHERE token=? AND expires>NOW() FOR SHARE", a.token).Scan(&a.uid)
			if errors.Is(err, sql.ErrNoRows) {
				middleware.Fail(w, 401, "AUTH_REQUIRED", "请登录")
				return
			}
			must(err)
		}
		reply := func(data any) {
			if payload, ok := data.(map[string]any); ok && (path == "state" || path == "login" || path == "submit") {
				payload["Notices"] = a.inbox("租客")
			}
			must(tx.Commit())
			if cookie.Value != "" || cookie.MaxAge < 0 {
				http.SetCookie(w, &cookie)
			}
			w.Header().Set("Content-Type", "application/json")
			must(json.NewEncoder(w).Encode(data))
		}
		if path == "recovery-code" {
			w.Header().Set("Cache-Control", "no-store")
			reply(a.issueRecovery(true, c.Current))
			return
		}
		if path == "close" {
			a.closeAccount(true, c.Current, c.Confirm)
			cookie.MaxAge = -1
			reply(struct{}{})
			return
		}
		if path == "notice-read" {
			reply(map[string]any{"Notices": a.markRead("租客", c.ID)})
			return
		}
		if path == "logout" {
			a.exec("DELETE FROM resident_sessions WHERE token=?", a.token)
			cookie.MaxAge = -1
			reply(struct{}{})
			return
		}
		check(path == "login" || path == "state" || path == "submit", "未知操作")
		links := scan(tx, "SELECT x.organization_id,x.lease_id,x.tenant_id,CONCAT(o.name,' · ',r.building_value,' ',r.no_value,' · ',l.start_value) FROM resident_links x JOIN organizations o ON o.id=x.organization_id JOIN leases l ON l.id=x.lease_id AND l.organization_id=x.organization_id JOIN rooms r ON r.id=l.room_value AND r.organization_id=x.organization_id WHERE x.resident_id=? AND o.enabled=1 ORDER BY l.start_value DESC,x.lease_id FOR SHARE OF x", func(r *sql.Rows) (l residentLink) { must(r.Scan(&l.Org, &l.Lease, &l.Tenant, &l.Label)); return }, a.uid)
		if len(links) == 0 {
			check(path != "submit", "绑定已解除，请刷新")
			reply(map[string]any{"Links": []residentLink{}})
			return
		}
		current := links[0]
		if c.Lease != "" {
			current = residentLink{Org: c.Org, Lease: c.Lease, Tenant: c.Tenant}
			found := false
			for _, l := range links {
				if l.Org == current.Org && l.Lease == current.Lease && l.Tenant == current.Tenant {
					found = true
					current = l
					break
				}
			}
			check(found, "未绑定该租约")
		}
		h, err := repository.Organization(tx, current.Org, false)
		must(err)
		var lease model.Lease
		for _, l := range h.Leases {
			if l.ID == current.Lease {
				lease = l
				break
			}
		}
		check(lease.ID != "", "租约不存在")
		bills := []map[string]any{}
		var outstanding int64
		for _, b := range h.Bills {
			if b.Lease != lease.ID {
				continue
			}
			var due int64
			for _, line := range b.Lines {
				due += line.Amount
			}
			for _, e := range h.Entries {
				if e.Bill == b.ID {
					due -= e.Amount
				}
			}
			if c.Bill == b.ID {
				outstanding = due
			}
			bills = append(bills, map[string]any{"ID": b.ID, "Kind": b.Kind, "Date": b.Date, "Lines": b.Lines, "Due": due})
		}
		meters := []model.Meter{}
		// Same-day moves can share a calendar date. Pair each lease with its own
		// check-in reading in ledger order and stop before the next tenancy.
		var leases []model.Lease
		for _, l := range h.Leases {
			if l.Room == lease.Room {
				leases = append(leases, l)
			}
		}
		index := -1
		for _, m := range h.Meters {
			if m.Room != lease.Room {
				continue
			}
			if m.Kind == "入住" {
				index++
			}
			if index < 0 || index >= len(leases) || leases[index].ID != lease.ID || m.Date < lease.Start || lease.Closed != "" && m.Date > lease.Closed {
				continue
			}
			m.Note = ""
			m.Room = ""
			meters = append(meters, m)
		}
		if path == "submit" {
			check(c.Lease != "" && lease.Closed == "", "已退租，仅可查询历史记录")
			check(len(c.Key) >= 16 && len(c.Key) <= 80 && len([]rune(c.Note)) <= 512, "提交编号或说明长度无效")
			var bill any
			mime := ""
			if c.Kind == "缴费" {
				check(c.Amount > 0 && c.Amount <= outstanding, "请核对账单待收金额")
				check(len(c.Proof) > 0 && len(c.Proof) <= 4<<20, "请上传不超过4MB的凭证")
				mime = http.DetectContentType(c.Proof)
				check(mime == "image/jpeg" || mime == "image/png" || mime == "application/pdf", "凭证支持 JPG、PNG 和 PDF")
				bill = c.Bill
			} else {
				check((c.Kind == "报修" || c.Kind == "续租" || c.Kind == "退租") && strings.TrimSpace(c.Note) != "", "请选择申请类型并填写说明")
				c.Proof = nil
				c.Amount = 0
			}
			a.exec("INSERT INTO resident_requests(organization_id,id,lease_id,tenant_id,resident_id,kind,note,bill_id,amount,mime,proof,request_key) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", current.Org, model.Uid(), lease.ID, current.Tenant, a.uid, c.Kind, c.Note, bill, c.Amount, mime, c.Proof, c.Key)
		}
		requests := scan(tx, requestSQL+" AND resident_id=? AND lease_id=? AND tenant_id=? ORDER BY created DESC", requestRow, current.Org, a.uid, current.Lease, current.Tenant)
		reply(map[string]any{"Links": links, "Current": current, "Start": lease.Start, "End": lease.End, "Closed": lease.Closed, "Versions": lease.Versions, "Deposit": lease.Deposit, "Bills": bills, "Meters": meters, "Requests": requests})
	})
}
