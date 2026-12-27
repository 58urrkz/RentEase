package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"rentease/internal/config"
	"rentease/internal/database"
	ops "rentease/internal/handler"
	"rentease/internal/job"
	"rentease/internal/router"
	"rentease/migrations"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "probe" {
		client := http.Client{Timeout: 3 * time.Second}
		r, err := client.Get("http://127.0.0.1:8090/readyz")
		if err != nil {
			log.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNoContent {
			log.Fatal("server not ready")
		}
		return
	}
	cfg := config.Load()
	platform := os.Getenv("RENT_PLATFORM") == "1"
	if platform && os.Getenv("SECURE") == "1" {
		if !ops.ValidOperatorSeeds() {
			log.Fatal("configure distinct 20-byte Base32 operator authenticator seeds")
		}
		if os.Getenv("RENT_SIMULATE_PAYMENTS") == "1" || os.Getenv("RENT_DEMO") == "1" {
			log.Fatal("secure platform cannot enable demo mode or simulated payments")
		}
	}
	var db *sql.DB
	var err error
	if platform {
		db, err = sql.Open("mysql", cfg.DSN)
		if err == nil {
			db.SetMaxOpenConns(16)
			db.SetMaxIdleConns(8)
			db.SetConnMaxIdleTime(5 * time.Minute)
			err = migrations.Platform(context.Background(), db)
		}
	} else {
		db, err = database.Open(cfg.DSN)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if platform && len(os.Args) == 2 && os.Args[1] == "init-operators" {
		if err := ops.InitOperators(db, os.Stdin); err != nil {
			log.Fatal(err)
		}
		return
	}
	var handler http.Handler
	if platform {
		handler = router.Platform(db, cfg.Static)
		job.StartPlatform(db)
	} else {
		job.Start(db)
		handler = router.New(db, cfg.Static)
	}
	log.Println(cfg.Addr)
	server := http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, WriteTimeout: 60 * time.Second}
	stop, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer release()
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	select {
	case err := <-failed:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-stop.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}
}
