package narration

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/teamabilities"
)

func repoLibrary(t testing.TB) *Library {
	t.Helper()
	lib, diags, err := Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatalf("%v\n%s", err, errorsText(diags))
	}
	return lib
}

// coverageRow is a content minimum: a key, an exact filter (nil for the
// generic entries) and the lines it needs across all files.
type coverageRow struct {
	key  string
	when map[string][]string
	min  int
}

// contentMinimums are the E4b stories' minimums; later stories add rows.
var contentMinimums = []coverageRow{
	// E4b.1: pitches, walks, plate appearances.
	{"pitch.ball", nil, 12},
	{"pitch.ball", map[string][]string{"count_after": {"3-0"}}, 3},
	{"pitch.ball", map[string][]string{"count_after": {"3-2"}}, 3},
	{"pitch.ball", map[string][]string{"pitch_kind": {"curve", "slider", "splitter"}}, 3},
	{"pitch.ball", map[string][]string{"pa_end": {"walk"}}, 3},
	{"pitch.called_strike", nil, 12},
	{"pitch.called_strike", map[string][]string{"count_after": {"0-2", "1-2", "2-2", "3-2"}}, 5},
	{"pitch.called_strike", map[string][]string{"count": {"0-0"}}, 3},
	{"pitch.called_strike", map[string][]string{"pa_end": {"strikeout"}}, 3},
	{"pitch.swinging_strike", nil, 12},
	{"pitch.swinging_strike", map[string][]string{"pitch_kind": {"slider", "curve", "splitter", "changeup"}}, 4},
	{"pitch.swinging_strike", map[string][]string{"pitch_kind": {"four_seam"}}, 3},
	{"pitch.swinging_strike", map[string][]string{"pa_end": {"strikeout"}}, 3},
	{"pitch.foul", nil, 12},
	{"pitch.foul", map[string][]string{"situation": {"two_strikes"}}, 5},
	{"pitch.in_play", nil, 5},
	{"pitch.hbp", nil, 5},
	{"hit_by_pitch", nil, 5},
	{"walk", nil, 8},
	{"walk", map[string][]string{"count": {"3-2"}}, 3},
	{"walk", map[string][]string{"situation": {"bases_loaded"}}, 3},
	{"plate_appearance_start", nil, 8},
	{"plate_appearance_start", map[string][]string{"situation": {"bases_loaded"}}, 2},
	{"plate_appearance_start", map[string][]string{"situation": {"walkoff_chance"}}, 2},
	{"plate_appearance_start", map[string][]string{"inning_phase": {"extras"}}, 2},
	{"pickoff_attempt", nil, 5},
	// E4b.2, E4b.3, E4b.4: outs, hits, running, home runs and strikeouts. The
	// generic rows are the plain lines every event of the key can use.
	{"out.groundout", map[string][]string{"outs": {"0", "1", "2"}}, 15},
	{"out.groundout", map[string][]string{"zone": {"third_base"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"third_base_hole"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"shortstop"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"shortstop_hole"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"up_the_middle"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"pitcher"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"second_base"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"second_base_hole"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"first_base"}}, 2},
	{"out.groundout", map[string][]string{"zone": {"first_base_line"}}, 2},
	{"out.groundout", map[string][]string{"quality": {"topped", "weak"}}, 3},
	{"out.groundout", map[string][]string{"margin": {"diving"}}, 3},
	{"out.groundout", map[string][]string{"margin": {"close_play"}}, 3},
	{"out.groundout", map[string][]string{"outs_after": {"3"}, "outs": {"0", "1", "2"}}, 3},
	{"out.flyout", map[string][]string{"outs": {"0", "1", "2"}}, 15},
	{"out.flyout", map[string][]string{"zone": {"left_line", "left_field"}}, 2},
	{"out.flyout", map[string][]string{"zone": {"left_center_gap", "center", "right_center_gap"}}, 2},
	{"out.flyout", map[string][]string{"zone": {"right_field", "right_line"}}, 2},
	{"out.flyout", map[string][]string{"zone": {"warning_track"}}, 4},
	{"out.flyout", map[string][]string{"quality": {"under", "weak"}}, 3},
	{"out.flyout", map[string][]string{"margin": {"diving"}}, 4},
	{"out.flyout", map[string][]string{"outs_after": {"3"}, "outs": {"0", "1", "2"}}, 3},
	{"out.lineout", map[string][]string{"outs": {"0", "1", "2"}}, 8},
	{"out.lineout", map[string][]string{"quality": {"solid", "barrel"}}, 3},
	{"out.lineout", map[string][]string{"margin": {"diving"}}, 2},
	{"out.lineout", map[string][]string{"outs_after": {"3"}, "outs": {"0", "1", "2"}}, 3},
	{"out.popout", map[string][]string{"outs": {"0", "1", "2"}}, 6},
	{"out.popout", map[string][]string{"margin": {"infield_fly"}, "outs": {"0", "1", "2"}}, 2},
	{"out.popout", map[string][]string{"outs_after": {"3"}, "outs": {"0", "1", "2"}}, 3},
	{"out.force", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"out.tag", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"out.tag", map[string][]string{"margin": {"close_play_at_plate"}}, 3},
	{"out.double_play", map[string][]string{"outs": {"0", "1", "2"}}, 8},
	{"out.double_play", map[string][]string{"situation": {"inning_over"}, "outs_after": {"3"}}, 3},
	{"sacrifice.fly", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"sacrifice.bunt", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"caught_stealing", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"hit.single", map[string][]string{"outs": {"0", "1", "2"}}, 20},
	{"hit.single", map[string][]string{"zone": {"third_base_hole"}}, 2},
	{"hit.single", map[string][]string{"zone": {"shortstop_hole"}}, 2},
	{"hit.single", map[string][]string{"zone": {"up_the_middle"}}, 2},
	{"hit.single", map[string][]string{"zone": {"second_base_hole"}}, 2},
	{"hit.single", map[string][]string{"zone": {"first_base_line"}}, 2},
	{"hit.single", map[string][]string{"quality": {"flare"}}, 4},
	{"hit.single", map[string][]string{"hit_type": {"liner"}}, 4},
	{"hit.single", map[string][]string{"quality": {"topped", "weak"}}, 3},
	{"hit.single", map[string][]string{"direction": {"oppo"}}, 2},
	{"hit.single", map[string][]string{"situation": {"rbi_opportunity"}}, 3},
	{"hit.double", map[string][]string{"outs": {"0", "1", "2"}}, 12},
	{"hit.double", map[string][]string{"zone": {"left_center_gap", "right_center_gap"}}, 4},
	{"hit.double", map[string][]string{"zone": {"left_line", "right_line"}}, 3},
	{"hit.double", map[string][]string{"margin": {"off_wall"}}, 3},
	{"hit.double", map[string][]string{"situation": {"rbi_opportunity"}}, 3},
	{"hit.triple", map[string][]string{"outs": {"0", "1", "2"}}, 6},
	{"hit.triple", map[string][]string{"zone": {"right_center_gap", "right_line"}}, 2},
	{"error", map[string][]string{"outs": {"0", "1", "2"}}, 6},
	{"error", map[string][]string{"error_kind": {"fielding"}}, 2},
	{"error", map[string][]string{"error_kind": {"throwing"}}, 2},
	{"diving_play", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"run_scored", map[string][]string{"outs": {"0", "1", "2"}}, 8},
	{"run_scored", map[string][]string{"situation": {"go_ahead"}}, 2},
	{"run_scored", map[string][]string{"situation": {"game_tying"}}, 2},
	{"run_scored", map[string][]string{"situation": {"lead_change"}}, 2},
	{"runner_advance", map[string][]string{"outs": {"0", "1", "2"}}, 5},
	{"ball_in_play", map[string][]string{"outs": {"0", "1", "2"}}, 3},
	{"fielded", map[string][]string{"outs": {"0", "1", "2"}}, 3},
	{"throw", map[string][]string{"outs": {"0", "1", "2"}}, 3},
	{"catch", map[string][]string{"outs": {"0", "1", "2"}}, 3},
	{"home_run", map[string][]string{"outs": {"0", "1", "2"}}, 12},
	{"home_run", map[string][]string{"runners_on": {"0"}}, 3},
	{"home_run", map[string][]string{"runners_on": {"1"}}, 3},
	{"home_run", map[string][]string{"runners_on": {"2"}}, 3},
	{"home_run", map[string][]string{"runners_on": {"3"}, "outs": {"0", "1", "2"}}, 4},
	{"home_run", map[string][]string{"distance_band": {"moonshot"}}, 4},
	{"home_run", map[string][]string{"distance_band": {"deep"}}, 3},
	{"home_run", map[string][]string{"situation": {"walk_off"}, "half": {"bottom"}}, 4},
	{"home_run", map[string][]string{"situation": {"go_ahead"}, "inning_phase": {"late", "extras"}}, 3},
	{"home_run", map[string][]string{"situation": {"game_tying"}}, 3},
	{"strikeout.swinging", map[string][]string{"outs": {"0", "1", "2"}}, 12},
	{"strikeout.looking", map[string][]string{"outs": {"0", "1", "2"}}, 10},
	{"strikeout.swinging", map[string][]string{"pitch_kind": {"slider", "curve", "splitter", "changeup"}}, 4},
	{"strikeout.swinging", map[string][]string{"pitch_kind": {"four_seam"}}, 3},
	{"strikeout.swinging", map[string][]string{"count": {"3-2"}}, 3},
	{"strikeout.swinging", map[string][]string{"outs_after": {"3"}, "situation": {"bases_loaded"}}, 3},
	{"strikeout.swinging", map[string][]string{"outs_after": {"3"}, "situation": {"risp"}}, 3},
	{"strikeout.swinging", map[string][]string{"milestone": {"k_count_10"}}, 3},
	{"strikeout.swinging", map[string][]string{"milestone": {"third_k_of_inning"}}, 3},
	{"strikeout.looking", map[string][]string{"count": {"3-2"}}, 3},
	{"strikeout.looking", map[string][]string{"outs_after": {"3"}, "situation": {"bases_loaded"}}, 3},
	{"strikeout.looking", map[string][]string{"outs_after": {"3"}, "situation": {"risp"}}, 3},
	{"strikeout.looking", map[string][]string{"milestone": {"k_count_10"}}, 3},
	{"strikeout.looking", map[string][]string{"milestone": {"third_k_of_inning"}}, 3},
	// E4b.5: game flow, the running game, and colour.
	{"game_start", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 5},
	{"lineups_announced", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 3},
	{"inning_start", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 6},
	{"inning_end", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 6},
	{"stolen_base", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 6},
	{"wild_pitch", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 5},
	{"passed_ball", map[string][]string{"inning_phase": {"early", "middle", "late", "extras"}}, 5},
	{"inning_start", map[string][]string{"inning_phase": {"late"}}, 2},
	{"inning_start", map[string][]string{"inning_phase": {"extras"}}, 2},
	{"inning_end", map[string][]string{"half_runs": {"none"}}, 2},
	{"inning_end", map[string][]string{"half_runs": {"big"}}, 2},
	{"game_end", map[string][]string{"end_reason": {"regulation", "walk_off", "extra_innings"}}, 8},
	{"game_end", map[string][]string{"end_reason": {"walk_off"}}, 3},
	{"game_end", map[string][]string{"end_reason": {"extra_innings"}}, 2},
	{"game_end", map[string][]string{"milestone": {"shutout"}}, 2},
	{"stolen_base", map[string][]string{"margin": {"close_play"}}, 2},
	{"color", map[string][]string{"milestone": {"first_hit_of_game"}}, 4},
	{"color", map[string][]string{"milestone": {"no_hitter_through_6"}}, 3},
	{"color", map[string][]string{"milestone": {"no_hitter_through_7"}}, 3},
	{"color", map[string][]string{"milestone": {"no_hitter_through_8"}}, 3},
	{"color", map[string][]string{"milestone": {"perfect_game_through_6"}}, 2},
	{"color", map[string][]string{"milestone": {"perfect_game_through_7"}}, 2},
	{"color", map[string][]string{"milestone": {"perfect_game_through_8"}}, 2},
	{"color", map[string][]string{"milestone": {"no_hitter_broken_up"}}, 3},
	{"color", map[string][]string{"milestone": {"immaculate_inning"}}, 3},
	{"color", map[string][]string{"milestone": {"cycle_watch"}}, 3},
	{"color", map[string][]string{"milestone": {"hit_for_cycle"}}, 3},
	{"color", map[string][]string{"milestone": {"multi_hr_game"}}, 3},
	{"color", map[string][]string{"milestone": {"pitch_count_100"}}, 3},
	{"color", map[string][]string{"milestone": {"pitch_count_125"}}, 3},
	{"color", map[string][]string{"event": {"plate_appearance_start"}, "situation": {"late_close"}, "runners_on": {"1", "2", "3"}}, 5},
	{"color", map[string][]string{"event": {"plate_appearance_start"}, "situation": {"risp"}, "outs": {"2"}}, 4},
	{"color", map[string][]string{"event": {"plate_appearance_start"}, "situation": {"bases_loaded"}, "outs": {"2"}}, 3},
	{"color", map[string][]string{"event": {"inning_start"}, "situation": {"blowout"}}, 3},
	{"color", map[string][]string{"event": {"inning_start"}, "inning_phase": {"extras"}}, 3},
	// E9.3, E4b.6: the starter abilities' announcements and Moonshot's frenzy.
	{"ability.clutch_gene.trigger", nil, 5},
	{"ability.speed_demon.trigger", nil, 5},
	{"ability.human_vacuum.trigger", nil, 5},
	{"ability.cannon_arm.trigger", nil, 5},
	{"ability.strikeout_artist.trigger", nil, 5},
	{"ability.grudge_holder.trigger", nil, 5},
	{"ability.night_owl.trigger", nil, 5},
	{"ability.bases_loaded_calm.trigger", nil, 5},
	{"ability.moonshot.trigger", nil, 5},
	{"custom.crowd_frenzy", nil, 5},
	{"custom.delay", nil, 3},
	// E9.6: the catalog batch announces with 3 lines or more (Two-Way Threat
	// and Home Cooking never announce).
	{"ability.hydraulic_swing.trigger", nil, 3},
	{"ability.third_eye.trigger", nil, 3},
	{"ability.sewer_rat.trigger", nil, 3},
	{"ability.showboat.trigger", nil, 3},
	{"ability.pack_mentality.trigger", nil, 3},
	{"ability.code_of_honor.trigger", nil, 3},
	{"ability.sugar_rush.trigger", nil, 3},
	{"ability.high_voltage.trigger", nil, 3},
	{"ability.overclocked.trigger", nil, 3},
	{"ability.seventh_heaven.trigger", nil, 3},
	// E4b.6: flavor events, 5 lines each and 3 after each pause, and two
	// generic lines per kind for an event that ships without its own.
	{"flavor.brownout", nil, 5},
	{"flavor.cheese_flood", nil, 5},
	{"flavor.kazoo_anthem", nil, 5},
	{"flavor.hexed_equipment", nil, 5},
	{"flavor.chant_war", nil, 5},
	{"flavor.vitality_mist", nil, 5},
	{"flavor.lighter_vigil", nil, 5},
	{"flavor.escaped_specimen", nil, 5},
	{"flavor.power_outage", nil, 5},
	{"flavor.hot_dog_cannon", nil, 5},
	{"flavor.wind_experiment", nil, 5},
	{"flavor.scoreboard_restored", nil, 5},
	{"flavor.escaped_specimen.end", nil, 3},
	{"flavor.power_outage.end", nil, 3},
	{"flavor.hot_dog_cannon.end", nil, 3},
	{"custom.flavor_event", map[string][]string{"flavor_kind": {"hindrance"}, "flavor_phase": {"start"}}, 2},
	{"custom.flavor_event", map[string][]string{"flavor_kind": {"boon"}, "flavor_phase": {"start"}}, 2},
	{"custom.flavor_event", map[string][]string{"flavor_kind": {"action"}, "flavor_phase": {"start"}}, 2},
	// E4b.6: the wind report (at least 10 lines in all) and wind colour.
	{"weather_report", map[string][]string{"wind": {"dome"}}, 2},
	{"weather_report", map[string][]string{"wind": {"calm"}}, 2},
	{"weather_report", map[string][]string{"wind": {"blowing_out"}}, 2},
	{"weather_report", map[string][]string{"wind": {"blowing_in"}}, 2},
	{"weather_report", map[string][]string{"wind": {"crosswind"}}, 1},
	{"weather_report", map[string][]string{"wind": {"strong"}}, 1},
	{"color", map[string][]string{"wind": {"blowing_out"}, "hit_type": {"fly"}}, 2},
	{"color", map[string][]string{"wind": {"blowing_in"}, "hit_type": {"fly"}}, 2},
	// E23.4: the persistent league.
	{"game_start", map[string][]string{"legacy": {"home_defending"}}, 3},
	{"game_start", map[string][]string{"legacy": {"away_defending"}}, 3},
	{"game_start", map[string][]string{"legacy": {"home_crowned"}}, 3},
	{"game_start", map[string][]string{"legacy": {"away_crowned"}}, 3},
	{"lineups_announced", map[string][]string{"legacy": {"home_new_faces"}, "inning_phase": {"early"}}, 3},
	{"lineups_announced", map[string][]string{"legacy": {"away_new_faces"}, "inning_phase": {"early"}}, 3},
	{"color", map[string][]string{"legacy": {"batter_returned"}, "event": {"plate_appearance_start"}}, 5},
}

// The wind report has at least 10 lines in all (E4b.6).
func TestWeatherReportLines(t *testing.T) {
	n := 0
	for _, e := range repoLibrary(t).Entries("weather_report") {
		n += len(e.Lines)
	}
	if n < 10 {
		t.Errorf("weather_report: %d lines, want at least 10", n)
	}
}

// What the content says about the weather: 72 degrees is the only
// temperature there is (E4b.6).
func TestWeatherStaysAt72(t *testing.T) {
	temp := regexp.MustCompile(`\b(\d+)\s*(degrees|°)`)
	lib := repoLibrary(t)
	for _, key := range lib.Keys() {
		for _, e := range lib.Entries(key) {
			for _, l := range e.Lines {
				for _, m := range temp.FindAllStringSubmatch(l.Text, -1) {
					if m[1] != "72" {
						t.Errorf("%s: %q: the temperature is always 72", l.ID, l.Text)
					}
				}
			}
		}
	}
}

// Every reserved custom subtype, every flavor event (and the line after its
// pause) and every ability that announces has a line of its own: none of
// them is narrated by a fallback (E4b.6).
func TestCustomKeysResolve(t *testing.T) {
	lib := repoLibrary(t)
	has := func(key string) bool { return len(lib.Entries(key)) > 0 }
	for _, sub := range events.CustomSubtypes {
		if !has("custom." + sub) {
			t.Errorf("reserved subtype %s has no custom.%s line", sub, sub)
		}
	}
	// Every registered team ability's key (E21.3; E21.4, E21.5, E21.2 add them).
	for _, id := range teamabilities.IDs() {
		m, _ := teamabilities.Lookup(id)
		if !has(m.NarrationKey) {
			t.Errorf("team ability %s: no lines for %s", id, m.NarrationKey)
		}
	}
	// The gear moments' keys (E20.3): every slot, plain and stolen.
	for _, slot := range GearSlots {
		for _, key := range []string{"gear." + slot, "gear." + slot + ".stolen"} {
			if !has(key) {
				t.Errorf("no lines for %s", key)
			}
		}
	}
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	params := abilities.ParamKeys(c.Params)
	fl, err := flavor.LoadDir("../../content/flavor", flavor.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range fl.IDs() {
		d, _ := fl.Get(id)
		if !has(d.NarrationKey) {
			t.Errorf("flavor event %s: no lines for %s", id, d.NarrationKey)
		}
		for _, a := range d.Actions {
			if a.Delay != nil && !has(a.Delay.EndKey) {
				t.Errorf("flavor event %s: no lines for %s", id, a.Delay.EndKey)
			}
		}
	}
	ab, err := abilities.LoadDir("../../content/abilities", abilities.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ab.IDs() {
		d, _ := ab.Get(id)
		if d.NarrationKey != "" && !has(d.NarrationKey) {
			t.Errorf("ability %s: no lines for %s", id, d.NarrationKey)
		}
		for _, e := range d.Effects {
			if e.Emit != nil && e.Emit.NarrationKey != "" && !has(e.Emit.NarrationKey) {
				t.Errorf("ability %s: no lines for %s", id, e.Emit.NarrationKey)
			}
		}
	}
}

func sameFilter(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		va, vb = slices.Clone(va), slices.Clone(vb)
		slices.Sort(va)
		slices.Sort(vb)
		if !slices.Equal(va, vb) {
			return false
		}
	}
	return true
}

func TestContentCoverage(t *testing.T) {
	lib := repoLibrary(t)
	for _, row := range contentMinimums {
		n := 0
		for _, e := range lib.Entries(row.key) {
			if sameFilter(e.When, row.when) {
				n += len(e.Lines)
			}
		}
		if n < row.min {
			t.Errorf("%s %v: %d lines, want at least %d", row.key, row.when, n, row.min)
		}
	}
}

var (
	pronounRE = regexp.MustCompile(`(?i)\b(he|she|him|his|her|hers|himself|herself)\b`)
	denyRE    = regexp.MustCompile(`(?i)bullpen|reliever|pinch.hit|\brain(s|ed|ing|y)?\b|injur`)
)

// The style guide (content/narration/README.md), as far as a test can
// check it: no gendered pronouns, nothing from the deny-list, at most 120
// characters rendered, and no line repeated within a key.
func TestContentStyle(t *testing.T) {
	lib := repoLibrary(t)
	for _, key := range lib.Keys() {
		seen := map[string]string{}
		typ, ok := keyType(key)
		data, hasData := Fixture(typ)
		for _, e := range lib.Entries(key) {
			for _, l := range e.Lines {
				if m := pronounRE.FindString(l.Text); m != "" {
					t.Errorf("%s: gendered pronoun %q in %q", l.ID, m, l.Text)
				}
				if strings.Contains(l.Text, "a {{mph") {
					t.Errorf("%s: \"a\" before a speed reads \"a 87 mph\": %q", l.ID, l.Text)
				}
				if m := denyRE.FindString(l.Text); m != "" {
					t.Errorf("%s: %q is on the deny-list (style guide): %q", l.ID, m, l.Text)
				}
				if prev, dup := seen[l.Text]; dup {
					t.Errorf("%s repeats %s: %q", l.ID, prev, l.Text)
				}
				seen[l.Text] = l.ID
				if !ok || !hasData {
					continue
				}
				out, err := lib.Render(l, data)
				if err != nil {
					continue // the validator reports it
				}
				if len([]rune(out)) > 120 {
					t.Errorf("%s: %d characters rendered (max 120): %q", l.ID, len([]rune(out)), out)
				}
				if r := []rune(out); len(r) > 0 && unicode.IsLower(r[0]) {
					t.Errorf("%s: starts in lowercase: %q", l.ID, out)
				}
			}
		}
	}
}

// Over 100 headless games: pitch lines don't repeat within the window
// except when every candidate was recent (the least-recently-used
// fallback), that fallback is rare, and two-strike called strikes get a
// two-strike line.
func TestPitchNarrationVariety(t *testing.T) {
	if testing.Short() {
		t.Skip("100 games")
	}
	lib := repoLibrary(t)
	entryOf := map[string]*Entry{}
	for _, key := range lib.Keys() {
		for _, e := range lib.Entries(key) {
			for _, l := range e.Lines {
				entryOf[l.ID] = e
			}
		}
	}
	opts := DefaultOptions()
	var pitches, reused, twoStrikeCalled, twoStrikeLines int
	for seed := uint64(1); seed <= 100; seed++ {
		setup, evs := simulatedGame(t, seed)
		res := NarrateAll(lib, seed, NewDirectory(setup.Away, setup.Home), opts, evs)
		lastUse := map[string]int{}
		for i, ev := range evs {
			r := res[i]
			if ev.Type == events.TypePitch {
				pitches++
				if r.Reused {
					reused++
				} else if j, ok := lastUse[r.LineID]; ok && i-j <= opts.RepeatWindow {
					t.Fatalf("seed %d: %s repeated after %d events without the fallback", seed, r.LineID, i-j)
				}
				p := ev.Payload.(events.Pitch)
				if p.Result == events.ResultCalledStrike && ev.State.Strikes == 2 {
					twoStrikeCalled++
					if _, ok := entryOf[r.LineID].When["count_after"]; ok {
						twoStrikeLines++
					}
				}
			}
			lastUse[r.LineID] = i
		}
	}
	if rate := float64(reused) / float64(pitches); rate >= 0.01 {
		t.Errorf("least-recently-used fallback on %.2f%% of %d pitches, want under 1%%", 100*rate, pitches)
	}
	if share := float64(twoStrikeLines) / float64(twoStrikeCalled); share < 0.9 {
		t.Errorf("two-strike called strikes: %.1f%% got a two-strike line, want at least 90%%", 100*share)
	}
	t.Logf("%d pitches, %d reused (%.3f%%); %d of %d two-strike called strikes got a two-strike line (%.1f%%)",
		pitches, reused, 100*float64(reused)/float64(pitches), twoStrikeLines, twoStrikeCalled,
		100*float64(twoStrikeLines)/float64(twoStrikeCalled))
}
