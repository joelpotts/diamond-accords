package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestID(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = RequestIDFrom(r.Context()) }))
	for _, tc := range []struct{ in, want string }{
		{"abc-123", "abc-123"},
		{"", ""},                       // generated
		{"has space", ""},              // rejected, generated
		{strings.Repeat("x", 129), ""}, // too long
		{"line\nbreak", ""},            // log injection
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set(RequestIDHeader, tc.in)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		got := rec.Header().Get(RequestIDHeader)
		if got != seen {
			t.Errorf("%q: header %q, context %q", tc.in, got, seen)
		}
		if tc.want != "" && got != tc.want {
			t.Errorf("%q: got %q", tc.in, got)
		}
		if tc.want == "" && (len(got) != 32 || got == tc.in) {
			t.Errorf("%q: generated %q", tc.in, got)
		}
	}
}

// Handlers that type-assert http.Flusher still find it, and a flush counts
// as sending the headers (so Recover won't write a second status).
func TestStatusWriterFlush(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := wrap(rec)
	f, ok := http.ResponseWriter(sw).(http.Flusher)
	if !ok {
		t.Fatal("not a Flusher")
	}
	f.Flush()
	if sw.status != 200 || !rec.Flushed {
		t.Fatalf("status %d, flushed %v", sw.status, rec.Flushed)
	}
	if wrap(sw) != sw {
		t.Fatal("wrap re-wrapped a statusWriter")
	}
}
