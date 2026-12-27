package middleware

import (
	"sort"
	"sync"
	"time"
)

type timing struct {
	at      time.Time
	elapsed time.Duration
	failed  bool
}
type Latency struct {
	Group           string
	Samples, Errors int
	P95ms           float64
}
type history struct {
	sync.Mutex
	data map[string][]timing
}

var timings = history{data: make(map[string][]timing)}

// Group by a fixed allowlist, never by arbitrary paths or query parameters.
func (h *history) record(path string, status int, start, end time.Time) {
	var group string
	switch path {
	case "/api/v2/state":
		group = "房东账本"
	case "/api/v2/save":
		group = "业务保存"
	case "/api/v2/rooms", "/api/v2/bills", "/api/v2/leases", "/api/v2/tenants", "/api/v2/meters", "/api/v2/repairs", "/api/v2/entries":
		group = "分页查询"
	case "/api/v2/resident/state", "/api/v2/resident/submit":
		group = "租客服务"
	case "/api/v2/admin/state":
		group = "运营工作台"
	default:
		return
	}
	h.Lock()
	defer h.Unlock()
	rows := h.data[group]
	if len(rows) >= 512 {
		rows = rows[1:]
	}
	h.data[group] = append(rows, timing{end, end.Sub(start), status >= 500})
}
func (h *history) snapshot(now time.Time) []Latency {
	h.Lock()
	defer h.Unlock()
	out := []Latency{}
	for group, rows := range h.data {
		x := Latency{Group: group}
		durations := []time.Duration{}
		for _, r := range rows {
			if now.Sub(r.at) > 15*time.Minute {
				continue
			}
			durations = append(durations, r.elapsed)
			if r.failed {
				x.Errors++
			}
		}
		x.Samples = len(durations)
		if x.Samples == 0 {
			continue
		}
		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
		x.P95ms = float64(durations[(95*x.Samples-1)/100].Microseconds()) / 1000
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group < out[j].Group })
	return out
}
func Latencies() []Latency { return timings.snapshot(time.Now()) }
