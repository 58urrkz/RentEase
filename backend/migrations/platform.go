package migrations

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"strings"
)

//go:embed platform_001.sql
var firstPlatformSchema string

//go:embed platform_002.sql
var requestsSchema string

//go:embed platform_003.sql
var residentsSchema string

//go:embed platform_004.sql
var operationsSchema string

//go:embed platform_005.sql
var commerceSchema string

//go:embed platform_006.sql
var rewardsSchema string

//go:embed platform_007.sql
var listingSchema string

//go:embed platform_008.sql
var deviceSchema string

//go:embed platform_009.sql
var factorSchema string

//go:embed platform_010.sql
var receiptSchema string

//go:embed platform_011.sql
var recoverySchema string

//go:embed platform_012.sql
var noticeSchema string

//go:embed platform_013.sql
var sourceSchema string

// Platform upgrades run only when explicitly requested on a separate copy.
// Keep the original household schema intact for offline rollback.
func Platform(ctx context.Context, db *sql.DB) error {
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	var locked int
	if err = c.QueryRowContext(ctx, "SELECT GET_LOCK(CONCAT('rent:',DATABASE()),10)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return errors.New("migration lock busy")
	}
	defer c.ExecContext(context.Background(), "SELECT RELEASE_LOCK(CONCAT('rent:',DATABASE()))")
	steps := []string{firstPlatformSchema, requestsSchema, residentsSchema, operationsSchema, commerceSchema, rewardsSchema, listingSchema, deviceSchema, factorSchema, receiptSchema, recoverySchema, noticeSchema, sourceSchema}
	if _, err = c.ExecContext(ctx, strings.Split(firstPlatformSchema, ";")[0]); err != nil {
		return err
	}
	var version, count int
	if err = c.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0),COUNT(*) FROM platform_versions").Scan(&version, &count); err != nil {
		return err
	}
	if version != count || version > len(steps) {
		return errors.New("incompatible platform schema")
	}
	for i := version; i < len(steps); i++ {
		for _, stmt := range strings.Split(steps[i], ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err = c.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
		if _, err = c.ExecContext(ctx, "INSERT INTO platform_versions(version) VALUES(?)", i+1); err != nil {
			return err
		}
	}
	return nil
}
