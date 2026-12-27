package repository

import (
	"database/sql"
	"encoding/json"
	"rentease/internal/model"
)

func Lock(tx *sql.Tx, h *model.Home) error {
	return load(tx, h, "SELECT doc FROM household WHERE id=1 FOR UPDATE")
}
func Snapshot(tx *sql.Tx, h *model.Home) error {
	return load(tx, h, "SELECT doc FROM household WHERE id=1")
}
func load(tx *sql.Tx, h *model.Home, q string) error {
	var data []byte
	if err := tx.QueryRow(q).Scan(&data); err != nil {
		return err
	}
	return json.Unmarshal(data, h)
}
func Save(tx *sql.Tx, h *model.Home) error {
	h.Revision++
	b, e := json.Marshal(h)
	if e != nil {
		return e
	}
	_, e = tx.Exec("UPDATE household SET doc=? WHERE id=1", b)
	return e
}
