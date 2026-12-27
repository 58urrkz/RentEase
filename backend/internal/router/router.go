package router

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"rentease/internal/handler"
	"rentease/internal/middleware"
	"strings"
	"time"
)

var versionedAsset = regexp.MustCompile(`^/assets/[A-Za-z0-9._-]+-[A-Za-z0-9_-]{8}\.(js|css)$`)

func New(db *sql.DB, static string) http.Handler {
	return routes(db, static, false)
}
func Platform(db *sql.DB, static string) http.Handler {
	return routes(db, static, true)
}
func routes(db *sql.DB, static string, platform bool) http.Handler {
	mux := http.NewServeMux()
	appPage := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(static, "index.html"))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if db == nil || db.PingContext(ctx) != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if platform {
		mux.Handle("/api/v2/device/report", middleware.API(middleware.LimitLogin(handler.DeviceReport(db))))
		mux.Handle("/api/v2/listing-public/", middleware.API(middleware.LimitLogin(handler.PublicListing(db))))
		mux.HandleFunc("GET /listing", appPage)
		mux.Handle("/api/v2/admin/", middleware.API(middleware.LimitLogin(handler.Operations(db))))
		mux.HandleFunc("GET /admin", appPage)
		mux.Handle("/api/v2/resident/", middleware.API(middleware.LimitLogin(handler.Resident(db))))
		mux.HandleFunc("GET /tenant", appPage)
		mux.Handle("/api/v2/", middleware.API(middleware.LimitLogin(handler.Platform(db))))
		mux.HandleFunc("GET /landlord", appPage)
		mux.Handle("/api/v2/trial", middleware.API(http.HandlerFunc(handler.Trial)))
		site := func(w http.ResponseWriter, r *http.Request) {
			html, err := os.ReadFile(filepath.Join(static, "index.html"))
			if err != nil {
				http.Error(w, "site unavailable", 503)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(bytes.Replace(html, []byte("<html "), []byte("<html data-site='public' "), 1))
		}
		mux.HandleFunc("GET /{$}", site)
		mux.HandleFunc("GET /trial", site)
		mux.HandleFunc("GET /help", site)
	} else {
		mux.HandleFunc("GET /{$}", appPage)
		mux.Handle("/api/", middleware.API(middleware.LimitLogin(handler.New(db))))
	}
	files := http.FileServer(http.Dir(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		// Only content-hashed output is immutable. The worker, OCR and other
		// assets have stable URLs and must revalidate after deployments.
		if versionedAsset.MatchString(r.URL.Path) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
	return http.NewCrossOriginProtection().Handler(mux)
}
