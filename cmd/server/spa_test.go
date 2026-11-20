package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/web"
)

// Without the embedspa tag nothing is built in: go test needs no frontend
// build, and / says where to get one.
func TestNoSPAWithoutTheBuildTag(t *testing.T) {
	if web.Embedded {
		t.Skip("built with -tags embedspa")
	}
	if fsys, source := spaFS(""); fsys != nil || source != "none" {
		t.Errorf("spaFS = %v, %q, want none", fsys, source)
	}
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db"})
	a, err := setup(&strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	newHandler(a, nil, gameServices{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Vite") {
		t.Errorf("/ = %d %q", rec.Code, rec.Body.String())
	}
}

// SPA_DIR serves a built web/dist from disk, tag or not.
func TestSPADirServesFromDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<div id=app>disk</div>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, source := spaFS(dir); !strings.HasPrefix(source, "dir ") {
		t.Errorf("source = %q", source)
	}
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db", "SPA_DIR": dir})
	a, err := setup(&strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(a, nil, gameServices{})
	for _, path := range []string{"/", "/games/abc"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "disk") {
			t.Errorf("GET %s = %d %q", path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/version", nil))
	if rec.Code != 200 {
		t.Errorf("the API under the app = %d", rec.Code)
	}
}
