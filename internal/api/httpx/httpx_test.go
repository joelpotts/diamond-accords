package httpx

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func req(query string) *http.Request { return httptest.NewRequest("GET", "/x?"+query, nil) }

func wantBadRequest(t *testing.T, err error) {
	t.Helper()
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 400 || ae.Code != CodeBadRequest {
		t.Fatalf("err %v, want 400 bad_request", err)
	}
}

func TestParseLimitOffset(t *testing.T) {
	for _, tc := range []struct {
		query         string
		limit, offset int
	}{
		{"", 50, 0},
		{"limit=10&offset=30", 10, 30},
		{"limit=1000", 200, 0}, // clamped
		{"offset=0", 50, 0},
	} {
		l, o, err := ParseLimitOffset(req(tc.query), 50, 200)
		if err != nil || l != tc.limit || o != tc.offset {
			t.Errorf("%q: %d, %d, %v; want %d, %d", tc.query, l, o, err, tc.limit, tc.offset)
		}
	}
	for _, q := range []string{"limit=-1", "limit=0", "limit=ten", "offset=-5", "offset=x", "limit=1.5"} {
		_, _, err := ParseLimitOffset(req(q), 50, 200)
		wantBadRequest(t, err)
	}
}

func TestParseCursor(t *testing.T) {
	if n, err := ParseCursor(req(""), "after"); n != 0 || err != nil {
		t.Fatalf("missing: %d %v", n, err)
	}
	if n, err := ParseCursor(req("after=120"), "after"); n != 120 || err != nil {
		t.Fatalf("120: %d %v", n, err)
	}
	for _, q := range []string{"after=-1", "after=abc"} {
		_, err := ParseCursor(req(q), "after")
		wantBadRequest(t, err)
	}
}

func TestWriteError(t *testing.T) {
	var logs bytes.Buffer
	r := httptest.NewRequest("GET", "/x", nil)
	r = r.WithContext(WithLogger(r.Context(), slog.New(slog.NewTextHandler(&logs, nil))))

	rec := httptest.NewRecorder()
	WriteError(rec, r, fmt.Errorf("loading game: %w", NotFound("game %s not found", "g1")))
	if rec.Code != 404 || rec.Body.String() != `{"error":{"code":"not_found","message":"game g1 not found"}}`+"\n" {
		t.Fatalf("wrapped APIError: %d %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	WriteError(rec, r, errors.New("sql: connection refused at /var/lib/secret.db"))
	if rec.Code != 500 || rec.Body.String() != `{"error":{"code":"internal","message":"internal server error"}}`+"\n" {
		t.Fatalf("unknown error: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "secret.db") {
		t.Errorf("real error not logged: %s", logs.String())
	}
}
