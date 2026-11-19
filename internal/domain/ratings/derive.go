package ratings

import (
	"fmt"
	"math"
	"slices"

	"baseball-sim/internal/domain"
)

// Visible is the set of display-only ratings for one player, each 1-100.
// Zero means "not applicable" and is omitted from JSON.
type Visible struct {
	Batting       int                     `json:"batting"`
	Power         int                     `json:"power"`
	Running       int                     `json:"running"`
	Fielding      int                     `json:"fielding,omitempty"` // at primary position
	Catching      int                     `json:"catching,omitempty"` // catchers only
	Pitching      int                     `json:"pitching,omitempty"` // players with a repertoire only
	Stamina       int                     `json:"stamina"`
	Overall       int                     `json:"overall"`
	FieldingByPos map[domain.Position]int `json:"fieldingByPos,omitempty"`
}

// Derive computes a player's visible ratings. It is pure: the same weights
// and player always give the same result. w must have passed Validate.
func Derive(w Weights, p domain.Player) Visible {
	attr := func(key string) float64 {
		if key == BestPitchGrade {
			return float64(bestPitchGrade(p.Pitches))
		}
		d, ok := domain.AttrByKey(key)
		if !ok {
			panic(fmt.Sprintf("ratings: unknown input %q (were the weights validated?)", key))
		}
		return float64(p.Attrs.Get(d.ID))
	}

	v := Visible{
		Batting: toRating(w.Ratings[Batting].eval(attr)),
		Power:   toRating(w.Ratings[Power].eval(attr)),
		Running: toRating(w.Ratings[Running].eval(attr)),
		Stamina: toRating(w.Ratings[Stamina].eval(attr)),
	}
	if hasPosition(p, domain.PosC) {
		v.Catching = toRating(w.Ratings[Catching].eval(attr))
	}
	if len(p.Pitches) > 0 {
		v.Pitching = toRating(w.Ratings[Pitching].eval(attr))
	}

	for _, pr := range p.Positions {
		raw := w.fielding(pr.Position).eval(attr)
		scale := w.ProficiencyFloor + (1-w.ProficiencyFloor)*float64(pr.Proficiency)/100
		if v.FieldingByPos == nil {
			v.FieldingByPos = make(map[domain.Position]int, len(p.Positions))
		}
		v.FieldingByPos[pr.Position] = toRating(raw * scale)
	}

	if len(p.Positions) > 0 {
		primary := p.Positions[0].Position
		v.Fielding = v.FieldingByPos[primary]
		visible := map[string]int{
			Batting: v.Batting, Power: v.Power, Running: v.Running, Fielding: v.Fielding,
			Catching: v.Catching, Pitching: v.Pitching, Stamina: v.Stamina,
		}
		v.Overall = toRating(w.Overall[primary].eval(func(k string) float64 { return float64(visible[k]) }))
	}
	return v
}

// toRating rounds half away from zero and clamps to 1..100.
func toRating(x float64) int {
	return min(max(int(math.Round(x)), 1), 100)
}

func bestPitchGrade(pitches []domain.PitchType) int {
	best := 0
	for _, pt := range pitches {
		best = max(best, pt.Grade)
	}
	return best
}

func hasPosition(p domain.Player, pos domain.Position) bool {
	return slices.ContainsFunc(p.Positions, func(r domain.PositionRating) bool { return r.Position == pos })
}
