package handler

import (
	"database/sql"
	"regexp"
	"strings"
	"time"
)

const (
	reconciliationPageSize = 20
	maxStatementRows       = 10000
)

var serviceOrderID = regexp.MustCompile("^[a-f0-9]{32}$")

type orderCheck struct {
	ID, Org, Status, Created           string
	Amount, Paid, Refunded, Difference int64
	PaymentID, RefundID, Issue         string
	OtherCount                         int
}

type reconciliation struct {
	Page, Size, Checked, Problems, Total int
	Items                                []orderCheck
}

// Compare both legs separately. A fully refunded order with no movements has
// zero net difference, as do pairs of over- and under-payments in aggregate.
const orderChecks = `WITH movements AS (
 SELECT o.id, o.organization_id, o.created, o.status, o.price, o.amount, o.coupon,
 COALESCE(MAX(IF(t.kind='模拟支付',t.id,NULL)),'') payment_id,
 COALESCE(MAX(IF(t.kind='模拟退款',t.id,NULL)),'') refund_id,
 COALESCE(SUM(IF(t.kind='模拟支付',t.amount,0)),0) paid,
 COALESCE(SUM(IF(t.kind='模拟退款',-t.amount,0)),0) refunded,
 COUNT(IF(t.kind NOT IN ('模拟支付','模拟退款'),1,NULL)) other_count,
 COALESCE(SUM(t.amount),0)-IF(o.status='已支付',o.amount,0) difference
 FROM service_orders o LEFT JOIN service_transactions t ON t.order_id=o.id
 WHERE (?='' OR o.id=?)
 GROUP BY o.id
), checks AS (
 SELECT m.*, CASE
 WHEN other_count>0 THEN '存在未知流水类型'
 WHEN status NOT IN ('待支付','已取消','试用','已支付','已退款') THEN '未知订单状态'
 WHEN status='试用' AND (amount<>0 OR coupon<>'') THEN '试用订单金额异常'
 WHEN status<>'试用' AND (amount<=0 OR amount>price OR (coupon='' AND amount<>price)) THEN '订单金额异常'
 WHEN coupon<>'' AND (p.code IS NULL OR p.discount<=0 OR amount<>price-p.discount) THEN '优惠金额不符'
 WHEN coupon<>'' AND status IN ('已支付','已退款') AND
      (u.order_id IS NULL OR u.code<>coupon OR u.organization_id<>m.organization_id) THEN '优惠核销不符'
 WHEN u.order_id IS NOT NULL AND (coupon='' OR status NOT IN ('已支付','已退款')) THEN '存在多余优惠核销'
 WHEN status IN ('待支付','已取消','试用') AND (payment_id<>'' OR refund_id<>'') THEN '非支付订单存在流水'
 WHEN status IN ('已支付','已退款') AND payment_id='' THEN '缺少支付流水'
 WHEN status IN ('已支付','已退款') AND paid<>amount THEN '支付金额不符'
 WHEN status='已支付' AND refund_id<>'' THEN '已支付订单存在退款流水'
 WHEN status='已退款' AND refund_id='' THEN '缺少退款流水'
 WHEN status='已退款' AND refunded<>amount THEN '退款金额不符'
 ELSE '' END issue
 FROM movements m
 LEFT JOIN promotions p ON p.code=m.coupon
 LEFT JOIN promotion_uses u ON u.order_id=m.id
) `

func reconcileOrders(tx *sql.Tx, c operatorInput) reconciliation {
	id := strings.ToLower(strings.TrimSpace(c.ID))
	check(id == "" || serviceOrderID.MatchString(id), "请输入完整的 32 位订单号")
	check(c.Page >= 0 && c.Page <= 1000000, "对账页码无效")
	r := reconciliation{Size: reconciliationPageSize}
	must(tx.QueryRow(orderChecks+"SELECT COUNT(*),COUNT(NULLIF(issue,'')) FROM checks", id, id).Scan(&r.Checked, &r.Problems))
	r.Total = r.Checked
	if c.IssuesOnly {
		r.Total = r.Problems
	}
	r.Page = min(max(c.Page, 1), max(1, (r.Total+r.Size-1)/r.Size))
	r.Items = scan(tx, orderChecks+`SELECT id,organization_id,
 IF(status='待支付' AND created<=NOW()-INTERVAL 30 MINUTE,'已超时',status),
 CAST(created AS CHAR),amount,paid,refunded,difference,payment_id,refund_id,issue,other_count
 FROM checks WHERE (?=0 OR issue<>'')
 ORDER BY created DESC,id DESC LIMIT ? OFFSET ?`, func(rows *sql.Rows) (v orderCheck) {
		must(rows.Scan(&v.ID, &v.Org, &v.Status, &v.Created, &v.Amount, &v.Paid, &v.Refunded, &v.Difference, &v.PaymentID, &v.RefundID, &v.Issue, &v.OtherCount))
		return
	}, id, id, c.IssuesOnly, r.Size, (r.Page-1)*r.Size)
	return r
}

type statementLine struct {
	Order, Kind string
	Amount      int64
}

type dailyStatement struct {
	Day   string
	Items []statementLine
}

// The database stores DATETIME values in UTC. Use the transaction timestamp,
// not order creation, so a later refund falls into its own Beijing calendar day.
func readStatement(tx *sql.Tx, day string) dailyStatement {
	d, err := time.Parse(time.DateOnly, day)
	check(err == nil && d.Year() >= 1900 && d.Year() < 2200, "对账日期无效")
	var utc bool
	must(tx.QueryRow("SELECT NOW()=UTC_TIMESTAMP()").Scan(&utc))
	check(utc, "请先确认数据库时区为 UTC")
	start := d.Add(-8 * time.Hour)
	items := scan(tx, `SELECT order_id,kind,amount FROM service_transactions
 WHERE created>=? AND created<? ORDER BY created,id LIMIT ?`, func(rows *sql.Rows) (line statementLine) {
		must(rows.Scan(&line.Order, &line.Kind, &line.Amount))
		check(serviceOrderID.MatchString(line.Order), "平台流水订单号异常，请先逐单核对")
		switch line.Kind {
		case "模拟支付":
			line.Kind = "支付"
			check(line.Amount > 0, "平台支付金额异常，请先逐单核对")
		case "模拟退款":
			line.Kind = "退款"
			check(line.Amount < 0, "平台退款金额异常，请先逐单核对")
		default:
			check(false, "平台流水类型异常，请先逐单核对")
		}
		return
	}, start.Format(time.DateTime), start.AddDate(0, 0, 1).Format(time.DateTime), maxStatementRows+1)
	check(len(items) <= maxStatementRows, "当日流水超过 10000 条，未生成不完整的账单")
	return dailyStatement{Day: day, Items: items}
}
