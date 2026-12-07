package multiseason

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	ms "baseball-sim/internal/calibration/multiseason"
	"baseball-sim/internal/offseason"
)

// grantKey is a team holding a team ability.
type grantKey struct{ ability, team string }

// grantStats is a team ability's firing for one team: in one game, or
// summed over a season.
type grantStats struct {
	games, triggers, announced int
}

// firing accumulates the run's firing counts. The per-season numbers come
// from the tables the stories built (offseason_candidates, _draws,
// _categories, _changes, team_ability_grants) and the observed events.
type firing struct {
	offseason  bool
	items      map[string]*ms.ItemFiring
	categories map[string]int
	settled    map[string]int
	// per season number, the team abilities' observed firing
	seasons map[int]map[grantKey]*grantStats
	held    map[int][]grantKey // per season number, the grants it played with
}

func newFiring(env Env, on bool) *firing {
	f := &firing{offseason: on, items: map[string]*ms.ItemFiring{}, categories: map[string]int{},
		settled: map[string]int{}, seasons: map[int]map[grantKey]*grantStats{}, held: map[int][]grantKey{}}
	if on {
		// Candidate-pool items only: Settlement items are never drawn on
		// Saturday; they show in Settlements.
		for _, id := range env.Items.IDs() {
			if it, ok := env.Items.Get(id); ok && it.Meta().Pool == offseason.PoolCandidate {
				f.items[id] = &ms.ItemFiring{ID: id}
			}
		}
		for _, id := range env.Categories.IDs() {
			f.categories[id] = 0
		}
	}
	return f
}

// observe adds one game's team-ability firing to season n.
func (f *firing) observe(n int, game map[grantKey]*grantStats) {
	season := f.seasons[n]
	if season == nil {
		season = map[grantKey]*grantStats{}
		f.seasons[n] = season
	}
	for k, g := range game {
		s := season[k]
		if s == nil {
			s = &grantStats{}
			season[k] = s
		}
		s.games += g.games
		s.triggers += g.triggers
		s.announced += g.announced
	}
}

func (f *firing) item(id string) *ms.ItemFiring {
	it := f.items[id]
	if it == nil {
		it = &ms.ItemFiring{ID: id}
		f.items[id] = it
	}
	return it
}

// query runs a query and calls row for each row.
func query(ctx context.Context, conn *sql.DB, q string, args []any, row func(*sql.Rows) error) error {
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// collect reads season's close and offseason into s and f, after its
// Reveal.
func (d *driver) collect(ctx context.Context, season string, n int, s *ms.Season, f *firing) error {
	conn := d.st.ReadDB()
	args := []any{season}
	wrap := func(what string, err error) error {
		if err != nil {
			return fmt.Errorf("multiseason: season %d %s: %w", n, what, err)
		}
		return nil
	}

	s.Crowns = map[string]int{}
	var pcts []float64
	err := query(ctx, conn, `SELECT team_id, w, l, crowns, champion FROM season_results WHERE season_id = ? ORDER BY team_id`, args, func(r *sql.Rows) error {
		var team string
		var w, l, crowns, champ int
		if err := r.Scan(&team, &w, &l, &crowns, &champ); err != nil {
			return err
		}
		s.Crowns[team] = crowns
		if champ == 1 {
			s.Champion, s.ChampionW, s.ChampionL = team, w, l
		}
		if w+l > 0 {
			pcts = append(pcts, float64(w)/float64(w+l))
		}
		return nil
	})
	if err := wrap("results", err); err != nil {
		return err
	}
	s.WinPctSD = ms.SD(pcts)

	var reset []string
	err = query(ctx, conn, `SELECT team_id FROM offseason_changes WHERE season_id = ? AND kind = 'hopper_reset' ORDER BY team_id`, args, func(r *sql.Rows) error {
		var t string
		err := r.Scan(&t)
		reset = append(reset, t)
		return err
	})
	if err := wrap("hopper", err); err != nil {
		return err
	}
	s.HopperTeam = strings.Join(reset, ",")
	if err := wrap("hopper returns", conn.QueryRowContext(ctx, `SELECT count(*) FROM offseason_changes
WHERE season_id = ? AND kind = 'hopper_in' AND json_extract(after, '$.extra.source') = 'pool'`, season).Scan(&s.Returns)); err != nil {
		return err
	}
	if err := wrap("lost and found", conn.QueryRowContext(ctx,
		`SELECT count(*) FROM gear WHERE holder_player_id IS NULL AND retired_into IS NULL`).Scan(&s.LostFound)); err != nil {
		return err
	}

	// Items: Saturday's candidates, Sunday's draws.
	err = query(ctx, conn, `SELECT item_id FROM offseason_candidates WHERE season_id = ?`, args, func(r *sql.Rows) error {
		var id string
		err := r.Scan(&id)
		f.item(id).Candidate++
		return err
	})
	if err := wrap("candidates", err); err != nil {
		return err
	}
	// A draw had no effect when the drawn item didn't apply (a fallback or
	// nothing did) or every ledger row it wrote left its target as it was
	// (capped away).
	err = query(ctx, conn, `
SELECT d.item_id, COALESCE(d.applied_item_id, ''),
       d.applied_item_id = d.item_id AND NOT EXISTS (
           SELECT 1 FROM offseason_changes c
           WHERE c.season_id = d.season_id AND c.team_id = d.team_id AND c.source = 'item'
             AND c.item_id = d.item_id AND c.kind != 'none' AND c.before != c.after)
FROM offseason_draws d WHERE d.season_id = ? AND d.item_id IS NOT NULL`, args, func(r *sql.Rows) error {
		var drawn, applied string
		var capped sql.NullBool
		if err := r.Scan(&drawn, &applied, &capped); err != nil {
			return err
		}
		f.item(drawn).Drawn++
		if applied != "" {
			f.item(applied).Applied++
		}
		if applied != drawn || capped.Bool {
			f.item(drawn).NoEffect++
		}
		return nil
	})
	if err := wrap("draws", err); err != nil {
		return err
	}
	err = query(ctx, conn, `SELECT category_id FROM offseason_categories WHERE season_id = ?`, args, func(r *sql.Rows) error {
		var id string
		err := r.Scan(&id)
		f.categories[id]++
		return err
	})
	if err := wrap("categories", err); err != nil {
		return err
	}
	// One Settlement is one plaintiff's block of settlement rows.
	err = query(ctx, conn, `SELECT DISTINCT team_id, COALESCE(item_id, '') FROM offseason_changes
WHERE season_id = ? AND source = 'settlement' AND kind != 'settlement_skipped'`, args, func(r *sql.Rows) error {
		var team, id string
		err := r.Scan(&team, &id)
		f.settled[id]++
		s.Settled++
		return err
	})
	if err := wrap("settlements", err); err != nil {
		return err
	}
	err = query(ctx, conn, `SELECT ability_id, team_id FROM team_ability_grants WHERE season_number = ? ORDER BY ability_id, team_id`,
		[]any{n}, func(r *sql.Rows) error {
			var k grantKey
			err := r.Scan(&k.ability, &k.team)
			f.held[n] = append(f.held[n], k)
			return err
		})
	return wrap("team abilities", err)
}

// finish fills the report's run-wide firing: items, categories, gear,
// team abilities and Settlements, every list sorted by ID.
func (f *firing) finish(ctx context.Context, conn *sql.DB, r *ms.Report) error {
	r.Items = []ms.ItemFiring{}
	for _, id := range slices.Sorted(maps.Keys(f.items)) {
		r.Items = append(r.Items, *f.items[id])
	}
	r.Categories = counts(f.categories)
	r.Settlements = counts(f.settled)

	gear := map[string]*ms.GearFiring{}
	err := query(ctx, conn, `SELECT type_id, rarity, count(*) FROM gear WHERE source != 'starting' GROUP BY type_id, rarity`, nil, func(row *sql.Rows) error {
		var typ, rarity string
		var n int
		if err := row.Scan(&typ, &rarity, &n); err != nil {
			return err
		}
		g := gear[typ]
		if g == nil {
			g = &ms.GearFiring{Type: typ}
			gear[typ] = g
		}
		switch rarity {
		case "standard":
			g.Standard += n
		case "custom":
			g.Custom += n
		case "prototype":
			g.Prototype += n
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("multiseason: gear: %w", err)
	}
	r.Gear = []ms.GearFiring{}
	for _, typ := range slices.Sorted(maps.Keys(gear)) {
		r.Gear = append(r.Gear, *gear[typ])
	}
	moves := map[string]int{}
	err = query(ctx, conn, `SELECT kind || CASE WHEN source = 'hopper' THEN ' (hopper)' ELSE '' END, count(*)
FROM gear_events WHERE source != 'starting' GROUP BY 1`, nil, func(row *sql.Rows) error {
		var kind string
		var n int
		err := row.Scan(&kind, &n)
		moves[kind] = n
		return err
	})
	if err != nil {
		return fmt.Errorf("multiseason: gear events: %w", err)
	}
	r.GearMoves = counts(moves)

	abilities := map[string]*ms.TeamAbilityFiring{}
	get := func(id string) *ms.TeamAbilityFiring {
		a := abilities[id]
		if a == nil {
			a = &ms.TeamAbilityFiring{ID: id, Silent: []string{}, Inactive: []string{}}
			abilities[id] = a
		}
		return a
	}
	for _, n := range slices.Sorted(maps.Keys(f.held)) {
		for _, k := range f.held[n] {
			a := get(k.ability)
			a.SeasonsHeld++
			s := f.seasons[n][k]
			if s == nil {
				s = &grantStats{}
			}
			a.GamesActive += s.games
			a.Triggers += s.triggers
			a.Announced += s.announced
			switch who := fmt.Sprintf("season %d %s", n, k.team); {
			case s.games == 0:
				a.Inactive = append(a.Inactive, who)
			case s.triggers == 0:
				a.Silent = append(a.Silent, who)
			}
		}
	}
	r.TeamAbilities = []ms.TeamAbilityFiring{}
	for _, id := range slices.Sorted(maps.Keys(abilities)) {
		r.TeamAbilities = append(r.TeamAbilities, *abilities[id])
	}
	return nil
}

func counts(m map[string]int) []ms.Count {
	out := []ms.Count{}
	for _, id := range slices.Sorted(maps.Keys(m)) {
		out = append(out, ms.Count{ID: id, N: m[id]})
	}
	return out
}
