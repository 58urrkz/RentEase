package model

import (
	"reflect"
	"testing"
)

func rejects(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if _, ok := recover().(Invalid); !ok {
			t.Fatal("expected validation error")
		}
	}()
	f()
}
func TestPricing(t *testing.T) {
	if cost("10:3,*:5", 20000) != 8000 || cost("0.55", 20000) != 1100 {
		t.Fatal("tariff")
	}
	if !reflect.DeepEqual(split(100, []int64{1, 1, 1}), []int64{34, 33, 33}) {
		t.Fatal("rounding")
	}
	rejects(t, func() { split(2, []int64{0}) })
	if rent(Lease{Rent: 290000}, "2024-02-15", "2024-03-01") != 150000 {
		t.Fatal("February")
	}
}
func TestLedger(t *testing.T) {
	h := Home{}
	do := func(a Action) { a.Actor = "test"; h.Apply(a, true) }
	room := Action{Op: "房源", Room: Room{No: "101", Floor: "1", Building: "A", Water: "3", Power: "1"}}
	do(room)
	rejects(t, func() { do(room) })
	l := Lease{Room: h.Rooms[0].ID, Start: "2024-02-01", End: "2025-01-01", Rent: 100000, Deposit: 100000, Cycle: 1}
	in := Action{Op: "入住", Lease: l, People: []Tenant{{Name: "sample"}}, Meter: Meter{Water: 100000}}
	do(in)
	rejects(t, func() { do(in) })
	id := h.Leases[0].ID
	b := h.Bills[0]
	if total(b.Lines) != 100000 || b.To != "2024-03-01" {
		t.Fatal(b)
	}
	pay := Action{Op: "收款", ID: b.ID, Date: l.Start, Amount: 60000}
	do(pay)
	if h.balance(b) != 40000 {
		t.Fatal("partial")
	}
	rejects(t, func() { do(pay) })
	do(Action{Op: "押金抵扣", Date: l.Start, ID: b.ID, Amount: 40000})
	if h.balance(b) != 0 || h.deposit(id) != 60000 {
		t.Fatal("deposit")
	}
	a := Action{Op: "抄表", ID: id, Date: "2024-02-10", Meter: Meter{Water: 120000}}
	do(a)
	if total(h.Bills[1].Lines) != 6000 {
		t.Fatal(h.Bills)
	}
	a.Meter.Water--
	rejects(t, func() { do(a) })
	a.Op = "换表"
	a.OldWater = 120000
	a.Meter.Water = 0
	do(a)
	do(Action{Op: "公摊", ID: "A", Target: l.Start, Date: "2024-02-10", Mode: "天数", Meter: Meter{Water: 30000}, Room: room.Room})
	if total(h.Bills[2].Lines) != 3000 {
		t.Fatal("share")
	}
	out := Action{Op: "退租", ID: id, Date: "2024-02-15"}
	do(out)
	rejects(t, func() { do(out) })
	if h.active(l.Room) != nil || h.balance(h.Bills[0]) != -51724 {
		t.Fatal(h.Bills)
	}
}
