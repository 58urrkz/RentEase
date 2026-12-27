package handler

import "database/sql"

type growth struct {
	Organizations, Billed, Paid, Active, Previous, Retained int
	Payments30, Refunds30                                   int64
}
type source struct {
	Channel                     string
	Registrations, Billed, Paid int
}

// One row per organization prevents multiplying bill and order counts.
func growthReport(tx *sql.Tx) (growth, []source) {
	var g growth
	channels := scan(tx, `SELECT COALESCE(s.channel,'历史来源未知'),COUNT(*),
 SUM(EXISTS(SELECT 1 FROM bills b WHERE b.organization_id=o.id)),
 SUM(EXISTS(SELECT 1 FROM service_orders p WHERE p.organization_id=o.id AND p.status='已支付' AND p.amount>0))
 FROM organizations o LEFT JOIN organization_sources s ON s.organization_id=o.id
 WHERE EXISTS(SELECT 1 FROM memberships m WHERE m.organization_id=o.id AND m.invite IS NULL)
 GROUP BY 1 ORDER BY 2 DESC,MAX(o.created) DESC,1`, func(rows *sql.Rows) (s source) {
		must(rows.Scan(&s.Channel, &s.Registrations, &s.Billed, &s.Paid))
		g.Organizations += s.Registrations
		g.Billed += s.Billed
		g.Paid += s.Paid
		return
	})
	must(tx.QueryRow(`SELECT COUNT(IF(recent,1,NULL)),COUNT(IF(previous_week,1,NULL)),COUNT(IF(recent AND previous_week,1,NULL))
 FROM (SELECT organization_id,MAX(created>=NOW()-INTERVAL 7 DAY) recent,MAX(created<NOW()-INTERVAL 7 DAY) previous_week
 FROM organization_events e WHERE created>=NOW()-INTERVAL 14 DAY AND created<=NOW() AND operation!='自动出账'
 AND EXISTS(SELECT 1 FROM memberships m WHERE m.organization_id=e.organization_id AND m.invite IS NULL)
 GROUP BY organization_id) activity`).Scan(&g.Active, &g.Previous, &g.Retained))
	must(tx.QueryRow(`SELECT COALESCE(SUM(IF(kind='模拟支付',amount,0)),0),COALESCE(SUM(IF(kind='模拟退款',-amount,0)),0)
 FROM service_transactions WHERE created>=NOW()-INTERVAL 30 DAY AND created<=NOW()`).Scan(&g.Payments30, &g.Refunds30))
	if len(channels) > 50 {
		channels = channels[:50]
	}
	return g, channels
}
