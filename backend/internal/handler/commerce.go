package handler

import (
	"database/sql"
	"errors"
	"os"
	"regexp"
	"rentease/internal/model"
	"strconv"
	"strings"
)

var couponPattern = regexp.MustCompile("^[A-Z0-9_-]{4,32}$")

func (a *account) commerceAdmin(path string, c operatorInput, audit func(string, string)) {
	switch path {
	case "plan":
		p := c.Plan
		check(p.Rooms >= 1 && p.Rooms <= 100000 && p.Members >= 1 && p.Members <= 5000 && p.Storage >= 1 && p.Storage <= 100000 && p.Trial >= 0 && p.Trial <= 90, "套餐限额或试用期无效")
		check(p.Tier == 0 && p.Price == 0 && p.Trial == 0 || p.Tier > 0 && p.Price > 0 && p.Price <= 10000000, "请核对套餐价格")
		check(a.exec("UPDATE service_plans SET price=?,trial_days=?,room_limit=?,member_limit=?,storage_mb=?,revision=revision+1 WHERE tier=? AND revision=?", p.Price, p.Trial, p.Rooms, p.Members, p.Storage, p.Tier, p.Revision) == 1, "配置已更新，请刷新")
		audit("调整套餐", strconv.Itoa(p.Tier))
	case "promotion":
		p := c.Campaign
		check(p.Bonus >= 0 && p.Bonus <= 90, "赠送天数须在0至90之间")
		code := strings.ToUpper(strings.TrimSpace(p.Code))
		check(couponPattern.MatchString(code) && p.Discount >= 1 && p.Discount <= 10000000 && p.Capacity >= 1 && p.Capacity <= 1000000 && p.Days >= 1 && p.Days <= 365, "请核对优惠码、额度、数量和有效期")
		a.exec("INSERT INTO promotions(code,discount,capacity,expires) VALUES(?,?,?,NOW()+INTERVAL ? DAY)", code, p.Discount, p.Capacity, p.Days)
		a.exec("INSERT INTO promotion_rewards VALUES(?,?)", code, p.Bonus)
		audit("创建优惠活动", code)
	case "disable-promotion":
		check(a.exec("UPDATE promotions SET enabled=0 WHERE code=? AND enabled=1", c.ID) == 1, "活动不存在或已结束")
		audit("结束活动", c.ID)
	case "refund":
		check(os.Getenv("RENT_SIMULATE_PAYMENTS") == "1", "未接入退款服务")
		err := a.tx.QueryRow("SELECT organization_id FROM service_orders WHERE id=?", c.ID).Scan(&a.org)
		check(!errors.Is(err, sql.ErrNoRows), "订单不存在")
		must(err)
		a.lockOrganization()
		var status string
		var amount, tier int
		var valid bool
		must(a.tx.QueryRow("SELECT status,amount,tier,COALESCE(ends>NOW(),0) FROM service_orders WHERE id=? FOR UPDATE", c.ID).Scan(&status, &amount, &tier, &valid))
		if status == "已退款" {
			return
		}
		check(status == "已支付" && valid, "只能退未结束的已支付订单")
		// The organization and order are locked. Do not create a refund for
		// a missing, inconsistent, or already reversed payment.
		report := reconcileOrders(a.tx, operatorInput{ID: c.ID})
		check(report.Checked == 1 && report.Problems == 0, "订单与流水不符，请先逐单核对")
		var latest string
		must(a.tx.QueryRow("SELECT id FROM service_orders WHERE organization_id=? AND tier=? AND status='已支付' ORDER BY ends DESC LIMIT 1 FOR UPDATE", a.org, tier).Scan(&latest))
		check(latest == c.ID, "请先退还后续续费订单")
		a.exec("UPDATE service_orders SET status='已退款' WHERE id=?", c.ID)
		a.exec("INSERT INTO service_transactions(id,order_id,kind,amount) VALUES(?,?,'模拟退款',?)", model.Uid(), c.ID, -amount)
		audit("模拟退款", c.ID)
	}
}

type payment struct {
	ID, Order, Kind, Created string
	Amount                   int64
}

func commerceReport(tx *sql.Tx) map[string]any {
	var paid, refunded, expected int64
	must(tx.QueryRow("SELECT COALESCE(SUM(GREATEST(amount,0)),0),COALESCE(SUM(GREATEST(-amount,0)),0),(SELECT COALESCE(SUM(amount),0) FROM service_orders WHERE status='已支付') FROM service_transactions").Scan(&paid, &refunded, &expected))
	return map[string]any{
		"Paid": paid, "Refunded": refunded, "Difference": paid - refunded - expected,
		"Plans":  scan(tx, planSQL+" ORDER BY tier", planRow),
		"Orders": scan(tx, ordersSQL+" ORDER BY created DESC,id DESC LIMIT 200", orderRow),
		"Campaigns": scan(tx, "SELECT code,discount,capacity,used,CAST(expires AS CHAR),enabled AND expires>NOW() AND used<capacity,COALESCE(bonus_days,0) FROM promotions LEFT JOIN promotion_rewards USING(code) ORDER BY expires DESC LIMIT 100", func(r *sql.Rows) (p promotion) {
			must(r.Scan(&p.Code, &p.Discount, &p.Capacity, &p.Used, &p.Expires, &p.Enabled, &p.Bonus))
			return
		}),
		"Payments": scan(tx, "SELECT id,order_id,kind,amount,CAST(created AS CHAR) FROM service_transactions ORDER BY created DESC LIMIT 200", func(r *sql.Rows) (p payment) { must(r.Scan(&p.ID, &p.Order, &p.Kind, &p.Amount, &p.Created)); return }),
	}
}
