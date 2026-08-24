package httpapi

import (
	"net/http"
	"sync/atomic"
	"time"
)

type Metrics struct {
	requests atomic.Int64
	failures atomic.Int64
	started  time.Time
}

func NewMetrics() *Metrics { return &Metrics{started: time.Now()} }
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		recorder := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(recorder, r)
		if recorder.status >= 500 {
			m.failures.Add(1)
		}
	})
}
func (m *Metrics) Snapshot() map[string]any {
	return map[string]any{"requests": m.requests.Load(), "failures": m.failures.Load(), "uptime_seconds": time.Since(m.started).Seconds()}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}
func (r *statusRecorder) Write(body []byte) (int, error) { return r.ResponseWriter.Write(body) }
