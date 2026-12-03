// Package offseasontest builds offseason fixtures without the database or
// content/ (like enginetest): a seeded league, plausible season stats, a
// Context, and Apply, which runs one item the way the Reveal will and
// checks the invariants every item must keep. It is pure.
package offseasontest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code" // the shipped code abilities
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/offseason"
)

// League builds an n-team league (teams T01..Tnn) from enginetest.Team,
// with attributes drawn from a seeded stream (20-80, platoon attributes
// -5..5), Generated equal to them, and FinalRank 1..n in team order.
func League(seed uint64, n int) *offseason.League {
	r := rng.New(seed).Stream("offseasontest.league")
	l := &offseason.League{Players: map[domain.PlayerID]*offseason.Player{}}
	for i := range n {
		id := domain.TeamID(fmt.Sprintf("T%02d", i+1))
		team, players := enginetest.Team(id, fmt.Sprintf("t%02dp", i+1))
		l.Teams = append(l.Teams, &offseason.Team{Team: team, FinalRank: i + 1})
		for _, p := range players {
			for _, d := range domain.AllAttrs() {
				if d.Min < 0 {
					p.Attrs.Set(d.ID, r.IntN(11)-5)
				} else {
					p.Attrs.Set(d.ID, 20+r.IntN(61))
				}
			}
			l.Players[p.ID] = &offseason.Player{Player: p, TeamID: id, Generated: p.Attrs}
		}
	}
	return l
}

// Stats builds plausible season stats for l (seeded): batting and
// pitching lines, standings matching FinalRank, the E18.1 counters.
func Stats(l *offseason.League, seed uint64) *offseason.SeasonStats {
	r := rng.New(seed).Stream("offseasontest.stats")
	s := &offseason.SeasonStats{SeasonID: "S"}
	n := len(l.Teams)
	for _, t := range l.Teams {
		w := 60 + 2*(n-t.FinalRank)
		ts := offseason.TeamStats{TeamID: t.ID, W: w, L: 120 - w, RS: 400 + r.IntN(200), RA: 400 + r.IntN(200),
			Errors: r.IntN(80), DPTurned: r.IntN(120), BestWinStreak: 1 + r.IntN(10), WorstLossStreak: 1 + r.IntN(10)}
		for _, slot := range t.Lineup {
			pa := 380 + r.IntN(100)
			bb, hbp, sf := r.IntN(50), r.IntN(8), r.IntN(6)
			ab := pa - bb - hbp - sf
			h := ab * (180 + r.IntN(150)) / 1000
			p := offseason.PlayerStats{PlayerID: slot.PlayerID, TeamID: t.ID, G: 114, PA: pa, AB: ab, H: h,
				D2B: h / 5, D3B: r.IntN(5), HR: r.IntN(30), RBI: r.IntN(90), R: r.IntN(90), BB: bb, SO: r.IntN(130),
				HBP: hbp, SB: r.IntN(20), CS: r.IntN(8), SF: sf, LOB: r.IntN(200), PitchesSeen: pa * 4, Fouls: r.IntN(300),
				WTFlyouts: r.IntN(10), HRLongFt: 330 + r.IntN(120), Errors: r.IntN(15), RBIOneRun: r.IntN(20)}
			// A hash, not the stream: an extra draw would move every later stat.
			p.Chances = 100 + int(rng.Hash64(seed, "offseasontest.chances", string(slot.PlayerID))%300)
			if slot.Position == domain.PosP {
				p.Outs, p.PitchSO, p.PitchBB, p.PitchHR, p.Pitches = 2700+r.IntN(300), 500+r.IntN(300), 200+r.IntN(100), 80+r.IntN(60), 15000
			}
			s.Players = append(s.Players, p)
			ts.AB, ts.H, ts.HR, ts.BB, ts.SO = ts.AB+p.AB, ts.H+p.H, ts.HR+p.HR, ts.BB+p.BB, ts.SO+p.SO
		}
		s.Teams = append(s.Teams, ts)
	}
	slices.SortFunc(s.Players, func(a, b offseason.PlayerStats) int {
		return cmp.Or(cmp.Compare(a.PlayerID, b.PlayerID), cmp.Compare(a.TeamID, b.TeamID))
	})
	return s
}

// Weights are the visible-rating weights from the embedded config/ratings.yaml.
func Weights(t testing.TB) ratings.Weights {
	t.Helper()
	w, err := ratings.ParseWeights(configfiles.RatingsYAML)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// Context is a Context over League(seed, n) and its Stats, season 1, with
// DefaultCaps, the embedded weights and the code abilities' registry.
func Context(t testing.TB, seed uint64, n int) *offseason.Context {
	t.Helper()
	c, err := NewContext(seed, n)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// NewContext is Context for tools (simcli items).
func NewContext(seed uint64, n int) (*offseason.Context, error) {
	reg, err := abilities.NewRegistry(nil)
	if err != nil {
		return nil, err
	}
	w, err := ratings.ParseWeights(configfiles.RatingsYAML)
	if err != nil {
		return nil, err
	}
	l := League(seed, n)
	st := Stats(l, seed)
	if err := st.Check(); err != nil {
		return nil, err
	}
	return &offseason.Context{Season: "S", SeasonNumber: 1, Seed: seed, League: l, Stats: st, Abilities: reg,
		Weights: w, Caps: offseason.DefaultCaps}, nil
}

// Stream is the stream the Reveal (E19.6) draws an item's targets from.
func Stream(c *offseason.Context, team domain.TeamID, item string) *rand.Rand {
	return offseason.ItemStream(c.Seed, team, item)
}

// Apply runs one item on team as the Reveal will (ChooseTargets with the
// item's stream, then Apply) and checks the invariants: an eligible item
// finds targets; ChooseTargets leaves the league unchanged; nothing on the
// receiving team goes down; raised attributes stay within
// min(Generated + 15, max) unless they were above before; at most 3
// abilities and 5 pitches; League.Validate passes; every Change has a
// valid kind and a Before different from its After. An item with no
// target returns nil.
func Apply(t testing.TB, c *offseason.Context, it offseason.Item, team domain.TeamID) []offseason.Change {
	t.Helper()
	id := it.Meta().ID
	eligible := it.Eligible(c, team)
	before := encode(t, c.League)
	targets, err := it.ChooseTargets(c, team, Stream(c, team, id))
	if after := encode(t, c.League); !bytes.Equal(before, after) {
		t.Fatalf("%s on %s: ChooseTargets changed the league", id, team)
	}
	if errors.Is(err, offseason.ErrNoTarget) {
		if eligible {
			t.Fatalf("%s on %s: eligible, but no target", id, team)
		}
		return nil
	}
	if err != nil {
		t.Fatalf("%s on %s: ChooseTargets: %v", id, team, err)
	}
	old := c.League.Clone()
	changes, err := it.Apply(c, team, targets)
	if errors.Is(err, offseason.ErrNoTarget) {
		return nil
	}
	if err != nil {
		t.Fatalf("%s on %s: Apply: %v", id, team, err)
	}
	for _, ch := range changes {
		if !ch.Kind.Valid() {
			t.Fatalf("%s on %s: change kind %q", id, team, ch.Kind)
		}
		if bytes.Equal(encode(t, ch.Before), encode(t, ch.After)) {
			t.Fatalf("%s on %s: a change whose before equals its after: %+v", id, team, ch)
		}
	}
	for _, pid := range old.Team(team).Roster {
		was, now := old.Player(pid), c.League.Player(pid)
		for _, d := range domain.AllAttrs() {
			b, a := was.Attrs.Get(d.ID), now.Attrs.Get(d.ID)
			if a < b {
				t.Fatalf("%s on %s: %s's %s went down, %d -> %d", id, team, pid, d.Key, b, a)
			}
			if ceil := min(was.Generated.Get(d.ID)+c.Caps.AttrGrowth, d.Max); a > b && a > ceil {
				t.Fatalf("%s on %s: %s's %s is %d, above its cap %d", id, team, pid, d.Key, a, ceil)
			}
		}
		for _, wp := range was.Pitches {
			i := slices.IndexFunc(now.Pitches, func(x domain.PitchType) bool { return x.Kind == wp.Kind })
			if i < 0 || now.Pitches[i].Grade < wp.Grade {
				t.Fatalf("%s on %s: %s's %s got worse or went", id, team, pid, wp.Kind)
			}
		}
	}
	if err := c.League.Validate(c.Caps); err != nil {
		t.Fatalf("%s on %s: %v", id, team, err)
	}
	return changes
}

func encode(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
