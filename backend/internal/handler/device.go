package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"strings"
	"time"
)

type deviceCommand struct{ Op, Kind, Lease, ID string }
type device struct {
	ID, Lease, Kind   string
	Observed, Reading int64
}

func (a *account) devices() []device {
	return scan(a.tx, "SELECT id,lease_id,kind,observed,reading FROM meter_devices WHERE organization_id=?", func(r *sql.Rows) (d device) { must(r.Scan(&d.ID, &d.Lease, &d.Kind, &d.Observed, &d.Reading)); return }, a.org)
}
func (a *account) configureDevice(h *model.Home, c deviceCommand) string {
	if c.Op == "解除" {
		check(a.exec("DELETE FROM meter_devices WHERE organization_id=? AND id=?", a.org, c.ID) == 1, "设备不存在")
		a.log("解除设备", c.ID)
		return ""
	}
	check(c.Op == "绑定" && (c.Kind == "水表" || c.Kind == "电表"), "设备类别无效")
	for _, l := range h.Leases {
		if l.ID == c.Lease && l.Closed == "" {
			id, key := model.Uid(), model.Uid()+model.Uid()
			a.exec("INSERT INTO meter_devices(id,organization_id,lease_id,kind,secret_digest) VALUES(?,?,?,?,?)", id, a.org, l.ID, c.Kind, digest(key))
			a.log("绑定"+c.Kind, id)
			return key
		}
	}
	panic(model.Invalid("请先选择在租合同"))
}

func DeviceReport(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		denied := func() { middleware.Fail(w, 401, "DEVICE_REQUIRED", "设备未授权") }
		if !ok || len(token) != 64 {
			denied()
			return
		}
		var input struct {
			Observed int64
			Reading  *int64
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
		dec.DisallowUnknownFields()
		check(r.Method == "POST" && dec.Decode(&input) == nil && input.Reading != nil && *input.Reading >= 0 && *input.Reading <= 1e9, "请提交千分单位的累计读数")
		now := time.Now().Unix()
		check(input.Observed >= now-86400 && input.Observed <= now+60, "上报时间无效")
		tx, err := db.BeginTx(r.Context(), nil)
		must(err)
		defer tx.Rollback()
		var id string
		var previous, reading int64
		err = tx.QueryRow("SELECT d.id,d.observed,d.reading FROM meter_devices d JOIN organizations o ON o.id=d.organization_id JOIN leases l ON l.organization_id=d.organization_id AND l.id=d.lease_id WHERE d.secret_digest=? AND o.enabled=1 AND l.closed_value='' FOR UPDATE OF d", digest(token)).Scan(&id, &previous, &reading)
		if errors.Is(err, sql.ErrNoRows) {
			denied()
			return
		}
		must(err)
		check(input.Observed > previous || input.Observed == previous && *input.Reading == reading, "请勿提交旧数据或更改同一时刻的读数")
		check(*input.Reading >= reading, "累计读数回退，请人工核对或重新绑定")
		if input.Observed > previous {
			_, err = tx.Exec("UPDATE meter_devices SET observed=?,reading=? WHERE id=?", input.Observed, *input.Reading, id)
			must(err)
		}
		must(tx.Commit())
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{}")
	})
}
