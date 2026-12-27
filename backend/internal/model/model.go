package model

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Room struct {
	Archived                                            bool
	Override                                            bool
	ID, Building, Floor, No, Layout, Area, Water, Power string
	Rent                                                int64
}
type Tenant struct{ ID, Name, Phone, Card, Note string }
type Lease struct {
	PayDay                                                  int
	ID, Room, Start, End, Closed, Inventory, Template, Note string
	People                                                  []string
	Cycle                                                   int
	Rent, Deposit                                           int64
	Versions                                                []Version
}
type Version struct {
	From, End, Template string
	Rent                int64
}
type Meter struct {
	ID                         string
	Room, Date, Kind, Note     string
	Water, Power, WUsed, PUsed int64
}
type Line struct {
	Name   string
	Amount int64
}
type Bill struct {
	ID, Lease, Date, From, To, Kind, Note string
	Lines                                 []Line
}
type Entry struct {
	ID, Lease, Bill, Date, Kind, Method, Note, Actor, Reverse string
	Amount                                                    int64
}
type Repair struct {
	ID, Room, Date, Note string
	Cost                 int64
	Done                 bool
}
type Settings struct{ Owner, Alerts, Templates string }
type Home struct {
	Revision int
	Rooms    []Room
	Tenants  []Tenant
	Leases   []Lease
	Meters   []Meter
	Bills    []Bill
	Entries  []Entry
	Repairs  []Repair
	Settings Settings
}
type Action struct {
	Op, Key, ID, Date, Note, Method, Actor, Target, Mode string
	Revision                                             int
	Room                                                 Room
	Lease                                                Lease
	People                                               []Tenant
	Meter                                                Meter
	Amount, OldWater, OldPower                           int64
	Lines                                                []Line
	Settings                                             Settings
	Rows                                                 []Action
}

func (h *Home) HasAttachmentTarget(id string) bool {
	if id == "" {
		return false
	}
	for _, x := range h.Rooms {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Tenants {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Leases {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Meters {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Bills {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Entries {
		if x.ID == id {
			return true
		}
	}
	for _, x := range h.Repairs {
		if x.ID == id {
			return true
		}
	}
	return false
}
func Uid() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type Invalid string

func (e Invalid) Error() string { return string(e) }

func check(ok bool, msg string) {
	if !ok {
		panic(Invalid(msg))
	}
}
func date(s string) time.Time {
	d, e := time.Parse("2006-01-02", s)
	check(e == nil && d.Year() >= 1900 && d.Year() < 2200, "日期无效")
	return d
}
func day(t time.Time) string { return t.Format("2006-01-02") }
func (h *Home) room(id string) *Room {
	for i, r := range h.Rooms {
		if r.ID == id {
			return &h.Rooms[i]
		}
	}
	panic(Invalid("房源不存在"))
}
func (h *Home) lease(id string) *Lease {
	for i, r := range h.Leases {
		if r.ID == id {
			return &h.Leases[i]
		}
	}
	panic(Invalid("合同不存在"))
}
func (h *Home) bill(id string) *Bill {
	for i, r := range h.Bills {
		if r.ID == id {
			return &h.Bills[i]
		}
	}
	panic(Invalid("账单不存在"))
}
func (h *Home) active(id string) *Lease {
	for i, r := range h.Leases {
		if r.Room == id && r.Closed == "" {
			return &h.Leases[i]
		}
	}
	return nil
}
func money(v int64) { check(v >= 0 && v <= 10000000000, "金额超出范围") }
func total(lines []Line) (s int64) {
	for _, l := range lines {
		s += l.Amount
	}
	return
}
func (h *Home) balance(b Bill) int64 {
	n := total(b.Lines)
	for _, e := range h.Entries {
		if e.Bill == b.ID {
			n -= e.Amount
		}
	}
	return n
}
func (h *Home) deposit(id string) (n int64) {
	for _, e := range h.Entries {
		if e.Lease == id {
			if e.Bill == "" {
				n += e.Amount
			} else if e.Kind == "押金抵扣" {
				n -= e.Amount
			}
		}
	}
	return
}
func round(a, b int64) int64 { return (a + b/2) / b }
func rent(l Lease, from, to string) int64 {
	var sum int64
	for t := date(from); t.Before(date(to)); {
		end := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		rate := l.Rent
		until := min(day(end), to)
		for _, v := range l.Versions {
			if v.From <= day(t) {
				rate = v.Rent
			} else {
				until = min(until, v.From)
			}
		}
		sum += round(rate*int64(date(until).Sub(t)/(24*time.Hour)), int64(end.AddDate(0, 0, -1).Day()))
		t = date(until)
	}
	return sum
}

// Readings use thousandths. A tier is cumulative units:price in yuan, ending with *.
func fixed(s string) int64 {
	p := strings.Split(s, ".")
	check(len(p) <= 2 && len(p[0]) > 0, "请输入数字")
	f := ""
	if len(p) == 2 {
		f = p[1]
	}
	check(len(f) <= 3, "最多三位小数")
	v, e := strconv.ParseInt(p[0]+f+strings.Repeat("0", 3-len(f)), 10, 64)
	check(e == nil && v >= 0 && v <= 1000000000, "费率或用量无效")
	return v
}
func cost(rule string, units int64) int64 {
	if !strings.Contains(rule, ":") {
		rule = "*:" + rule
	}
	var amount, prev int64
	for _, tier := range strings.Split(rule, ",") {
		p := strings.Split(tier, ":")
		check(len(p) == 2, "阶梯格式应为 10:3,*:5")
		limit := int64(1000000001)
		if p[0] != "*" {
			limit = fixed(p[0])
		}
		check(limit > prev, "阶梯需递增")
		price := fixed(p[1])
		check(price <= 1000000, "单价过高")
		amount += max(0, min(limit, units)-prev) * price
		prev = limit
	}
	check(prev == 1000000001, "最后一档请用 *")
	return round(amount, 10000)
}
func split(amount int64, weights []int64) []int64 {
	check(amount >= 0, "总表低于分表合计")
	var sum int64
	for _, w := range weights {
		sum += w
	}
	check(sum > 0 || amount == 0, "分摊权重为零")
	out := make([]int64, len(weights))
	if amount == 0 {
		return out
	}
	rem := make([]int64, len(out))
	idx := make([]int, len(out))
	left := amount
	for i, w := range weights {
		q, r := new(big.Int), new(big.Int)
		q.QuoRem(q.Mul(big.NewInt(w), big.NewInt(amount)), big.NewInt(sum), r)
		out[i] = q.Int64()
		rem[i] = r.Int64()
		idx[i] = i
		left -= out[i]
	}
	sort.SliceStable(idx, func(i, j int) bool { return rem[idx[i]] > rem[idx[j]] })
	for _, i := range idx[:left] {
		out[i]++
	}
	return out
}
func (h *Home) addBill(l Lease, a Action, kind, from, to string, lines []Line) Bill {
	date(a.Date)
	for _, b := range h.Bills {
		check(b.Lease != l.ID || b.Kind != kind || b.From != from || kind == "杂费" && b.Note != a.Note, "该期账单已存在")
	}
	b := Bill{Uid(), l.ID, a.Date, from, to, kind, a.Note, lines}
	h.Bills = append(h.Bills, b)
	return b
}
func (h *Home) next(l Lease) string {
	d := l.Start
	for _, b := range h.Bills {
		if b.Lease == l.ID && b.Kind == "房租" {
			d = max(d, b.To)
		}
	}
	return d
}
func (h *Home) issue(l Lease, until string) {
	for from := h.next(l); from < min(l.End, until); {
		t := date(from)
		to := min(l.End, until, day(time.Date(t.Year(), t.Month()+time.Month(l.Cycle), 1, 0, 0, 0, 0, time.UTC)))
		h.addBill(l, Action{Date: min(h.paymentDate(l), day(date(to).AddDate(0, 0, -1)))}, "房租", from, to, []Line{{"房租", rent(l, from, to)}})
		from = to
	}
}
func (h *Home) paymentDate(l Lease) string {
	from := h.next(l)
	if from == l.Start || l.PayDay == 0 {
		return from
	}
	t := date(from)
	return day(time.Date(t.Year(), t.Month(), min(l.PayDay, time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()), 0, 0, 0, 0, time.UTC))
}
func (h *Home) last(id string) Meter {
	for i := len(h.Meters) - 1; i >= 0; i-- {
		if h.Meters[i].Room == id {
			return h.Meters[i]
		}
	}
	return Meter{}
}
func (h *Home) read(a Action, l Lease) {
	m := a.Meter
	m.Date = a.Date
	m.Room = l.Room
	m.Kind = a.Op
	m.Note = a.Note
	m.ID = Uid()
	prev := h.last(l.Room)
	r := h.room(l.Room)
	check(m.Date >= prev.Date && m.Date >= l.Start && m.Date <= l.End, "抄表日期异常")
	date(m.Date)
	for _, n := range []int64{m.Water, m.Power, a.OldWater, a.OldPower} {
		check(n >= 0 && n <= 1000000000, "读数超出范围")
	}
	w, p := m.Water, m.Power
	if a.Op == "换表" {
		w, p = a.OldWater, a.OldPower
	}
	m.WUsed = w - prev.Water
	m.PUsed = p - prev.Power
	check(m.WUsed >= 0 && m.PUsed >= 0, "读数回退，请核实或登记换表")
	if m.WUsed+m.PUsed > 0 {
		h.addBill(l, a, "水电", m.Date, m.Date, []Line{{fmt.Sprintf("水 %.3f 吨 · %s", float64(m.WUsed)/1000, r.Water), cost(r.Water, m.WUsed)}, {fmt.Sprintf("电 %.3f 度 · %s", float64(m.PUsed)/1000, r.Power), cost(r.Power, m.PUsed)}})
	}
	h.Meters = append(h.Meters, m)
}
func (h *Home) share(a Action) {
	start := a.Target
	end := a.Date
	check(date(start).Before(date(end)), "区间无效")
	var ids []Lease
	var ws, ps []int64
	w, p := a.Meter.Water, a.Meter.Power
	check(w <= 1000000000 && p <= 1000000000, "超出范围")
	for _, l := range h.Leases {
		if h.room(l.Room).Building != a.ID {
			continue
		}
		from, to := max(l.Start, start), min(l.End, end)
		if l.Closed != "" {
			to = min(to, l.Closed)
		}
		if from >= to {
			continue
		}
		var x, y int64
		left, right := false, false
		for _, m := range h.Meters {
			if m.Room == l.Room {
				left = left || m.Date == from
				right = right || m.Date == to
			}
			if m.Room == l.Room && m.Date > from && m.Date <= to {
				x += m.WUsed
				y += m.PUsed
			}
		}
		check(left && right, "缺少公摊区间起止读数："+h.room(l.Room).No)
		for _, b := range h.Bills {
			check(b.Lease != l.ID || b.Kind != "公摊" || b.To <= start || b.From >= end, "公摊期间重叠")
		}
		w -= x
		p -= y
		if a.Mode == "天数" {
			x = int64(date(to).Sub(date(from)) / (24 * time.Hour))
			y = x
		}
		ids = append(ids, l)
		ws = append(ws, x)
		ps = append(ps, y)
	}
	check(len(ids) > 0 && w >= 0 && p >= 0, "无适用租约或总表小于分表")
	water, power := split(cost(a.Room.Water, w), ws), split(cost(a.Room.Power, p), ps)
	for i, l := range ids {
		h.addBill(l, a, "公摊", start, end, []Line{{"公共水费 " + a.Room.Water, water[i]}, {"公共电费 " + a.Room.Power, power[i]}})
	}
}
