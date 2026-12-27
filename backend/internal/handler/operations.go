package handler

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"rentease/internal/job"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"runtime"
	"strings"
)

type ticket struct {
	ID, Category, Body, Status, Reply, Created string
	Revision                                   int
}

const ticketSQL = "SELECT id,category,body,status,reply,CAST(created AS CHAR),revision FROM tickets"

func ticketRow(r *sql.Rows) (t ticket) {
	must(r.Scan(&t.ID, &t.Category, &t.Body, &t.Status, &t.Reply, &t.Created, &t.Revision))
	return
}

func validText(s string, n int) bool { return strings.TrimSpace(s) != "" && len([]rune(s)) <= n }

func InitOperators(db *sql.DB, r io.Reader) error {
	var keys struct{ Admin, Support string }
	if err := json.NewDecoder(r).Decode(&keys); err != nil {
		return err
	}
	if len(keys.Admin) < 24 || len(keys.Support) < 24 || keys.Admin == keys.Support {
		return errors.New("invalid operator configuration")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, op := range []struct{ name, role, pass string }{{"ops", "管理员", keys.Admin}, {"support", "客服", keys.Support}} {
		salt := model.Uid()
		if _, err = tx.Exec("INSERT INTO operators(name,role,salt,password_hash) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE name=name", op.name, op.role, salt, hash(op.pass, salt)); err != nil {
			return err
		}
		var existing string
		var saved []byte
		if err = tx.QueryRow("SELECT salt,password_hash FROM operators WHERE name=?", op.name).Scan(&existing, &saved); err != nil {
			return err
		}
		if subtle.ConstantTimeCompare(saved, hash(op.pass, existing)) != 1 {
			return errors.New("operator file does not match existing accounts")
		}
	}
	return tx.Commit()
}

type operatorInput struct {
	Page                                                   int
	IssuesOnly                                             bool
	Day                                                    string
	NoticePage                                             int
	Audience, Key                                          string
	Code                                                   string
	Plan                                                   plan
	Campaign                                               promotion
	Name, Password, ID, Title, Body, Status, Reply, Search string
	Enabled                                                *bool
	Revision                                               int
}
type directoryRow struct {
	ID, Name, Created string
	Enabled           bool
}
type event struct{ Actor, Operation, Target, Created string }

func directoryScan(r *sql.Rows) (x directoryRow) {
	must(r.Scan(&x.ID, &x.Name, &x.Created, &x.Enabled))
	return
}

func Operations(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		check(r.Method == "POST", "请求方式无效")
		path := strings.TrimPrefix(r.URL.Path, "/api/v2/admin/")
		var c operatorInput
		check(json.NewDecoder(io.LimitReader(r.Body, 32768)).Decode(&c) == nil, "提交内容无效")
		var options *sql.TxOptions
		if path == "refund" || path == "publish" {
			options = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
		}
		if path == "reconcile" || path == "statement" {
			options = &sql.TxOptions{Isolation: sql.LevelRepeatableRead}
		}
		tx, err := db.BeginTx(r.Context(), options)
		must(err)
		defer tx.Rollback()
		a := account{tx: tx}
		cookie := http.Cookie{Name: "rent_ops", Path: "/api/v2/admin", HttpOnly: true, Secure: os.Getenv("SECURE") == "1", SameSite: http.SameSiteStrictMode}
		var name, role string
		audit := func(op, target string) {
			a.exec("INSERT INTO operator_events(actor,operation,target) VALUES(?,?,?)", name, op, target)
		}
		if path == "login" {
			check(len(c.Name) <= 64 && len(c.Password) <= 256, "登录信息无效")
			var salt string
			var saved []byte
			err = tx.QueryRow("SELECT name,role,salt,password_hash FROM operators WHERE name=?", c.Name).Scan(&name, &role, &salt, &saved)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				must(err)
			}
			if subtle.ConstantTimeCompare(hash(c.Password, salt), saved) != 1 || !a.verifyFactor(name, c.Code) {
				if name == "" {
					name = "未知账号"
				}
				audit("登录失败", "")
				must(tx.Commit())
				middleware.Fail(w, 401, "AUTH_REQUIRED", "账号、密码或动态码错误")
				return
			}
			cookie.Value = model.Uid() + model.Uid()
			a.exec("INSERT INTO operator_sessions VALUES(?,?,NOW()+INTERVAL 4 HOUR)", operatorSession(cookie.Value), name)
			audit("登录", "")
		} else {
			if s, e := r.Cookie(cookie.Name); e == nil {
				a.token = operatorSession(s.Value)
			}
			err = tx.QueryRow("SELECT o.name,o.role FROM operators o JOIN operator_sessions s ON s.operator_name=o.name WHERE s.token=? AND s.expires>NOW() FOR SHARE", a.token).Scan(&name, &role)
			if errors.Is(err, sql.ErrNoRows) {
				middleware.Fail(w, 401, "AUTH_REQUIRED", "请登录平台后台")
				return
			}
			must(err)
		}
		if role != "管理员" && path != "login" && path != "logout" && path != "state" && path != "reply" {
			middleware.Fail(w, 403, "FORBIDDEN", "需平台管理员权限")
			return
		}
		switch path {
		case "login", "state":
		case "reconcile", "statement":
			var result any
			if path == "reconcile" {
				result = reconcileOrders(tx, c)
			} else {
				result = readStatement(tx, c.Day)
				audit("读取平台日流水", c.Day)
			}
			must(tx.Commit())
			w.Header().Set("Content-Type", "application/json")
			must(json.NewEncoder(w).Encode(result))
			return
		case "plan", "promotion", "disable-promotion", "refund":
			a.commerceAdmin(path, c, audit)
		case "logout":
			a.exec("DELETE FROM operator_sessions WHERE token=?", a.token)
			audit("退出", "")
			must(tx.Commit())
			cookie.MaxAge = -1
			http.SetCookie(w, &cookie)
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, "{}")
			return
		case "user", "organization":
			check(len(c.ID) == 32, "无效编号")
			check(c.Enabled != nil, "请明确选择启用或停用")
			enabled := *c.Enabled
			var n int64
			if path == "user" {
				n = a.exec("UPDATE users SET enabled=? WHERE id=? AND password_hash IS NOT NULL", enabled, c.ID)
				if !enabled {
					a.exec("DELETE FROM platform_sessions WHERE user_id=?", c.ID)
					a.exec("DELETE FROM account_recovery WHERE scope_name='landlord' AND account_id=?", c.ID)
				}
			} else {
				n = a.exec("UPDATE organizations SET enabled=? WHERE id=? AND EXISTS(SELECT 1 FROM memberships WHERE organization_id=? AND role='管理员' AND invite IS NULL)", enabled, c.ID, c.ID)
				if !enabled {
					a.exec("DELETE FROM platform_sessions WHERE organization_id=?", c.ID)
				}
			}
			check(n == 1, "记录不存在或状态已变化")
			audit(map[bool]string{true: "启用", false: "停用"}[enabled]+map[string]string{"user": "账号", "organization": "组织"}[path], c.ID)
		case "reply":
			check(validText(c.Reply, 1000) && (c.Status == "处理中" || c.Status == "已解决"), "请填写回复和处理状态")
			check(a.exec("UPDATE tickets SET status=?,reply=?,revision=revision+1 WHERE id=? AND revision=? AND status!='已解决'", c.Status, c.Reply, c.ID, c.Revision) == 1, "工单已更新，请刷新")
			audit("处理工单", c.ID)
		case "publish", "template":
			a.composeNotice(c, path, name, audit)
		case "remove-template":
			check(a.exec("DELETE FROM notice_templates WHERE id=?", c.ID) == 1, "模板已删除")
			audit("删除消息模板", c.ID)
		case "withdraw":
			check(a.exec("UPDATE announcements SET published=0 WHERE id=? AND published=1", c.ID) == 1, "公告已撤回")
			audit("撤回公告", c.ID)
		default:
			panic(model.Invalid("接口不存在"))
		}
		out := map[string]any{"Name": name, "Role": role, "Tickets": scan(tx, ticketSQL+" ORDER BY (status='已解决'),created DESC LIMIT 200", ticketRow)}
		if role == "管理员" {
			out["Commerce"] = commerceReport(tx)
			g, channels := growthReport(tx)
			out["Growth"], out["Channels"] = g, channels
			check(len(c.Search) <= 256, "搜索条件过长")
			var users, residents, rooms, pending int
			must(tx.QueryRow("SELECT (SELECT COUNT(*) FROM users WHERE password_hash IS NOT NULL),(SELECT COUNT(*) FROM residents WHERE OCTET_LENGTH(name)<=64),(SELECT COUNT(*) FROM rooms WHERE archived_value='false'),(SELECT COUNT(*) FROM tickets WHERE status!='已解决')").Scan(&users, &residents, &rooms, &pending))
			out["Counts"] = map[string]int{"成员账号": users, "组织": g.Organizations, "租客账号": residents, "未归档房间": rooms, "已出账组织": g.Billed, "未结工单": pending, "近七天活跃组织": g.Active}
			out["Users"] = scan(tx, "SELECT id,name,CAST(created AS CHAR),enabled FROM users WHERE password_hash IS NOT NULL AND (LOCATE(?,name)>0 OR id=?) ORDER BY created DESC LIMIT 100", directoryScan, c.Search, c.Search)
			out["Organizations"] = scan(tx, "SELECT id,name,CAST(created AS CHAR),enabled FROM organizations o WHERE EXISTS(SELECT 1 FROM memberships m WHERE m.organization_id=o.id) AND (LOCATE(?,name)>0 OR id=?) ORDER BY created DESC LIMIT 100", directoryScan, c.Search, c.Search)
			check(c.NoticePage >= 0 && c.NoticePage <= 1000000, "公告页码错误")
			var total int
			must(tx.QueryRow("SELECT COUNT(*) FROM announcements").Scan(&total))
			page := min(max(c.NoticePage, 1), max(1, (total+49)/50))
			out["NoticePage"], out["NoticeTotal"] = page, total
			out["Notices"] = a.noticeHistory(page)
			out["Templates"] = scan(tx, "SELECT id,title,body,audience FROM notice_templates ORDER BY created DESC,id DESC", func(r *sql.Rows) (n noticeTemplate) { must(r.Scan(&n.ID, &n.Title, &n.Body, &n.Audience)); return })
			out["Events"] = scan(tx, "SELECT actor,operation,target,CAST(created AS CHAR) FROM operator_events ORDER BY id DESC LIMIT 100", func(r *sql.Rows) (e event) { must(r.Scan(&e.Actor, &e.Operation, &e.Target, &e.Created)); return })
			count, failed, ms := middleware.Stats()
			out["LoginAlerts"] = middleware.LoginAlerts()
			stats := db.Stats()
			out["Latency"] = middleware.Latencies()
			out["Pool"] = map[string]any{"Waits": stats.WaitCount, "WaitMs": stats.WaitDuration.Milliseconds(), "Idle": stats.Idle, "Closed": stats.MaxIdleClosed}
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			success, failures, latest := job.BillingStatus()
			out["Health"] = map[string]any{
				"Requests": count, "Errors": failed, "MeanMs": ms, "Open": stats.OpenConnections,
				"InUse": stats.InUse, "Max": stats.MaxOpenConnections, "Heap": mem.HeapAlloc,
				"Billing": success, "Failures": failures, "LatestBilling": latest,
			}
		}
		must(tx.Commit())
		if cookie.Value != "" {
			http.SetCookie(w, &cookie)
		}
		w.Header().Set("Content-Type", "application/json")
		must(json.NewEncoder(w).Encode(out))
	})
}
