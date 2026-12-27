package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProxyLimit(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("RENT_BEHIND_CADDY", mode)
		h := LimitLogin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
		request := func(client string) int {
			r := httptest.NewRequest("POST", "/api/v2/login", nil)
			r.Header.Set("X-Rent-Client", client)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w.Code
		}
		for range 30 {
			if request("192.0.2.1") != 204 {
				t.Fatal("early limit")
			}
		}
		if request("192.0.2.1") != 429 {
			t.Fatal("limit missing")
		}
		if (request("192.0.2.2") == 204) != (mode == "1") {
			t.Fatal("incorrect proxy trust")
		}
	}
}

func TestLimit(t *testing.T) {
	l := loginLimits{clients: make(map[string]bucket)}
	now := time.Now()
	for i := 0; i < 30; i++ {
		if !l.allow("127.0.0.1:100", now) {
			t.Fatal(i)
		}
	}
	if l.allow("127.0.0.1:200", now) || !l.allow("[::1]:100", now) || !l.allow("127.0.0.1:100", now.Add(time.Minute)) {
		t.Fatal("client isolation or expiry")
	}
}
