package handler

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"rentease/internal/dto"
	"rentease/internal/middleware"
	"rentease/internal/model"
	"rentease/internal/repository"
	"rentease/internal/service"
	"rentease/internal/storage"
	"strings"
)

func check(ok bool, msg string) {
	if !ok {
		panic(model.Invalid(msg))
	}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func hash(password, salt string) []byte {
	b, e := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	must(e)
	return b
}
func cookieName() string {
	if os.Getenv("RENT_DEMO") == "1" {
		return "rent_demo"
	}
	return "rent"
}
func cookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(), Value: token, HttpOnly: true, Path: "/", Secure: os.Getenv("SECURE") == "1", SameSite: http.SameSiteStrictMode})
}
func scan[T any](tx *sql.Tx, q string, f func(*sql.Rows) T, args ...any) []T {
	rows, e := tx.Query(q, args...)
	must(e)
	defer rows.Close()
	var out []T
	for rows.Next() {
		out = append(out, f(rows))
	}
	must(rows.Err())
	return out
}
func New(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decode := func(v any) { check(json.NewDecoder(r.Body).Decode(v) == nil, "提交内容无效") }
		tx, e := db.BeginTx(r.Context(), nil)
		must(e)
		defer tx.Rollback()
		run := func(q string, args ...any) { _, e := tx.Exec(q, args...); must(e) }
		var res dto.Response
		h := &res.Home
		path := strings.TrimPrefix(r.URL.Path, "/api/")
		var token string
		if c, e := r.Cookie(cookieName()); e == nil {
			token = digest(c.Value)
		}
		if path == "login" {
			var c dto.Credentials
			decode(&c)
			check(len(c.Password) <= 256 && len(c.Code) <= 256 && len(c.Name) <= 64, "账号或密码格式错误")
			var salt string
			var saved []byte
			if c.Code != "" {
				// Serialize initial account creation without locking the business ledger.
				var version int
				must(tx.QueryRow("SELECT version FROM schema_versions ORDER BY version LIMIT 1 FOR UPDATE").Scan(&version))
				check(len(c.Password) >= 10 && len(c.Name) > 0 && len(c.Name) <= 64, "账号必填，密码至少10字节")
				var count int
				must(tx.QueryRow("SELECT count(*) FROM members").Scan(&count))
				salt = model.Uid()
				if count == 0 {
					check(os.Getenv("SETUP_CODE") != "" && subtle.ConstantTimeCompare([]byte(c.Code), []byte(os.Getenv("SETUP_CODE"))) == 1, "初始化码错误")
					run("INSERT INTO members(name,role,salt,hash) VALUES(?,?,?,?)", c.Name, "管理员", salt, hash(c.Password, salt))
				} else {
					rr, e := tx.Exec("UPDATE members SET salt=?,hash=?,invite=NULL WHERE name=? AND invite=? AND expires>NOW()", salt, hash(c.Password, salt), c.Name, digest(c.Code))
					must(e)
					n, _ := rr.RowsAffected()
					check(n == 1, "邀请码无效或过期")
				}
			}
			err := tx.QueryRow("SELECT salt,hash FROM members WHERE name=? AND hash IS NOT NULL FOR UPDATE", c.Name).Scan(&salt, &saved)
			if errors.Is(err, sql.ErrNoRows) {
				hash(c.Password, "invalid")
			} else {
				must(err)
			}
			check(err == nil && subtle.ConstantTimeCompare(hash(c.Password, salt), saved) == 1, "账号或密码错误")
			s := model.Uid() + model.Uid()
			token = digest(s)
			run("DELETE FROM sessions WHERE expires<=NOW()")
			run("INSERT INTO sessions VALUES(?,?,NOW()+INTERVAL 12 HOUR)", token, c.Name)
			cookie(w, s)
		}
		e = tx.QueryRow("SELECT m.name,m.role FROM members m JOIN sessions s ON m.name=s.name WHERE s.token=? AND s.expires>NOW()", token).Scan(&res.Me.Name, &res.Me.Role)
		if errors.Is(e, sql.ErrNoRows) {
			middleware.Fail(w, 401, "AUTH_REQUIRED", "请登录")
			return
		}
		must(e)
		name := res.Me.Name
		admin := res.Me.Role == "管理员"
		read := res.Me.Role == "只读"
		switch path {
		case "save":
			check(!read, "只读账号")
			must(repository.Lock(tx, h))
		case "logout", "download", "password":
		default:
			must(repository.Snapshot(tx, h))
		}
		audit := func(op, id, key string) {
			run("INSERT INTO audit(operation,actor,target,request_id) VALUES(?,?,?,?)", op, name, id, key)
		}
		switch path {
		case "logout":
			run("DELETE FROM sessions WHERE token=?", token)
			cookie(w, "")
			must(tx.Commit())
			return
		case "login":
			audit("登录", "", model.Uid())
		case "state":
		case "password":
			var change struct{ Current, Password string }
			decode(&change)
			check(len(change.Current) <= 256 && len(change.Password) >= 10 && len(change.Password) <= 256 && change.Current != change.Password, "请设置不同的新密码，长度为10至256字节")
			var salt string
			var saved []byte
			must(tx.QueryRow("SELECT salt,hash FROM members WHERE name=? FOR UPDATE", name).Scan(&salt, &saved))
			check(subtle.ConstantTimeCompare(hash(change.Current, salt), saved) == 1, "原密码错误")
			salt = model.Uid()
			run("UPDATE members SET salt=?,hash=?,invite=NULL,expires=NULL WHERE name=?", salt, hash(change.Password, salt), name)
			run("DELETE FROM sessions WHERE name=?", name)
			audit("修改密码", "", model.Uid())
			must(tx.Commit())
			cookie(w, "")
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, "{}")
			return
		case "reset":
			check(admin, "需管理员")
			var c dto.Credentials
			decode(&c)
			res.Invite = model.Uid()
			rr, err := tx.Exec("UPDATE members SET salt=NULL,hash=NULL,invite=?,expires=NOW()+INTERVAL 30 MINUTE WHERE name=? AND role!='管理员'", digest(res.Invite), c.Name)
			must(err)
			count, err := rr.RowsAffected()
			must(err)
			check(count == 1, "请选择非管理员成员")
			run("DELETE FROM sessions WHERE name=?", c.Name)
			audit("重置成员密码", c.Name, model.Uid())
		case "invite", "remove", "role":
			check(admin, "需管理员")
			var c dto.Credentials
			decode(&c)
			check(c.Name != "" && len(c.Name) <= 64 && c.Name != name, "成员名称无效")
			if path == "invite" {
				check(c.Role == "只读" || c.Role == "经办", "角色无效")
				res.Invite = model.Uid()
				run("INSERT INTO members(name,role,invite,expires) VALUES(?,?,?,NOW()+INTERVAL 1 DAY)", c.Name, c.Role, digest(res.Invite))
			} else if path == "role" {
				check(c.Role == "只读" || c.Role == "经办", "角色无效")
				run("UPDATE members SET role=? WHERE name=? AND role!='管理员'", c.Role, c.Name)
				run("DELETE FROM sessions WHERE name=?", c.Name)
			} else {
				run("DELETE FROM members WHERE name=? AND role!='管理员'", c.Name)
			}
			audit(path, c.Name, model.Uid())
		case "save", "preview":
			check(!read, "只读账号")
			var a model.Action
			decode(&a)
			a.Actor = name
			must(service.Apply(tx, h, a, admin, path == "save"))
		case "upload":
			check(!read, "只读账号")
			b, err := io.ReadAll(r.Body)
			check(err == nil && len(b) > 0 && len(b) <= 8<<20, "文件最大8MB")
			mime := http.DetectContentType(b)
			check(mime == "image/jpeg" || mime == "image/png" || mime == "application/pdf", "仅支持 JPG、PNG、PDF")
			id := r.URL.Query().Get("id")
			check(h.HasAttachmentTarget(id), "附件关联记录不存在")
			must(storage.Attachments.Put(tx, model.Uid(), id, r.URL.Query().Get("name"), mime, b))
			audit("上传", id, model.Uid())
		case "download":
			check(admin, "仅管理员可查看附件")
			id := r.URL.Query().Get("id")
			mime, b, err := storage.Attachments.Get(tx, id)
			must(err)
			audit("查看附件", id, model.Uid())
			must(tx.Commit())
			w.Header().Set("Content-Type", mime)
			w.Write(b)
			return
		case "identity":
			check(admin, "需管理员")
			id := r.URL.Query().Get("id")
			audit("查看证件", id, model.Uid())
			must(tx.Commit())
			for _, p := range h.Tenants {
				if p.ID == id {
					json.NewEncoder(w).Encode(p.Card)
					return
				}
			}
			return
		default:
			panic(model.Invalid("接口不存在"))
		}
		if admin {
			res.Members = scan(tx, "SELECT name,role,hash IS NULL FROM members", func(r *sql.Rows) (m dto.Member) { must(r.Scan(&m.Name, &m.Role, &m.Pending)); return })
			res.Logs = scan(tx, "SELECT actor,operation,target,CAST(created AS CHAR) FROM audit ORDER BY id DESC LIMIT 200", func(r *sql.Rows) (m dto.Log) { must(r.Scan(&m.Actor, &m.Operation, &m.Target, &m.Time)); return })
			res.Files = scan(tx, "SELECT id,target,label FROM files", func(r *sql.Rows) (m dto.File) { must(r.Scan(&m.ID, &m.Target, &m.Name)); return })
		}
		redact(h, read)
		must(tx.Commit())
		w.Header().Set("Content-Type", "application/json")
		must(json.NewEncoder(w).Encode(res))
	})
}

func redact(h *model.Home, read bool) {
	if read {
		h.Settings = model.Settings{Alerts: h.Settings.Alerts}
		for i := range h.Leases {
			l := &h.Leases[i]
			l.Note = ""
			l.Inventory = ""
			l.Template = ""
			for j := range l.Versions {
				l.Versions[j].Template = ""
			}
		}
		for i := range h.Entries {
			h.Entries[i].Note = ""
		}
		for i := range h.Meters {
			h.Meters[i].Note = ""
		}
		for i := range h.Repairs {
			h.Repairs[i].Note = "维修事项"
		}
	}
	for i, p := range h.Tenants {
		if p.Card != "" {
			h.Tenants[i].Card = "••••••"
		}
		if read {
			h.Tenants[i].Phone = "••••"
			h.Tenants[i].Note = ""
			h.Tenants[i].Name = string([]rune(p.Name)[0]) + "**"
		}
	}
}
