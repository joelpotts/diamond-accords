package items

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/offseason"
)

// Shared helpers of the role, lineup and pitch items (E19.4).

// fieldingAt is the player's visible fielding if they played pos with
// their own proficiency (E19.4 rule 1.3).
func fieldingAt(c *offseason.Context, id domain.PlayerID, pos domain.Position) int {
	p := c.League.Player(id)
	x := p.Clone()
	x.Positions = []domain.PositionRating{{Position: pos, Proficiency: proficiency(p)}}
	return ratings.Derive(c.Weights, x).Fielding
}

// pitchingWith is the player's visible pitching rating with repertoire r.
func pitchingWith(c *offseason.Context, id domain.PlayerID, r []domain.PitchType) int {
	x := c.League.Player(id).Clone()
	x.Pitches = r
	return ratings.Derive(c.Weights, x).Pitching
}

// proficiency is the player's own (the generator gives one position; a
// player who changes position keeps it).
func proficiency(p *offseason.Player) int {
	if len(p.Positions) == 0 {
		return 50
	}
	return p.Positions[0].Proficiency
}

// slotOf is the player's 0-based batting slot, -1 if not in the lineup.
func slotOf(t *offseason.Team, id domain.PlayerID) int {
	for i, s := range t.Lineup {
		if s.PlayerID == id {
			return i
		}
	}
	return -1
}

// swapPositions is t's lineup with a and b's positions exchanged and
// everyone in the same batting slot.
func swapPositions(t *offseason.Team, a, b domain.PlayerID) [domain.LineupSize]domain.LineupSlot {
	l := t.Lineup
	i, j := slotOf(t, a), slotOf(t, b)
	l[i].Position, l[j].Position = l[j].Position, l[i].Position
	return l
}

// pitcherOf is the team's lineup pitcher, or "".
func pitcherOf(c *offseason.Context, team domain.TeamID) domain.PlayerID {
	if ps := c.Members(team, offseason.AmongPitcher); len(ps) > 0 {
		return ps[0]
	}
	return ""
}

// stat is the player's season line (zero when they have none).
func stat(c *offseason.Context, id domain.PlayerID) offseason.PlayerStats {
	if c.Stats != nil {
		if s := c.Stats.Player(id); s != nil {
			return *s
		}
	}
	return offseason.PlayerStats{PlayerID: id}
}

// number reads a Targets.Params number (an int before JSON, a float64
// after).
func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}
