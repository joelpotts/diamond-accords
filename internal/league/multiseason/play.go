package multiseason

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"baseball-sim/internal/calibration"
	ms "baseball-sim/internal/calibration/multiseason"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// played is one game's result: its log and what was observed in it.
type played struct {
	events []events.Event
	acc    calibration.Accumulator
	ta     map[grantKey]*grantStats
	err    error
}

// playSeason plays every game of season in game-day order. Within a
// game-day, every setup is built first (the server's planner, from the
// database as the previous game-day left it) and stored as the scheduler
// stores it, the games are played on opts.Workers goroutines, and then
// they are finished one by one in game ID order (the single writer), so
// the database and the report don't depend on Workers.
func (d *driver) playSeason(ctx context.Context, season string, n int, f *firing) (ms.Season, error) {
	out := ms.Season{Number: n}
	cfg, err := league.LoadConfig(ctx, d.st, season)
	if err != nil {
		return out, err
	}
	days, err := seasonGames(ctx, d.st, season)
	if err != nil {
		return out, err
	}
	var total calibration.Accumulator
	quality := map[domain.TeamID]float64{}
	var played asPlayed
	for _, day := range days {
		preps := make([]games.Prepared, len(day))
		for i, g := range day {
			if preps[i], err = d.setups.PrepareSetup(ctx, season, cfg, g); err != nil {
				return out, err
			}
			for _, ts := range []engine.TeamSnapshot{preps[i].Setup.Away, preps[i].Setup.Home} {
				if _, seen := quality[ts.Team.ID]; !seen {
					quality[ts.Team.ID] = d.quality(ts)
					played.add(ts)
				}
			}
		}
		if err := d.st.WriteTx(ctx, func(q *db.Queries) error {
			for i, g := range day {
				snap, hooksJSON, err := preps[i].Rows()
				if err != nil {
					return err
				}
				n, err := q.SetGameSetup(ctx, db.SetGameSetupParams{
					SetupSnapshot: snap, EngineVersion: preps[i].Setup.Version, Hooks: hooksJSON, ID: g.ID,
				})
				if err != nil {
					return err
				}
				if n == 0 {
					return fmt.Errorf("multiseason: game %s isn't scheduled", g.ID)
				}
			}
			return nil
		}); err != nil {
			return out, err
		}

		results := d.playDay(ctx, preps)
		for i, g := range day {
			res := &results[i]
			if res.err != nil {
				return out, GameError{GameID: g.ID, Seed: g.Seed, Err: res.err}
			}
			if err := d.st.MarkInProgress(ctx, g.ID, g.ScheduledAt); err != nil {
				return out, err
			}
			if err := d.st.FinishGame(ctx, store.FinishGameInput{GameID: g.ID, Events: res.events}); err != nil {
				return out, err
			}
			total.Merge(&res.acc)
			f.observe(n, res.ta)
			out.Games++
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
	}
	m := total.Metrics()
	out.Offense = make(map[string]float64, len(ms.OffenseMetrics))
	for _, k := range ms.OffenseMetrics {
		out.Offense[k] = m[k]
	}
	qs := make([]float64, 0, len(quality))
	for _, id := range slices.Sorted(maps.Keys(quality)) {
		qs = append(qs, quality[id])
	}
	if len(qs) > 0 {
		out.QualitySD = ms.SD(qs)
		out.QualityBest, out.QualityWorst = slices.Max(qs), slices.Min(qs)
		out.QualityGap = out.QualityBest - out.QualityWorst
	}
	out.BatHitting, out.BatFielding, out.Pitching = played.means()
	return out, nil
}

// The as-played attribute sets (E22.3): what drives scoring on each side
// of the ball. Clutch, Composure and the catchers' Framing and Blocking
// are left out: they count only in some plate appearances or for one
// position.
var (
	coreHitting  = []domain.AttrID{domain.Contact, domain.Power, domain.Eye, domain.AvoidK, domain.Gap}
	coreFielding = []domain.AttrID{domain.Range, domain.Reaction, domain.Hands, domain.ArmStrength, domain.ArmAccuracy}
	corePitching = []domain.AttrID{domain.Velocity, domain.Movement, domain.Control}
)

// asPlayed sums a season's lineups as the game sees them: position
// players' core hitting and fielding, pitchers' core pitching.
type asPlayed struct {
	hit, field, pitch float64
	batters, pitchers int
}

func mean(a domain.Attributes, ids []domain.AttrID) float64 {
	sum := 0
	for _, id := range ids {
		sum += a.Get(id)
	}
	return float64(sum) / float64(len(ids))
}

func (p *asPlayed) add(ts engine.TeamSnapshot) {
	for _, slot := range ts.Lineup() {
		pl, ok := ts.Players[slot.PlayerID]
		if !ok {
			continue
		}
		if slot.Position == domain.PosP {
			p.pitch += mean(pl.Attrs, corePitching)
			p.pitchers++
			continue
		}
		p.hit += mean(pl.Attrs, coreHitting)
		p.field += mean(pl.Attrs, coreFielding)
		p.batters++
	}
}

func (p asPlayed) means() (hit, field, pitch float64) {
	if p.batters > 0 {
		hit, field = p.hit/float64(p.batters), p.field/float64(p.batters)
	}
	if p.pitchers > 0 {
		pitch = p.pitch / float64(p.pitchers)
	}
	return hit, field, pitch
}

// quality is a team's mean visible overall as the game sees its nine
// (gear included: the setup's players carry their effective attributes).
func (d *driver) quality(ts engine.TeamSnapshot) float64 {
	sum := 0
	for _, id := range slices.Sorted(maps.Keys(ts.Players)) {
		sum += ratings.Derive(d.env.Weights, ts.Players[id]).Overall
	}
	if len(ts.Players) == 0 {
		return 0
	}
	return float64(sum) / float64(len(ts.Players))
}

// playDay plays the game-day's games on the workers.
func (d *driver) playDay(ctx context.Context, preps []games.Prepared) []played {
	out := make([]played, len(preps))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(d.opts.Workers, len(preps)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i] = play(preps[i])
			}
		}()
	}
	for i := range preps {
		if ctx.Err() != nil {
			out[i].err = ctx.Err()
			continue
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}

// play runs one game to its end, observing every event. A panic is an
// engine error.
func play(p games.Prepared) (res played) {
	defer func() {
		if r := recover(); r != nil {
			res.err = fmt.Errorf("panic: %v", r)
		}
	}()
	holders := teamHooks(p)
	res.ta = map[grantKey]*grantStats{}
	stats := func(k grantKey) *grantStats {
		s := res.ta[k]
		if s == nil {
			s = &grantStats{}
			res.ta[k] = s
		}
		return s
	}
	for id, teams := range holders {
		for _, t := range teams {
			stats(grantKey{ability: id, team: t}).games = 1
		}
	}
	g, err := engine.New(p.Setup)
	if err != nil {
		res.err = err
		return res
	}
	for {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			return res
		}
		if err != nil {
			res.err = err
			return res
		}
		for _, ev := range evs {
			res.acc.Observe(ev)
			for _, tag := range ev.Tags {
				if id, ok := strings.CutPrefix(tag, "team_active:"); ok {
					for _, t := range holders[id] {
						stats(grantKey{ability: id, team: t}).triggers++
					}
				}
			}
			if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == "team_ability_active" {
				if a, err := events.ParseTeamAbilityActive(c); err == nil {
					stats(grantKey{ability: a.AbilityID, team: string(a.TeamID)}).announced++
				}
			}
		}
		res.events = append(res.events, evs...)
	}
}

// teamHooks maps each team ability planned into the game to the teams
// holding it (hook IDs team:<ability>:<team>, teamabilities.HookID). A
// modifier's team_active:<id> tag doesn't say whose it is, so when both
// teams hold the same ability a trigger counts for both.
func teamHooks(p games.Prepared) map[string][]string {
	out := map[string][]string{}
	for _, h := range p.Manifest.Hooks {
		rest, ok := strings.CutPrefix(h.ID, "team:")
		if !ok {
			continue
		}
		id, team, ok := strings.Cut(rest, ":")
		if ok {
			out[id] = append(out[id], team)
		}
	}
	return out
}
