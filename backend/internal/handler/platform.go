package handler

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"rentease/internal/dto"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"rentease/internal/repository"
	"rentease/internal/service"
	"strings"
)

func Platform(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v2/")
		if r.Method == "GET" && !collections[path] {
			middleware.Fail(w, 405, "METHOD_NOT_ALLOWED", "不支持此请求方法")
			return
		}
		decode := func(out any) { check(json.NewDecoder(r.Body).Decode(out) == nil, "提交内容无效") }
		// Authentication can establish a snapshot before a concurrent writer
		// commits. Writers take the organization lock before reading any rows
		// and must see the latest ledger and request fingerprint after waiting.
		var opts *sql.TxOptions
		if path == "close" || path == "transfer" || path == "save" || path == "review" || path == "resident-invite" || path == "unlink" || path == "invite" || path == "upload" || path == "subscription" || path == "listing" || path == "device" {
			opts = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
		}
		tx, err := db.BeginTx(r.Context(), opts)
		must(err)
		defer tx.Rollback()
		a := &account{tx: tx}
		if path == "recover" {
			check(r.Method == "POST", "请求方式无效")
			var c recoveryInput
			decode(&c)
			a.recoverPassword(false, c)
			must(tx.Commit())
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, "{}")
			return
		}
		var raw string
		if path == "login" || path == "register" {
			var c accountInput
			decode(&c)
			raw = a.login(c, path == "register")
		} else if c, e := r.Cookie("rent_platform"); e == nil {
			a.token = digest(c.Value)
		}
		if !a.authenticate() {
			middleware.Fail(w, 401, "AUTH_REQUIRED", "请登录")
			return
		}
		if raw == "" && (path != "state" || r.Header.Get("X-Organization") != "") && r.Header.Get("X-Organization") != a.org {
			middleware.Fail(w, 409, "WORKSPACE_CHANGED", "组织已变更，请刷新页面")
			return
		}
		respond := func(v any) {
			must(tx.Commit())
			if raw != "" {
				platformCookie(w, raw)
			}
			w.Header().Set("Content-Type", "application/json")
			must(json.NewEncoder(w).Encode(v))
		}
		admin := a.me.Role == "管理员"
		read := a.me.Role == "只读"
		if r.Method == "GET" {
			respond(a.page(path, r, read))
			return
		}
		var res workspace
		switch path {
		case "login", "register":
			a.log(map[bool]string{true: "注册", false: "登录"}[path == "register"], "")
		case "state", "save", "preview", "upload", "identity":
		case "listing", "device":
			check(admin, "需管理员")
		case "subscription":
			check(admin, "需管理员")
			var c orderCommand
			decode(&c)
			a.lockOrganization()
			a.order(c)
		case "notice-read":
			var c struct{ ID string }
			decode(&c)
			respond(map[string]any{"Notices": a.markRead("房东", c.ID)})
			return
		case "feedback":
			var c ticket
			decode(&c)
			check(c.Category == "使用问题" || c.Category == "功能建议" || c.Category == "故障反馈", "工单类别无效")
			check(validText(c.Body, 1000), "请填写不超过1000字的反馈")
			a.exec("INSERT INTO tickets(id,organization_id,user_id,category,body) VALUES(?,?,?,?,?)", model.Uid(), a.org, a.uid, c.Category, c.Body)
		case "review", "resident-invite", "unlink":
			check(admin, "需管理员")
		case "proof":
			check(admin, "需管理员")
			a.proof(w, r.URL.Query().Get("id"))
			return
		case "switch":
			var c accountInput
			decode(&c)
			a.exec("DELETE FROM platform_sessions WHERE token=?", a.token)
			a.org = c.OrganizationID
			var n int
			must(tx.QueryRow("SELECT COUNT(*) FROM memberships WHERE organization_id=? AND user_id=? AND invite IS NULL", a.org, a.uid).Scan(&n))
			check(n == 1, "无权访问该组织")
			raw = a.issue()
			check(a.authenticate(), "组织不可用")
			a.log("切换组织", "")
			respond(struct{}{})
			return
		case "recovery-code":
			check(r.Method == "POST", "请求方式无效")
			var c recoveryInput
			decode(&c)
			w.Header().Set("Cache-Control", "no-store")
			respond(a.issueRecovery(false, c.Current))
			return
		case "close", "transfer":
			check(r.Method == "POST", "请求方式无效")
			var c closeInput
			decode(&c)
			if path == "transfer" {
				a.transferAdmin(c)
			} else {
				a.closeAccount(false, c.Current, c.Confirm)
			}
			platformCookie(w, "")
			respond(struct{}{})
			return
		case "logout", "password":
			if path == "password" {
				var change struct{ Current, Password string }
				decode(&change)
				check(len(change.Current) <= 256 && len(change.Password) >= 10 && len(change.Password) <= 256 && change.Current != change.Password, "请设置不同的新密码，长度为10至256字节")
				var salt string
				var saved []byte
				must(tx.QueryRow("SELECT salt,password_hash FROM users WHERE id=? FOR UPDATE", a.uid).Scan(&salt, &saved))
				check(subtle.ConstantTimeCompare(hash(change.Current, salt), saved) == 1, "原密码错误")
				salt = model.Uid()
				a.exec("UPDATE users SET salt=?,password_hash=? WHERE id=?", salt, hash(change.Password, salt), a.uid)
				a.exec("DELETE FROM platform_sessions WHERE user_id=?", a.uid)
				a.log("修改密码", "")
				a.exec("DELETE FROM account_recovery WHERE scope_name='landlord' AND account_id=?", a.uid)
			} else {
				a.exec("DELETE FROM platform_sessions WHERE token=?", a.token)
			}
			platformCookie(w, "")
			respond(struct{}{})
			return
		case "invite", "role", "remove":
			if path == "invite" {
				a.lockOrganization()
			}
			var c dto.Credentials
			decode(&c)
			res.Invite = a.member(path, c)
		case "download":
			check(admin, "需管理员")
			id := r.URL.Query().Get("id")
			var data []byte
			var mime string
			err = tx.QueryRow("SELECT mime,data FROM attachments WHERE organization_id=? AND id=?", a.org, id).Scan(&mime, &data)
			check(!errors.Is(err, sql.ErrNoRows), "附件不存在")
			must(err)
			a.log("查看附件", id)
			must(tx.Commit())
			w.Header().Set("Content-Type", mime)
			w.Header().Set("Content-Disposition", "attachment")
			w.Write(data)
			return
		default:
			middleware.Fail(w, 404, "NOT_FOUND", "接口不存在")
			return
		}
		res.OrganizationID = a.org
		res.Notices = a.inbox("房东")
		res.Tickets = scan(tx, ticketSQL+" WHERE organization_id=? AND user_id=? ORDER BY created DESC LIMIT 50", ticketRow, a.org, a.uid)
		res.Me = a.me
		res.Home, err = repository.Organization(tx, a.org, opts != nil)
		must(err)
		h := &res.Home
		switch path {
		case "save", "preview":
			check(!read, "只读账号")
			var action model.Action
			decode(&action)
			action.Actor = a.me.Name
			before := openRooms(h)
			must(service.ApplyOrganization(tx, a.org, a.uid, h, action, admin, path == "save"))
			if path == "save" {
				a.retireListings()
				a.exec("DELETE d FROM meter_devices d JOIN leases l ON l.organization_id=d.organization_id AND l.id=d.lease_id WHERE d.organization_id=? AND l.closed_value<>''", a.org)
			}
			if after := openRooms(h); after > before {
				check(after <= a.usage().Current.Rooms, "超过房间限额，请减少新增数量或升级套餐")
			}
		case "listing":
			var c listingCommand
			decode(&c)
			a.changeListing(h, c)
		case "device":
			var c deviceCommand
			decode(&c)
			res.DeviceSecret = a.configureDevice(h, c)
		case "review", "resident-invite", "unlink":
			var c decision
			decode(&c)
			if path == "review" {
				a.review(h, c)
			} else {
				res.Invite = a.inviteResident(h, c, path == "unlink")
			}
		case "identity":
			check(admin, "需管理员")
			for _, p := range h.Tenants {
				if p.ID == r.URL.Query().Get("id") {
					a.log("查看证件", p.ID)
					respond(p.Card)
					return
				}
			}
			panic(model.Invalid("租客不存在"))
		case "upload":
			check(!read, "只读账号")
			id, label := r.URL.Query().Get("id"), r.URL.Query().Get("name")
			check(h.HasAttachmentTarget(id) && len([]rune(label)) <= 128 && label != "", "请检查附件名称和关联记录")
			data, e := io.ReadAll(r.Body)
			check(e == nil && len(data) > 0 && len(data) <= 8<<20, "文件最大8MB")
			m := a.usage()
			check(m.Bytes+int64(len(data)) <= int64(m.Current.Storage)<<20, "附件存储空间不足")
			mime := http.DetectContentType(data)
			check(mime == "image/jpeg" || mime == "image/png" || mime == "application/pdf", "仅支持 JPG、PNG、PDF")
			a.exec("INSERT INTO attachments(organization_id,id,target,label,mime,data) VALUES(?,?,?,?,?,?)", a.org, model.Uid(), id, label, mime, data)
			a.log("上传", id)
		}
		res.Organizations = scan(tx, "SELECT o.id,o.name,m.role FROM memberships m JOIN organizations o ON o.id=m.organization_id WHERE m.user_id=? AND m.invite IS NULL AND o.enabled=1 ORDER BY o.name,o.id", func(r *sql.Rows) (o organization) { must(r.Scan(&o.ID, &o.Name, &o.Role)); return }, a.uid)
		if !read {
			res.Devices = a.devices()
		}
		if admin {
			res.Subscription = a.subscription()
			a.listingState(&res)
			a.links(&res)
			res.Members = scan(tx, "SELECT u.name,m.role,m.invite IS NOT NULL FROM memberships m JOIN users u ON m.user_id=u.id WHERE m.organization_id=? ORDER BY u.name", func(r *sql.Rows) (m dto.Member) { must(r.Scan(&m.Name, &m.Role, &m.Pending)); return }, a.org)
			res.Files = scan(tx, "SELECT id,target,label FROM attachments WHERE organization_id=?", func(r *sql.Rows) (m dto.File) { must(r.Scan(&m.ID, &m.Target, &m.Name)); return }, a.org)
			res.Logs = scan(tx, "SELECT COALESCE(actor,''),COALESCE(operation,''),COALESCE(target,''),CAST(created AS CHAR) FROM organization_events WHERE organization_id=? ORDER BY id DESC LIMIT 200", func(r *sql.Rows) (m dto.Log) { must(r.Scan(&m.Actor, &m.Operation, &m.Target, &m.Time)); return }, a.org)
		}
		redact(h, read)
		respond(res)
	})
}
