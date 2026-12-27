package handler

import (
	"database/sql"
	"errors"
	"rentease/internal/model"
)

type notice struct {
	ID, Title, Body, Created, Audience string
	Published, Read                    bool
	Author                             string `json:",omitempty"`
	Readers                            int    `json:",omitempty"`
}
type noticeTemplate struct{ ID, Title, Body, Audience string }

const noticeJoin = " FROM announcements n LEFT JOIN notice_publications p ON p.id=n.id "
const eligible = " n.published=1 AND COALESCE(p.audience,'房东') IN (?, '全部') "
const noticeFields = "n.id,n.title,n.body,DATE_FORMAT(COALESCE(p.sent_at,n.created),'%Y-%m-%d %H:%i:%s'),n.published,COALESCE(p.audience,'房东')"

func (a *account) inbox(scope string) []notice {
	return scan(a.tx, "SELECT "+noticeFields+",EXISTS(SELECT 1 FROM notice_reads r WHERE r.notice_id=n.id AND r.scope_name=? AND r.account_id=?)"+noticeJoin+"WHERE "+eligible+" ORDER BY COALESCE(p.sent_at,n.created) DESC,n.id DESC LIMIT 50", func(r *sql.Rows) (n notice) {
		must(r.Scan(&n.ID, &n.Title, &n.Body, &n.Created, &n.Published, &n.Audience, &n.Read))
		return
	}, scope, a.uid, scope)
}
func (a *account) markRead(scope, id string) []notice {
	var actual string
	err := a.tx.QueryRow("SELECT n.id"+noticeJoin+"WHERE n.id=? AND "+eligible+" FOR SHARE OF n", id, scope).Scan(&actual)
	check(!errors.Is(err, sql.ErrNoRows), "公告已撤回或不可见")
	must(err)
	a.exec("INSERT INTO notice_reads(notice_id,scope_name,account_id) VALUES(?,?,?) ON DUPLICATE KEY UPDATE account_id=account_id", actual, scope, a.uid)
	return a.inbox(scope)
}
func (a *account) noticeHistory(page int) []notice {
	return scan(a.tx, "SELECT "+noticeFields+",COALESCE(p.author,''),(SELECT COUNT(*) FROM notice_reads r WHERE r.notice_id=n.id)"+noticeJoin+"ORDER BY COALESCE(p.sent_at,n.created) DESC,n.id DESC LIMIT 50 OFFSET ?", func(r *sql.Rows) (n notice) {
		must(r.Scan(&n.ID, &n.Title, &n.Body, &n.Created, &n.Published, &n.Audience, &n.Author, &n.Readers))
		return
	}, (page-1)*50)
}
func (a *account) composeNotice(c operatorInput, path, name string, audit func(string, string)) {
	if c.Audience == "" {
		c.Audience = "房东"
	}
	check(c.Audience == "房东" || c.Audience == "租客" || c.Audience == "全部", "请选择公告范围")
	check(validText(c.Title, 80) && validText(c.Body, 1000), "请填写公告标题及正文")
	id := model.Uid()
	if path == "template" {
		a.exec("INSERT INTO notice_templates(id,title,body,audience) VALUES(?,?,?,?)", id, c.Title, c.Body, c.Audience)
		audit("新增消息模板", id)
		return
	}
	if c.Key == "" {
		c.Key = model.Uid()
	}
	check(len(c.Key) >= 16 && len(c.Key) <= 80, "请检查发布编号")
	a.exec("INSERT INTO announcements(id,title,body) VALUES(?,?,?)", id, c.Title, c.Body)
	a.exec("INSERT INTO notice_publications(id,audience,author,request_key) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE request_key=request_key", id, c.Audience, name, c.Key)
	var publishedID, title, body, audience string
	must(a.tx.QueryRow("SELECT n.id,n.title,n.body,p.audience"+noticeJoin+"WHERE p.author=? AND p.request_key=?", name, c.Key).Scan(&publishedID, &title, &body, &audience))
	if publishedID != id {
		check(c.Title == title && c.Body == body && c.Audience == audience, "发布编号已被其他内容使用")
		a.exec("DELETE FROM announcements WHERE id=?", id)
		return
	}
	audit("发布公告", id)
}
