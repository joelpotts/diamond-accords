package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/store/storetest"
)

type testServer struct {
	h    http.Handler
	logs *bytes.Buffer
}

func newTestServer(t *testing.T, d Deps) testServer {
	t.Helper()
	logs := &bytes.Buffer{}
	d.Logger = slog.New(slog.NewJSONHandler(logs, nil))
	h := New(d)
	return testServer{h: h, logs: logs}
}

func (ts testServer) do(method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

// wantError checks the exact error shape.
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type %q", ct)
	}
	var body map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	e, ok := body["error"]
	if len(body) != 1 || !ok || len(e) != 2 || e["code"] != code || e["message"] == "" {
		t.Fatalf("body %s, want {\"error\":{\"code\":%q,\"message\":...}}", rec.Body, code)
	}
}

func TestHealthz(t *testing.T) {
	rec := newTestServer(t, Deps{}).do("GET", "/healthz", nil)
	if rec.Code != 200 || rec.Body.String() != `{"status":"ok"}`+"\n" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
}

func TestReadyz(t *testing.T) {
	t.Run("db up", func(t *testing.T) {
		rec := newTestServer(t, Deps{Store: storetest.New(t)}).do("GET", "/readyz", nil)
		if rec.Code != 200 || rec.Body.String() != `{"status":"ready","checks":{"db":"ok"}}`+"\n" {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("db closed", func(t *testing.T) {
		st := storetest.New(t)
		st.Close()
		ts := newTestServer(t, Deps{Store: st})
		rec := ts.do("GET", "/readyz", nil)
		if rec.Code != 503 || rec.Body.String() != `{"status":"unavailable","checks":{"db":"fail"}}`+"\n" {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
		if !strings.Contains(ts.logs.String(), "readiness check failed") {
			t.Errorf("failure not logged: %s", ts.logs)
		}
	})
	t.Run("a failing extra check", func(t *testing.T) {
		checks := []ReadinessCheck{
			Check("scheduler", func(context.Context) error { return errors.New("not running") }),
			Check("cache", func(context.Context) error { return nil }),
		}
		rec := newTestServer(t, Deps{Checks: checks}).do("GET", "/readyz", nil)
		if rec.Code != 503 || rec.Body.String() != `{"status":"unavailable","checks":{"cache":"ok","scheduler":"fail"}}`+"\n" {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
	})
}

func TestVersion(t *testing.T) {
	rec := newTestServer(t, Deps{EngineVersion: "0.2.0+abc"}).do("GET", "/api/v1/version", nil)
	var v versionDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &v); rec.Code != 200 || err != nil || v.EngineVersion != "0.2.0+abc" || v.GoVersion == "" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestNotFoundAndMethodNotAllowed(t *testing.T) {
	ts := newTestServer(t, Deps{})
	wantError(t, ts.do("GET", "/api/v1/does-not-exist", nil), 404, "not_found")
	wantError(t, ts.do("GET", "/nope", nil), 404, "not_found")
	rec := ts.do("POST", "/api/v1/version", nil)
	wantError(t, rec, 405, "method_not_allowed")
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Errorf("Allow %q", allow)
	}
	wantError(t, ts.do("DELETE", "/healthz", nil), 405, "method_not_allowed")
}

func TestAdminPing(t *testing.T) {
	ts := newTestServer(t, Deps{Config: config.Config{AdminToken: "s3cret"}})
	for name, hdr := range map[string]map[string]string{
		"no header":    nil,
		"wrong token":  {"Authorization": "Bearer wrong"},
		"basic auth":   {"Authorization": "Basic czNjcmV0Og=="},
		"no scheme":    {"Authorization": "s3cret"},
		"empty bearer": {"Authorization": "Bearer "},
	} {
		t.Run(name, func(t *testing.T) {
			rec := ts.do("GET", "/api/v1/admin/ping", hdr)
			wantError(t, rec, 401, "unauthorized")
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("WWW-Authenticate %q", rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
	rec := ts.do("GET", "/api/v1/admin/ping", map[string]string{"Authorization": "Bearer s3cret"})
	if rec.Code != 200 || rec.Body.String() != `{"ok":true}`+"\n" {
		t.Fatalf("with token: %d %s", rec.Code, rec.Body)
	}

	disabled := newTestServer(t, Deps{})
	wantError(t, disabled.do("GET", "/api/v1/admin/ping", map[string]string{"Authorization": "Bearer "}), 503, "unavailable")
	// An unknown admin path is a 404 either way.
	wantError(t, ts.do("GET", "/api/v1/admin/nope", nil), 404, "not_found")
}

// logLines decodes the JSON log lines.
func logLines(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(logs)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("log line %q: %v", sc.Text(), err)
		}
		out = append(out, m)
	}
	return out
}

func TestOneLogLinePerRequest(t *testing.T) {
	ts := newTestServer(t, Deps{})
	rec := ts.do("GET", "/api/v1/version", map[string]string{"X-Request-ID": "abc-123"})
	ts.do("GET", "/nope", nil)
	if rec.Header().Get("X-Request-ID") != "abc-123" {
		t.Errorf("X-Request-ID %q", rec.Header().Get("X-Request-ID"))
	}
	lines := logLines(t, ts.logs)
	if len(lines) != 2 {
		t.Fatalf("%d log lines, want 2:\n%s", len(lines), ts.logs)
	}
	first := lines[0]
	for _, k := range []string{"request_id", "method", "status", "duration_ms", "bytes", "path", "pattern"} {
		if _, ok := first[k]; !ok {
			t.Errorf("log line has no %s: %v", k, first)
		}
	}
	if first["request_id"] != "abc-123" || first["pattern"] != "GET /api/v1/version" || first["status"] != 200.0 {
		t.Errorf("log line %v", first)
	}
	if lines[1]["status"] != 404.0 || lines[1]["request_id"] == "" {
		t.Errorf("404 log line %v", lines[1])
	}
}

func TestPanicReturnsJSON500AndKeepsServing(t *testing.T) {
	logs := &bytes.Buffer{}
	s := &server{log: slog.New(slog.NewJSONHandler(logs, nil)), mux: http.NewServeMux()}
	s.handle("GET /boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })
	s.handle("GET /fine", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	h := chain(s, s.log)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/boom", nil))
	wantError(t, rec, 500, "internal")
	if !strings.Contains(rec.Body.String(), `"message":"internal server error"`) || strings.Contains(rec.Body.String(), "kaboom") {
		t.Errorf("body %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/fine", nil))
	if rec.Code != 204 {
		t.Fatalf("after the panic: %d", rec.Code)
	}
	out := logs.String()
	if !strings.Contains(out, "panic serving request") || !strings.Contains(out, "kaboom") || !strings.Contains(out, "server_test.go") {
		t.Errorf("no stack logged:\n%s", out)
	}
	var requests int
	for _, l := range logLines(t, bytes.NewBufferString(out)) {
		if l["msg"] == "request" {
			requests++
		}
	}
	if requests != 2 {
		t.Errorf("%d request lines, want 2", requests)
	}
}

func TestAbortHandlerIsNotSwallowed(t *testing.T) {
	s := &server{log: discardLogger(), mux: http.NewServeMux()}
	s.handle("GET /abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	defer func() {
		if p := recover(); p != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	chain(s, s.log).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/abort", nil))
	t.Fatal("no panic")
}

// Behind every middleware, a stream handler can still flush and set write
// deadlines: what SSE needs (E5). Uses a real server, since httptest's
// recorder doesn't support deadlines.
func TestStreamRouteCanFlushAndSetDeadlines(t *testing.T) {
	s := &server{log: discardLogger(), mux: http.NewServeMux()}
	errs := make(chan error, 3)
	s.stream("GET /stream", func(w http.ResponseWriter, _ *http.Request) {
		rc := http.NewResponseController(w)
		_, _ = w.Write([]byte("data: 1\n\n"))
		errs <- rc.Flush()
		errs <- rc.SetWriteDeadline(time.Now().Add(time.Minute))
		errs <- rc.SetWriteDeadline(time.Time{})
	})
	srv := httptest.NewServer(chain(s, s.log))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	for range 3 {
		if err := <-errs; err != nil {
			t.Fatalf("response controller: %v", err)
		}
	}
	if res.Header.Get("X-Request-ID") == "" {
		t.Error("no X-Request-ID: middleware not applied")
	}
}

func TestNormalRoutesGetATimeout(t *testing.T) {
	s := &server{log: discardLogger(), mux: http.NewServeMux()}
	var deadline time.Time
	s.handle("GET /x", func(_ http.ResponseWriter, r *http.Request) { deadline, _ = r.Context().Deadline() })
	chain(s, s.log).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
	if d := time.Until(deadline); d <= 0 || d > RequestTimeout {
		t.Fatalf("context deadline in %v", d)
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
