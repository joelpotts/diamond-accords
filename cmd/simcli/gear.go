package main

import (
	"fmt"
	"path/filepath"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
)

// fixtureGear gives a fixture league gear (E20.2), so simcli items and
// simcli offseason can show the gear items: content/gear, with starting
// gear drawn at a 30% rate from the league seed, every fourth piece left
// in the Lost & Found.
func fixtureGear(contentDir string, reg *abilities.Registry, c *offseason.Context) error {
	cat, err := gear.LoadDir(filepath.Join(contentDir, "gear"), gear.Options{Abilities: reg})
	if err != nil {
		return err
	}
	cfg := gear.DefaultConfig()
	cfg.StartingGear.Rate = 0.3
	teams := make([]domain.Team, len(c.League.Teams))
	for i, t := range c.League.Teams {
		teams[i] = t.Team
	}
	pieces, err := gear.Starting(cat, cfg, c.Seed, teams)
	if err != nil {
		return err
	}
	g := &offseason.GearState{Catalog: cat, Weights: cfg.RarityWeights, Pieces: map[string]*gear.Piece{}, Next: map[string]int{}}
	for i, np := range pieces {
		p := np.Piece
		if i%4 == 3 {
			p.Holder = ""
		}
		g.Pieces[p.Serial] = &p
		g.Next[p.TypeID] = max(g.Next[p.TypeID], p.Number+1)
	}
	c.League.Gear = g
	return nil
}

// gearLine describes a gear change: "made Arcade Paddle #0001 (to p_3)".
func gearLine(ch offseason.Change) string {
	s, ok := offseason.ParseGearSnapshot(ch.After)
	if !ok {
		return ""
	}
	to := s.HolderPlayer
	if to == "" {
		to = "the Lost & Found"
	}
	line := fmt.Sprintf("%s %s (%s, to %s)", s.Event, s.Name, s.Rarity, to)
	if ch.OtherTeamID != "" {
		line += " from " + string(ch.OtherTeamID)
	}
	return line
}
