package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/narration"
)

// testEnv points simcli at the repo's content and config (tests run in
// cmd/simcli) and at a database path that must never be created.
func testEnv(t *testing.T) (dbPath string) {
	t.Helper()
	dbPath = filepath.Join(t.TempDir(), "never.db")
	t.Setenv("APP_ENV", "test")
	t.Setenv("CONTENT_DIR", "../../content")
	t.Setenv("SIM_CONFIG_PATH", "../../config/sim.yaml")
	t.Setenv("DATABASE_PATH", dbPath)
	return dbPath
}

func simcli(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// simcli game --form (E24.3) prints the 18 hidden offsets after a text
// game; ndjson never carries them.
func TestGameForm(t *testing.T) {
	testEnv(t)
	out, stderr, code := simcli(t, "game", "--seed", "42", "--form")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	i := strings.Index(out, "form (hidden; E24.3)")
	if i < 0 {
		t.Fatalf("no form block:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(out[i:]), "\n")
	if len(lines) != 20 || !strings.HasPrefix(lines[2], "away     1") || !strings.HasPrefix(lines[19], "home     9") {
		t.Errorf("form block:\n%s", out[i:])
	}
	nd, _, _ := simcli(t, "game", "--seed", "42", "--form", "--format", "ndjson")
	if strings.Contains(nd, "form (hidden") || strings.Contains(nd, `"offset"`) || strings.Contains(nd, `"form"`) {
		t.Error("ndjson output carries form")
	}
}

func TestGameIsDeterministic(t *testing.T) {
	db := testEnv(t)
	a, stderr, code := simcli(t, "game", "--seed", "42", "--box")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b, _, _ := simcli(t, "game", "--seed", "42", "--box")
	if a != b {
		t.Fatal("same flags, different output")
	}
	for _, want := range []string{"--- Top of the 1st ---", " R   H  E", "Pitching"} {
		if !strings.Contains(a, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	// The game's last line is one of the game_end lines (gameflow.yaml and
	// the baseline), each of which gives the final score or names the winner.
	final := false
	for _, want := range []string{"ballgame", "Ballgame", "Walk-off", "Final score", "It's over", "That's the game", "The last out is in",
		"All done in", "A final from", "come up short", "shutout", "blank the", "extra innings"} {
		final = final || strings.Contains(a, want)
	}
	if !final {
		t.Error("output lacks the final line")
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Error("simcli created a database file")
	}
	plain, _, _ := simcli(t, "game", "--seed", "42", "--narrate=false")
	if !strings.Contains(plain, "T1 0-0, 0 out:") {
		t.Errorf("plain format:\n%.500s", plain)
	}
}

func TestNDJSON(t *testing.T) {
	testEnv(t)
	out, stderr, code := simcli(t, "game", "--seed", "7", "--format", "ndjson")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var last events.Event
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(nil, 1<<20)
	n := int64(0)
	for sc.Scan() {
		ev, err := events.Decode(sc.Bytes())
		if err != nil {
			t.Fatalf("line %d: %v", n+1, err)
		}
		n++
		if ev.Seq != n {
			t.Fatalf("seq %d at line %d", ev.Seq, n)
		}
		if ev.Narration == "" {
			t.Fatalf("seq %d has no narration", ev.Seq)
		}
		last = ev
	}
	if last.Type != events.TypeGameEnd {
		t.Errorf("last event is %s", last.Type)
	}
}

func TestDifferentSeedsAndLeagues(t *testing.T) {
	testEnv(t)
	a, _, _ := simcli(t, "game", "--seed", "42")
	b, _, _ := simcli(t, "game", "--seed", "43")
	c, _, _ := simcli(t, "game", "--seed", "42", "--league-seed", "2")
	if a == b {
		t.Error("different seeds, same game")
	}
	if firstLine(a) == firstLine(c) {
		t.Errorf("different league seeds, same teams: %s", firstLine(a))
	}
}

func firstLine(s string) string { line, _, _ := strings.Cut(s, "\n"); return line }

// Box score totals match the event stream, over 50 games.
func TestBoxScoreConsistency(t *testing.T) {
	testEnv(t)
	e, err := loadEnv("../../content", "../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	league, err := e.league(1, 4, "normal", true)
	if err != nil {
		t.Fatal(err)
	}
	for seed := range uint64(50) {
		away, home := league[seed%4], league[(seed+1)%4]
		box := newBoxScore(away, home, narration.NewDirectory(away, home))
		var hits, runs, rbi [2]int
		err := playGame(mustSetup(t, e, "box", seed, away, home), func(ev events.Event) error {
			box.observe(ev)
			bat, _ := sides(ev.State)
			switch p := ev.Payload.(type) {
			case events.Hit, events.HomeRun:
				hits[bat]++
			case events.RunScored:
				runs[bat]++
				if p.BatterID != "" {
					rbi[bat]++
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		final := [2]int{box.final.Away, box.final.Home}
		for side := range 2 {
			line, bR, bRBI := 0, 0, 0
			for _, r := range box.runs[side] {
				line += r
			}
			for _, l := range box.batting[side] {
				bR += l.r
				bRBI += l.rbi
			}
			if line != final[side] || box.hits[side] != hits[side] || bR != runs[side] || bRBI != rbi[side] {
				t.Fatalf("seed %d side %d: line %d final %d, hits %d/%d, R %d/%d, RBI %d/%d",
					seed, side, line, final[side], box.hits[side], hits[side], bR, runs[side], bRBI, rbi[side])
			}
			if p := box.pitching[1-side]; p.r != runs[side] || p.h != hits[side] {
				t.Fatalf("seed %d: pitching line %+v vs runs %d hits %d", seed, p, runs[side], hits[side])
			}
		}
	}
}

func withoutTiming(s string) string {
	var keep []string
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "time:") {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}

// 1,000 games: the summary doesn't depend on --workers, and it's fast (D1).
func TestGamesSummaryIgnoresWorkers(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 2,000 games")
	}
	testEnv(t)
	start := time.Now()
	one, stderr, code := simcli(t, "games", "--n", "1000", "--workers", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	eight, _, _ := simcli(t, "games", "--n", "1000", "--workers", "8")
	if withoutTiming(one) != withoutTiming(eight) {
		t.Fatalf("summaries differ:\n%s\n---\n%s", one, eight)
	}
	if time.Since(start) > 60*time.Second {
		t.Errorf("2,000 games took %s", time.Since(start))
	}
	t.Logf("\n%s", one)
}

// E4.4: every event of 100 games gets clean, non-empty narration.
func TestNarrationCoverage(t *testing.T) {
	testEnv(t)
	e, err := loadEnv("../../content", "../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	league, err := e.league(3, 6, "normal", true)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 100 {
		away, home := league[i%6], league[(i+2)%6]
		n := narration.New(lib, rng.New(uint64(i)).Stream(rng.Narration), narration.NewDirectory(away, home), narration.DefaultOptions())
		var prev events.StateSnapshot
		err := playGame(mustSetup(t, e, "cov", uint64(i), away, home), func(ev events.Event) error {
			res := n.Narrate(ev, prev)
			prev = ev.State
			text := res.Text
			if res.LineID == "" || text == "" || strings.Contains(text, "{{") || strings.Contains(text, "<no value>") || strings.Contains(text, "<nil>") {
				t.Fatalf("game %d seq %d %s: %q (line %q)", i, ev.Seq, ev.Type, text, res.LineID)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// brokenBIP returns a play with no batter move, which the engine rejects.
type brokenBIP struct{}

func (brokenBIP) ResolveBIP(engine.PlayView, engine.ContactInfo, engine.Streams) engine.PlayOutcome {
	return engine.PlayOutcome{Result: engine.ResultSingle, Moves: []state.RunnerMove{}}
}

func TestEngineErrorExitsOneWithTheSeed(t *testing.T) {
	testEnv(t)
	orig := newResolvers
	t.Cleanup(func() { newResolvers = orig })
	newResolvers = func(c engine.Constants) (engine.PitchResolver, engine.BIPResolver, engine.ChaosResolver) {
		p, _, ch := orig(c)
		return p, brokenBIP{}, ch
	}
	_, stderr, code := simcli(t, "game", "--seed", "42")
	if code != 1 || !strings.Contains(stderr, "--seed 42") || !strings.Contains(stderr, "last event:") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestUsageErrors(t *testing.T) {
	testEnv(t)
	for _, args := range [][]string{
		{}, {"dance"}, {"game", "--format", "xml"}, {"game", "--away", "1", "--home", "1"},
		{"game", "--away", "5"}, {"game", "--mode", "wild"}, {"games", "--n", "0"}, {"game", "extra"},
		{"calibrate", "--league", "wild"}, {"calibrate", "--games", "0"},
	} {
		if _, _, code := simcli(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestVersion(t *testing.T) {
	testEnv(t)
	out, _, code := simcli(t, "version")
	if code != 0 || !strings.Contains(out, "engine version: "+engine.CodeVersion+"+") || !strings.Contains(out, "sim config hash: ") {
		t.Errorf("exit %d: %s", code, out)
	}
}

func mustSetup(t *testing.T, e env, id string, seed uint64, away, home engine.TeamSnapshot) engine.Setup {
	t.Helper()
	s, err := e.setup(id, seed, away, home)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The flavor smoke test (E10.6): every starter listed, and the same
// report for any --workers.
func TestFlavorReport(t *testing.T) {
	testEnv(t)
	one, stderr, code := simcli(t, "flavor", "--n", "60", "--workers", "1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"brownout", "scoreboard_restored", "home win rate", "runs a game"} {
		if !strings.Contains(one, want) {
			t.Errorf("no %q in\n%s", want, one)
		}
	}
	if four, _, _ := simcli(t, "flavor", "--n", "60", "--workers", "4"); four != one {
		t.Errorf("reports differ:\n%s\n---\n%s", one, four)
	}
}

// --events=off and --events=default play different games on one seed (E10.5);
// the same flag plays the same game. A file works too, and a bad one is a
// usage error naming its path.
func TestEventsFlag(t *testing.T) {
	testEnv(t)
	play := func(flag string) string {
		out, stderr, code := simcli(t, "game", "--seed", "42", "--events", flag)
		if code != 0 {
			t.Fatalf("--events %s: exit %d: %s", flag, code, stderr)
		}
		return out
	}
	off, def := play("off"), play("default")
	if off == def {
		t.Error("--events off and default gave the same game")
	}
	if off != play("off") || def != play("default") {
		t.Error("the same flag gave different games")
	}
	if strings.Contains(off, "Wind") || strings.Contains(off, "wind") {
		t.Errorf("a game with events off mentions the wind:\n%s", off)
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("events:\n  wind: { ft_per_mph: 4 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if play(good) == def {
		t.Error("a file with a stronger wind changed nothing")
	}
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("events:\n  wnid: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := simcli(t, "game", "--seed", "42", "--events", bad)
	if code != 2 || !strings.Contains(stderr, "events.wnid") {
		t.Errorf("bad file: exit %d: %s", code, stderr)
	}
}
