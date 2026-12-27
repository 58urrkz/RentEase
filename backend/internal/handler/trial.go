package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"rentease/internal/model"
)

// Construct a new example for each request. No cookies, database or caller-supplied
// identifiers participate in the calculation.
func Trial(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Rent, Water, Power int64
		Paid               bool
	}
	check(r.Method == "POST" && json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&input) == nil, "请填写试算数据")
	check(input.Rent > 0 && input.Rent <= 100000000 && input.Water >= 0 && input.Water <= 10000000 && input.Power >= 0 && input.Power <= 10000000, "请核对月租和水电用量")
	var h model.Home
	h.Apply(model.Action{Op: "房源", Room: model.Room{Building: "云栖公寓", Floor: "3", No: "301", Rent: input.Rent, Water: "3", Power: "0.8"}}, true)
	h.Apply(model.Action{Op: "入住", Lease: model.Lease{Room: h.Rooms[0].ID, Start: "2026-01-01", End: "2026-02-01", Cycle: 1, Rent: input.Rent}, People: []model.Tenant{{Name: "示例租客"}}}, true)
	h.Apply(model.Action{Op: "抄表", ID: h.Leases[0].ID, Date: "2026-01-31", Meter: model.Meter{Water: input.Water, Power: input.Power}}, true)
	var lines []model.Line
	var total, received int64
	for _, b := range h.Bills {
		var due int64
		for _, l := range b.Lines {
			lines = append(lines, l)
			due += l.Amount
		}
		total += due
		if input.Paid && due > 0 {
			h.Apply(model.Action{Op: "收款", ID: b.ID, Amount: due, Method: "演示", Date: "2026-01-31"}, true)
		}
	}
	for _, e := range h.Entries {
		received += e.Amount
	}
	w.Header().Set("Content-Type", "application/json")
	must(json.NewEncoder(w).Encode(map[string]any{"Lines": lines, "Total": total, "Received": received, "Due": total - received}))
}
