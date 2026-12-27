package database

import (
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
	"rentease/migrations"
)

func Open(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	if err = migrations.Apply(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
