package handler

import (
	"crypto/subtle"
	"database/sql"
	"rentease/internal/model"
)

type closeInput struct{ Current, Confirm, Name string }

func (a *account) verifyCurrent(resident bool, current string) {
	query := "SELECT salt,password_hash FROM users WHERE id=? AND enabled=1 FOR UPDATE"
	if resident {
		query = "SELECT salt,password_hash FROM residents WHERE id=? FOR UPDATE"
	}
	check(len(current) > 0 && len(current) <= 256, "请输入当前密码")
	var salt string
	var saved []byte
	must(a.tx.QueryRow(query, a.uid).Scan(&salt, &saved))
	check(subtle.ConstantTimeCompare(hash(current, salt), saved) == 1, "当前密码错误")
}

func (a *account) transferAdmin(c closeInput) {
	check(a.me.Role == "管理员" && c.Confirm == "转交管理员", "请确认转交管理员")
	a.verifyCurrent(false, c.Current)
	a.lockOrganization()
	check(a.exec("UPDATE memberships m JOIN users u ON u.id=m.user_id SET m.role='管理员' WHERE m.organization_id=? AND m.invite IS NULL AND m.user_id<>? AND m.role<>'管理员' AND u.enabled=1 AND u.password_hash IS NOT NULL AND u.name=?", a.org, a.uid, c.Name) == 1, "请选择已激活的其他成员")
	check(a.exec("UPDATE memberships SET role='经办' WHERE organization_id=? AND user_id=? AND role='管理员'", a.org, a.uid) == 1, "权限已变更")
	a.exec("DELETE s FROM platform_sessions s JOIN users u ON u.id=s.user_id WHERE s.organization_id=? AND (s.user_id=? OR u.name=?)", a.org, a.uid, c.Name)
	a.log("转交管理员", c.Name)
}

func (a *account) closeAccount(resident bool, current, confirm string) {
	check(confirm == "注销账号", "请输入注销账号进行确认")
	a.verifyCurrent(resident, current)
	// Keep historical foreign keys, replacing credentials and the login name.
	alias := "已注销的历史账号不可用于登录" + model.Uid()
	scope := "landlord"
	if resident {
		scope = "resident"
		a.exec("DELETE FROM resident_sessions WHERE resident_id=?", a.uid)
		a.exec("DELETE FROM resident_links WHERE resident_id=?", a.uid)
		a.exec("UPDATE residents SET name=?,salt=?,password_hash=RANDOM_BYTES(32) WHERE id=?", alias, model.Uid(), a.uid)
	} else {
		admins := scan(a.tx, "SELECT organization_id FROM memberships WHERE user_id=? AND role='管理员' AND invite IS NULL ORDER BY organization_id FOR UPDATE", func(r *sql.Rows) (id string) { must(r.Scan(&id)); return }, a.uid)
		for _, org := range admins {
			var id string
			must(a.tx.QueryRow("SELECT id FROM organizations WHERE id=? FOR UPDATE", org).Scan(&id))
			var occupied bool
			must(a.tx.QueryRow("SELECT EXISTS(SELECT 1 FROM memberships WHERE organization_id=? AND user_id<>?) OR EXISTS(SELECT 1 FROM rooms WHERE organization_id=?) OR EXISTS(SELECT 1 FROM service_orders WHERE organization_id=?)", org, a.uid, org, org).Scan(&occupied))
			check(!occupied, "请先在有其他成员、房源或订单的组织中转交管理员权限")
			a.exec("UPDATE organizations SET enabled=0 WHERE id=?", org)
		}
		a.exec("DELETE FROM memberships WHERE user_id=?", a.uid)
		a.exec("UPDATE users SET name=?,enabled=0,salt=NULL,password_hash=NULL,channel=NULL WHERE id=?", alias, a.uid)
	}
	a.exec("DELETE FROM account_recovery WHERE scope_name=? AND account_id=?", scope, a.uid)
	a.exec("INSERT INTO operator_events(actor,operation,target) VALUES('自助服务','注销账号',?)", scope)
}
