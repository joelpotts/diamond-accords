package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"baseball-sim/internal/calibration"
	"baseball-sim/internal/engine"
)

// calibrateJSON runs calibrate and returns its JSON report without the
// elapsed time, plus the text output.
func calibrateJSON(t *testing.T, args ...string) (string, string, calibration.JSON) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.json")
	args = append([]string{"calibrate", "--targets", "../../config/calibration.yaml", "--json", path}, args...)
	out, stderr, code := simcli(t, args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc calibration.JSON
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return regexp.MustCompile(`"elapsedMs": \d+`).ReplaceAllString(string(b), ""), out, doc
}

// 200 games: a well-formed report, identical with 1 and 4 workers. It
// checks the shape, not the tuning.
func TestCalibrateReport(t *testing.T) {
	if testing.Short() {
		t.Skip("4,200 games")
	}
	testEnv(t)
	one, out, doc := calibrateJSON(t, "--games", "200", "--workers", "1")
	four, _, _ := calibrateJSON(t, "--games", "200", "--workers", "4")
	if one != four {
		t.Errorf("--workers 1 and 4 differ:\n%s\n%s", one, four)
	}
	if len(doc.Metrics) != len(calibration.MetricNames) || len(doc.Extremes) != 3 || doc.Games != 200 ||
		doc.ExtremesGames != 4000 || doc.Counts.Games != 200 || !strings.HasPrefix(doc.EngineVersion, engine.CodeVersion+"+") ||
		!strings.HasSuffix(doc.EngineVersion, "+"+doc.SimConfigHash) {
		t.Fatalf("report %+v", doc)
	}
	for _, m := range doc.Metrics {
		if m.Status != "pass" && m.Status != "warn" && m.Status != "fail" || m.Value <= 0 {
			t.Errorf("metric %+v", m)
		}
	}
	for _, want := range []string{"sim config " + doc.SimConfigHash, "runs/team/game", "pitches/game", "extremes: Contact90 BA", "RESULT: "} {
		if !strings.Contains(out, want) {
			t.Errorf("text report lacks %q:\n%s", want, out)
		}
	}
}

// --fail-on-tolerance: exit 1 when a metric fails. Targets nothing can
// meet make sure one does.
func TestCalibrateFailOnTolerance(t *testing.T) {
	testEnv(t)
	b, err := os.ReadFile("../../config/calibration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	impossible := filepath.Join(t.TempDir(), "targets.yaml")
	y := strings.Replace(string(b), "ba:                 { target: 0.245", "ba:                 { target: 0.900", 1)
	if err := os.WriteFile(impossible, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"calibrate", "--games", "20", "--extremes=false", "--targets", impossible}
	if out, _, code := simcli(t, args...); code != 0 || !strings.Contains(out, "RESULT: FAIL") {
		t.Fatalf("without the flag: exit %d\n%s", code, out)
	}
	if _, _, code := simcli(t, append(args, "--fail-on-tolerance")...); code != 1 {
		t.Fatalf("with the flag: exit %d, want 1", code)
	}
}

// An engine error exits 2, naming the seed to reproduce it.
func TestCalibrateEngineErrorExitsTwo(t *testing.T) {
	testEnv(t)
	orig := newResolvers
	t.Cleanup(func() { newResolvers = orig })
	newResolvers = func(c engine.Constants) (engine.PitchResolver, engine.BIPResolver, engine.ChaosResolver) {
		p, _, ch := orig(c)
		return p, brokenBIP{}, ch
	}
	_, stderr, code := simcli(t, "calibrate", "--games", "10", "--targets", "../../config/calibration.yaml")
	if code != 2 || !strings.Contains(stderr, "reproduce with --seed") || !strings.Contains(stderr, "calibrate-1-0") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}
