package model

import "testing"

func TestTransferAndRefund(t *testing.T) {
	h := Home{}
	do := func(op string, a Action) { a.Op = op; h.Apply(a, true) }
	for _, no := range []string{"101", "102"} {
		do("房源", Action{Room: Room{No: no, Floor: "1", Building: "A", Water: "3", Power: "0.6", Override: no == "101"}})
	}
	do("费率", Action{ID: "A", Room: Room{Water: "5", Power: "0.8"}})
	if h.Rooms[0].Water != "3" || h.Rooms[1].Water != "5" {
		t.Fatal(h.Rooms)
	}
	l := Lease{Room: h.Rooms[0].ID, Start: "2024-01-01", End: "2024-09-01", Rent: 310000, Cycle: 1, PayDay: 31}
	do("入住", Action{Lease: l, People: []Tenant{{Name: "a"}, {Name: "b"}}})
	l = h.Leases[0]
	do("出账", Action{ID: l.ID})
	if h.Bills[1].Date != "2024-02-29" {
		t.Fatal(h.Bills)
	}
	do("收款", Action{ID: h.Bills[1].ID, Date: l.Start, Amount: 310000})
	newLease := l
	newLease.Room = h.Rooms[1].ID
	newLease.Start = "2024-02-01"
	do("换房", Action{ID: l.ID, Date: newLease.Start, Lease: newLease})
	if h.active(l.Room) != nil || len(h.active(newLease.Room).People) != 2 || len(h.Tenants) != 2 {
		t.Fatal("transfer")
	}
	do("退款", Action{ID: h.Bills[1].ID, Date: newLease.Start, Amount: 310000})
	if h.balance(h.Bills[1]) != 0 {
		t.Fatal("refund")
	}
	do("冲正", Action{ID: h.Entries[1].ID, Date: newLease.Start, Note: "错退"})
	if h.balance(h.Bills[1]) != -310000 {
		t.Fatal("reverse")
	}
	do("减免", Action{ID: h.Bills[0].ID, Date: newLease.Start, Amount: 10000})
	if h.balance(h.Bills[0]) != 300000 {
		t.Fatal("discount")
	}
	do("报修", Action{ID: l.Room, Date: l.Start, Note: "faucet"})
	do("完工", Action{ID: h.Repairs[0].ID, Date: l.Start, Amount: 8800})
	if !h.Repairs[0].Done || h.Repairs[0].Cost != 8800 {
		t.Fatal("repair")
	}
}
func TestImport(t *testing.T) {
	h := Home{}
	r := Room{Building: "B", Floor: "1", No: "101", Water: "3", Power: "1"}
	h.Apply(Action{Op: "批量", Rows: []Action{
		{Op: "房源", Room: r},
		{Op: "入住", Room: r, People: []Tenant{{Name: "A"}}, Lease: Lease{Start: "2025-02-01", End: "2025-05-01", Cycle: 1, Rent: 1000}},
		{Op: "历史账单", Room: r, Note: "水费", Date: "2025-01-01", Amount: 3000, Lines: []Line{{Amount: 1000}}}}}, true)
	if len(h.Bills) != 2 || h.balance(h.Bills[1]) != 2000 {
		t.Fatal(h.Bills)
	}
}
