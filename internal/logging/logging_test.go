package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestJSONLines(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, slog.LevelInfo, "json")
	log.Info("pitch thrown", Game("g_1"), Season("s_2026"), Seq(42))
	log.Warn("second line")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want one JSON object per line, got %d lines:\n%s", len(lines), buf.String())
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("line 1 is not JSON: %v", err)
	}
	for _, k := range []string{"time", "level", "msg"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing key %q in %v", k, got)
		}
	}
	// JSON numbers decode as float64.
	if got["game_id"] != "g_1" || got["season_id"] != "s_2026" || got["seq"] != float64(42) {
		t.Errorf("attributes = %v", got)
	}
}

func TestLevelFilters(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, slog.LevelWarn, "json")
	log.Info("hidden")
	log.Warn("shown")
	if strings.Contains(buf.String(), "hidden") || !strings.Contains(buf.String(), "shown") {
		t.Errorf("output = %s", buf.String())
	}
}

func TestTextFormat(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, slog.LevelInfo, "text").Info("hello", Game("g_1"))
	if out := buf.String(); !strings.Contains(out, "msg=hello") || !strings.Contains(out, "game_id=g_1") {
		t.Errorf("output = %s", out)
	}
}
