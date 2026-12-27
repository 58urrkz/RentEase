package model

func (l Lease) checkCycle() {
	check(l.Cycle == 1 || l.Cycle == 3 || l.Cycle == 6 || l.Cycle == 12, "付款周期无效")
}

func (h *Home) Accrue(today string) int {
	n := len(h.Bills)
	for _, l := range h.Leases {
		if l.Closed != "" {
			continue
		}
		// Recheck stored data before advancing the billing period. A zero
		// cycle would leave the cursor unchanged and stall every later lease.
		l.checkCycle()
		for from := h.next(l); from <= today && from < l.End; from = h.next(l) {
			t := date(from)
			h.issue(l, day(t.AddDate(0, l.Cycle, 1-t.Day())))
		}
	}
	return len(h.Bills) - n
}
