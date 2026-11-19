package httpx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// WriteJSON sends v as JSON with the given status. Pass DTO structs, never
// domain types: the API must not expose hidden attributes (§5.2).
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so an encoding error can only be logged.
	// It means v isn't encodable, a programming error.
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Default().Error("httpx: encode response", "err", err)
	}
}

type loggerKey struct{}

// WithLogger stores the request's logger (the middleware.Logger one, which
// carries request_id) in ctx.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// Logger returns the request's logger, or slog.Default() outside a request.
func Logger(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}
