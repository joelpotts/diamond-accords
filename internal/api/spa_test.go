package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// dist stands in for web/dist.
func dist() fstest.MapFS {
	return fstest.MapFS{
		"index.html":              {Data: []byte(`<!doctype html><div id="app"></div><script type="module" src="/assets/index-abc123.js"></script>`)},
		"favicon.ico":             {Data: []byte("icon")},
		"assets/index-abc123.js":  {Data: []byte("console.log(1)")},
		"assets/index-abc123.css": {Data: []byte("body{}")},
		"assets/_chunk-1.js":      {Data: []byte("export {}")},
	}
}

func spaServer(t *testing.T, fsys fstest.MapFS) http.Handler {
	t.Helper()
	d := Deps{SPA: fsys}
	if fsys == nil {
		d.SPA = nil
	}
	return New(d)
}

func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestSPAServesFilesAndFallsBackForRoutes(t *testing.T) {
	h := spaServer(t, dist())
	for _, path := range []string{"/", "/games/abc123", "/games/abc123/replay", "/schedule", "/teams/t_1", "/admin", "/index.html", "/games/"} {
		rec := do(h, "GET", path)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(rec.Body.String(), `id="app"`) {
			t.Errorf("GET %s = %d %q %q, want index.html", path, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s: Cache-Control %q, want no-cache", path, got)
		}
	}
	js := do(h, "GET", "/assets/index-abc123.js")
	if js.Code != 200 || js.Body.String() != "console.log(1)" || !strings.Contains(js.Header().Get("Content-Type"), "javascript") {
		t.Errorf("the script: %d %q %q", js.Code, js.Header().Get("Content-Type"), js.Body.String())
	}
	if got := js.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("hashed asset Cache-Control = %q", got)
	}
	if css := do(h, "GET", "/assets/index-abc123.css"); !strings.HasPrefix(css.Header().Get("Content-Type"), "text/css") {
		t.Errorf("css type %q", css.Header().Get("Content-Type"))
	}
	if rec := do(h, "GET", "/assets/_chunk-1.js"); rec.Code != 200 {
		t.Errorf("a chunk starting with _: %d", rec.Code)
	}
	if rec := do(h, "GET", "/favicon.ico"); rec.Code != 200 || rec.Header().Get("Cache-Control") == "" || strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("favicon: %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec := do(h, "HEAD", "/games/x"); rec.Code != 200 || rec.Body.Len() != 0 {
		t.Errorf("HEAD: %d with %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestSPAMissingFilesAndAPIPathsAre404(t *testing.T) {
	h := spaServer(t, dist())
	for _, path := range []string{"/assets/nope.js", "/assets/", "/assets/nope", "/missing.png", "/api/v1/nope", "/api/", "/api", "/api/v1/stream/nope", "/metrics", "/debug/pprof/heap"} {
		rec := do(h, "GET", path)
		if rec.Code != 404 {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
			continue
		}
		var body struct{ Error struct{ Code string } }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "not_found" {
			t.Errorf("GET %s: body %q, want the JSON not_found error", path, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "app") && strings.Contains(rec.Body.String(), "<div") {
			t.Errorf("GET %s fell back to index.html", path)
		}
		if rec.Header().Get("Cache-Control") == "public, max-age=31536000, immutable" {
			t.Errorf("GET %s: a 404 must not be cached as immutable", path)
		}
	}
	// A path that tries to climb out of dist can't leave it.
	if rec := do(h, "GET", "/assets/../../etc/passwd"); strings.Contains(rec.Body.String(), "root:") {
		t.Error("path traversal")
	}
}

func TestSPADoesNotShadowRoutes(t *testing.T) {
	h := spaServer(t, dist())
	if rec := do(h, "GET", "/healthz"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Errorf("/healthz = %d %q", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/readyz"); rec.Code != 200 {
		t.Errorf("/readyz = %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/v1/version"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "engineVersion") {
		t.Errorf("/api/v1/version = %d %q", rec.Code, rec.Body.String())
	}
	// A POST nobody handles is the API's JSON 405, not the app.
	if rec := do(h, "POST", "/games/abc"); rec.Code != 405 || !strings.Contains(rec.Body.String(), "error") {
		t.Errorf("POST /games/abc = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSPASecurityHeaders(t *testing.T) {
	h := spaServer(t, dist())
	for _, path := range []string{"/", "/schedule", "/assets/index-abc123.js", "/favicon.ico"} {
		rec := do(h, "GET", path)
		for k, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "same-origin",
			"Content-Security-Policy": "default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'",
		} {
			if got := rec.Header().Get(k); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, k, got, want)
			}
		}
	}
	// The API's responses are not given the page's CSP.
	if got := do(h, "GET", "/api/v1/version").Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("API response has a CSP: %q", got)
	}
}

func TestWithoutSPAOnlyTheRootSaysWhereToGetOne(t *testing.T) {
	h := spaServer(t, nil)
	rec := do(h, "GET", "/")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Vite") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("/ = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	// Everything else is still the JSON 404 it always was.
	if rec := do(h, "GET", "/games/abc"); rec.Code != 404 || !strings.Contains(rec.Body.String(), "not_found") {
		t.Errorf("/games/abc = %d %q", rec.Code, rec.Body.String())
	}
}
