package items

import (
	"errors"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/offseason"
)

// Mound Audition (M5 plan §8.3, E19.4): the position player with the best
// pitching arm takes the mound with a new repertoire; the pitcher takes
// their place in the field. Only when the newcomer rates higher.
func init() {
	offseason.Register(moundAudition{offseason.Base{M: offseason.Meta{
		ID: "mound_audition", Name: "Mound Audition",
		Description: "The position player with the best pitching arm takes the mound, with a new repertoire. The pitcher takes their place in the field.",
		Kind:        offseason.KindRole, Tags: []string{"pitching"},
		Faction: "NovaCast", Origin: "A NovaCast talent show with one judge, one mound and no rehearsal.",
		Version: 1,
	}}})
}

type moundAudition struct{ offseason.Base }

// auditionRepertoire is a position player's own repertoire if they have
// one, else one generated from a stream keyed on the season seed and the
// player (not the item's stream), so the Audit and the Reveal agree.
func auditionRepertoire(c *offseason.Context, id domain.PlayerID) []domain.PitchType {
	if p := c.League.Player(id); len(p.Pitches) > 0 {
		return append([]domain.PitchType(nil), p.Pitches...)
	}
	return gen.Repertoire(rng.New(c.Seed).Stream("item:mound_audition:repertoire:"+string(id)), gen.ModeNormal)
}

// audition is the best position player, their repertoire and rating, and
// whether they out-rate the pitcher: highest rating, then Control, then
// the earlier batting slot. No randomness.
func audition(c *offseason.Context, team domain.TeamID) (best domain.PlayerID, rep []domain.PitchType, ok bool) {
	pitcher := pitcherOf(c, team)
	if pitcher == "" {
		return "", nil, false
	}
	score, control := -1, -1
	for _, id := range c.Members(team, offseason.AmongPosition) { // batting order: earlier wins ties
		r := auditionRepertoire(c, id)
		s, ctl := pitchingWith(c, id, r), c.League.Player(id).Attrs.Get(domain.Control)
		if s > score || s == score && ctl > control {
			best, rep, score, control = id, r, s, ctl
		}
	}
	own := pitchingWith(c, pitcher, c.League.Player(pitcher).Pitches)
	return best, rep, best != "" && score > own
}

func (moundAudition) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, ok := audition(c, team)
	return ok
}

func (moundAudition) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	best, _, ok := audition(c, team)
	if !ok {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: []domain.PlayerID{best, pitcherOf(c, team)}}, nil
}

func (moundAudition) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	best, rep, ok := audition(c, team)
	if !ok || len(t.Players) != 2 || t.Players[0] != best || t.Players[1] != pitcherOf(c, team) {
		return nil, offseason.ErrNoTarget
	}
	old := t.Players[1]
	tm := c.League.Team(team)
	newPos := tm.Lineup[slotOf(tm, best)].Position
	lineup := swapPositions(tm, best, old)
	up, err := c.SetRole(best, []domain.PositionRating{{Position: domain.PosP, Proficiency: proficiency(c.League.Player(best))}}, rep)
	if err != nil {
		return nil, noTarget(err)
	}
	down, err := c.SetRole(old, []domain.PositionRating{{Position: newPos, Proficiency: proficiency(c.League.Player(old))}}, nil)
	if err != nil {
		return nil, err
	}
	l, err := c.SetLineup(team, lineup)
	if err != nil {
		return nil, err
	}
	return []offseason.Change{up, down, l}, nil
}

// noTarget turns a cap error into ErrNoTarget, so the Reveal falls back
// instead of aborting.
func noTarget(err error) error {
	if errors.Is(err, offseason.ErrPitchCap) {
		return offseason.ErrNoTarget
	}
	return err
}
