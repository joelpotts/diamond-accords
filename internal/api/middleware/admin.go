package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"baseball-sim/internal/api/httpx"
)

// RequireAdmin guards admin routes with Authorization: Bearer <token>.
// A missing, malformed or wrong header is a 401 with WWW-Authenticate:
// Bearer. An empty token (ADMIN_TOKEN unset, allowed outside prod) closes
// admin routes with a 503 instead of leaving them open.
//
// The comparison is constant-time. E14.5 adds rate limiting and rotation.
func RequireAdmin(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token == "" {
				httpx.WriteError(w, r, httpx.Unavailable("admin disabled: ADMIN_TOKEN is not set"))
				return
			}
			got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				httpx.WriteError(w, r, httpx.Errorf(http.StatusUnauthorized, httpx.CodeUnauthorized,
					"missing or invalid admin token"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
