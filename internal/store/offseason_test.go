package store_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func weights(t *testing.T) ratings.Weights {
	t.Helper()
	w, err := ratings.ParseWeights(configfiles.RatingsYAML)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func countRows(t *testing.T, s *store.Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.ReadDB().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOffseasonLeagueLoadAndSave(t *testing.T) {
	s := storetest.New(t)
	teams := storetest.League(t, s, 4)
	ctx := context.Background()
	w := weights(t)
	// Season N's own copy of the rosters and lineups: never touched.
	for _, q := range []string{
		`INSERT INTO seasons (id, name, config, status) VALUES ('S1', 'S1', '{}', 'running')`,
		`INSERT INTO roster_entries (team_id, player_id, season_id, slot) SELECT team_id, player_id, 'S1', slot FROM roster_entries WHERE season_id = 'exhibition'`,
		`INSERT INTO lineups (team_id, season_id, slots) SELECT team_id, 'S1', slots FROM lineups WHERE season_id = 'exhibition'`,
	} {
		if _, err := s.WriteDB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := func() string {
		var out string
		if err := s.ReadDB().QueryRow(`SELECT group_concat(slots, '|') FROM (SELECT slots FROM lineups WHERE season_id = 'S1' ORDER BY team_id)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	seasonLineups := snapshot()
	versions := countRows(t, s, `SELECT count(*) FROM player_attributes`)

	var l *offseason.League
	err := s.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		l, err = store.LoadOffseasonLeague(ctx, q, storetest.Season)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Teams) != 4 || len(l.Players) != 36 || string(l.Teams[0].ID) != minID(teams) {
		t.Fatalf("%d teams, %d players", len(l.Teams), len(l.Players))
	}
	if err := l.Validate(offseason.DefaultCaps); err != nil {
		t.Fatal(err)
	}

	// Nothing dirty: nothing written.
	var res store.SaveOffseasonResult
	err = s.WriteTx(ctx, func(q *db.Queries) error {
		res, err = store.SaveOffseasonLeague(ctx, q, l, storetest.Season, w)
		return err
	})
	if err != nil || res != (store.SaveOffseasonResult{}) || countRows(t, s, `SELECT count(*) FROM player_attributes`) != versions {
		t.Fatalf("clean save: %+v %v", res, err)
	}

	// One raised player with a new ability, and one team's lineup.
	c := &offseason.Context{SeasonNumber: 3, League: l, Weights: w, Caps: offseason.DefaultCaps}
	team := l.Teams[1]
	pid := team.Lineup[0].PlayerID
	p := l.Player(pid)
	p.Generated.Set(domain.Contact, 30) // plenty of headroom
	before := p.Attrs.Get(domain.Contact)
	p.Attrs.Set(domain.Contact, 30)
	if _, ok := c.Raise(pid, []offseason.AttrAdd{{Attr: domain.Contact, Amount: 5}}); !ok {
		t.Fatal("no raise")
	}
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: "moonshot", Params: map[string]any{"x": 2.0}}) // params: Heirloom copies them (E19.3)
	p.AbilityMeta = append(p.AbilityMeta, offseason.AbilityMeta{AcquiredSeason: 3, Source: "test_item"})
	if _, err := s.WriteDB().Exec(`INSERT OR IGNORE INTO abilities (id, name, description, kind, definition, version) VALUES ('moonshot', 'Moonshot', 'x', 'data', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	lineup := team.Lineup
	lineup[0], lineup[1] = lineup[1], lineup[0]
	if _, err := c.SetLineup(team.ID, lineup); err != nil {
		t.Fatal(err)
	}
	err = s.WriteTx(ctx, func(q *db.Queries) error {
		res, err = store.SaveOffseasonLeague(ctx, q, l, storetest.Season, w)
		return err
	})
	if err != nil || res != (store.SaveOffseasonResult{Players: 1, AttributeVersions: 1, Teams: 1}) {
		t.Fatalf("save: %+v %v", res, err)
	}
	if got := countRows(t, s, `SELECT count(*) FROM player_attributes`); got != versions+1 {
		t.Errorf("%d attribute versions, want %d", got, versions+1)
	}
	var attrs, visible string
	if err := s.ReadDB().QueryRow(`SELECT attrs, visible FROM player_attributes WHERE player_id = ? ORDER BY version DESC LIMIT 1`, pid).Scan(&attrs, &visible); err != nil {
		t.Fatal(err)
	}
	var a domain.Attributes
	_ = json.Unmarshal([]byte(attrs), &a)
	want, _ := json.Marshal(ratings.Derive(w, p.Player))
	if a.Get(domain.Contact) != 35 || visible != string(want) {
		t.Errorf("stored Contact %d (was %d), visible %s, want %s", a.Get(domain.Contact), before, visible, want)
	}
	if got := countRows(t, s, `SELECT count(*) FROM player_abilities WHERE player_id = ? AND ability_id = 'moonshot' AND acquired_season = 3 AND source = 'test_item' AND params = '{"x":2}'`, pid); got != 1 {
		t.Errorf("ability meta not stored")
	}
	if snapshot() != seasonLineups {
		t.Error("season S1's lineups changed")
	}

	// Load again: the same league, meta included.
	var again *offseason.League
	_ = s.WriteTx(ctx, func(q *db.Queries) error {
		again, err = store.LoadOffseasonLeague(ctx, q, storetest.Season)
		return err
	})
	ap := again.Player(pid)
	if ap.Attrs.Get(domain.Contact) != 35 || again.Team(team.ID).Lineup != lineup ||
		ap.AbilityMeta[len(ap.AbilityMeta)-1] != (offseason.AbilityMeta{AcquiredSeason: 3, Source: "test_item"}) ||
		ap.Abilities[len(ap.Abilities)-1].Params["x"] != 2.0 {
		t.Errorf("reloaded %+v", ap.AbilityMeta)
	}
}

func minID(ids []string) string {
	m := ids[0]
	for _, id := range ids {
		m = min(m, id)
	}
	return m
}

func TestOffseasonChangesLedger(t *testing.T) {
	s := storetest.New(t)
	teams := storetest.League(t, s, 2)
	ctx := context.Background()
	if _, err := s.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status) VALUES ('S1', 'S1', '{}', 'completed')`); err != nil {
		t.Fatal(err)
	}
	var player string
	_ = s.ReadDB().QueryRow(`SELECT player_id FROM roster_entries WHERE team_id = ? LIMIT 1`, teams[0]).Scan(&player)
	ch := offseason.Change{Seq: 1, RevealOrder: 2, Source: offseason.SourceItem, ItemID: "remedial_batting_clinic",
		TeamID: domain.TeamID(teams[0]), Kind: offseason.ChangeAttributes, PlayerID: domain.PlayerID(player),
		Targets: offseason.Targets{Players: []domain.PlayerID{domain.PlayerID(player)}},
		Before:  offseason.Snapshot{Attrs: map[string]int{"Contact": 50, "Eye": 41}},
		After:   offseason.Snapshot{Attrs: map[string]int{"Contact": 53, "Eye": 44}}}
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for _, bad := range []offseason.Change{func() offseason.Change { c := ch; c.Kind = "teleport"; return c }(),
		func() offseason.Change { c := ch; c.Source = "magic"; return c }()} {
		err := s.WriteTx(ctx, func(q *db.Queries) error {
			return store.InsertOffseasonChanges(ctx, q, "S1", []offseason.Change{bad}, at)
		})
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Errorf("accepted %s/%s: %v", bad.Kind, bad.Source, err)
		}
	}
	if err := s.WriteTx(ctx, func(q *db.Queries) error {
		return store.InsertOffseasonChanges(ctx, q, "S1", []offseason.Change{ch}, at)
	}); err != nil {
		t.Fatal(err)
	}
	var got []offseason.Change
	_ = s.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		got, err = store.OffseasonChanges(ctx, q, "S1")
		return err
	})
	a, _ := json.Marshal(got)
	b, _ := json.Marshal([]offseason.Change{ch})
	if string(a) != string(b) {
		t.Errorf("round trip:\n%s\n%s", a, b)
	}
	var stored string
	_ = s.ReadDB().QueryRow(`SELECT before FROM offseason_changes`).Scan(&stored)
	if stored != `{"attrs":{"Contact":50,"Eye":41}}` {
		t.Errorf("stored before %s", stored)
	}
}

// No faction or origin anywhere in the schema, nor in an upserted item.
func TestOffseasonItemsHaveNoLore(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	cat, err := offseason.LoadItems(osDirFS(t, "content/items"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := offseason.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteTx(ctx, func(q *db.Queries) error { return store.UpsertOffseasonItems(ctx, q, r) }); err != nil {
		t.Fatal(err)
	}
	var cols string
	_ = s.ReadDB().QueryRow(`SELECT group_concat(name, ' ') FROM (
SELECT name FROM pragma_table_info('offseason_items') UNION ALL SELECT name FROM pragma_table_info('offseason_changes')
UNION ALL SELECT name FROM pragma_table_info('player_abilities'))`).Scan(&cols)
	if strings.Contains(cols, "faction") || strings.Contains(cols, "origin") {
		t.Errorf("columns %s", cols)
	}
	var row string
	_ = s.ReadDB().QueryRow(`SELECT id || name || description || kind || impl || version FROM offseason_items WHERE id = 'remedial_batting_clinic'`).Scan(&row)
	for _, lore := range []string{"Horsehide", "chalk lines"} { // its faction and origin
		if strings.Contains(row, lore) {
			t.Errorf("%q in a stored item", lore)
		}
	}
	if !strings.Contains(row, "Remedial Batting Clinic") {
		t.Errorf("row %q", row)
	}
}

// The migration on existing player_abilities rows: they get 0, generated;
// down and up again keep them.
func TestOffseasonMigrationKeepsAbilities(t *testing.T) {
	s := storetest.New(t)
	storetest.League(t, s, 2)
	ctx := context.Background()
	var player string
	_ = s.ReadDB().QueryRow(`SELECT player_id FROM roster_entries LIMIT 1`).Scan(&player)
	for _, q := range []string{
		`INSERT OR IGNORE INTO abilities (id, name, description, kind, definition, version) VALUES ('moonshot', 'Moonshot', 'x', 'data', '{}', 1)`,
		`DELETE FROM player_abilities WHERE player_id = '` + player + `'`,
	} {
		if _, err := s.WriteDB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteDB().Exec(`INSERT INTO player_abilities (player_id, ability_id, slot, params) VALUES (?, 'moonshot', 0, '{}')`, player); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, `SELECT count(*) FROM player_abilities WHERE player_id = ? AND acquired_season = 0 AND source = 'generated'`, player); n != 1 {
		t.Errorf("%d rows with 0, generated", n)
	}
}

func osDirFS(t *testing.T, rel string) fs.FS {
	t.Helper()
	return os.DirFS(filepath.Join(storetest.Root(t), rel))
}

// PitchPolished sums Pitch Polish's grade deltas over every offseason, by
// pitcher and kind, and ignores other items (E19.4's growth cap).
func TestPitchPolished(t *testing.T) {
	s := storetest.New(t)
	teams := storetest.League(t, s, 2)
	ctx := context.Background()
	for _, id := range []string{"S1", "S2"} {
		if _, err := s.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status) VALUES (?, ?, '{}', 'completed')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	var player string
	_ = s.ReadDB().QueryRow(`SELECT player_id FROM roster_entries WHERE team_id = ? LIMIT 1`, teams[0]).Scan(&player)
	pid := domain.PlayerID(player)
	pitch := func(seq int, item, kind string, from, to int) offseason.Change {
		k := domain.PitchSlider
		if kind == "Curve" {
			k = domain.PitchCurve
		}
		return offseason.Change{Seq: seq, RevealOrder: 1, Source: offseason.SourceItem, ItemID: item, TeamID: domain.TeamID(teams[0]),
			Kind: offseason.ChangePitch, PlayerID: pid, Targets: offseason.Targets{Pitch: kind},
			Before: offseason.Snapshot{Pitches: []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 50, Usage: 0.5}, {Kind: k, Grade: from, Usage: 0.5}}},
			After:  offseason.Snapshot{Pitches: []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 50, Usage: 0.5}, {Kind: k, Grade: to, Usage: 0.5}}}}
	}
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if err := s.WriteTx(ctx, func(q *db.Queries) error {
		if err := store.InsertOffseasonChanges(ctx, q, "S1", []offseason.Change{pitch(1, "pitch_polish", "Slider", 60, 66)}, at); err != nil {
			return err
		}
		return store.InsertOffseasonChanges(ctx, q, "S2", []offseason.Change{pitch(1, "pitch_polish", "Slider", 66, 72),
			pitch(2, "pitch_polish", "Curve", 97, 100), pitch(3, "new_pitch_patent", "Curve", 0, 50)}, at)
	}); err != nil {
		t.Fatal(err)
	}
	var got map[domain.PlayerID]map[domain.PitchKind]int
	_ = s.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		got, err = store.PitchPolished(ctx, q)
		return err
	})
	if want := map[domain.PitchKind]int{domain.PitchSlider: 12, domain.PitchCurve: 3}; !reflect.DeepEqual(got[pid], want) || len(got) != 1 {
		t.Errorf("polished %v, want %v", got, want)
	}
}
