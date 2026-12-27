package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"rentease/internal/model"
)

// Table names come exclusively from the fixed mappings below. Preserve the
// original order because meter baselines and entry history rely on it.
func readRows[T any](tx *sql.Tx, org, table string, out *[]T) error {
	return readRowsContext(context.Background(), tx, org, table, out)
}

func readRowsContext[T any](ctx context.Context, tx *sql.Tx, org, table string, out *[]T) error {
	rows, err := tx.QueryContext(ctx, "SELECT payload FROM "+table+" WHERE organization_id=? ORDER BY position_no", org)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			return err
		}
		var item T
		if err = json.Unmarshal(data, &item); err != nil {
			return err
		}
		*out = append(*out, item)
	}
	return rows.Err()
}
func Organization(tx *sql.Tx, org string, lock bool) (model.Home, error) {
	var h model.Home
	var settings []byte
	q := "SELECT revision,settings FROM organizations WHERE id=? AND enabled=1"
	if lock {
		q += " FOR UPDATE"
	}
	if err := tx.QueryRow(q, org).Scan(&h.Revision, &settings); err != nil {
		return h, err
	}
	if err := json.Unmarshal(settings, &h.Settings); err != nil {
		return h, err
	}
	for _, err := range []error{
		readRows(tx, org, "rooms", &h.Rooms), readRows(tx, org, "tenants", &h.Tenants),
		readRows(tx, org, "leases", &h.Leases), readRows(tx, org, "meters", &h.Meters),
		readRows(tx, org, "bills", &h.Bills), readRows(tx, org, "entries", &h.Entries),
		readRows(tx, org, "repairs", &h.Repairs),
	} {
		if err != nil {
			return h, err
		}
	}
	return h, nil
}

func syncRows[T any](tx *sql.Tx, org, table string, old, items []T, id func(T) string) error {
	if len(items) < len(old) {
		return errors.New("ledger rows cannot be removed")
	}
	for i, item := range items {
		if i < len(old) && reflect.DeepEqual(item, old[i]) {
			continue
		}
		b, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if id(item) == "" {
			return fmt.Errorf("%s: missing record id", table)
		}
		if i >= len(old) {
			_, err = tx.Exec("INSERT INTO "+table+"(organization_id,id,position_no,revision,payload) VALUES(?,?,?,1,?)", org, id(item), i, b)
		} else {
			if id(item) != id(old[i]) {
				return errors.New("row identity changed")
			}
			var result sql.Result
			result, err = tx.Exec("UPDATE "+table+" SET payload=?,revision=revision+1 WHERE organization_id=? AND id=?", b, org, id(item))
			if err == nil {
				n, e := result.RowsAffected()
				if e != nil || n != 1 {
					return errors.New("record no longer available")
				}
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// before and after must not share slice backing arrays.
func StoreOrganization(tx *sql.Tx, org string, before, h model.Home) error {
	settings, err := json.Marshal(h.Settings)
	if err != nil {
		return err
	}
	result, err := tx.Exec("UPDATE organizations SET settings=?,revision=? WHERE id=? AND revision=?", settings, h.Revision, org, before.Revision)
	if err != nil {
		return err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return model.Invalid("组织数据已更新，请刷新")
	}
	for _, err := range []error{
		syncRows(tx, org, "rooms", before.Rooms, h.Rooms, func(x model.Room) string { return x.ID }),
		syncRows(tx, org, "tenants", before.Tenants, h.Tenants, func(x model.Tenant) string { return x.ID }),
		syncRows(tx, org, "leases", before.Leases, h.Leases, func(x model.Lease) string { return x.ID }),
		syncRows(tx, org, "meters", before.Meters, h.Meters, func(x model.Meter) string { return x.ID }),
		syncRows(tx, org, "bills", before.Bills, h.Bills, func(x model.Bill) string { return x.ID }),
		syncRows(tx, org, "entries", before.Entries, h.Entries, func(x model.Entry) string { return x.ID }),
		syncRows(tx, org, "repairs", before.Repairs, h.Repairs, func(x model.Repair) string { return x.ID }),
	} {
		if err != nil {
			return err
		}
	}
	return nil
}
