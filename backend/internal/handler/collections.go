package handler

import (
	"encoding/json"
	"net/http"
	"rentease/internal/model"
	"strconv"
)

var collections = map[string]bool{"rooms": true, "tenants": true, "leases": true, "meters": true, "bills": true, "entries": true, "repairs": true}

type collectionPage struct {
	Page, Size, Total, Revision int
	Items                       []any
	Versions                    []int
}

func pageNumber(s string, fallback, limit int) int {
	if s == "" {
		return fallback
	}
	n, err := strconv.Atoi(s)
	check(err == nil && n > 0 && n <= limit, "分页参数无效")
	return n
}

func (a *account) page(table string, r *http.Request, read bool) collectionPage {
	check(collections[table], "资源不存在")
	q := r.URL.Query()
	out := collectionPage{Page: pageNumber(q.Get("page"), 1, 1000000), Size: pageNumber(q.Get("size"), 20, 100), Items: []any{}, Versions: []int{}}
	must(a.tx.QueryRow("SELECT revision FROM organizations WHERE id=?", a.org).Scan(&out.Revision))
	where := " WHERE organization_id=?"
	args := []any{a.org}
	if id := q.Get("id"); id != "" {
		where += " AND id=?"
		args = append(args, id)
	}
	must(a.tx.QueryRow("SELECT COUNT(*) FROM "+table+where, args...).Scan(&out.Total))
	rows, err := a.tx.Query("SELECT revision,payload FROM "+table+where+" ORDER BY position_no LIMIT ? OFFSET ?", append(args, out.Size, (out.Page-1)*out.Size)...)
	must(err)
	defer rows.Close()
	for rows.Next() {
		var version int
		var data []byte
		must(rows.Scan(&version, &data))
		out.Versions = append(out.Versions, version)
		out.Items = append(out.Items, publicRow(table, data, read))
	}
	must(rows.Err())
	return out
}

// Decode a typed record before applying the same visibility rules as the dashboard.
func publicRow(table string, data []byte, read bool) any {
	var h model.Home
	var row any
	switch table {
	case "rooms":
		row = &model.Room{}
	case "tenants":
		h.Tenants = make([]model.Tenant, 1)
		row = &h.Tenants[0]
	case "leases":
		h.Leases = make([]model.Lease, 1)
		row = &h.Leases[0]
	case "meters":
		h.Meters = make([]model.Meter, 1)
		row = &h.Meters[0]
	case "bills":
		row = &model.Bill{}
	case "entries":
		h.Entries = make([]model.Entry, 1)
		row = &h.Entries[0]
	case "repairs":
		h.Repairs = make([]model.Repair, 1)
		row = &h.Repairs[0]
	default:
		panic(model.Invalid("未知资源"))
	}
	must(json.Unmarshal(data, row))
	redact(&h, read)
	return row
}
