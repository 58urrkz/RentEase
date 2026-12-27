package job

import (
	"context"
	"database/sql"
	"log/slog"
	"sync/atomic"
	"time"

	"rentease/internal/model"
	"rentease/internal/repository"
)

const billingPageSize = 128

type BillingRun struct {
	StartedAt, FinishedAt   int64
	Scanned, Failed, Issued int
	ScanFailed              bool
}

type billingSnapshot struct {
	LastSuccess, Failures int64
	Latest                BillingRun
}

// One scheduler writes per process. Readers always see a coherent snapshot.
type billingMonitor struct {
	state atomic.Pointer[billingSnapshot]
}

var billing billingMonitor

func (m *billingMonitor) snapshot() billingSnapshot {
	if s := m.state.Load(); s != nil {
		return *s
	}
	return billingSnapshot{}
}

func BillingStatus() (int64, int64, BillingRun) {
	s := billing.snapshot()
	return s.LastSuccess, s.Failures, s.Latest
}

func StartPlatform(db *sql.DB) {
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			billing.run(context.Background(), db)
			// An unrelated cleanup failure must not prevent rent collection.
			if err := purgeExpiredViewings(db); err != nil {
				slog.Error("viewing cleanup failed")
			}
			for _, q := range []string{
				"DELETE FROM account_recovery WHERE expires<=UTC_TIMESTAMP()",
				"DELETE FROM operator_sessions WHERE expires<=NOW()",
				"DELETE FROM resident_sessions WHERE expires<=NOW()",
				"DELETE FROM platform_sessions WHERE expires<=NOW()",
			} {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_, err := db.ExecContext(ctx, q)
				cancel()
				if err != nil {
					slog.Error("expired credential cleanup failed")
				}
			}
			<-ticker.C
		}
	}()
}

func purgeExpiredViewings(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, "DELETE v FROM viewing_requests v JOIN viewing_receipts p ON p.request_id=v.id WHERE v.visit_day<DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)-INTERVAL 7 DAY")
	return err
}

func (m *billingMonitor) run(ctx context.Context, db *sql.DB) {
	start := time.Now()
	r := BillingRun{StartedAt: start.Unix()}
	s := m.snapshot()
	s.Latest = r
	m.state.Store(&s)
	today := start.UTC().Add(8 * time.Hour).Format(time.DateOnly)
	after := ""
	for {
		ids, err := organizationPage(ctx, db, after)
		if err != nil {
			r.ScanFailed = true
			slog.Error("billing scan failed")
			break
		}
		for _, org := range ids {
			r.Scanned++
			issued, err := billOrganization(ctx, db, org, today)
			if err != nil {
				r.Failed++
				slog.Error("billing failed", "organization", org)
				continue
			}
			r.Issued += issued
		}
		if len(ids) < billingPageSize {
			break
		}
		after = ids[len(ids)-1]
	}
	r.FinishedAt = time.Now().Unix()
	m.finish(r)
}

func (m *billingMonitor) finish(r BillingRun) {
	s := m.snapshot()
	s.Latest = r
	s.Failures += int64(r.Failed)
	if r.ScanFailed {
		s.Failures++
	} else if r.Failed == 0 {
		s.LastSuccess = r.FinishedAt
	}
	m.state.Store(&s)
}

// Release the cursor before starting any transaction, even with one connection.
func organizationPage(ctx context.Context, db *sql.DB, after string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT id FROM organizations WHERE enabled=1 AND id>? ORDER BY id LIMIT ?", after, billingPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func billOrganization(ctx context.Context, db *sql.DB, org, today string) (issued int, err error) {
	defer func() {
		if recover() != nil {
			issued, err = 0, model.Invalid("出账失败")
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n, err := repository.AccrueBills(ctx, tx, org, today)
	if err != nil || n == 0 {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO organization_events(organization_id,operation,actor,target,request_id) VALUES(?,'自动出账','系统',?,?)", org, today, model.Uid()); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}
