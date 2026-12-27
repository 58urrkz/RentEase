package job

import (
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
	"os"
	"rentease/internal/model"
	"rentease/migrations"
	"testing"
)

func TestViewingRetentionDB(t *testing.T) {
	dsn := os.Getenv("VIEWING_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if db.QueryRow("SELECT DATABASE()").Scan(&name) != nil || name != "rent_factor_test" {
		t.Fatal("unexpected schema")
	}
	if err = migrations.Platform(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Pin the database clock to 00:00 Beijing time, still the previous UTC day.
	exec("SET timestamp=1800028800")
	org, room, token := model.Uid(), model.Uid(), model.Uid()
	exec("INSERT INTO organizations(id,name,settings) VALUES(?,'fixture',JSON_OBJECT())", org)
	exec("INSERT INTO rooms(organization_id,id,position_no,revision,payload) VALUES(?,?,0,0,JSON_OBJECT())", org, room)
	exec("INSERT INTO rental_listings(token,organization_id,room_id,title,district,description,rent) VALUES(?,?,?,'t','d','',1)", token, org, room)
	for i, age := range []int{7, 8, 9} {
		id := model.Uid()
		exec("INSERT INTO viewing_requests(id,token,visitor,phone,visit_day,slot) VALUES(?,?,'fixture','0000000',DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)-INTERVAL ? DAY,'AM')", id, token, age)
		if i < 2 {
			exec("INSERT INTO viewing_receipts VALUES(?,?)", id, model.Uid())
		}
	}
	for range 2 {
		if err = purgeExpiredViewings(db); err != nil {
			t.Fatal(err)
		}
		var count, kept, receipts int
		err = db.QueryRow("SELECT COUNT(*),SUM(v.visit_day=DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)-INTERVAL 7 DAY),COUNT(p.request_id) FROM viewing_requests v LEFT JOIN viewing_receipts p ON p.request_id=v.id WHERE v.token=?", token).Scan(&count, &kept, &receipts)
		if err != nil || count != 2 || kept != 1 || receipts != 1 {
			t.Fatal(count, kept, receipts, err)
		}
		var orphan int
		if db.QueryRow("SELECT COUNT(*) FROM viewing_receipts p LEFT JOIN viewing_requests v ON p.request_id=v.id WHERE v.id IS NULL").Scan(&orphan) != nil || orphan != 0 {
			t.Fatal("orphaned receipts")
		}
	}
}
