package domain

import (
	"errors"
	"fmt"
)

// lineupPositions are the positions a lineup must cover, once each. There is
// the pitcher bats.
var lineupPositions = []Position{PosP, PosC, Pos1B, Pos2B, Pos3B, PosSS, PosLF, PosCF, PosRF}

// Validate reports every rule the player breaks.
func (p Player) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if p.ID == "" {
		add("missing id")
	}
	if p.Bats != HandL && p.Bats != HandR && p.Bats != HandS {
		add("bats: invalid hand %q", p.Bats)
	}
	if p.Throws != HandL && p.Throws != HandR {
		add("throws: invalid hand %q", p.Throws)
	}
	if len(p.Positions) == 0 {
		add("no positions")
	}
	for _, r := range p.Positions {
		if r.Position == PosUnknown || int(r.Position) >= len(positionNames) {
			add("positions: invalid position %d", r.Position)
		}
		if r.Proficiency < 1 || r.Proficiency > 100 {
			add("positions: %s proficiency %d, want 1..100", r.Position, r.Proficiency)
		}
	}
	if err := p.Attrs.Validate(); err != nil {
		errs = append(errs, err)
	}
	if p.CanPitch() && len(p.Pitches) == 0 {
		add("pitcher has no pitches")
	}
	for _, pt := range p.Pitches {
		if pt.Kind == PitchUnknown || int(pt.Kind) >= len(pitchKindNames) {
			add("pitches: invalid kind %d", pt.Kind)
		}
		if pt.Grade < 1 || pt.Grade > 100 {
			add("pitches: %s grade %d, want 1..100", pt.Kind, pt.Grade)
		}
		if pt.Usage <= 0 {
			add("pitches: %s usage %g, want > 0", pt.Kind, pt.Usage)
		}
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("player %s: %w", p.ID, err)
	}
	return nil
}

// Validate reports every rule the team breaks. It checks references between
// the team's lists; players themselves are validated separately.
func (t Team) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	onRoster := make(map[PlayerID]struct{}, len(t.Roster)) // a set
	for _, id := range t.Roster {
		if _, dup := onRoster[id]; dup {
			add("roster: duplicate player %s", id)
		}
		onRoster[id] = struct{}{}
	}
	if len(t.Roster) != RosterSize {
		add("roster: %d players, want %d", len(t.Roster), RosterSize)
	}
	checkRef := func(where string, id PlayerID) {
		if _, ok := onRoster[id]; !ok {
			add("%s: player %q not on roster", where, id)
		}
	}

	seenPlayer := map[PlayerID]bool{}
	seenPos := map[Position]bool{}
	for i, s := range t.Lineup {
		where := fmt.Sprintf("lineup slot %d", i+1)
		checkRef(where, s.PlayerID)
		if seenPlayer[s.PlayerID] {
			add("%s: player %s listed twice", where, s.PlayerID)
		}
		if seenPos[s.Position] {
			add("%s: position %s listed twice", where, s.Position)
		}
		seenPlayer[s.PlayerID] = true
		seenPos[s.Position] = true
	}
	for _, pos := range lineupPositions {
		if !seenPos[pos] {
			add("lineup: no player at %s", pos)
		}
	}

	if err := t.Park.Dimensions.Validate(); err != nil {
		add("park %s: %v", t.Park.Name, err)
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("team %s: %w", t.ID, err)
	}
	return nil
}
