package weekend

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// hopperEnv is the reveal fixture whose champion wins its third crown at
// the close (every team starts with 2), whose season S1 is number 3, with
// returnChance 1 and three players in the pool since season 1 (a pitcher
// and two fielders, copies of existing players), and gear on every team.
type hopperEnv struct {
	*env
	r        *Revealer
	champion string
	pool     []string // pool player IDs
}

func newHopperEnv(t *testing.T) *hopperEnv {
	t.Helper()
	ctx := context.Background()
	var cat *gear.Catalog
	var reg *abilities.Registry
	e, r := newRevealEnv(t, func(e *env) {
		cat, reg = setupGear(t, e)
		e.a.Gear, e.a.GearWeights, e.a.Abilities = cat, gear.DefaultConfig().RarityWeights, reg
		e.a.HopperCalls = ThirdCrown
		e.exec(t, `UPDATE teams SET crowns = 2`)
	})
	h := &hopperEnv{env: e, r: r}
	h.champion = e.rows(t, `SELECT team_id FROM season_results WHERE season_id = ? AND champion = 1`, revealSeason)[0]
	if n := e.rows(t, `SELECT crowns FROM teams WHERE id = ?`, h.champion)[0]; n != "3" {
		t.Fatalf("champion has %s crowns", n)
	}
	e.exec(t, `UPDATE seasons SET number = 3, config = json_set(config, '$.hopper', json('{"returnChance": 1}')) WHERE id = ?`, revealSeason)

	// Three pool players: copies of another team's pitcher, catcher and LF.
	other := e.teams[0]
	if other == h.champion {
		other = e.teams[1]
	}
	tm, _, err := e.st.LoadTeam(ctx, domain.TeamID(other), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []domain.Position{domain.PosP, domain.PosC, domain.PosLF} {
		for _, sl := range tm.Lineup {
			if sl.Position != want {
				continue
			}
			id := "pool-" + string(sl.PlayerID)
			for _, table := range []string{"players", "player_attributes", "player_pitches", "player_abilities"} {
				e.copyRows(t, table, string(sl.PlayerID), id)
			}
			e.exec(t, `INSERT INTO hopper_pool (player_id, left_team_id, position, entered_season, entered_at) VALUES (?, ?, ?, 1, '2026-01-01T00:00:00Z')`,
				id, other, want.String())
			h.pool = append(h.pool, id)
		}
	}

	names, err := gen.LoadNames(filepath.Join(storetest.Root(t), "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	genCfg := gen.DefaultConfig(names)
	genCfg.Abilities.Pool = gen.AbilityPool{Position: reg.Drawable(abilities.DrawPosition), Pitcher: reg.Drawable(abilities.DrawPitcher)}
	r.Gear, r.GearWeights, r.Abilities, r.Steps = cat, gear.DefaultConfig().RarityWeights, reg, HopperSteps(genCfg)
	return h
}

func (e *env) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.st.WriteDB().Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

// copyRows copies table's rows of player from into player to.
func (e *env) copyRows(t *testing.T, table, from, to string) {
	t.Helper()
	col := "player_id"
	if table == "players" {
		col = "id"
	}
	cols := e.rows(t, `SELECT name FROM pragma_table_info(?)`, table)
	sel := make([]string, len(cols))
	for i, c := range cols {
		sel[i] = c
		if c == col {
			sel[i] = "?"
		}
	}
	e.exec(t, fmt.Sprintf(`INSERT INTO %s (%s) SELECT %s FROM %s WHERE %s = ?`, table, strings.Join(cols, ", "), strings.Join(sel, ", "), table, col), to, from)
}

// lineupOf is a team's lineup in the roster season: "id@pos" in order.
func (e *env) lineupOf(t *testing.T, team string) []string {
	t.Helper()
	return e.rows(t, `SELECT json_extract(value, '$.player_id') || '@' || json_extract(value, '$.position')
FROM lineups, json_each(lineups.slots) WHERE team_id = ? AND season_id = ? ORDER BY CAST(key AS INTEGER)`, team, storetest.Season)
}

// playerState is what a returning player must keep: attributes, pitches,
// abilities.
func (e *env) playerState(t *testing.T, id string) string {
	t.Helper()
	var out []string
	out = append(out, e.rows(t, `SELECT attrs FROM player_attributes WHERE player_id = ? ORDER BY version DESC LIMIT 1`, id)...)
	out = append(out, e.rows(t, `SELECT kind || grade FROM player_pitches WHERE player_id = ? ORDER BY slot`, id)...)
	out = append(out, e.rows(t, `SELECT ability_id || params || acquired_season || source FROM player_abilities WHERE player_id = ? ORDER BY slot`, id)...)
	return strings.Join(out, "|")
}

func TestHopperReset(t *testing.T) {
	ctx := context.Background()
	h := newHopperEnv(t)
	e := h.env
	before := e.lineupOf(t, h.champion)
	departed := make([]string, len(before))
	for i, s := range before {
		departed[i] = strings.Split(s, "@")[0]
	}
	poolState := map[string]string{}
	for _, id := range h.pool {
		poolState[id] = e.playerState(t, id)
	}
	seasonN := e.seasonN(t)
	if n := e.count(t, "offseason_candidates WHERE team_id = '"+h.champion+"'"); n != 0 {
		t.Fatalf("the Hoppered team has %d candidates", n)
	}

	if err := h.r.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}

	// The nine are in the pool; the lineup has nine others in the same slots.
	pooled := e.rows(t, `SELECT player_id || left_team_id || position || entered_season FROM hopper_pool WHERE left_team_id = ? ORDER BY player_id`, h.champion)
	if len(pooled) != 9 {
		t.Fatalf("%d of the champion's players in the pool", len(pooled))
	}
	after := e.lineupOf(t, h.champion)
	returned := 0
	for i := range before {
		bID, bPos, _ := strings.Cut(before[i], "@")
		aID, aPos, _ := strings.Cut(after[i], "@")
		if aPos != bPos || aID == bID || slices.Contains(departed, aID) {
			t.Errorf("slot %d: %s, was %s", i+1, after[i], before[i])
		}
		if slices.Contains(h.pool, aID) {
			returned++
			if got := e.playerState(t, aID); got != poolState[aID] {
				t.Errorf("returning %s changed:\n%s\nwas\n%s", aID, got, poolState[aID])
			}
			if pos := e.rows(t, `SELECT json_extract(positions, '$[0].position') FROM players WHERE id = ?`, aID)[0]; pos != aPos {
				t.Errorf("returning %s plays %s at %s", aID, pos, aPos)
			}
			continue
		}
		if !strings.HasPrefix(aID, "p_") || len(aID) != 14 {
			t.Errorf("generated id %q", aID)
		}
		for _, row := range e.rows(t, `SELECT acquired_season || source FROM player_abilities WHERE player_id = ?`, aID) {
			if row != "3generated" {
				t.Errorf("%s ability meta %s", aID, row)
			}
		}
	}
	if returned != 3 {
		t.Errorf("%d returns, want 3 (returnChance 1, a pitcher and two fielders eligible)", returned)
	}
	for _, id := range h.pool {
		if n := e.count(t, "hopper_pool WHERE player_id = '"+id+"'"); n != 0 {
			t.Errorf("returned %s is still in the pool", id)
		}
	}
	if n := e.count(t, "roster_entries WHERE season_id = '"+storetest.Season+"' AND team_id = '"+h.champion+"'"); n != 9 {
		t.Errorf("%d roster entries", n)
	}

	// Crowns 0, titles unchanged; no gear on anyone who left or arrived.
	if c := e.rows(t, `SELECT crowns FROM teams WHERE id = ?`, h.champion)[0]; c != "0" {
		t.Errorf("crowns %s", c)
	}
	if n := e.count(t, "season_results WHERE team_id = '"+h.champion+"' AND champion = 1"); n != 1 {
		t.Errorf("titles %d", n)
	}
	for _, id := range append(slices.Clone(departed), strings.Split(strings.Join(after, ","), ",")...) {
		id, _, _ = strings.Cut(id, "@")
		if n := e.count(t, "gear WHERE holder_player_id = '"+id+"'"); n != 0 {
			t.Errorf("%s holds %d pieces", id, n)
		}
	}
	if n := e.count(t, "gear_events WHERE source = 'hopper' AND kind = 'lost'"); n < 2 {
		t.Errorf("%d hopper gear moves, want the leadoff's bat and the second's glove", n)
	}

	// Season N's own rosters and lineups are untouched.
	if got := e.seasonN(t); got != seasonN {
		t.Error("season S1's rosters or lineups changed")
	}

	// The ledger: 1 reset, 9 out, 9 in, after every other row.
	kinds := e.rows(t, `SELECT kind FROM offseason_changes WHERE season_id = ? ORDER BY seq`, revealSeason)
	first := slices.Index(kinds, "hopper_reset")
	count := map[string]int{}
	for i, k := range kinds {
		count[k]++
		if strings.HasPrefix(k, "hopper") && i < first {
			t.Errorf("a %s row before the reset", k)
		}
		if i > first && !strings.HasPrefix(k, "hopper") && k != "gear" {
			t.Errorf("a %s row after the Hopper's", k)
		}
	}
	if count["hopper_reset"] != 1 || count["hopper_out"] != 9 || count["hopper_in"] != 9 {
		t.Errorf("ledger kinds %v", count)
	}
	if src := e.rows(t, `SELECT DISTINCT source FROM offseason_changes WHERE season_id = ? AND kind LIKE 'hopper%'`, revealSeason); !slices.Equal(src, []string{"hopper"}) {
		t.Errorf("sources %v", src)
	}
	if n := e.count(t, "offseason_draws WHERE team_id = '"+h.champion+"' AND hoppered = 1 AND item_id IS NULL"); n != 1 {
		t.Errorf("the champion's draw isn't marked Hoppered")
	}

	// Heirloom's history (E19.3) is now this reset's nine.
	var hist offseason.HopperHistory
	err := e.st.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		hist, err = store.LoadHopperHistory(ctx, q)
		return err
	})
	if err != nil || hist == nil {
		t.Fatalf("history %v %v", hist, err)
	}
	if players, ok := hist.LastReset(); !ok || len(players) != 9 || !slices.Contains(departed, string(players[0].ID)) {
		t.Errorf("last reset %v %v", players, ok)
	}
}

// Same database state and season seed: the same arrivals and ledger.
func TestHopperResetIsDeterministic(t *testing.T) {
	run := func() string {
		h := newHopperEnv(t)
		if err := h.r.Run(context.Background(), revealSeason); err != nil {
			t.Fatal(err)
		}
		out := h.lineupOf(t, h.champion)
		out = append(out, h.rows(t, `SELECT seq || kind || COALESCE(player_id, '') || before || after FROM offseason_changes WHERE kind LIKE 'hopper%' ORDER BY seq`)...)
		out = append(out, h.rows(t, `SELECT player_id || left_team_id || position FROM hopper_pool ORDER BY player_id`)...)
		return strings.Join(out, "\n")
	}
	if first, second := run(), run(); first != second {
		t.Error("two runs on the same state differ")
	}
}
