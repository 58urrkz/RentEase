package model

import (
	"fmt"
	"strings"
)

func (h *Home) Apply(a Action, admin bool) {
	money(a.Amount)
	switch a.Op {
	case "归档", "恢复":
		check(admin, "需管理员")
		r := h.room(a.ID)
		check(h.active(a.ID) == nil, "在租房间不能归档")
		if a.Op == "归档" {
			for _, o := range h.Repairs {
				check(o.Room != a.ID || o.Done, "请先完成维修")
			}
			for _, l := range h.Leases {
				if l.Room == a.ID {
					check(h.deposit(l.ID) == 0, "请先处理剩余押金")
					for _, b := range h.Bills {
						check(b.Lease != l.ID || h.balance(b) == 0, "请先结清账单")
					}
				}
			}
		}
		r.Archived = a.Op == "归档"
	case "批量处理":
		check(len(a.Rows) > 0 && len(a.Rows) <= 500, "请选择1至500间房")
		seen := map[string]bool{}
		for i, row := range a.Rows {
			check(row.Op == "抄表" || row.Op == "出账" || row.Op == "房源", "不支持批量操作")
			check(row.Op == a.Rows[0].Op, "一次只能执行一种操作")
			id := row.ID
			if row.Op == "房源" {
				id = row.Room.ID
				check(id != "", "请选择已有房间")
			}
			check(!seen[id], "同一房间不能重复提交")
			seen[id] = true
			row.Actor = a.Actor
			h.applyRow(i, row, admin)
		}
	case "设置":
		check(admin, "需管理员")
		if a.Settings.Alerts != "" {
			for _, n := range strings.Split(strings.ReplaceAll(a.Settings.Alerts, "，", ","), ",") {
				var v int
				_, err := fmt.Sscanf(strings.TrimSpace(n), "%d", &v)
				check(err == nil && fmt.Sprint(v) == strings.TrimSpace(n) && v >= 0 && v <= 365, "提醒日请填0至365的整数，用逗号分隔")
			}
		}
		h.Settings = a.Settings
	case "批量":
		check(admin && len(a.Rows) > 0 && len(a.Rows) <= 2000, "请管理员提交1至2000行")
		for i, row := range a.Rows {
			check(row.Op == "房源" || row.Op == "入住" || row.Op == "杂费" || row.Op == "租客" || row.Op == "历史账单", "导入类型无效")
			row.Actor = a.Actor
			if row.Room.No != "" && row.Op != "房源" {
				for _, r := range h.Rooms {
					if r.Building == row.Room.Building && r.No == row.Room.No {
						row.Lease.Room = r.ID
						if l := h.active(r.ID); l != nil {
							row.ID = l.ID
						}
					}
				}
			}
			h.applyRow(i, row, true)
		}
	case "房源":
		check(admin, "需管理员")
		r := a.Room
		r.Archived = false
		if r.ID != "" {
			check(!h.room(r.ID).Archived, "请先恢复房源")
		}
		money(r.Rent)
		cost(r.Water, 0)
		cost(r.Power, 0)
		check(strings.TrimSpace(r.Building) != "" && r.No != "" && r.Floor != "", "请填写楼栋、楼层及房号")
		for _, v := range h.Rooms {
			check(v.ID == r.ID || v.Building != r.Building || v.No != r.No, "同楼房号重复 "+r.No)
		}
		if r.ID == "" {
			r.ID = Uid()
			h.Rooms = append(h.Rooms, r)
		} else {
			*h.room(r.ID) = r
		}
	case "费率":
		check(admin, "需管理员")
		cost(a.Room.Water, 0)
		cost(a.Room.Power, 0)
		for i, r := range h.Rooms {
			if r.Building == a.ID && !r.Override && !r.Archived {
				h.Rooms[i].Water = a.Room.Water
				h.Rooms[i].Power = a.Room.Power
			}
		}
	case "租客":
		check(admin, "需管理员")
		for _, p := range a.People {
			h.person(p)
		}
	case "入住":
		l := a.Lease
		check(l.PayDay >= 0 && l.PayDay <= 31, "收租日应为1至31")
		check(!h.room(l.Room).Archived, "已归档的房间不能入住")
		check(h.active(l.Room) == nil && h.last(l.Room).Date <= l.Start, "已有租约或与历史交叠")
		check(date(l.Start).Before(date(l.End)) && len(a.People) > 0, "请检查租期和入住人")
		money(l.Rent)
		money(l.Deposit)
		l.checkCycle()
		l.ID = Uid()
		l.People = nil
		l.Closed = ""
		l.Versions = []Version{{l.Start, l.End, l.Template, l.Rent}}
		for _, p := range a.People {
			l.People = append(l.People, h.person(p))
		}
		h.Leases = append(h.Leases, l)
		check(a.Meter.Water >= 0 && a.Meter.Power >= 0 && a.Meter.Water <= 1e9 && a.Meter.Power <= 1e9, "初始读数无效")
		h.Meters = append(h.Meters, Meter{ID: Uid(), Room: l.Room, Date: l.Start, Kind: "入住", Water: a.Meter.Water, Power: a.Meter.Power})
		if l.Deposit > 0 {
			h.Entries = append(h.Entries, Entry{Uid(), l.ID, "", l.Start, "收押金", a.Method, "", a.Actor, "", l.Deposit})
		}
		h.issue(l, day(date(l.Start).AddDate(0, l.Cycle, -date(l.Start).Day()+1)))
	case "出账":
		l := h.lease(a.ID)
		check(l.Closed == "" && h.next(*l) < l.End, "无待出账期")
		t := date(h.next(*l))
		h.issue(*l, day(t.AddDate(0, l.Cycle, 1-t.Day())))
	case "续签调租":
		l := h.lease(a.ID)
		check(l.Closed == "" && a.Date >= h.next(*l) && a.Date <= l.End && date(a.Date).Before(date(a.Lease.End)), "生效日需在未出账期内或原到期日")
		money(a.Amount)
		l.End = a.Lease.End
		l.Rent = a.Amount
		l.Template = a.Lease.Template
		check(a.Date > l.Versions[len(l.Versions)-1].From, "生效日期需晚于上一版")
		l.Versions = append(l.Versions, Version{a.Date, l.End, l.Template, l.Rent})
	case "抄表", "换表", "退租", "换房":
		l := h.lease(a.ID)
		check(l.Closed == "", "已退租")
		h.read(a, *l)
		if a.Op == "退租" || a.Op == "换房" {
			h.issue(*l, a.Date)
			for i, b := range h.Bills {
				if b.Lease == l.ID && b.Kind == "房租" && b.To > a.Date {
					diff := total(b.Lines) - rent(*l, b.From, a.Date)
					if diff > 0 {
						h.Bills[i].Lines = append(b.Lines, Line{"退租折算 - " + a.Date, -diff})
						var waiver int64
						for _, entry := range h.Entries {
							if entry.Bill == b.ID && entry.Kind == "减免" {
								waiver += entry.Amount
							}
						}
						check(waiver <= total(h.Bills[i].Lines), "退租后本期房租将低于已减免额，请先冲正该期减免再结算")
					}
				}
			}
			l.Closed = a.Date
			l.Note = a.Note
			if a.Op == "换房" {
				var people []Tenant
				for _, id := range l.People {
					people = append(people, Tenant{ID: id})
				}
				h.Apply(Action{Op: "入住", Lease: a.Lease, People: people, Meter: Meter{Water: a.OldWater, Power: a.OldPower}, Method: a.Method, Actor: a.Actor}, admin)
				check(a.Lease.Start == a.Date, "换房日期不符")
			}
		}
	case "公摊":
		check(admin, "需管理员")
		h.share(a)
	case "历史账单":
		check(admin, "需管理员")
		l := h.lease(a.ID)
		check(a.Note != "" && a.Amount > 0 && len(a.Lines) == 1, "请填写历史项目、金额")
		paid := a.Lines[0].Amount
		check(paid >= 0 && paid <= a.Amount, "实收无效")
		b := h.addBill(*l, a, "杂费", a.Date, a.Date, []Line{{a.Note, a.Amount}})
		if paid > 0 {
			h.Apply(Action{Op: "收款", ID: b.ID, Actor: a.Actor, Method: "历史导入", Amount: paid, Date: a.Date}, admin)
		}
	case "杂费":
		l := h.lease(a.ID)
		check(a.Note != "" && a.Amount > 0, "请填项目和金额")
		h.addBill(*l, a, a.Op, a.Date, a.Date, []Line{{a.Note, a.Amount}})
	case "收款", "减免", "退款", "押金抵扣", "退押金", "冲正":
		date(a.Date)
		check(admin || a.Op == "收款", "需管理员确认")
		e := Entry{Uid(), "", "", a.Date, a.Op, a.Method, a.Note, a.Actor, "", a.Amount}
		if a.Op == "冲正" {
			check(a.Note != "", "请填写冲正原因")
			for _, old := range h.Entries {
				check(old.Reverse != a.ID, "已冲正")
				if old.ID == a.ID {
					check(old.Reverse == "" && old.Kind != "收押金", "不可冲正")
					if old.Kind == "收款" {
						var net int64
						for _, p := range h.Entries {
							if p.Bill == old.Bill && (p.Kind == "收款" || p.Kind == "退款") {
								net += p.Amount
							}
						}
						check(net >= old.Amount, "该收款已部分退款，请先核对并冲正退款")
					}
					e.Lease = old.Lease
					e.Bill = old.Bill
					e.Kind = old.Kind
					e.Amount = -old.Amount
					e.Reverse = old.ID
					e.Method = old.Method
				}
			}
			check(e.Reverse != "", "未找到流水")
		} else {
			check(a.Amount > 0, "金额需大于零")
			if a.Op == "退押金" {
				e.Lease = h.lease(a.ID).ID
				e.Amount = -a.Amount
			} else {
				b := h.bill(a.ID)
				e.Lease = b.Lease
				e.Bill = b.ID
				left := h.balance(*b)
				if a.Op == "退款" {
					check(a.Amount <= -left, "仅可退还多收款，错收请冲正")
					e.Amount = -a.Amount
				} else {
					check(a.Amount <= left, "金额超出应收")
				}
			}
		}
		h.Entries = append(h.Entries, e)
		check(h.deposit(e.Lease) >= 0, "押金不足")
	case "报修":
		check(!h.room(a.ID).Archived, "请先恢复房源")
		date(a.Date)
		check(a.Note != "", "请填写问题")
		h.Repairs = append(h.Repairs, Repair{Uid(), a.ID, a.Date, a.Note, 0, false})
	case "完工":
		date(a.Date)
		for i, r := range h.Repairs {
			if r.ID == a.ID && !r.Done {
				h.Repairs[i].Done = true
				h.Repairs[i].Cost = a.Amount
				h.Repairs[i].Date = a.Date
				return
			}
		}
		panic(Invalid("维修单不存在"))
	default:
		panic(Invalid(fmt.Sprintf("未知操作 %s", a.Op)))
	}
}
func (h *Home) applyRow(i int, row Action, admin bool) {
	defer func() {
		if e := recover(); e != nil {
			if msg, ok := e.(Invalid); ok {
				panic(Invalid(fmt.Sprintf("第 %d 项（%s）：%s", i+1, row.Op, msg)))
			}
			panic(e)
		}
	}()
	h.Apply(row, admin)
}
func (h *Home) person(p Tenant) string {
	if p.ID != "" {
		for _, t := range h.Tenants {
			if t.ID == p.ID {
				return p.ID
			}
		}
		panic(Invalid("档案不存在"))
	}
	check(strings.TrimSpace(p.Name) != "", "请输入姓名")
	p.ID = Uid()
	h.Tenants = append(h.Tenants, p)
	return p.ID
}
