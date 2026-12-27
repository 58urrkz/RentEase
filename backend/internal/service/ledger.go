package service

import (
	"context"
	"database/sql"
	"errors"
	"rentease/internal/model"
	"rentease/internal/repository"
)

type DocumentSigner interface {
	Submit(ctx context.Context, leaseID string, pdf []byte) (reference string, err error)
}
type Notifier interface {
	Send(ctx context.Context, member string, message string) error
}

func Apply(tx *sql.Tx, h *model.Home, a model.Action, admin, save bool) error {
	if len(a.Key) < 16 {
		return model.Invalid("缺少操作编号")
	}
	// Authentication may have opened an older consistent snapshot. Read the
	// latest committed request after acquiring the ledger lock.
	var actor, operation string
	err := tx.QueryRow("SELECT actor,operation FROM audit WHERE request_id=? FOR UPDATE", a.Key).Scan(&actor, &operation)
	if err == nil {
		if actor != a.Actor || operation != a.Op {
			return model.Invalid("操作编号冲突")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if a.Revision != h.Revision {
		return model.Invalid("数据已变化，请刷新后重试")
	}
	h.Apply(a, admin)
	if !save {
		return nil
	}
	if err := repository.Save(tx, h); err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO audit(operation,actor,target,request_id) VALUES(?,?,?,?)", a.Op, a.Actor, a.ID, a.Key)
	return err
}
