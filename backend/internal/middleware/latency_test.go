package middleware

import (
	"testing"
	"time"
)

func TestLatencyWindow(t *testing.T) {
	h := history{data: make(map[string][]timing)}
	now := time.Now()
	h.record("/api/v2/state", 500, now.Add(-time.Hour), now.Add(-time.Hour))
	h.record("/unknown", 500, now, now)
	for i := 1; i <= 100; i++ {
		status := 200
		if i == 50 {
			status = 500
		}
		h.record("/api/v2/state", status, now.Add(-time.Duration(i)*time.Millisecond), now)
	}
	x := h.snapshot(now)
	if len(x) != 1 || x[0].P95ms != 95 || x[0].Errors != 1 || x[0].Samples != 100 {
		t.Fatal(x)
	}
	for range 600 {
		h.record("/api/v2/state", 200, now, now)
	}
	if h.snapshot(now)[0].Samples != 512 || len(h.snapshot(now.Add(16*time.Minute))) != 0 {
		t.Fatal("unexpected retention")
	}
}
