package weekend

import (
	"context"
	"encoding/json"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/league/hopper"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// HopperSteps is Revealer.Steps with the Hopper reset (E22.1): when a team
// has three crowns, the Reveal ends with a hopper.Step over the pool, the
// season's hopper.returnChance and a generator of new players (E16.2's
// league player generator with genCfg, normal mode, the seeding ability
// pool; no gear). With no such team there is no step. It agrees with
// ThirdCrown, the Audit's HopperCalls: both read teams.crowns.
func HopperSteps(genCfg gen.Config) func(ctx context.Context, q *db.Queries, season string, c *offseason.Context) (offseason.Steps, error) {
	return func(ctx context.Context, q *db.Queries, season string, c *offseason.Context) (offseason.Steps, error) {
		crowns, err := store.TeamCrowns(ctx, q)
		if err != nil {
			return offseason.Steps{}, err
		}
		any3 := false
		for _, t := range c.League.Teams {
			any3 = any3 || crowns[t.ID] >= hopper.Crowns
		}
		if !any3 {
			return offseason.Steps{}, nil
		}
		pool, err := store.LoadHopperPool(ctx, q)
		if err != nil {
			return offseason.Steps{}, err
		}
		chance, err := returnChance(ctx, q, season)
		if err != nil {
			return offseason.Steps{}, err
		}
		step := &hopper.Step{Crowns: crowns, Pool: pool, ReturnChance: chance, Gen: Generator(genCfg)}
		return offseason.Steps{Hopper: step}, nil
	}
}

// Generator makes a Hopper arrival with E16.2's league player generator:
// genCfg (with the seeding ability pool), normal mode, the slot's
// position. No gear: new players arrive empty-handed.
func Generator(genCfg gen.Config) hopper.Generate {
	return func(seed uint64, slot hopper.Slot) (domain.Player, error) {
		pg, err := gen.NewPlayerGenerator(seed, genCfg)
		if err != nil {
			return domain.Player{}, err
		}
		return pg.Player(gen.Options{Position: slot.Position}), nil
	}
}

// returnChance is season's hopper.returnChance from its stored config,
// hopper.DefaultReturnChance when it has none (created before E22.1).
func returnChance(ctx context.Context, q *db.Queries, season string) (float64, error) {
	row, err := q.GetSeason(ctx, season)
	if err != nil {
		return 0, fmt.Errorf("weekend: hopper: season %s: %w", season, err)
	}
	var cfg struct {
		Hopper *struct {
			ReturnChance *float64 `json:"returnChance"`
		} `json:"hopper"`
	}
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil {
		return 0, fmt.Errorf("weekend: hopper: season %s config: %w", season, err)
	}
	if cfg.Hopper == nil || cfg.Hopper.ReturnChance == nil {
		return hopper.DefaultReturnChance, nil
	}
	if r := *cfg.Hopper.ReturnChance; r < 0 || r > 1 {
		return 0, fmt.Errorf("weekend: hopper: season %s: hopper.returnChance %v: want 0 to 1", season, r)
	}
	return *cfg.Hopper.ReturnChance, nil
}

// ThirdCrown is Auditor.HopperCalls (E22.1): the team has three crowns, so
// the Hopper takes it at the Reveal and it gets no candidates.
func ThirdCrown(ctx context.Context, q *db.Queries, _ string, team domain.TeamID) (bool, error) {
	return store.HopperCalls(ctx, q, team)
}
