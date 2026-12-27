package router

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"index.html", "sw.js", "assets/App-Z8aBc_d-.js", "assets/index-12345678.css", "assets/plain.js"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("<html lang=\"zh-CN\">"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, platform := range []bool{true, false} {
		h := routes(nil, dir, platform)
		check := func(path string, code int, cache string) {
			t.Helper()
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != code || w.Header().Get("Cache-Control") != cache {
				t.Fatalf("%s %d %s", path, w.Code, w.Header().Get("Cache-Control"))
			}
			if path == "/" && strings.Contains(w.Body.String(), "data-site='public'") != platform {
				t.Fatal("incorrect home page")
			}
		}
		check("/", 200, "no-cache")
		if platform {
			for _, path := range []string{"/trial", "/help", "/listing", "/landlord", "/tenant", "/admin"} {
				check(path, 200, "no-cache")
			}
		}
		check("/assets/", 404, "")
		check("/assets/missing-12345678.js", 404, "")
		check("/sw.js", 200, "no-cache")
		check("/assets/plain.js", 200, "no-cache")
		for _, path := range []string{"/assets/App-Z8aBc_d-.js", "/assets/index-12345678.css"} {
			check(path, 200, "public, max-age=31536000, immutable")
		}
	}
}

func TestProbesAndErrors(t *testing.T) {
	h := New(nil, t.TempDir())
	for path, want := range map[string]int{"/healthz": 204, "/readyz": 503, "/api/state": 422} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("%s %d", path, w.Code)
		}
		if want == 422 {
			var p struct{ Code, RequestID string }
			if json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Code != "INVALID_OPERATION" || p.RequestID == "" || p.RequestID != w.Header().Get("X-Request-ID") {
				t.Fatal(w.Body.String())
			}
		}
	}
}
