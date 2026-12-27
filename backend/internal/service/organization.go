package service

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"rentease/internal/model"
	"rentease/internal/repository"
)

func Copy(h model.Home) (model.Home, error) {
	var out model.Home
	raw, err := json.Marshal(h)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

// The caller locks the organization before reading the ledger and the request log.
func ApplyOrganization(tx *sql.Tx, org, uid string, h *model.Home, a model.Action, admin, save bool) error {
	if len(a.Key) < 16 || len(a.Key) > 80 {
		return model.Invalid("操作编号长度无效")
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	fp := sha256.Sum256(b)
	var same bool
	err = tx.QueryRow("SELECT user_id=? AND fingerprint=? FROM organization_requests WHERE organization_id=? AND request_id=?", uid, fp[:], org, a.Key).Scan(&same)
	if err == nil {
		if !same {
			return model.Invalid("操作编号已用于其他请求")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if a.Revision != h.Revision {
		return model.Invalid("账本已更新，请刷新后重试")
	}
	if !save {
		h.Apply(a, admin)
		return nil
	}
	before, err := Copy(*h)
	if err != nil {
		return err
	}
	h.Apply(a, admin)
	h.Revision++
	if err = repository.StoreOrganization(tx, org, before, *h); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO organization_requests(organization_id,request_id,user_id,fingerprint) VALUES(?,?,?,?)", org, a.Key, uid, fp[:]); err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO organization_events(organization_id,operation,actor,target,request_id) VALUES(?,?,?,?,?)", org, a.Op, a.Actor, a.ID, fmt.Sprintf("%x", sha256.Sum256([]byte(a.Key))))
	return err
}
