package handler

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"github.com/go-sql-driver/mysql"
	"net/http"
	"os"
	"rentease/internal/dto"
	"rentease/internal/model"
	"strings"
)

type organization struct{ ID, Name, Role string }
type workspace struct {
	Devices      []device
	DeviceSecret string `json:",omitempty"`
	Listings     []listing
	Viewings     []viewing
	Subscription *subscription
	Notices      []notice
	Tickets      []ticket
	Bindings     []binding
	Requests     []residentRequest
	dto.Response
	OrganizationID string
	Organizations  []organization
}
type accountInput struct {
	dto.Credentials
	Organization, OrganizationID, Channel string
}
type account struct {
	tx              *sql.Tx
	uid, org, token string
	me              dto.Member
}

func (a *account) exec(q string, args ...any) int64 {
	rr, err := a.tx.Exec(q, args...)
	var dup *mysql.MySQLError
	if errors.As(err, &dup) && dup.Number == 1062 {
		panic(model.Invalid("账号或记录已存在"))
	}
	must(err)
	n, err := rr.RowsAffected()
	must(err)
	return n
}
func (a *account) log(op, target string) {
	a.exec("INSERT INTO organization_events(organization_id,operation,actor,target,request_id) VALUES(?,?,?,?,?)", a.org, op, a.me.Name, target, model.Uid())
}
func (a *account) login(c accountInput, register bool) string {
	c.Name = strings.TrimSpace(c.Name)
	check(c.Name != "" && len(c.Name) <= 64 && len(c.Password) <= 256 && len(c.Code) <= 256, "账号或密码格式错误")
	if register {
		c.Organization = strings.TrimSpace(c.Organization)
		check(c.Organization != "" && len(c.Organization) <= 128 && len(c.Channel) <= 64 && len(c.Password) >= 10, "请填写组织名称，密码至少10字节")
		a.org = model.Uid()
		a.uid = model.Uid()
		salt := model.Uid()
		a.exec("INSERT INTO users(id,name,salt,password_hash,channel) VALUES(?,?,?,?,?)", a.uid, c.Name, salt, hash(c.Password, salt), c.Channel)
		a.exec("INSERT INTO organizations(id,name,settings) VALUES(?,?,JSON_OBJECT())", a.org, c.Organization)
		a.exec("INSERT INTO organization_sources(organization_id,channel) VALUES(?,COALESCE(NULLIF(?,''),'直接访问'))", a.org, strings.TrimSpace(c.Channel))
		a.exec("INSERT INTO memberships(organization_id,user_id,role) VALUES(?,?,'管理员')", a.org, a.uid)
	} else {
		var saved []byte
		var salt sql.NullString
		err := a.tx.QueryRow("SELECT id,salt,password_hash FROM users WHERE name=? AND enabled=1 FOR UPDATE", c.Name).Scan(&a.uid, &salt, &saved)
		if errors.Is(err, sql.ErrNoRows) {
			hash(c.Password, "missing")
			panic(model.Invalid("账号或密码错误"))
		}
		must(err)
		if len(saved) > 0 {
			check(subtle.ConstantTimeCompare(hash(c.Password, salt.String), saved) == 1, "账号或密码错误")
		} else {
			check(c.Code != "" && len(c.Password) >= 10, "请使用邀请码激活，密码至少10字节")
		}
		if c.Code != "" {
			err = a.tx.QueryRow("SELECT organization_id FROM memberships WHERE user_id=? AND invite=? AND expires>NOW() FOR UPDATE", a.uid, digest(c.Code)).Scan(&a.org)
			check(!errors.Is(err, sql.ErrNoRows), "邀请码无效或过期")
			must(err)
			if len(saved) == 0 {
				s := model.Uid()
				a.exec("UPDATE users SET salt=?,password_hash=? WHERE id=?", s, hash(c.Password, s), a.uid)
			}
			a.exec("UPDATE memberships SET invite=NULL,expires=NULL WHERE organization_id=? AND user_id=?", a.org, a.uid)
		} else {
			err = a.tx.QueryRow("SELECT m.organization_id FROM memberships m JOIN organizations o ON m.organization_id=o.id WHERE m.user_id=? AND m.invite IS NULL AND o.enabled=1 AND (?='' OR o.id=?) ORDER BY (m.role='管理员') DESC,o.created,o.id LIMIT 1", a.uid, c.OrganizationID, c.OrganizationID).Scan(&a.org)
			check(!errors.Is(err, sql.ErrNoRows), "没有可用的组织")
			must(err)
		}
	}
	return a.issue()
}
func (a *account) issue() string {
	s := model.Uid() + model.Uid()
	a.token = digest(s)
	a.exec("INSERT INTO platform_sessions(token,organization_id,user_id,expires) VALUES(?,?,?,NOW()+INTERVAL 12 HOUR)", a.token, a.org, a.uid)
	return s
}
func platformCookie(w http.ResponseWriter, s string) {
	c := &http.Cookie{Name: "rent_platform", Value: s, Path: "/api/v2", HttpOnly: true, Secure: os.Getenv("SECURE") == "1", SameSite: http.SameSiteStrictMode}
	if s == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}
func (a *account) authenticate() bool {
	err := a.tx.QueryRow("SELECT s.user_id,s.organization_id,u.name,m.role FROM platform_sessions s JOIN memberships m ON m.organization_id=s.organization_id AND m.user_id=s.user_id JOIN users u ON u.id=s.user_id JOIN organizations o ON o.id=s.organization_id WHERE s.token=? AND s.expires>NOW() AND m.invite IS NULL AND u.enabled=1 AND o.enabled=1 FOR SHARE OF s,m,u", a.token).Scan(&a.uid, &a.org, &a.me.Name, &a.me.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	must(err)
	return true
}
func (a *account) member(op string, c dto.Credentials) string {
	check(a.me.Role == "管理员", "需管理员")
	c.Name = strings.TrimSpace(c.Name)
	check(len(c.Name) > 0 && len(c.Name) <= 64, "请填写有效账号")
	if op != "remove" {
		check(c.Role == "只读" || c.Role == "经办", "权限无效")
	}
	if op == "invite" {
		code := model.Uid()
		a.exec("INSERT INTO users(id,name) VALUES(?,?) ON DUPLICATE KEY UPDATE id=id", model.Uid(), c.Name)
		var uid string
		must(a.tx.QueryRow("SELECT id FROM users WHERE name=?", c.Name).Scan(&uid))
		check(uid != a.uid, "不能邀请自己")
		a.exec("DELETE FROM memberships WHERE user_id=? AND organization_id=? AND invite IS NOT NULL AND expires<=NOW()", uid, a.org)
		n := a.exec("UPDATE memberships SET invite=?,role=?,expires=NOW()+INTERVAL 1 DAY WHERE user_id=? AND organization_id=? AND invite IS NOT NULL", digest(code), c.Role, uid, a.org)
		if n == 0 {
			m := a.usage()
			check(m.Members < m.Current.Members, "已达成员限额，请先移除成员或升级套餐")
			a.exec("INSERT INTO memberships(organization_id,user_id,role,invite,expires) VALUES(?,?,?,?,NOW()+INTERVAL 1 DAY)", a.org, uid, c.Role, digest(code))
		}
		a.log("邀请成员", c.Name)
		return code
	}
	var uid string
	err := a.tx.QueryRow("SELECT m.user_id FROM memberships m JOIN users u ON m.user_id=u.id WHERE m.organization_id=? AND u.name=? AND m.role!='管理员' FOR UPDATE", a.org, c.Name).Scan(&uid)
	check(!errors.Is(err, sql.ErrNoRows), "未找到可管理的成员")
	must(err)
	if op == "remove" {
		a.exec("DELETE FROM memberships WHERE organization_id=? AND user_id=?", a.org, uid)
		a.log("移除成员", c.Name)
	} else {
		a.exec("UPDATE memberships SET role=? WHERE organization_id=? AND user_id=?", c.Role, a.org, uid)
		a.exec("DELETE FROM platform_sessions WHERE organization_id=? AND user_id=?", a.org, uid)
		a.log("变更权限", c.Name)
	}
	return ""
}
