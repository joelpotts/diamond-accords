// Package enginetest has helpers for testing the engine without the real
// pitch and ball-in-play models: hand-built teams, a random stub resolver,
// a scripted resolver and the invariant checker. E2.9 builds on them.
package enginetest

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
)

// order is the batting order's positions: the pitcher bats ninth.
var order = []domain.Position{
	domain.PosCF, domain.PosSS, domain.Pos1B, domain.PosLF, domain.Pos3B,
	domain.PosRF, domain.Pos2B, domain.PosC, domain.PosP,
}

// Team builds a valid team with players <prefix>1..<prefix>9 batting in
// that order; <prefix>9 is the pitcher. Every attribute is average.
func Team(id domain.TeamID, prefix string) (domain.Team, []domain.Player) {
	t := domain.Team{ID: id, City: "Test", Name: string(id), Abbrev: string(id), Park: domain.Park{Name: string(id) + " Park"}}
	var players []domain.Player
	for i, pos := range order {
		p := domain.Player{
			ID:        domain.PlayerID(fmt.Sprintf("%s%d", prefix, i+1)),
			FirstName: "Test", LastName: fmt.Sprintf("%s%d", prefix, i+1),
			Bats: domain.HandR, Throws: domain.HandR,
			Positions: []domain.PositionRating{{Position: pos, Proficiency: 50}},
			Attrs:     domain.DefaultAttributes(),
			// The generator's average tendencies (gen.baseTraits).
			Traits: domain.Traits{PullPct: 0.40, GroundBallPct: 0.44, Aggressiveness: 0.50},
		}
		if pos == domain.PosP {
			p.Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 50, Usage: 1}}
		}
		players = append(players, p)
		t.Roster = append(t.Roster, p.ID)
		t.Lineup[i] = domain.LineupSlot{PlayerID: p.ID, Position: pos}
	}
	return t, players
}

// Setup is a valid game between "away" (a1..a9) and "home" (h1..h9) with
// the given resolvers, default rules and constants c.
func Setup(seed uint64, c engine.Constants, pitch engine.PitchResolver, bip engine.BIPResolver) engine.Setup {
	at, ap := Team("away", "a")
	ht, hp := Team("home", "h")
	away, err := engine.NewTeamSnapshot(at, ap)
	if err != nil {
		panic(err)
	}
	home, err := engine.NewTeamSnapshot(ht, hp)
	if err != nil {
		panic(err)
	}
	rules := engine.DefaultRules()
	rules.MaxInnings = 50
	return engine.Setup{
		GameID: fmt.Sprintf("test-%d", seed), Seed: seed, Away: away, Home: home, Rules: rules,
		Version: engine.Version(c), Constants: c, Pitch: pitch, BIP: bip,
	}
}
