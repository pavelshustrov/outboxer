package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/pavelshustrov/outboxer/internal/metrics"
)

// MetricsMiddleware injects the Metrics instance into the request context
// and records HTTP request count and duration.
func MetricsMiddleware(m metrics.Metrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		r = r.WithContext(metrics.WithMetrics(r.Context(), m))

		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(rw, r)

		duration := time.Since(start)
		tagged := m.WithTags(r.Method, r.URL.Path, fmt.Sprintf("%d", rw.statusCode))
		tagged.Increment("http.request.count")
		tagged.Timing("http.request.duration", duration)
	})
}
