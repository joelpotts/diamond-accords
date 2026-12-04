package events

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata golden files")

// allTypes lists every Type constant. Adding a constant without adding it
// here (and to the Catalog) fails TestCatalogIsComplete's count check.
var allTypes = []Type{
	TypeGameStart, TypeLineupsAnnounced, TypeWeatherReport, TypeInningStart, TypeInningEnd,
	TypeGameEnd, TypePlateAppearanceStart, TypePitch,
	TypePickoffAttempt, TypeBallInPlay, TypeFielded, TypeThrow, TypeCatch, TypeError,
	TypeDivingPlay, TypeStrikeout, TypeWalk, TypeHitByPitch, TypeHit, TypeHomeRun, TypeOut,
	TypeSacrifice, TypeRunnerAdvance, TypeRunScored, TypeStolenBase, TypeCaughtStealing,
	TypeWildPitch, TypePassedBall, TypePitcherRattled, TypePitcherSettled, TypeCustom,
}

// The MVP types from the story's catalog table (bold), plus hit_by_pitch,
// and the types later stories defined (weather_report, E10.1; catch and
// diving_play, E2b.3; throw, E2b.4; the running game, E2b.5).
var mvpTypes = []Type{
	TypeGameStart, TypeLineupsAnnounced, TypeWeatherReport, TypeInningStart, TypeInningEnd, TypeGameEnd,
	TypePlateAppearanceStart, TypePitch, TypePickoffAttempt, TypeBallInPlay, TypeFielded, TypeCatch, TypeDivingPlay, TypeThrow, TypeError,
	TypeStrikeout, TypeWalk, TypeHitByPitch, TypeHit, TypeHomeRun, TypeOut, TypeSacrifice,
	TypeRunnerAdvance, TypeRunScored, TypeStolenBase, TypeCaughtStealing, TypeWildPitch, TypePassedBall, TypePitcherRattled, TypePitcherSettled, TypeCustom,
}

func TestCatalogIsComplete(t *testing.T) {
	if len(Catalog) != len(allTypes) {
		t.Errorf("Catalog has %d entries, allTypes %d", len(Catalog), len(allTypes))
	}
	categories := Enums[0].Values
	for _, typ := range allTypes {
		info, ok := Lookup(typ)
		if !ok {
			t.Errorf("%s: not in Catalog", typ)
			continue
		}
		if !slices.Contains(categories, string(info.Category)) || info.Description == "" {
			t.Errorf("%s: category %q, description %q", typ, info.Category, info.Description)
		}
		mvp := slices.Contains(mvpTypes, typ)
		if mvp == info.Reserved() {
			t.Errorf("%s: MVP %v but reserved %v", typ, mvp, info.Reserved())
		}
		if info.Reserved() {
			if info.Story == "" {
				t.Errorf("%s: reserved without an owning story", typ)
			}
			continue
		}
		ex := info.Example()
		if ex.EventType() != typ {
			t.Errorf("%s: example is a %s", typ, ex.EventType())
		}
		if reflect.TypeOf(info.New()).Elem() != reflect.TypeOf(ex) {
			t.Errorf("%s: New() and Example() types differ", typ)
		}
	}
}

// Every payload field needs a camelCase json tag and a doc tag: the docs
// and TypeScript are generated from them.
func TestPayloadFieldsAreDocumented(t *testing.T) {
	var check func(t reflect.Type, path string)
	seen := map[reflect.Type]bool{}
	check = func(typ reflect.Type, path string) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		for i := range typ.NumField() {
			f := typ.Field(i)
			name := path + "." + f.Name
			tag := f.Tag.Get("json")
			if tag == "-" && f.Tag.Get("extra") == "true" {
				tag = "extra" // free-form keys next to the named ones (events.Custom.Fields)
			}
			if tag == "" || tag == "-" || strings.ContainsAny(tag[:1], "ABCDEFGHIJKLMNOPQRSTUVWXYZ_") {
				t.Errorf("%s: json tag %q", name, tag)
			}
			if f.Tag.Get("doc") == "" {
				t.Errorf("%s: missing doc tag", name)
			}
			ft := f.Type
			for ft.Kind() == reflect.Slice {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				check(ft, name)
			}
		}
	}
	for _, info := range MVP() {
		check(reflect.TypeOf(info.Example()), string(info.Type))
	}
}

func TestRoundTripIsByteIdentical(t *testing.T) {
	for i, info := range MVP() {
		ev := ExampleEvent(info, int64(i+1))
		ev.Tags = []string{"rbi_opportunity", "two_strikes"}
		first, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Decode(first)
		if err != nil {
			t.Fatalf("%s: decode: %v\n%s", info.Type, err, first)
		}
		if !reflect.DeepEqual(decoded, ev) {
			t.Errorf("%s: decoded event differs:\n got  %#v\n want %#v", info.Type, decoded, ev)
		}
		second, _ := json.Marshal(decoded)
		if !bytes.Equal(first, second) {
			t.Errorf("%s: re-encoded bytes differ:\n%s\n%s", info.Type, first, second)
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	valid, _ := json.Marshal(ExampleEvent(MVP()[0], 1))
	tests := map[string]string{
		"unknown type":          strings.Replace(string(valid), `"type":"game_start"`, `"type":"dance_off"`, 1),
		"reserved type":         strings.Replace(string(valid), `"type":"game_start"`, `"type":"stolen_base"`, 1),
		"unknown payload field": strings.Replace(string(valid), `"parkName"`, `"parkNmae"`, 1),
		"unknown envelope key":  strings.Replace(string(valid), `"seq"`, `"sequence"`, 1),
		"not JSON":              "{",
	}
	for name, data := range tests {
		if data == string(valid) {
			t.Fatalf("%s: replacement didn't apply", name)
		}
		if _, err := Decode([]byte(data)); err == nil {
			t.Errorf("%s: decoded without error", name)
		}
	}
}

// fakeGame stands in for engine state.
type fakeGame struct {
	state StateSnapshot
	pitch int
}

func TestEmitter(t *testing.T) {
	g := &fakeGame{state: StateSnapshot{Inning: 1, Half: Top, BatterID: "p_1"}}
	em := NewEmitter("g_1", func() StateSnapshot { return g.state }, func() SimTime {
		return SimTime{Inning: g.state.Inning, Half: g.state.Half, PitchOfPA: g.pitch}
	})

	em.Emit(GameStart{AwayTeamID: "t_1", HomeTeamID: "t_2"})
	g.pitch = 1
	g.state.Balls = 1
	g.state.Bases[0] = "p_9"
	em.Emit(Pitch{BatterID: "p_1", Result: ResultBall}, WithTags("b", "a", "b"))
	g.state.Score.Away = 1 // the away team takes the lead
	em.Emit(RunScored{RunnerID: "p_9"}, WithSource("ability:moonshot"))

	evs := em.Drain()
	for i, ev := range evs {
		if ev.Seq != int64(i+1) || ev.GameID != "g_1" {
			t.Errorf("event %d: seq %d game %q", i, ev.Seq, ev.GameID)
		}
	}
	if evs[1].State.Balls != 1 || evs[1].SimTime.PitchOfPA != 1 || evs[0].State.Balls != 0 {
		t.Error("snapshot or sim time not taken at emit time")
	}
	if !slices.Equal(evs[1].Tags, []string{"a", "b"}) {
		t.Errorf("tags = %v, want sorted and deduplicated", evs[1].Tags)
	}
	if evs[0].Source != SourceEngine || evs[2].Source != "ability:moonshot" {
		t.Errorf("sources = %q, %q", evs[0].Source, evs[2].Source)
	}
	if evs[1].Category != CategoryPitch || evs[1].Importance != Routine || evs[2].Importance != Big {
		t.Errorf("category/importance = %s %d, run %d", evs[1].Category, evs[1].Importance, evs[2].Importance)
	}

	// Changing the game afterwards must not reach events already emitted.
	g.state.Bases[0] = "p_changed"
	g.state.Score.Away = 99
	if evs[1].State.Bases[0] != "p_9" || evs[2].State.Score.Away != 1 {
		t.Error("emitted snapshot changed with the game state")
	}

	if again := em.Drain(); len(again) != 0 {
		t.Errorf("second Drain returned %d events", len(again))
	}
	em.Emit(Walk{BatterID: "p_1"})
	if evs := em.Drain(); len(evs) != 1 || evs[0].Seq != 4 {
		t.Errorf("seq after drain = %v, want contiguous 4", evs)
	}

	defer func() {
		if recover() == nil {
			t.Error("emitting an unregistered payload should panic")
		}
	}()
	em.Emit(unregistered{})
}

type unregistered struct{}

func (unregistered) EventType() Type { return "nope" }

func TestImportance(t *testing.T) {
	tied := StateSnapshot{Score: Score{Away: 2, Home: 2}}
	awayLeads := StateSnapshot{Score: Score{Away: 3, Home: 2}}
	tests := []struct {
		name       string
		p          Payload
		prev, post StateSnapshot
		want       int
	}{
		{"routine pitch", Pitch{Result: ResultBall}, tied, tied, 0},
		{"single", Hit{Kind: Single}, tied, tied, 1},
		{"double", Hit{Kind: Double}, tied, tied, 2},
		{"triple", Hit{Kind: Triple}, tied, tied, 2},
		{"home run", HomeRun{}, tied, awayLeads, 3},
		{"game end", GameEnd{}, awayLeads, awayLeads, 3},
		{"walk-off", GameEnd{WalkOff: true}, awayLeads, awayLeads, 3},
		{"strikeout", Strikeout{}, tied, tied, 1},
		{"walk", Walk{}, tied, tied, 1},
		{"ground out", Out{Kind: OutGround, OutsOnPlay: 1}, tied, tied, 1},
		{"double play", Out{Kind: OutDP, OutsOnPlay: 2}, tied, tied, 2},
		{"error", Error{}, tied, tied, 2},
		{"inning start", InningStart{}, tied, tied, 1},
		{"runner advance", RunnerAdvance{}, tied, tied, 1},
		{"run_scored taking the lead", RunScored{}, tied, awayLeads, 2},
		{"tying run", RunScored{}, awayLeads, tied, 2},
		{"walk that forces in the go-ahead run", Walk{}, tied, awayLeads, 2},
	}
	for _, tt := range tests {
		ev := Event{Type: tt.p.EventType(), Payload: tt.p, State: tt.post}
		if got := Importance(ev, tt.prev); got != tt.want {
			t.Errorf("%s: importance %d, want %d", tt.name, got, tt.want)
		}
	}
}

// The ball_in_play envelope has the §7.1 shape: same keys, same nesting,
// narration and displayMs omitted while empty.
func TestEnvelopeShape(t *testing.T) {
	info, _ := Lookup(TypeBallInPlay)
	data, _ := json.Marshal(ExampleEvent(info, 183))
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	keys := func(v any) []string {
		out := []string{}
		for k := range v.(map[string]any) {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	want := map[string][]string{
		"":        {"category", "gameId", "importance", "payload", "seq", "simTime", "source", "state", "type"},
		"simTime": {"half", "inning", "pitchOfPA"},
		"state":   {"balls", "bases", "batterId", "inning", "half", "outs", "pitchCount", "pitcherId", "score", "strikes"},
		"payload": {"batterId", "exitVelo", "fielderId", "hitType", "launchAngle", "pitcherId", "quality", "spray", "zone"},
	}
	for section, w := range want {
		v := any(m)
		if section != "" {
			v = m[section]
		}
		slices.Sort(w)
		if got := keys(v); !slices.Equal(got, w) {
			t.Errorf("%s keys = %v\nwant %v", or(section, "envelope"), got, w)
		}
	}
	if s := string(data); !strings.Contains(s, `"bases":["p_1001",null,null]`) || !strings.Contains(s, `"score":{"away":3,"home":2}`) {
		t.Errorf("state encoding: %s", s)
	}
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func TestSeedIsAString(t *testing.T) {
	data, _ := json.Marshal(GameStart{Seed: 18446744073709551557})
	if !strings.Contains(string(data), `"seed":"18446744073709551557"`) {
		t.Errorf("seed encoding: %s", data)
	}
}

func TestRound1(t *testing.T) {
	for in, want := range map[float64]float64{103.44: 103.4, 103.45: 103.5, -22.46: -22.5, 18: 18} {
		if got := Round1(in); got != want {
			t.Errorf("Round1(%v) = %v, want %v", in, got, want)
		}
	}
}

// Golden envelope per MVP type: the contract the frontend builds against.
// Run `go test ./internal/engine/events -update` after an intended change.
func TestGoldenEnvelopes(t *testing.T) {
	for i, info := range MVP() {
		data, err := json.MarshalIndent(ExampleEvent(info, int64(i+1)), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, '\n')
		path := filepath.Join("testdata", string(info.Type)+".golden.json")
		if *update {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update to create)", err)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("%s differs from %s:\n%s", info.Type, path, data)
		}
	}
}
