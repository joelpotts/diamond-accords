package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/engine"
)

// prodEnv clears the config variables and sets APP_ENV=prod plus the given
// ones. Tests run in cmd/server, so the ratings path points back to the root.
func prodEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range []string{"DATABASE_PATH", "ADMIN_TOKEN", "LOG_LEVEL", "LOG_FORMAT", "HTTP_ADDR"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("APP_ENV", "prod")
	t.Setenv("RATINGS_CONFIG_PATH", "../../config/ratings.yaml")
	t.Setenv("SIM_CONFIG_PATH", "../../config/sim.yaml")
	t.Setenv("CONTENT_DIR", "../../content")
	t.Setenv("LEAGUE_CONFIG_PATH", "../../config/league.yaml")
	t.Setenv("CYCLE_CONFIG_PATH", "../../config/cycle.default.yaml")
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func TestSetupProdNamesAllMissingVars(t *testing.T) {
	prodEnv(t, nil)
	_, err := setup(&bytes.Buffer{})
	if err == nil {
		t.Fatal("want error")
	}
	for _, v := range []string{"DATABASE_PATH", "ADMIN_TOKEN"} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("error %q does not name %s", err, v)
		}
	}
}

func TestStartupLineIsRedacted(t *testing.T) {
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "s3cret-token", "DATABASE_PATH": "/data/bb.db"})
	var buf bytes.Buffer
	if _, err := setup(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"msg":"server starting"`) {
		t.Errorf("no JSON startup line: %s", out)
	}
	if strings.Contains(out, "s3cret-token") {
		t.Errorf("admin token leaked: %s", out)
	}
}

func TestSetupRejectsBadRatingsFile(t *testing.T) {
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db", "RATINGS_CONFIG_PATH": "nope.yaml"})
	if _, err := setup(&bytes.Buffer{}); err == nil {
		t.Fatal("want error for missing ratings file")
	}
}

func TestOpenStoreMigrates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sub", "server.db") // parent dir is created
	for i := range 2 {                                     // a restart finds nothing to migrate
		s, err := openStore(ctx, path)
		if err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
		if got, err := s.R.GetSchemaInfo(ctx, "created_by"); err != nil || got != "E0.5" {
			t.Fatalf("start %d: schema_info = %q, %v", i+1, got, err)
		}
		s.Close()
	}
}

func TestVersionEndpoint(t *testing.T) {
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db"})
	a, err := setup(&bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.engineVersion, engine.CodeVersion+"+") {
		t.Fatalf("engineVersion = %q", a.engineVersion)
	}
	rec := httptest.NewRecorder()
	newHandler(a, nil, gameServices{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/version", nil))
	var got struct{ EngineVersion string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil || got.EngineVersion != a.engineVersion {
		t.Fatalf("got %d %q, want engineVersion %q", rec.Code, rec.Body.String(), a.engineVersion)
	}
}

func TestSetupRejectsBadSimConfig(t *testing.T) {
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db", "SIM_CONFIG_PATH": "nope.yaml"})
	if _, err := setup(&bytes.Buffer{}); err == nil {
		t.Fatal("want error for missing sim config")
	}
}

func TestSetupRejectsBrokenNarration(t *testing.T) {
	content := t.TempDir()
	dir := filepath.Join(content, "narration")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("- key: hit.single\n  text: [\"{{.Batter\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db", "CONTENT_DIR": content})
	var buf bytes.Buffer
	if _, err := setup(&buf); err == nil || !strings.Contains(buf.String(), "bad.yaml:2") {
		t.Fatalf("err = %v, log:\n%s", err, buf.String())
	}
}

// A broken categories file (E18.3) stops the server before it serves.
func TestSetupRejectsBrokenCategories(t *testing.T) {
	content := t.TempDir()
	repo, err := filepath.Abs("../../content")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "categories" {
			if err := os.Symlink(filepath.Join(repo, e.Name()), filepath.Join(content, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := filepath.Join(content, "categories")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pool.yaml"), []byte("- id: most_home_runs\n  stat: nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db", "CONTENT_DIR": content})
	if _, err := setup(&bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "pool.yaml:1 most_home_runs") {
		t.Fatalf("err = %v", err)
	}
	// The repo's content starts.
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/data/bb.db"})
	if a, err := setup(&bytes.Buffer{}); err != nil || a.categories == nil || len(a.categories.IDs()) != 36 {
		t.Fatalf("repo content: %v", err)
	}
}
