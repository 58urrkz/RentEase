package model

import "testing"

func TestBillingPeriods(t *testing.T) {
	for _, a := range []struct {
		cycle int
		want  string
	}{{1, "2024-03-01"}, {3, "2024-05-01"}, {6, "2024-08-01"}, {12, "2025-02-01"}} {
		h := Home{Rooms: []Room{{ID: "r", Water: "1", Power: "1"}}}
		l := Lease{Room: "r", Start: "2024-02-15", End: "2025-02-15", Rent: 290000, Cycle: a.cycle}
		h.Apply(Action{Op: "入住", Lease: l, People: []Tenant{{Name: "p"}}}, true)
		if h.Bills[0].To != a.want || total(h.Bills[0].Lines) != 150000+int64(a.cycle-1)*290000 {
			t.Fatal(a, h.Bills)
		}
		h.Accrue("2025-02-15")
		var n int64
		for _, b := range h.Bills {
			n += total(b.Lines)
		}
		if n != 150000+11*290000+145000 {
			t.Fatal(n)
		}
	}
}
func TestShareAndReuse(t *testing.T) {
	h := Home{}
	r := Room{Building: "A", No: "101", Floor: "1", Water: "2", Power: "1"}
	h.Apply(Action{Op: "房源", Room: r}, true)
	l := Lease{Room: h.Rooms[0].ID, Start: "2026-01-01", End: "2026-02-01", Cycle: 1, Rent: 100000}
	h.Apply(Action{Op: "入住", Lease: l, People: []Tenant{{Name: "A"}}}, true)
	h.Apply(Action{Op: "退租", ID: h.Leases[0].ID, Date: l.End, Meter: Meter{Water: 90000}}, true)
	h.Apply(Action{Op: "公摊", Target: l.Start, Date: l.End, ID: "A", Room: r, Mode: "天数", Meter: Meter{Water: 100000}}, true)
	if total(h.Bills[2].Lines) != 2000 {
		t.Fatal(h.Bills)
	}
	l.Start = l.End
	l.End = "2026-04-01"
	h.Apply(Action{Op: "入住", Lease: l, People: []Tenant{{ID: h.Tenants[0].ID}}}, true)
	if len(h.Tenants) != 1 || len(h.Leases) != 2 || h.Leases[0].Closed != l.Start {
		t.Fatal("records not preserved")
	}
}
