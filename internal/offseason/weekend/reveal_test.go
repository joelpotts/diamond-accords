package weekend

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

var revealedAt = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

// revealSeason is the numbered season played, closed, audited and
// revealed; storetest.Season holds the current league's rosters.
const revealSeason = "S1"

// newRevealEnv is a 4-team league whose season S1 (rosters and lineups
// copied from the roster season, as E16.3 does) played 6 games and is
// closed and audited. before runs before the Audit (gear, E20.2).
func newRevealEnv(t *testing.T, before ...func(*env)) (*env, *Revealer) {
	t.Helper()
	return newRevealEnvWith(t, nil, before...)
}

// newRevealEnvWith is newRevealEnv with played run after S1's games and
// before the Audit (E21.2 files Grievances there).
func newRevealEnvWith(t *testing.T, played func(*env), before ...func(*env)) (*env, *Revealer) {
	t.Helper()
	ctx := context.Background()
	e := newEnv(t)
	for _, f := range before {
		f(e)
	}
	if _, err := e.st.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status, number, stats_sealed) VALUES (?, 'Season 1', '{"seed":"20261220"}', 'running', 1, 1)`, revealSeason); err != nil {
		t.Fatal(err)
	}
	if err := e.st.WriteTx(ctx, func(q *db.Queries) error {
		for _, team := range e.teams {
			if _, err := q.CopyRoster(ctx, db.CopyRosterParams{SeasonID: revealSeason, FromSeason: storetest.Season, TeamID: team}); err != nil {
				return err
			}
			if _, err := q.CopyLineup(ctx, db.CopyLineupParams{SeasonID: revealSeason, FromSeason: storetest.Season, TeamID: team}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, p := range [][2]int{{0, 1}, {2, 3}, {0, 2}, {1, 3}, {0, 3}, {1, 2}} {
		storetest.SeasonGame(t, e.st, fmt.Sprintf("R%d", i+1), revealSeason, e.teams[p[0]], e.teams[p[1]], uint64(60+i), int64(1+i/2))
	}
	if played != nil {
		played(e)
	}
	e.closeSeason(t, revealSeason)
	if err := e.a.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}
	return e, &Revealer{Store: e.st, Items: e.a.Items, Abilities: e.a.Abilities, Weights: e.a.Weights,
		RosterSeason: storetest.Season, Now: func() time.Time { return revealedAt }}
}

// rows is the result of q, one string per row.
func (e *env) rows(t *testing.T, q string, args ...any) []string {
	t.Helper()
	rs, err := e.st.ReadDB().Query(q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// revealDump is every Reveal row and the current attributes, revealed_at
// aside.
func (e *env) revealDump(t *testing.T) string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT items_version FROM offseason_reveals`,
		`SELECT team_id || reveal_order || final_rank || COALESCE(slot, '-') || COALESCE(item_id, '-') || COALESCE(applied_item_id, '-') || hoppered FROM offseason_draws ORDER BY reveal_order`,
		`SELECT seq || reveal_order || team_id || source || COALESCE(item_id, '') || kind || COALESCE(player_id, '') || targets || before || after FROM offseason_changes ORDER BY seq`,
		`SELECT player_id || version || attrs FROM player_attributes ORDER BY player_id, version`,
		`SELECT team_id || season_id || slots FROM lineups ORDER BY team_id, season_id`,
	} {
		out = append(out, e.rows(t, q)...)
	}
	return strings.Join(out, "\n")
}

// seasonN is season S1's own rows: rosters, lineups and game setups.
func (e *env) seasonN(t *testing.T) string {
	t.Helper()
	var out []string
	out = append(out, e.rows(t, `SELECT team_id || player_id || slot FROM roster_entries WHERE season_id = ? ORDER BY team_id, slot`, revealSeason)...)
	out = append(out, e.rows(t, `SELECT team_id || slots FROM lineups WHERE season_id = ? ORDER BY team_id`, revealSeason)...)
	out = append(out, e.rows(t, `SELECT id || setup_snapshot FROM games ORDER BY id`)...)
	return strings.Join(out, "\n")
}

func TestRevealNeedsAnAudit(t *testing.T) {
	e := newEnv(t)
	r := &Revealer{Store: e.st, Items: e.a.Items, Abilities: e.a.Abilities, Weights: e.a.Weights, RosterSeason: storetest.Season}
	if err := r.Run(context.Background(), storetest.Season); !errors.Is(err, ErrNotAudited) {
		t.Fatalf("err %v", err)
	}
	if e.count(t, "offseason_reveals") != 0 {
		t.Error("an unaudited season was revealed")
	}
}

func TestReveal(t *testing.T) {
	e, r := newRevealEnv(t)
	ctx := context.Background()
	seasonN := e.seasonN(t)
	before := map[string]domain.Attributes{}
	for _, team := range e.teams {
		_, players, err := e.st.LoadTeam(ctx, domain.TeamID(team), storetest.Season)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range players {
			before[string(p.ID)] = p.Attrs
		}
	}
	if v, err := e.st.OffseasonReveal(ctx, revealSeason); err != nil || v != nil {
		t.Fatalf("before the Reveal: %+v %v", v, err)
	}

	if err := r.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}
	if e.count(t, "offseason_reveals") != 1 || e.count(t, "offseason_draws") != 4 {
		t.Fatalf("%d reveals, %d draws", e.count(t, "offseason_reveals"), e.count(t, "offseason_draws"))
	}
	// Reveal order is last place first.
	order := e.rows(t, `SELECT d.reveal_order || ':' || r.final_rank FROM offseason_draws d JOIN season_results r ON r.season_id = d.season_id AND r.team_id = d.team_id ORDER BY d.reveal_order`)
	if strings.Join(order, " ") != "1:4 2:3 3:2 4:1" {
		t.Errorf("reveal order %v", order)
	}
	// Every team has at least one ledger row; seq is contiguous.
	for _, team := range e.teams {
		if n := e.rows(t, `SELECT count(*) FROM offseason_changes WHERE team_id = ?`, team); n[0] == "0" {
			t.Errorf("team %s has no ledger row", team)
		}
	}
	if got := e.rows(t, `SELECT CAST(max(seq) = count(*) AND min(seq) = 1 AS TEXT) FROM offseason_changes`); got[0] != "1" {
		t.Error("seq isn't contiguous from 1")
	}

	// LoadTeam for the current league sees the changes; season N is untouched.
	moved := 0
	for _, team := range e.teams {
		_, players, err := e.st.LoadTeam(ctx, domain.TeamID(team), storetest.Season)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range players {
			if p.Attrs != before[string(p.ID)] {
				moved++
			}
		}
	}
	changed := e.rows(t, `SELECT count(DISTINCT player_id) FROM offseason_changes WHERE kind = 'attributes'`)
	if fmt.Sprint(moved) != changed[0] || moved == 0 {
		t.Errorf("%d players' current attributes moved, the ledger changed %s", moved, changed[0])
	}
	if e.seasonN(t) != seasonN {
		t.Error("season N's rosters, lineups or game setups changed")
	}

	// A second run changes nothing.
	dump := e.revealDump(t)
	if err := r.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}
	if e.revealDump(t) != dump {
		t.Error("a second Reveal changed rows")
	}

	// The published view.
	v, err := e.st.OffseasonReveal(ctx, revealSeason)
	if err != nil || v == nil || v.PublishedAt != "2026-12-20T12:00:00Z" || len(v.Teams) != 4 || v.Sky == nil {
		t.Fatalf("view %+v %v", v, err)
	}
	for i, tv := range v.Teams {
		if tv.Rank != 4-i || tv.Name == "" || len(tv.DrawnFrom) == 0 || len(tv.Changes) == 0 {
			t.Errorf("team view %d: %+v", i, tv)
		}
	}
}

// An unexpected error after everything is saved rolls it all back.
func TestRevealIsAtomic(t *testing.T) {
	e, r := newRevealEnv(t)
	attrs := e.count(t, "player_attributes")
	lineups := e.rows(t, `SELECT team_id || slots FROM lineups ORDER BY team_id, season_id`)
	boom := errors.New("boom")
	fault = func() error { return boom }
	t.Cleanup(func() { fault = nil })
	if err := r.Run(context.Background(), revealSeason); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	for _, table := range []string{"offseason_reveals", "offseason_draws", "offseason_changes"} {
		if n := e.count(t, table); n != 0 {
			t.Errorf("%s: %d rows left", table, n)
		}
	}
	if e.count(t, "player_attributes") != attrs || !reflect.DeepEqual(e.rows(t, `SELECT team_id || slots FROM lineups ORDER BY team_id, season_id`), lineups) {
		t.Error("attributes or lineups changed by a failed Reveal")
	}
}

// failingStep fails the Reveal from inside the pure part.
type failingStep struct{}

func (failingStep) Name() string { return "failing" }

func (failingStep) Apply(*offseason.Context, domain.TeamID, *rand.Rand) ([]offseason.Change, error) {
	return nil, errors.New("step boom")
}

func TestRevealStepErrorWritesNothing(t *testing.T) {
	e, r := newRevealEnv(t)
	attrs := e.count(t, "player_attributes")
	r.Steps = func(context.Context, *db.Queries, string, *offseason.Context) (offseason.Steps, error) {
		return offseason.Steps{TeamAbility: failingStep{}}, nil
	}
	if err := r.Run(context.Background(), revealSeason); err == nil || !strings.Contains(err.Error(), "step boom") {
		t.Fatalf("err %v", err)
	}
	if e.count(t, "offseason_reveals") != 0 || e.count(t, "offseason_changes") != 0 || e.count(t, "player_attributes") != attrs {
		t.Error("a failed Reveal left rows")
	}
}

// Two identical databases give identical Reveals, revealed_at aside.
func TestRevealIsDeterministic(t *testing.T) {
	var dumps []string
	for range 2 {
		e, r := newRevealEnv(t)
		if err := r.Run(context.Background(), revealSeason); err != nil {
			t.Fatal(err)
		}
		dumps = append(dumps, e.revealDump(t))
	}
	if dumps[0] != dumps[1] || dumps[0] == "" {
		t.Error("two identical seasons revealed differently")
	}
}

// The cycle's step records the due time.
func TestRevealStep(t *testing.T) {
	e, r := newRevealEnv(t)
	r.Now = nil
	due := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	err := e.st.WriteTx(context.Background(), func(q *db.Queries) error {
		return r.Step()(context.Background(), league.StepContext{Q: q, Season: league.CreatedSeason{ID: revealSeason}, At: due})
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.rows(t, `SELECT revealed_at FROM offseason_reveals`); len(got) != 1 || got[0] != "2026-12-20T12:00:00Z" {
		t.Errorf("revealed_at %v", got)
	}
}

// closeSeason closes season (E18.2) at auditedAt.
func (e *env) closeSeason(t *testing.T, season string) {
	t.Helper()
	sky, err := league.LoadSkyColors(os.DirFS(filepath.Join(storetest.Root(t), "content")))
	if err != nil {
		t.Fatal(err)
	}
	if err := league.CloseSeason(context.Background(), league.CloseDeps{Store: e.st, Sky: sky, Now: func() time.Time { return auditedAt }}, season); err != nil {
		t.Fatal(err)
	}
}
