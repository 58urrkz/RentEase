package handler

import (
	"database/sql"
	"errors"
	"os"
	"rentease/internal/model"
	"strings"
)

type plan struct {
	Tier, Price, Trial, Rooms, Members, Storage, Revision int
	Label                                                 string
}
type promotion struct {
	Bonus                          int
	Code, Expires                  string
	Discount, Capacity, Used, Days int
	Enabled                        bool
}
type serviceOrder struct {
	Bonus                                          int
	ID, Org, Status, Coupon, Created, Starts, Ends string
	Tier, Price, Amount                            int
}
type orderCommand struct {
	Op, ID, Key, Coupon string
	Tier, Revision      int
}
type subscription struct {
	Current               plan
	Until                 string
	Rooms, Members        int
	Bytes                 int64
	TrialUsed, Simulation bool
	Plans                 []plan
	Orders                []serviceOrder
}

func openRooms(h *model.Home) int {
	n := 0
	for _, r := range h.Rooms {
		if !r.Archived {
			n++
		}
	}
	return n
}
func (a *account) lockOrganization() {
	var id string
	must(a.tx.QueryRow("SELECT id FROM organizations WHERE id=? AND enabled=1 FOR UPDATE", a.org).Scan(&id))
}

const planSQL = "SELECT tier,label,price,trial_days,room_limit,member_limit,storage_mb,revision FROM service_plans"

func planRow(r *sql.Rows) (p plan) {
	must(r.Scan(&p.Tier, &p.Label, &p.Price, &p.Trial, &p.Rooms, &p.Members, &p.Storage, &p.Revision))
	return
}

const ordersSQL = "SELECT id,organization_id,tier,price,amount,coupon,IF(status='待支付' AND created<=NOW()-INTERVAL 30 MINUTE,'已超时',status),CAST(created AS CHAR),COALESCE(CAST(starts AS CHAR),''),COALESCE(CAST(ends AS CHAR),''),COALESCE((SELECT bonus_days FROM promotion_rewards WHERE code=coupon),0) FROM service_orders"

func orderRow(r *sql.Rows) (o serviceOrder) {
	must(r.Scan(&o.ID, &o.Org, &o.Tier, &o.Price, &o.Amount, &o.Coupon, &o.Status, &o.Created, &o.Starts, &o.Ends, &o.Bonus))
	return
}

func (a *account) usage() subscription {
	var s subscription
	var tier int
	err := a.tx.QueryRow("SELECT tier,CAST(ends AS CHAR) FROM service_orders WHERE organization_id=? AND status IN ('已支付','试用') AND starts<=NOW() AND ends>NOW() ORDER BY tier DESC,ends DESC LIMIT 1", a.org).Scan(&tier, &s.Until)
	if !errors.Is(err, sql.ErrNoRows) {
		must(err)
	}
	if tier > 0 {
		must(a.tx.QueryRow("SELECT CAST(MAX(ends) AS CHAR) FROM service_orders WHERE organization_id=? AND tier=? AND status IN ('已支付','试用')", a.org, tier).Scan(&s.Until))
	}
	s.Plans = scan(a.tx, planSQL+" ORDER BY tier", planRow)
	for _, p := range s.Plans {
		if p.Tier == tier {
			s.Current = p
		}
	}
	must(a.tx.QueryRow("SELECT (SELECT COUNT(*) FROM rooms WHERE organization_id=? AND archived_value='false'),(SELECT COUNT(*) FROM memberships WHERE organization_id=? AND (invite IS NULL OR expires>NOW())),(SELECT COALESCE(SUM(OCTET_LENGTH(data)),0) FROM attachments WHERE organization_id=?),EXISTS(SELECT 1 FROM service_orders WHERE organization_id=? AND status='试用')", a.org, a.org, a.org, a.org).Scan(&s.Rooms, &s.Members, &s.Bytes, &s.TrialUsed))
	s.Simulation = os.Getenv("RENT_SIMULATE_PAYMENTS") == "1"
	return s
}
func (a *account) subscription() *subscription {
	s := a.usage()
	s.Orders = scan(a.tx, ordersSQL+" WHERE organization_id=? ORDER BY created DESC,id DESC LIMIT 100", orderRow, a.org)
	return &s
}

// All lifecycle transitions hold the organization lock. Monetary values are server-side cents.
func (a *account) order(c orderCommand) {
	c.Coupon = strings.ToUpper(strings.TrimSpace(c.Coupon))
	if c.Op == "支付" || c.Op == "取消" {
		a.settle(c)
		return
	}
	check(c.Op == "下单" || c.Op == "试用", "未知订单操作")
	check(c.Op != "下单" || os.Getenv("RENT_SIMULATE_PAYMENTS") == "1", "未接入支付服务，暂不能创建付费订单")
	check(len(c.Key) >= 16 && len(c.Key) <= 80 && len(c.Coupon) <= 32, "请检查请求编号和优惠码")
	var tier int
	var code, status string
	err := a.tx.QueryRow("SELECT tier,coupon,status FROM service_orders WHERE organization_id=? AND request_key=?", a.org, c.Key).Scan(&tier, &code, &status)
	if err == nil {
		check(tier == c.Tier && code == c.Coupon && (status == "试用") == (c.Op == "试用"), "操作编号已占用")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		must(err)
	}
	s := a.usage()
	plans := scan(a.tx, planSQL+" WHERE tier=? AND tier>0 FOR SHARE", planRow, c.Tier)
	check(len(plans) == 1, "套餐不存在")
	p := plans[0]
	check(c.Revision == p.Revision, "套餐内容已变更，请刷新后重试")
	id := model.Uid()
	if c.Op == "试用" {
		check(c.Coupon == "" && !s.TrialUsed && s.Current.Tier == 0 && p.Trial > 0, "当前组织无法申请试用")
		a.exec("INSERT INTO service_orders(id,organization_id,request_key,tier,price,amount,status,starts,ends) VALUES(?,?,?,?,?,0,'试用',NOW(),NOW()+INTERVAL ? DAY)", id, a.org, c.Key, p.Tier, p.Price, p.Trial)
	} else {
		check(p.Tier >= s.Current.Tier, "当前套餐有效期内仅可续费或升级")
		amount := p.Price
		if c.Coupon != "" {
			var discount int
			err = a.tx.QueryRow("SELECT discount FROM promotions p WHERE code=? AND enabled=1 AND expires>NOW() AND used<capacity AND NOT EXISTS(SELECT 1 FROM promotion_uses u WHERE u.code=p.code AND organization_id=?)", c.Coupon, a.org).Scan(&discount)
			check(!errors.Is(err, sql.ErrNoRows), "优惠码无效、已使用或已结束")
			must(err)
			check(discount < amount, "优惠额须小于套餐价格")
			amount -= discount
		}
		a.exec("INSERT INTO service_orders(id,organization_id,request_key,tier,price,amount,coupon,status) VALUES(?,?,?,?,?,?,?,'待支付')", id, a.org, c.Key, p.Tier, p.Price, amount, c.Coupon)
	}
	a.log("会员"+c.Op, id)
}
func (a *account) settle(c orderCommand) {
	var status, coupon string
	var amount, tier int
	var valid bool
	err := a.tx.QueryRow("SELECT status,coupon,amount,tier,created>NOW()-INTERVAL 30 MINUTE FROM service_orders WHERE organization_id=? AND id=? FOR UPDATE", a.org, c.ID).Scan(&status, &coupon, &amount, &tier, &valid)
	check(!errors.Is(err, sql.ErrNoRows), "订单不存在")
	must(err)
	if c.Op == "取消" {
		if status == "已取消" {
			return
		}
		check(status == "待支付", "订单无法取消")
		a.exec("UPDATE service_orders SET status='已取消' WHERE id=?", c.ID)
		a.log("取消订单", c.ID)
		return
	}
	check(os.Getenv("RENT_SIMULATE_PAYMENTS") == "1", "未接入支付服务")
	if status == "已支付" || status == "已退款" {
		return
	}
	check(valid && status == "待支付", "订单已关闭或超时")
	check(tier >= a.usage().Current.Tier, "请重新选择套餐")
	bonus := 0
	if coupon != "" {
		must(a.tx.QueryRow("SELECT COALESCE(MAX(bonus_days),0) FROM promotion_rewards WHERE code=?", coupon).Scan(&bonus))
		check(a.exec("UPDATE promotions SET used=used+1 WHERE code=? AND enabled=1 AND expires>NOW() AND used<capacity", coupon) == 1, "优惠已结束，请重新下单")
		a.exec("INSERT INTO promotion_uses(code,organization_id,order_id) VALUES(?,?,?)", coupon, a.org, c.ID)
	}
	var start string
	must(a.tx.QueryRow("SELECT CAST(GREATEST(NOW(),COALESCE(MAX(ends),NOW())) AS CHAR) FROM service_orders WHERE organization_id=? AND tier=? AND status IN ('已支付','试用')", a.org, tier).Scan(&start))
	a.exec("UPDATE service_orders SET status='已支付',starts=?,ends=DATE_ADD(?,INTERVAL ? DAY) WHERE id=?", start, start, 30+bonus, c.ID)
	a.exec("INSERT INTO service_transactions(id,order_id,kind,amount) VALUES(?,?,'模拟支付',?)", model.Uid(), c.ID, amount)
	a.log("模拟支付", c.ID)
}
