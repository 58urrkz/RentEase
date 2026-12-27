// Run on an offline copy. The default rehearses the data import in a rolled-back transaction.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	"log"
	"os"
	"reflect"
	"rentease/internal/model"
	"rentease/internal/repository"
	"rentease/migrations"
)

const org = "00000000000000000000000000000001"

func main() {
	commit := flag.Bool("commit", false, "retain verified rows in a separate, offline target")
	flag.Parse()
	if err := run(*commit); err != nil {
		log.Fatal(err)
	}
}
func run(commit bool) error {
	db, err := sql.Open("mysql", os.Getenv("MYSQL_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrations.Platform(context.Background(), db); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var h model.Home
	if err = repository.Lock(tx, &h); err != nil {
		return err
	}
	var n int
	if err = tx.QueryRow("SELECT COUNT(*) FROM organizations").Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("target already initialized")
	}
	for _, q := range []string{
		"INSERT INTO organizations(id,name,settings,revision) VALUES(?, '家庭房产',JSON_OBJECT(),-1)",
		"INSERT INTO users(id,name,salt,password_hash) SELECT LEFT(SHA2(CONCAT(?,name),256),32), name,salt,hash FROM members",
		"INSERT INTO memberships(organization_id,user_id,role,invite,expires) SELECT ?,u.id,m.role,m.invite,m.expires FROM members m JOIN users u ON u.name=m.name",
		"INSERT INTO attachments(organization_id,id,target,label,mime,data) SELECT ?,id,target,label,mime,data FROM files",
		"INSERT INTO organization_events(organization_id,operation,actor,target,created,request_id) SELECT ?,operation,actor,target,created,request_id FROM audit ORDER BY id",
	} {
		if _, err = tx.Exec(q, org); err != nil {
			return err
		}
	}
	if err = repository.StoreOrganization(tx, org, model.Home{Revision: -1}, h); err != nil {
		return err
	}
	got, err := repository.Organization(tx, org, false)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(h, got) {
		return fmt.Errorf("ledger comparison failed")
	}
	var files, members, events int
	if err = tx.QueryRow("SELECT (SELECT COUNT(*) FROM files),(SELECT COUNT(*) FROM members),(SELECT COUNT(*) FROM audit)").Scan(&files, &members, &events); err != nil {
		return err
	}
	var valid int
	if err = tx.QueryRow("SELECT COUNT(*) FROM files f JOIN attachments a ON a.organization_id=? AND a.id=f.id WHERE BINARY f.data=BINARY a.data AND f.label=a.label AND f.mime=a.mime AND f.target=a.target", org).Scan(&valid); err != nil {
		return err
	}
	if valid != files {
		return fmt.Errorf("file verification failed")
	}
	if err = tx.QueryRow("SELECT COUNT(*) FROM memberships m JOIN users u ON u.id=m.user_id JOIN members old ON old.name=u.name WHERE m.organization_id=? AND old.role=m.role AND old.hash<=>u.password_hash AND old.salt<=>u.salt", org).Scan(&valid); err != nil {
		return err
	}
	if valid != members {
		return fmt.Errorf("member verification failed")
	}
	if err = tx.QueryRow("SELECT COUNT(*) FROM organization_events WHERE organization_id=?", org).Scan(&valid); err != nil {
		return err
	}
	if valid != events {
		return fmt.Errorf("audit verification failed")
	}
	fmt.Printf("verified rooms=%d leases=%d bills=%d entries=%d attachments=%d members=%d events=%d\n", len(h.Rooms), len(h.Leases), len(h.Bills), len(h.Entries), files, members, events)
	if commit {
		return tx.Commit()
	}
	if err = checkIsolation(tx, h); err != nil {
		return err
	}
	if err = tx.Rollback(); err != nil {
		return err
	}
	if err = db.QueryRow("SELECT COUNT(*) FROM organizations WHERE id=?", org).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("rollback verification failed")
	}
	fmt.Println("data import rolled back; additive schema retained")
	return nil
}

func checkIsolation(tx *sql.Tx, original model.Home) error {
	other := model.Uid()
	if _, err := tx.Exec("INSERT INTO organizations(id,name,settings,revision) VALUES(?, '隔离演练',JSON_OBJECT(),0)", other); err != nil {
		return err
	}
	id := model.Uid()
	if len(original.Rooms) > 0 {
		id = original.Rooms[0].ID
	}
	before := model.Home{}
	after := model.Home{Revision: 1, Rooms: []model.Room{{ID: id, Building: "隔离测试", Floor: "1", No: "101", Rent: 10000}}}
	if err := repository.StoreOrganization(tx, other, before, after); err != nil {
		return err
	}
	loaded, err := repository.Organization(tx, other, true)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(loaded, after) {
		return fmt.Errorf("second organization received unexpected records")
	}
	loaded.Rooms[0].Rent = 20000
	loaded.Revision++
	if err = repository.StoreOrganization(tx, other, after, loaded); err != nil {
		return err
	}
	if err = repository.StoreOrganization(tx, other, after, loaded); err == nil {
		return fmt.Errorf("stale write accepted")
	}
	check, err := repository.Organization(tx, org, false)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(check, original) {
		return fmt.Errorf("cross-organization change")
	}
	fmt.Println("same room id isolated across organizations, stale write rejected")
	return nil
}
