package middleware

import (
	"testing"
	"time"
)

func TestLoginAlerts(t *testing.T) {
	loginLog.events = nil
	defer func() { loginLog.events = nil }()
	now := time.Now()
	observeLogin("/api/v2/login", 401, "expired", now.Add(-16*time.Minute))
	observeLogin("/api/v2/login", 200, "success", now)
	observeLogin("/api/v2/state", 401, "expired session", now)
	if len(LoginAlerts()) != 0 {
		t.Fatal("irrelevant requests recorded")
	}
	for range 101 {
		observeLogin("/api/v2/resident/login", 422, "test", now)
	}
	observeLogin("/api/v2/admin/login", 429, "limited", now)
	x := LoginAlerts()
	if len(x) != 100 || x[0].RequestID != "limited" || x[0].Status != 429 || x[1].Portal != "租客" {
		t.Fatal("incorrect login alert window")
	}
}
