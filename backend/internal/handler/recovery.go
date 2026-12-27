package handler

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"rentease/internal/model"
	"strings"
)

type recoveryInput struct{ Name, Current, Recovery, Password string }

// Each portal authenticates its own session before issuing a code.
func (a *account) issueRecovery(resident bool, current string) map[string]string {
	scope := "landlord"
	if resident {
		scope = "resident"
	}
	a.verifyCurrent(resident, current)
	code := model.Uid() + model.Uid()
	a.exec("DELETE FROM account_recovery WHERE scope_name=? AND account_id=?", scope, a.uid)
	a.exec("INSERT INTO account_recovery(scope_name,account_id,code_digest,expires) VALUES(?,?,?,UTC_TIMESTAMP()+INTERVAL 90 DAY)", scope, a.uid, digest(code))
	return map[string]string{"Recovery": code}
}

func (a *account) recoverPassword(resident bool, c recoveryInput) {
	const invalid = "账号或恢复码无效，或恢复码已过期"
	c.Name = strings.TrimSpace(c.Name)
	check(len(c.Name) > 0 && len(c.Name) <= 64 && len(c.Recovery) == 64, invalid)
	check(len(c.Password) >= 10 && len(c.Password) <= 256, "密码长度应为 10 至 256 字节")
	scope, query := "landlord", "SELECT id,salt,password_hash FROM users WHERE name=? AND enabled=1 AND password_hash IS NOT NULL FOR UPDATE"
	if resident {
		scope, query = "resident", "SELECT id,salt,password_hash FROM residents WHERE name=? FOR UPDATE"
	}
	var salt string
	var saved []byte
	err := a.tx.QueryRow(query, c.Name).Scan(&a.uid, &salt, &saved)
	check(!errors.Is(err, sql.ErrNoRows), invalid)
	must(err)
	check(a.exec("DELETE FROM account_recovery WHERE scope_name=? AND account_id=? AND code_digest=? AND expires>UTC_TIMESTAMP()", scope, a.uid, digest(c.Recovery)) == 1, invalid)
	check(subtle.ConstantTimeCompare(hash(c.Password, salt), saved) != 1, "请设置与原密码不同的新密码")
	salt = model.Uid()
	if resident {
		a.exec("UPDATE residents SET salt=?,password_hash=? WHERE id=?", salt, hash(c.Password, salt), a.uid)
		a.exec("DELETE FROM resident_sessions WHERE resident_id=?", a.uid)
	} else {
		a.exec("UPDATE users SET salt=?,password_hash=? WHERE id=?", salt, hash(c.Password, salt), a.uid)
		a.exec("DELETE FROM platform_sessions WHERE user_id=?", a.uid)
	}
}
