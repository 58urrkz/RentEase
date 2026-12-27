package middleware

import (
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

type bucket struct {
	until time.Time
	count int
}
type loginLimits struct {
	mu      sync.Mutex
	clients map[string]bucket
}

func (l *loginLimits) allow(addr string, now time.Time) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.clients[host]
	if !now.Before(b.until) {
		if len(l.clients) >= 4096 {
			for k, v := range l.clients {
				if !now.Before(v.until) {
					delete(l.clients, k)
				}
			}
			if len(l.clients) >= 4096 {
				return false
			}
		}
		b = bucket{until: now.Add(time.Minute)}
	}
	if b.count >= 30 {
		return false
	}
	b.count++
	l.clients[host] = b
	return true
}
func LimitLogin(next http.Handler) http.Handler {
	behindProxy := os.Getenv("RENT_BEHIND_CADDY") == "1"
	limits := loginLimits{clients: make(map[string]bucket)}
	recovery := loginLimits{clients: make(map[string]bucket)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr := r.RemoteAddr
		if behindProxy {
			if ip := net.ParseIP(r.Header.Get("X-Rent-Client")); ip != nil {
				addr = net.JoinHostPort(ip.String(), "0")
			}
		}
		switch r.URL.Path {
		case "/api/v2/transfer", "/api/v2/close", "/api/v2/resident/close", "/api/v2/recover", "/api/v2/recovery-code", "/api/v2/resident/recover", "/api/v2/resident/recovery-code":
			if !recovery.allow(addr, time.Now()) {
				w.Header().Set("Retry-After", "60")
				Fail(w, 429, "LOGIN_LIMIT", "尝试过于频繁，请一分钟后重试")
				return
			}
		case "/api/login", "/api/password", "/api/v2/register", "/api/v2/login", "/api/v2/password", "/api/v2/resident/login", "/api/v2/admin/login", "/api/v2/listing-public/book", "/api/v2/listing-public/cancel", "/api/v2/device/report":
			if !limits.allow(addr, time.Now()) {
				w.Header().Set("Retry-After", "60")
				Fail(w, 429, "LOGIN_LIMIT", "尝试过于频繁，请一分钟后重试")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
