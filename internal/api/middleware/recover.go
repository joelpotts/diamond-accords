package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"baseball-sim/internal/api/httpx"
)

// Recover turns a handler panic into a logged stack trace and, if nothing
// was sent yet, the JSON 500. The server keeps serving.
//
// http.ErrAbortHandler is re-panicked: it is how a handler deliberately
// aborts a response, and net/http handles it quietly.
//
// Recover is outermost, so the request ID isn't in the context yet; it
// reads it back from the response header RequestID set.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := wrap(w)
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(p)
				}
				logger.Error("panic serving request",
					"panic", p, "method", r.Method, "path", r.URL.Path,
					"request_id", sw.Header().Get(RequestIDHeader), "stack", string(debug.Stack()))
				if sw.status == 0 {
					httpx.WriteError(sw, r, httpx.ErrInternal)
				}
			}()
			next.ServeHTTP(sw, r)
		})
	}
}
