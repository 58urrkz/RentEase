package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"rentease/internal/model"
)

// AccrueBills holds the same organization lock as interactive ledger writes.
// Accrue only appends bills. Do not load or overwrite unrelated ledger fields.
// The caller commits the audit event in the same transaction.
func AccrueBills(ctx context.Context, tx *sql.Tx, org, today string) (int, error) {
	var h model.Home
	err := tx.QueryRowContext(ctx, "SELECT revision FROM organizations WHERE id=? AND enabled=1 FOR UPDATE", org).Scan(&h.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil // Disabled or removed since the scan.
	}
	if err != nil {
		return 0, err
	}
	if err = readRowsContext(ctx, tx, org, "leases", &h.Leases); err != nil || len(h.Leases) == 0 {
		return 0, err
	}
	if err = readRowsContext(ctx, tx, org, "bills", &h.Bills); err != nil {
		return 0, err
	}
	first := len(h.Bills)
	count := h.Accrue(today)
	if count == 0 {
		return 0, nil
	}
	for i, bill := range h.Bills[first:] {
		data, err := json.Marshal(bill)
		if err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO bills(organization_id,id,position_no,revision,payload) VALUES(?,?,?,1,?)", org, bill.ID, first+i, data); err != nil {
			return 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE organizations SET revision=revision+1 WHERE id=?", org); err != nil {
		return 0, err
	}
	return count, nil
}
