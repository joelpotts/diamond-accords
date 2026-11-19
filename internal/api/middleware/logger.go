package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"baseball-sim/internal/api/httpx"
)

// Logger writes one log line per request, when it finishes: method, path,
// the route pattern that matched, status, bytes, duration and request ID.
// It also puts a logger carrying request_id in the context
// (httpx.Logger(ctx)) for handlers to use.
//
// A panicking request is still logged (as a 500) before the panic carries
// on to Recover.
func Logger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := wrap(w)
			reqLog := logger.With("request_id", RequestIDFrom(r.Context()))
			r = r.WithContext(httpx.WithLogger(r.Context(), reqLog))

			logLine := func(status int) {
				level := slog.LevelInfo
				if status >= 500 {
					level = slog.LevelError
				}
				// The mux sets r.Pattern on the request it is handed, which is r.
				reqLog.Log(r.Context(), level, "request",
					"method", r.Method, "path", r.URL.Path, "pattern", r.Pattern,
					"status", status, "bytes", sw.bytes,
					"duration_ms", float64(time.Since(start).Microseconds())/1000)
			}
			defer func() {
				if p := recover(); p != nil {
					logLine(http.StatusInternalServerError)
					panic(p)
				}
			}()
			next.ServeHTTP(sw, r)
			status := sw.status
			if status == 0 {
				status = http.StatusOK // the handler wrote nothing: net/http sends 200
			}
			logLine(status)
		})
	}
}
