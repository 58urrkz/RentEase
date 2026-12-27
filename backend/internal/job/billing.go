package job

import (
	"database/sql"
	"log"
	"rentease/internal/model"
	"rentease/internal/repository"
	"time"
)

func Start(db *sql.DB) {
	run(db)
	go func() {
		for range time.Tick(15 * time.Minute) {
			run(db)
		}
	}()
}
func run(db *sql.DB) {
	defer func() {
		if e := recover(); e != nil {
			log.Printf("automatic billing failed: %T", e)
		}
	}()
	must := func(e error) {
		if e != nil {
			panic(e)
		}
	}
	tx, e := db.Begin()
	must(e)
	defer tx.Rollback()
	var h model.Home
	must(repository.Lock(tx, &h))
	today := time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)
	if h.Accrue(today) == 0 {
		return
	}
	must(repository.Save(tx, &h))
	_, e = tx.Exec("INSERT INTO audit(operation,actor,target,request_id) VALUES('自动出账','系统',?,?)", today, model.Uid())
	must(e)
	must(tx.Commit())
}
