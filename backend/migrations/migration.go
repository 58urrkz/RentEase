package migrations

import (
	"database/sql"
	_ "embed"
	"errors"
	"strings"
)

//go:embed schema.sql
var schema string

// Version 1 is additive. Re-running the base DDL also recreates transient sessions after a restore.
func Apply(db *sql.DB) error {
	for _, s := range strings.Split(schema, ";") {
		if strings.TrimSpace(s) != "" {
			if _, err := db.Exec(s); err != nil {
				return err
			}
		}
	}
	var version int
	if err := db.QueryRow("SELECT COALESCE(MAX(version),0) FROM schema_versions").Scan(&version); err != nil {
		return err
	}
	if version > 1 {
		return errors.New("database version is newer than this build")
	}
	_, err := db.Exec("INSERT IGNORE INTO schema_versions(version) VALUES(1)")
	return err
}
