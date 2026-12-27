package middleware

import (
	"sync"
	"time"
)

type loginAlert struct {
	Portal, RequestID string
	Status            int
	At                int64
}

var loginLog struct {
	sync.Mutex
	events []loginAlert
}

func observeLogin(path string, status int, id string, now time.Time) {
	if status != 401 && status != 422 && status != 429 {
		return
	}
	var portal string
	switch path {
	case "/api/v2/login":
		portal = "房东"
	case "/api/v2/resident/login":
		portal = "租客"
	case "/api/v2/admin/login":
		portal = "运营"
	case "/api/v2/recover", "/api/v2/resident/recover":
		portal = "密码找回"
	default:
		return
	}
	loginLog.Lock()
	defer loginLog.Unlock()
	if len(loginLog.events) >= 100 {
		loginLog.events = loginLog.events[1:]
	}
	loginLog.events = append(loginLog.events, loginAlert{portal, id, status, now.Unix()})
}
func LoginAlerts() []loginAlert {
	loginLog.Lock()
	defer loginLog.Unlock()
	out := []loginAlert{}
	cutoff := time.Now().Unix() - 900
	for i := len(loginLog.events) - 1; i >= 0; i-- {
		if loginLog.events[i].At >= cutoff {
			out = append(out, loginLog.events[i])
		}
	}
	return out
}
