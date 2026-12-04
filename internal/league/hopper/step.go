package hopper

import (
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
)

// Step is the Hopper reset (E22.1) as the Reveal's last step
// (offseason.HopperStep): every team with three crowns sends its nine into
// the pool, their gear to the Lost & Found, and gets nine arrivals from the
// Hopper Draw, each at the departing player's batting-order slot and
// position. It changes the league in memory and returns the ledger rows;
// the Revealer saves both (store.SaveOffseasonLeague, store.SaveHopper).
type Step struct {
	Crowns       map[domain.TeamID]int // every team's crowns now (after the close)
	Pool         []PoolEntry           // the pool before this Reveal
	ReturnChance float64               // season N's hopper.returnChance
	Gen          Generate
}

var _ offseason.HopperStep = (*Step)(nil)

// SourceHopper is a Hopper move's source on gear (the piece's source and
// gear_events.source) and on new players' abilities' meta.
const SourceHopper = "hopper"

// Hoppered lists the teams with Crowns or more crowns, sorted: they skip
// their item and Settlement.
func (s *Step) Hoppered(c *offseason.Context) []domain.TeamID {
	var out []domain.TeamID
	for _, t := range c.League.Teams {
		if s.Crowns[t.ID] >= Crowns {
			out = append(out, t.ID)
		}
	}
	return out
}

// Apply resets each team, in order, and returns its rows: hopper_reset,
// then a hopper_out per departing player (batting order) with the gear
// rows of the pieces they held, then a hopper_in per arrival. Every row
// carries the team's ID.
func (s *Step) Apply(c *offseason.Context, teams []domain.TeamID, _ *rand.Rand) ([]offseason.Change, error) {
	var all []offseason.Change
	for _, id := range teams {
		changes, err := s.reset(c, id)
		if err != nil {
			return nil, err
		}
		all = append(all, changes...)
	}
	return all, nil
}

func ids(lineup [domain.LineupSize]domain.LineupSlot) []any {
	out := make([]any, len(lineup))
	for i, sl := range lineup {
		out[i] = string(sl.PlayerID)
	}
	return out
}

func (s *Step) reset(c *offseason.Context, id domain.TeamID) ([]offseason.Change, error) {
	t := c.League.Team(id)
	before := t.Lineup
	var slots []Slot
	for i, sl := range before {
		slots = append(slots, Slot{TeamID: id, Order: i + 1, Position: sl.Position})
	}
	arrivals, err := Draw(c.Seed, c.SeasonNumber, s.ReturnChance, slots, s.Pool, s.Gen)
	if err != nil {
		return nil, err
	}

	var outs, gearRows, ins []offseason.Change
	for i, sl := range before {
		outs = append(outs, offseason.Change{Kind: offseason.ChangeHopperOut, TeamID: id, PlayerID: sl.PlayerID,
			Before: offseason.Snapshot{Extra: map[string]any{"teamId": string(id), "order": i + 1, "position": sl.Position.String()}},
			After:  offseason.Snapshot{Extra: map[string]any{"pool": true}}})
		if c.HasGear() {
			for _, p := range c.League.Gear.Held(sl.PlayerID) {
				snap := c.Snap(p)
				p.Holder, p.Source, p.AcquiredSeason = "", SourceHopper, c.SeasonNumber
				ch := c.RecordGear(snap, p, gear.EventLost, sl.PlayerID, SourceHopper)
				ch.TeamID = id
				gearRows = append(gearRows, ch)
			}
		}
		if p := c.League.Player(sl.PlayerID); p != nil {
			p.TeamID = "" // in the pool: on no roster
		}
	}

	for i, a := range arrivals {
		p := &offseason.Player{Player: a.Player, TeamID: id, Dirty: true}
		after := map[string]any{"teamId": string(id), "order": i + 1, "position": a.Slot.Position.String(), "source": "generated"}
		if a.FromPool != nil {
			p.Generated, p.AbilityMeta = a.FromPool.Generated, slices.Clone(a.FromPool.AbilityMeta)
			after["source"] = "pool"
			after["lastTeamId"] = string(a.FromPool.LeftTeamID)
			after["lastSeasonNumber"] = a.FromPool.EnteredSeason
		} else {
			p.Generated = a.Player.Attrs
			for range a.Player.Abilities {
				p.AbilityMeta = append(p.AbilityMeta, offseason.AbilityMeta{AcquiredSeason: c.SeasonNumber, Source: offseason.SourceGenerated})
			}
		}
		c.League.Players[a.Player.ID] = p
		ins = append(ins, offseason.Change{Kind: offseason.ChangeHopperIn, TeamID: id, PlayerID: a.Player.ID,
			After: offseason.Snapshot{Extra: after}})
		old := t.Lineup[i].PlayerID
		t.Lineup[i].PlayerID = a.Player.ID
		if k := slices.Index(t.Roster, old); k >= 0 {
			t.Roster[k] = a.Player.ID
		}
	}
	t.Dirty, t.RosterChanged = true, true

	reset := offseason.Change{Kind: offseason.ChangeHopperReset, TeamID: id,
		Before: offseason.Snapshot{Extra: map[string]any{"crowns": s.Crowns[id], "players": ids(before)}},
		After:  offseason.Snapshot{Extra: map[string]any{"crowns": 0, "players": ids(t.Lineup)}}}
	out := append([]offseason.Change{reset}, outs...)
	out = append(out, gearRows...)
	return append(out, ins...), nil
}
