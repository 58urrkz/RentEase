package storage

import "database/sql"

// AttachmentStore keeps files private behind authenticated handlers.
// A MinIO implementation can store object keys in the files table.
type AttachmentStore interface {
	Put(tx *sql.Tx, id, target, label, mime string, data []byte) error
	Get(tx *sql.Tx, id string) (mime string, data []byte, err error)
}

type mysqlFiles struct{}

func (mysqlFiles) Put(tx *sql.Tx, id, target, label, mime string, data []byte) error {
	_, err := tx.Exec("INSERT INTO files VALUES(?,?,?,?,?)", id, target, label, mime, data)
	return err
}

func (mysqlFiles) Get(tx *sql.Tx, id string) (mime string, data []byte, err error) {
	err = tx.QueryRow("SELECT mime,data FROM files WHERE id=?", id).Scan(&mime, &data)
	return
}

var Attachments AttachmentStore = mysqlFiles{}
