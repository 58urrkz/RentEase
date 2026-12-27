package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"rentease/internal/model"
	"strings"
	"sync/atomic"
	"time"
)

func Fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message, "requestId": w.Header().Get("X-Request-ID")})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

var requests, serverErrors, totalMicros atomic.Uint64

func Stats() (uint64, uint64, float64) {
	count := requests.Load()
	return count, serverErrors.Load(), float64(totalMicros.Load()) / float64(max(count, 1)) / 1000
}
func API(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := model.Uid()
		out := &recorder{w, 200}
		w = out
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		defer func() {
			if e := recover(); e != nil {
				if v, ok := e.(model.Invalid); ok {
					Fail(w, 422, "INVALID_OPERATION", string(v))
				} else {
					Fail(w, 500, "INTERNAL_ERROR", "服务处理失败，请检查数据库和输入")
				}
			}
			requests.Add(1)
			timings.record(r.URL.Path, out.status, start, time.Now())
			observeLogin(r.URL.Path, out.status, id, time.Now())
			if out.status >= 500 {
				serverErrors.Add(1)
			}
			totalMicros.Add(uint64(time.Since(start).Microseconds()))
			slog.Info("api", "request_id", id, "path", r.URL.Path, "status", out.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		list := r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v2/")
		if (!list && r.Method != "POST") || r.Header.Get("X-Rent") != "1" {
			panic(model.Invalid("无效请求"))
		}
		r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
		next.ServeHTTP(w, r)
	})
}
