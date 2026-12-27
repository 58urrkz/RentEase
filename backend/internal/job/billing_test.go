package job

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"rentease/internal/model"
	"rentease/migrations"
)

func TestBillingSnapshot(t *testing.T) {
	var m billingMonitor
	for _, tc := range []struct {
		run             BillingRun
		success, errors int64
	}{
		{BillingRun{FinishedAt: 100}, 100, 0},
		{BillingRun{FinishedAt: 200, Scanned: 5, Failed: 2}, 100, 2},
		{BillingRun{FinishedAt: 300, Scanned: 2, Failed: 1, ScanFailed: true}, 100, 4},
		{BillingRun{FinishedAt: 400, ScanFailed: true}, 100, 5},
		{BillingRun{FinishedAt: 500, Scanned: 4, Issued: 2}, 500, 5},
	} {
		m.finish(tc.run)
		got := m.snapshot()
		if got.LastSuccess != tc.success || got.Failures != tc.errors || got.Latest != tc.run {
			t.Fatalf("unexpected snapshot %+v", got)
		}
	}
}

func TestPlatformBillingDB(t *testing.T) {
	dsn := os.Getenv("BILLING_TEST_DSN")
	if dsn == "" {
		t.Skip("use tests/integration/billing.ps1 with a fresh MySQL container")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	var tables int
	if db.QueryRow("SELECT DATABASE(),(SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE())").Scan(&name, &tables) != nil || name != "rent_billing_test" || tables != 0 {
		t.Fatal("expected empty, disposable billing database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if err = migrations.Platform(ctx, db); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	const enabled = billingPageSize + 1
	id := func(i int) string { return fmt.Sprintf("%032x", i) }
	var values []string
	var args []any
	for i := 1; i <= enabled+1; i++ {
		values = append(values, "(?,'fixture',JSON_OBJECT('Owner','unchanged'),?)")
		args = append(args, id(i), i <= enabled)
	}
	exec("INSERT INTO organizations(id,name,settings,enabled) VALUES "+strings.Join(values, ","), args...)
	bad, conflict, healthy, disabled := id(1), id(2), id(enabled), id(enabled+1)
	for _, org := range []string{bad, conflict, healthy, disabled} {
		l := model.Lease{ID: model.Uid(), Room: model.Uid(), Start: "2024-01-01", End: "2024-03-01", Cycle: 1, Rent: 12345}
		if org == bad {
			l.Cycle = 0
		}
		data, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO rooms(organization_id,id,position_no,revision,payload) VALUES(?,?,0,1,JSON_OBJECT('ID',?))", org, l.Room, l.Room)
		exec("INSERT INTO leases(organization_id,id,position_no,revision,payload) VALUES(?,?,0,1,?)", org, l.ID, data)
		if org == conflict {
			// The second rent insert will collide after the first insert succeeded.
			exec("INSERT INTO bills(organization_id,id,position_no,revision,payload) VALUES(?,?,2,1,JSON_OBJECT('Kind','杂费','Lease',?))", org, model.Uid(), l.ID)
		}
	}
	verify := func(org string, rent, revision int) {
		t.Helper()
		var count, total, rev, events int
		var owner string
		err := db.QueryRowContext(ctx, `SELECT revision,settings->>'$.Owner',
			(SELECT COUNT(*) FROM bills WHERE organization_id=o.id AND kind_value='房租'),
			(SELECT COALESCE(SUM(CAST(payload->>'$.Lines[0].Amount' AS SIGNED)),0) FROM bills WHERE organization_id=o.id AND kind_value='房租'),
			(SELECT COUNT(*) FROM organization_events WHERE organization_id=o.id AND operation='自动出账')
			FROM organizations o WHERE id=?`, org).Scan(&rev, &owner, &count, &total, &events)
		if err != nil || rev != revision || events != revision || count != rent || total != 12345*rent || owner != "unchanged" {
			t.Fatalf("org %s rev %d owner %s bills %d total %d events %d error %v", org, rev, owner, count, total, events, err)
		}
	}
	var m billingMonitor
	m.run(ctx, db)
	s := m.snapshot()
	if s.LastSuccess != 0 || s.Failures != 2 || s.Latest.ScanFailed || s.Latest.Failed != 2 || s.Latest.Scanned != enabled || s.Latest.Issued != 2 {
		t.Fatalf("partial scan %+v", s)
	}
	verify(bad, 0, 0)
	verify(conflict, 0, 0)
	verify(disabled, 0, 0)
	verify(healthy, 2, 1)
	exec("UPDATE leases SET payload=JSON_SET(payload,'$.Cycle',1) WHERE organization_id=?", bad)
	exec("UPDATE bills SET position_no=0 WHERE organization_id=?", conflict)
	m.run(ctx, db)
	s = m.snapshot()
	if s.LastSuccess == 0 || s.Latest.Failed != 0 || s.Latest.Issued != 4 || s.Failures != 2 {
		t.Fatalf("recovered scan %+v", s)
	}
	m.run(ctx, db)
	if got := m.snapshot(); got.Latest.Issued != 0 || got.Failures != 2 || got.Latest.Scanned != enabled {
		t.Fatalf("repeated scan %+v", got)
	}
	verify(bad, 2, 1)
	verify(conflict, 2, 1)
	verify(healthy, 2, 1)
	verify(disabled, 0, 0)
	// Two instances observe the same newly enabled organization concurrently.
	db.SetMaxOpenConns(2)
	exec("UPDATE organizations SET enabled=1 WHERE id=?", disabled)
	results := make(chan int, 2)
	for range 2 {
		go func() {
			n, err := billOrganization(ctx, db, disabled, "2024-02-01")
			if err != nil {
				t.Error(err)
			}
			results <- n
		}()
	}
	if <-results+<-results != 2 {
		t.Fatal("concurrent billing duplicated or missed rent")
	}
	verify(disabled, 2, 1)
	cancel()
	m.run(ctx, db)
	if got := m.snapshot(); !got.Latest.ScanFailed || got.Failures != 3 || got.LastSuccess == 0 {
		t.Fatalf("interrupted scan %+v", got)
	}
}
