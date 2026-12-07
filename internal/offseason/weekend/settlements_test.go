package weekend

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// fileGrievances files S1's Grievances for the reveal fixture's 4 teams:
// teams 0 and 1 sue each other, so do 2 and 3. Each pair played once, so
// exactly one of each pair wins.
func fileGrievances(t *testing.T, e *env) {
	t.Helper()
	for i, p := range [][2]int{{0, 1}, {1, 0}, {2, 3}, {3, 2}} {
		e.exec(t, `INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index) VALUES (?, ?, ?, ?, ?)`,
			revealSeason, e.teams[p[0]], e.teams[p[1]], []string{"the good stapler", "the corner office", "naming rights to Tuesday", "the parking space"}[i], i)
	}
}

// winner is the team that won the one S1 game between a and b.
func (e *env) winner(t *testing.T, a, b string) string {
	t.Helper()
	return e.rows(t, `SELECT CASE WHEN away_score > home_score THEN away_team_id ELSE home_team_id END FROM games
WHERE season_id = ? AND status = 'final' AND ((away_team_id = ? AND home_team_id = ?) OR (away_team_id = ? AND home_team_id = ?))`,
		revealSeason, a, b, b, a)[0]
}

// The Audit decides every Grievance; the Reveal pays every upheld
// plaintiff exactly one Settlement, in its own block, marked with the
// Grievance; nobody else gets one.
func TestSettlements(t *testing.T) {
	e, r := newRevealEnvWith(t, func(e *env) { fileGrievances(t, e) })
	upheld := map[string]string{} // plaintiff -> defendant
	for _, p := range [][2]int{{0, 1}, {2, 3}} {
		a, b := e.teams[p[0]], e.teams[p[1]]
		w := e.winner(t, a, b)
		upheld[w] = map[bool]string{true: b, false: a}[w == a]
	}
	verdicts := e.rows(t, `SELECT plaintiff_id || ' ' || verdict || ' ' || (decided_at IS NOT NULL) FROM grievances WHERE season_id = ? ORDER BY plaintiff_id`, revealSeason)
	for _, v := range verdicts {
		f := strings.Fields(v)
		want := league.VerdictDismissed
		if _, ok := upheld[f[0]]; ok {
			want = league.VerdictUpheld
		}
		if f[1] != want || f[2] != "1" {
			t.Errorf("verdict %q, want %s", v, want)
		}
	}
	if len(verdicts) != 4 {
		t.Fatalf("%d verdicts", len(verdicts))
	}

	if err := r.Run(context.Background(), revealSeason); err != nil {
		t.Fatal(err)
	}
	order := map[string]string{} // reveal order -> team
	for _, row := range e.rows(t, `SELECT reveal_order || ' ' || team_id FROM offseason_draws`) {
		f := strings.Fields(row)
		order[f[0]] = f[1]
	}
	settled := map[string][]string{} // plaintiff -> item IDs
	for _, row := range e.rows(t, `SELECT reveal_order || ' ' || item_id || ' ' || kind || ' ' || json_extract(targets, '$.params.defendant') || ' ' || json_extract(targets, '$.params.stakes')
FROM offseason_changes WHERE source = 'settlement' ORDER BY seq`) {
		f := strings.SplitN(row, " ", 5)
		plaintiff := order[f[0]]
		def, ok := upheld[plaintiff]
		if !ok {
			t.Errorf("a settlement row in %s's block, which lost: %s", plaintiff, row)
			continue
		}
		stakes := e.rows(t, `SELECT stakes FROM grievances WHERE season_id = ? AND plaintiff_id = ?`, revealSeason, plaintiff)[0]
		if f[3] != def || f[4] != stakes || f[2] == string(offseason.ChangeSettlementSkipped) {
			t.Errorf("%s's settlement row %q, want defendant %s and stakes %q", plaintiff, row, def, stakes)
		}
		if !slices.Contains(settled[plaintiff], f[1]) {
			settled[plaintiff] = append(settled[plaintiff], f[1])
		}
	}
	for p := range upheld {
		items := settled[p]
		if len(items) != 1 {
			t.Errorf("%s got settlements %v, want one", p, items)
			continue
		}
		it, ok := r.Items.Get(items[0])
		if !ok || it.Meta().Pool != offseason.PoolSettlement {
			t.Errorf("%s's settlement %s isn't a Settlement item", p, items[0])
		}
		if items[0] == "injunction" {
			g := e.rows(t, `SELECT params FROM team_ability_grants WHERE season_number = 2 AND team_id = ? AND ability_id = 'injunction' AND source = 'settlement'`, p)
			if len(g) != 1 || g[0] != `{"against":"`+upheld[p]+`"}` {
				t.Errorf("%s's Injunction grant %v", p, g)
			}
		}
	}
	noLore(t, e)
}

// noLore: no faction or origin in what the Settlements wrote.
func noLore(t *testing.T, e *env) {
	t.Helper()
	for _, row := range append(e.rows(t, `SELECT targets || before || after FROM offseason_changes`),
		e.rows(t, `SELECT params || source FROM team_ability_grants`)...) {
		low := strings.ToLower(row)
		for _, bad := range []string{"faction", "origin", "litigrate"} {
			if strings.Contains(low, bad) {
				t.Errorf("%q in %s", bad, row)
			}
		}
	}
}

// A Hoppered plaintiff's verdict stands, but it gets a settlement_skipped
// row instead of a Settlement.
func TestSettlementSkippedByTheHopper(t *testing.T) {
	h := newHopperEnv(t)
	e := h.env
	def := e.teams[0]
	if def == h.champion {
		def = e.teams[1]
	}
	e.exec(t, `INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index, verdict, decided_at)
VALUES (?, ?, ?, 'the good stapler', 0, 'upheld', '2026-12-19T09:00:00Z')`, revealSeason, h.champion, def)
	if err := h.r.Run(context.Background(), revealSeason); err != nil {
		t.Fatal(err)
	}
	rows := e.rows(t, `SELECT team_id || ' ' || kind || ' ' || COALESCE(item_id, '-') || ' ' || COALESCE(other_team_id, '-') || ' ' || json_extract(targets, '$.params.reason')
FROM offseason_changes WHERE source = 'settlement'`)
	if want := []string{h.champion + " settlement_skipped - " + def + " hopper"}; !slices.Equal(rows, want) {
		t.Errorf("settlement rows %v, want %v", rows, want)
	}
	if v := e.rows(t, `SELECT verdict FROM grievances WHERE plaintiff_id = ?`, h.champion); !slices.Equal(v, []string{"upheld"}) {
		t.Errorf("verdict %v", v)
	}
}

// The Injunction's grant is written for the next season number with only
// its own params, source settlement, and lands in that season's grants.
func TestGrantSettlementAbilities(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	plaintiff, def := e.teams[0], e.teams[1]
	targets := offseason.Targets{Team: domain.TeamID(def), Ability: teamabilities.InjunctionID,
		Params: map[string]any{"against": def, offseason.ParamStakes: "the good stapler", offseason.ParamDefendant: def}}
	changes := []offseason.Change{
		{Source: offseason.SourceSettlement, Kind: offseason.ChangeTeamAbility, TeamID: domain.TeamID(plaintiff), ItemID: "injunction", Targets: targets},
		{Source: offseason.SourceItem, Kind: offseason.ChangeTeamAbility, TeamID: domain.TeamID(def), Targets: targets}, // not a Settlement
	}
	for range 2 { // idempotent
		if err := e.st.WriteTx(ctx, func(q *db.Queries) error { return grantSettlementAbilities(ctx, q, 2, changes) }); err != nil {
			t.Fatal(err)
		}
	}
	var gs []teamabilities.Grant
	if err := e.st.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		gs, err = league.TeamAbilityGrants(ctx, q, 2)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := []teamabilities.Grant{{AbilityID: teamabilities.InjunctionID, TeamID: domain.TeamID(plaintiff), Params: map[string]any{"against": def}, Source: "settlement"}}
	got, _ := json.Marshal(gs)
	exp, _ := json.Marshal(want)
	if string(got) != string(exp) {
		t.Errorf("grants %s, want %s", got, exp)
	}
}
