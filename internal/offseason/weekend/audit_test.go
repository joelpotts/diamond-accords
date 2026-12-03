package weekend

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	_ "baseball-sim/internal/offseason/items"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

var auditedAt = time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

// env is a 4-team league whose season (storetest.Season, also the roster
// season) has played 6 real games and is sealed.
type env struct {
	st    *store.Store
	teams []string
	a     *Auditor
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	teams := storetest.League(t, st, 4)
	if _, err := st.WriteDB().Exec(`UPDATE seasons SET config = '{"seed":"20261219"}', stats_sealed = 1 WHERE id = ?`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	for i, p := range [][2]int{{0, 1}, {2, 3}, {0, 2}, {1, 3}, {0, 3}, {1, 2}} {
		storetest.SeasonGame(t, st, fmt.Sprintf("G%d", i+1), storetest.Season, teams[p[0]], teams[p[1]], uint64(40+i), int64(1+i/2))
	}
	root := storetest.Root(t)
	cats, err := offseason.LoadCategories(os.DirFS(filepath.Join(root, "content", "categories")))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := offseason.LoadItems(os.DirFS(filepath.Join(root, "content", "items")))
	if err != nil {
		t.Fatal(err)
	}
	items, err := offseason.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := abilities.NewRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := ratings.ParseWeights(configfiles.RatingsYAML)
	if err != nil {
		t.Fatal(err)
	}
	return &env{st: st, teams: teams, a: &Auditor{Store: st, Categories: cats, Items: items, Abilities: abs, Weights: w,
		RosterSeason: storetest.Season, Now: func() time.Time { return auditedAt }}}
}

func (e *env) close(t *testing.T) {
	t.Helper()
	sky, err := league.LoadSkyColors(os.DirFS(filepath.Join(storetest.Root(t), "content")))
	if err != nil {
		t.Fatal(err)
	}
	if err := league.CloseSeason(context.Background(), league.CloseDeps{Store: e.st, Sky: sky, Now: func() time.Time { return auditedAt }}, storetest.Season); err != nil {
		t.Fatal(err)
	}
}

func (e *env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.st.ReadDB().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) sealed(t *testing.T) bool {
	t.Helper()
	var s int
	if err := e.st.ReadDB().QueryRow(`SELECT stats_sealed FROM seasons WHERE id = ?`, storetest.Season).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s == 1
}

// dump is every Audit row, in key order, without audited_at.
func (e *env) dump(t *testing.T) string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT categories_version || items_version FROM offseason_audits`,
		`SELECT category_id || draw_order || name || award || winner_team_id || COALESCE(winner_player_id, '') || value || display || tied || ranks FROM offseason_categories ORDER BY draw_order`,
		`SELECT team_id || slot || category_id || rank FROM offseason_known_for ORDER BY team_id, slot`,
		`SELECT team_id || slot || item_id || targets FROM offseason_candidates ORDER BY team_id, slot`,
	} {
		rows, err := e.st.ReadDB().Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		rows.Close()
	}
	return strings.Join(out, "\n")
}

func TestAuditNeedsAClosedSeason(t *testing.T) {
	e := newEnv(t)
	if err := e.a.Run(context.Background(), storetest.Season); !errors.Is(err, ErrNotClosed) {
		t.Fatalf("err %v", err)
	}
	if e.count(t, "offseason_audits") != 0 || !e.sealed(t) {
		t.Error("an unclosed season was audited or unsealed")
	}
}

func TestAudit(t *testing.T) {
	e := newEnv(t)
	e.close(t)
	ctx := context.Background()
	if err := e.a.Run(ctx, storetest.Season); err != nil {
		t.Fatal(err)
	}
	cats, known, cands := e.count(t, "offseason_categories"), e.count(t, "offseason_known_for"), e.count(t, "offseason_candidates")
	if e.count(t, "offseason_audits") != 1 || cats < offseason.KnownForSize || cats > offseason.DrawSize || known != 4*3 ||
		cands < 4 || cands > 4*2 { // two items in the repo pool (before E19.2): 1-2 each
		t.Errorf("rows: %d categories, %d known-for, %d candidates", cats, known, cands)
	}
	if e.sealed(t) {
		t.Error("still sealed after the Audit")
	}
	if e.count(t, "offseason_items") != len(e.a.Items.IDs()) {
		t.Error("items not upserted")
	}
	// A second run changes nothing.
	before := e.dump(t)
	if err := e.a.Run(ctx, storetest.Season); err != nil {
		t.Fatal(err)
	}
	if e.dump(t) != before || e.count(t, "offseason_audits") != 1 {
		t.Error("a second Audit changed rows")
	}
	// The published view.
	v, err := e.st.OffseasonAudit(ctx, storetest.Season)
	if err != nil || v == nil || v.PublishedAt != "2026-12-19T00:00:00Z" || len(v.Teams) != 4 || !v.Results.Champion.Available ||
		v.Teams[0].Team.ID != v.Results.Champion.Team.ID || v.Teams[0].Rank != 1 || len(v.Categories) != cats {
		t.Fatalf("view %+v %v", v, err)
	}
	for _, tv := range v.Teams {
		if len(tv.KnownFor) != 3 || len(tv.Candidates) == 0 || tv.KnownFor[0].Label == "" || tv.Candidates[0].Name == "" {
			t.Errorf("team view %+v", tv)
		}
	}
	// The next season sees this week's categories as last week's.
	if _, err := e.st.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status, previous_season_id) VALUES ('S2', 'S2', '{}', 'draft', ?)`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	var last []string
	_ = e.st.WriteTx(ctx, func(q *db.Queries) error {
		last, err = store.PreviousCategoryIDs(ctx, q, "S2")
		return err
	})
	var drawn []string
	for _, c := range v.Categories {
		drawn = append(drawn, c.ID)
	}
	if !slices.Equal(last, drawn) {
		t.Errorf("previous categories %v, drawn %v", last, drawn)
	}
	if none, _ := e.st.OffseasonAudit(ctx, "S2"); none != nil {
		t.Error("an unaudited season has an audit")
	}
	if _, err := e.st.OffseasonAudit(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown season: %v", err)
	}
}

// A failure after the rows are saved, before the unseal, leaves nothing
// and the season sealed.
func TestAuditIsAtomic(t *testing.T) {
	e := newEnv(t)
	e.close(t)
	boom := errors.New("boom")
	fault = func() error { return boom }
	t.Cleanup(func() { fault = nil })
	if err := e.a.Run(context.Background(), storetest.Season); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	for _, table := range []string{"offseason_audits", "offseason_categories", "offseason_known_for", "offseason_candidates", "offseason_items"} {
		if n := e.count(t, table); n != 0 {
			t.Errorf("%s: %d rows left", table, n)
		}
	}
	if !e.sealed(t) {
		t.Error("unsealed by a failed Audit")
	}
}

// Two identical databases give identical Audits, audited_at aside.
func TestAuditIsDeterministic(t *testing.T) {
	var dumps []string
	for range 2 {
		e := newEnv(t)
		e.close(t)
		if err := e.a.Run(context.Background(), storetest.Season); err != nil {
			t.Fatal(err)
		}
		dumps = append(dumps, e.dump(t))
	}
	if dumps[0] != dumps[1] || dumps[0] == "" {
		t.Error("two identical seasons audited differently")
	}
}

// HopperCalls: that team has known-for rows and no candidates.
func TestAuditHopper(t *testing.T) {
	e := newEnv(t)
	e.close(t)
	var champion string
	_ = e.st.ReadDB().QueryRow(`SELECT team_id FROM season_results WHERE champion = 1`).Scan(&champion)
	e.a.HopperCalls = func(_ context.Context, _ *db.Queries, _ string, team domain.TeamID) (bool, error) {
		return string(team) == champion, nil
	}
	if err := e.a.Run(context.Background(), storetest.Season); err != nil {
		t.Fatal(err)
	}
	var known, cands int
	_ = e.st.ReadDB().QueryRow(`SELECT count(*) FROM offseason_known_for WHERE team_id = ?`, champion).Scan(&known)
	_ = e.st.ReadDB().QueryRow(`SELECT count(*) FROM offseason_candidates WHERE team_id = ?`, champion).Scan(&cands)
	if known != 3 || cands != 0 {
		t.Errorf("hoppered team: %d known-for, %d candidates", known, cands)
	}
}
