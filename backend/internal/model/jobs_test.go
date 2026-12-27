package model

import "testing"

func TestAutomatic(t *testing.T) {
	h := Home{Leases: []Lease{{ID: "l", Start: "2024-01-31", End: "2024-06-02", Cycle: 1, Rent: 310000, Versions: []Version{{From: "2024-01-31", Rent: 310000}}}}}
	if h.Accrue("2024-02-29") != 2 || h.Accrue("2024-02-29") != 0 || total(h.Bills[0].Lines) != 10000 {
		t.Fatal(h.Bills)
	}
	h.Apply(Action{Op: "续签调租", ID: "l", Date: "2024-03-01", Lease: Lease{End: "2024-09-02"}, Amount: 320000}, true)
	if h.Accrue("2024-03-01") != 1 || total(h.Bills[2].Lines) != 320000 {
		t.Fatal(h.Bills)
	}
}
