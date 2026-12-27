package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"rentease/internal/model"
	"rentease/internal/service"
	"slices"
	"time"
)

type decision struct {
	ID, Lease, Tenant, Reply string
	Approve                  *bool
}
type binding struct {
	Lease, Tenant string
	Bound         bool
}

func (a *account) links(res *workspace) {
	res.Bindings = scan(a.tx, "SELECT lease_id,tenant_id,resident_id IS NOT NULL FROM resident_links WHERE organization_id=? AND (resident_id IS NOT NULL OR expires>NOW())", func(r *sql.Rows) (b binding) { must(r.Scan(&b.Lease, &b.Tenant, &b.Bound)); return }, a.org)
	res.Requests = scan(a.tx, requestSQL+" ORDER BY created DESC", requestRow, a.org)
}
func (a *account) inviteResident(h *model.Home, c decision, unlink bool) string {
	var lease model.Lease
	for _, l := range h.Leases {
		if l.ID == c.Lease {
			lease = l
			break
		}
	}
	check(slices.Contains(lease.People, c.Tenant), "租约和入住人不匹配")
	if unlink {
		a.exec("DELETE FROM resident_links WHERE organization_id=? AND lease_id=? AND tenant_id=?", a.org, c.Lease, c.Tenant)
		a.log("解除租客绑定", c.Lease)
		return ""
	}
	check(lease.Closed == "", "已退租")
	code := model.Uid()
	a.exec("DELETE FROM resident_links WHERE organization_id=? AND lease_id=? AND tenant_id=? AND resident_id IS NULL", a.org, c.Lease, c.Tenant)
	a.exec("INSERT INTO resident_links(organization_id,lease_id,tenant_id,invite,expires) VALUES(?,?,?,?,NOW()+INTERVAL 1 DAY)", a.org, c.Lease, c.Tenant, digest(code))
	a.log("邀请租客", c.Lease)
	return code
}
func (a *account) proof(w http.ResponseWriter, id string) {
	var mime string
	var data []byte
	err := a.tx.QueryRow("SELECT mime,proof FROM resident_requests WHERE organization_id=? AND id=? AND kind='缴费'", a.org, id).Scan(&mime, &data)
	check(!errors.Is(err, sql.ErrNoRows), "凭证不存在")
	must(err)
	a.log("查看缴费凭证", id)
	must(a.tx.Commit())
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", "attachment")
	w.Write(data)
}
func (a *account) review(h *model.Home, c decision) {
	check(c.Approve != nil, "请明确选择受理或拒绝")
	var kind, lease, bill, status, note string
	var amount int64
	err := a.tx.QueryRow("SELECT kind,lease_id,COALESCE(bill_id,''),status,note,amount FROM resident_requests WHERE organization_id=? AND id=? FOR UPDATE", a.org, c.ID).Scan(&kind, &lease, &bill, &status, &note, &amount)
	check(!errors.Is(err, sql.ErrNoRows), "申请不存在")
	must(err)
	if status != "待处理" {
		return
	}
	check(len([]rune(c.Reply)) <= 512, "回复过长")
	status = "已拒绝"
	if *c.Approve {
		status = "已受理"
		act := model.Action{Key: "resident-" + c.ID, Actor: a.me.Name, Revision: h.Revision, Date: time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)}
		if kind == "缴费" {
			act.Op = "收款"
			act.ID = bill
			act.Amount = amount
			act.Method = "凭证核验"
			status = "已入账"
		} else if kind == "报修" {
			for _, l := range h.Leases {
				if l.ID == lease && l.Closed == "" {
					act.ID = l.Room
				}
			}
			check(act.ID != "", "已退租，请另行联系")
			act.Op = "报修"
			act.Note = note
		}
		if act.Op != "" {
			must(service.ApplyOrganization(a.tx, a.org, a.uid, h, act, true, true))
		}
	}
	a.exec("UPDATE resident_requests SET status=?,reply=? WHERE organization_id=? AND id=?", status, c.Reply, a.org, c.ID)
	a.log(kind+status, c.ID)
}
