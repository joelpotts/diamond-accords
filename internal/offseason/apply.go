package offseason

import (
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
)

// The mutation helpers: each checks its cap, changes the league, marks the
// player or team Dirty, and returns one Change with Before and After
// filled. The Reveal (E19.6) fills Source, ItemID, TeamID and Seq.

// AttrAdd raises one attribute.
type AttrAdd struct {
	Attr   domain.AttrID
	Amount int // > 0
}

// AttrValue sets one attribute.
type AttrValue struct {
	Attr  domain.AttrID
	Value int
}

func (c *Context) visible(p *Player) *ratings.Visible {
	v := ratings.Derive(c.Weights, p.Player)
	return &v
}

func (c *Context) player(id domain.PlayerID) (*Player, error) {
	p := c.League.Player(id)
	if p == nil {
		return nil, fmt.Errorf("%w: unknown player %s", ErrNoTarget, id)
	}
	return p, nil
}

// Raise adds each amount, clamped to the player's Headroom (never above
// min(Generated + growth cap, max), never lowering). ok is false, and
// nothing changes, when every attribute is already at its cap.
func (c *Context) Raise(id domain.PlayerID, adds []AttrAdd) (Change, bool) {
	p := c.League.Player(id)
	if p == nil {
		return Change{}, false
	}
	before, after := map[string]int{}, map[string]int{}
	vis := c.visible(p)
	for _, a := range adds {
		amt := min(max(a.Amount, 0), c.Headroom(id, a.Attr))
		if amt == 0 {
			continue
		}
		key := a.Attr.String()
		if _, seen := before[key]; !seen {
			before[key] = p.Attrs.Get(a.Attr)
		}
		p.Attrs.Set(a.Attr, p.Attrs.Get(a.Attr)+amt)
		after[key] = p.Attrs.Get(a.Attr)
	}
	if len(after) == 0 {
		return Change{}, false
	}
	p.Dirty = true
	return Change{Kind: ChangeAttributes, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}},
		Before: Snapshot{Attrs: before, Visible: vis}, After: Snapshot{Attrs: after, Visible: c.visible(p)}}, true
}

// SetAttrs sets values (copies and swaps, E19.5 and E21.2). capped applies
// the growth cap (the receiver), but never lowers a value already above
// it; the other side of a swap is uncapped. A player on the receiving team
// whose value would drop returns ErrNotABoon, and nothing changes. Values
// that don't change are left out; ErrNoTarget if none changes.
func (c *Context) SetAttrs(id domain.PlayerID, vals []AttrValue, capped bool, receiver domain.TeamID) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	next := p.Attrs
	for _, v := range vals {
		val := v.Attr.Def().Clamp(v.Value)
		cur := p.Attrs.Get(v.Attr)
		if capped {
			val = min(val, max(c.Ceiling(id, v.Attr), cur))
		}
		if p.TeamID == receiver && val < cur {
			return Change{}, fmt.Errorf("%w: %s %s %d -> %d", ErrNotABoon, id, v.Attr, cur, val)
		}
		next.Set(v.Attr, val)
	}
	before, after := map[string]int{}, map[string]int{}
	for _, v := range vals {
		if b, a := p.Attrs.Get(v.Attr), next.Get(v.Attr); b != a {
			before[v.Attr.String()], after[v.Attr.String()] = b, a
		}
	}
	if len(after) == 0 {
		return Change{}, fmt.Errorf("%w: nothing changes for %s", ErrNoTarget, id)
	}
	vis := c.visible(p)
	p.Attrs, p.Dirty = next, true
	return Change{Kind: ChangeAttributes, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}},
		Before: Snapshot{Attrs: before, Visible: vis}, After: Snapshot{Attrs: after, Visible: c.visible(p)}}, nil
}

func abilityIDs(p *Player) []string {
	out := make([]string, len(p.Abilities))
	for i, a := range p.Abilities {
		out[i] = a.ID
	}
	return out
}

// GiveAbility adds an ability from c.Abilities (never a negative one),
// gained in this season's offseason from source (an item ID). At the cap
// it first forgets the oldest: lowest AcquiredSeason, then lowest slot;
// Targets.Params then carries {"forgot": "<id>"}.
func (c *Context) GiveAbility(id domain.PlayerID, abilityID, source string) (Change, error) {
	return c.GiveAbilityRef(id, domain.AbilityRef{ID: abilityID}, source)
}

// GiveAbilityRef is GiveAbility with the ability's params (Heirloom copies
// its holder's, E19.3); they're cloned.
func (c *Context) GiveAbilityRef(id domain.PlayerID, ref domain.AbilityRef, source string) (Change, error) {
	abilityID := ref.ID
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	info, ok := c.Abilities.Info(abilityID)
	if !ok {
		return Change{}, fmt.Errorf("%w: unknown ability %q", ErrNoTarget, abilityID)
	}
	if info.Polarity == "negative" {
		return Change{}, fmt.Errorf("%w: %s is a negative ability", ErrNotABoon, abilityID)
	}
	if slices.ContainsFunc(p.Abilities, func(a domain.AbilityRef) bool { return a.ID == abilityID }) {
		return Change{}, fmt.Errorf("%w: %s has %s", ErrAbilityHeld, id, abilityID)
	}
	before := abilityIDs(p)
	t := Targets{Players: []domain.PlayerID{id}, Ability: abilityID}
	for len(p.Abilities) >= c.Caps.Abilities && len(p.Abilities) > 0 {
		oldest := 0
		for i, m := range p.AbilityMeta {
			if m.AcquiredSeason < p.AbilityMeta[oldest].AcquiredSeason {
				oldest = i
			}
		}
		t.Params = map[string]any{"forgot": p.Abilities[oldest].ID}
		p.Abilities = slices.Delete(p.Abilities, oldest, oldest+1)
		p.AbilityMeta = slices.Delete(p.AbilityMeta, oldest, oldest+1)
	}
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: abilityID, Params: maps.Clone(ref.Params)})
	p.AbilityMeta = append(p.AbilityMeta, AbilityMeta{AcquiredSeason: c.SeasonNumber, Source: source})
	p.Dirty = true
	return Change{Kind: ChangeAbility, PlayerID: id, Targets: t,
		Before: Snapshot{Abilities: before}, After: Snapshot{Abilities: abilityIDs(p)}}, nil
}

// AddPitch adds a pitch kind the player lacks (ErrPitchCap at the cap),
// last. Its usage is the mean of the existing pitches' (E19.4; 1 for a
// first pitch) and every usage is then divided by the new total, so they
// sum to 1 again; pt.Usage is ignored.
func (c *Context) AddPitch(id domain.PlayerID, pt domain.PitchType) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	if slices.ContainsFunc(p.Pitches, func(x domain.PitchType) bool { return x.Kind == pt.Kind }) {
		return Change{}, fmt.Errorf("%w: %s already throws a %s", ErrNoTarget, id, pt.Kind)
	}
	if len(p.Pitches) >= c.Caps.Pitches {
		return Change{}, fmt.Errorf("%w: %s throws %d pitches", ErrPitchCap, id, len(p.Pitches))
	}
	before, vis := slices.Clone(p.Pitches), c.visible(p)
	pt.Usage = 1
	if n := len(p.Pitches); n > 0 {
		var sum float64
		for _, x := range p.Pitches {
			sum += x.Usage
		}
		pt.Usage = sum / float64(n)
	}
	p.Pitches = append(p.Pitches, pt)
	var total float64
	for _, x := range p.Pitches {
		total += x.Usage
	}
	for i := range p.Pitches {
		p.Pitches[i].Usage /= total
	}
	p.Dirty = true
	return Change{Kind: ChangePitch, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}, Pitch: pt.Kind.String()},
		Before: Snapshot{Pitches: before, Visible: vis}, After: Snapshot{Pitches: slices.Clone(p.Pitches), Visible: c.visible(p)}}, nil
}

// SetPitchGrade raises one pitch's grade, clamped to 100; it never lowers
// it (ErrNoTarget when it wouldn't rise).
func (c *Context) SetPitchGrade(id domain.PlayerID, kind domain.PitchKind, grade int) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	i := slices.IndexFunc(p.Pitches, func(x domain.PitchType) bool { return x.Kind == kind })
	if i < 0 {
		return Change{}, fmt.Errorf("%w: %s doesn't throw a %s", ErrNoTarget, id, kind)
	}
	grade = min(grade, 100)
	if grade <= p.Pitches[i].Grade {
		return Change{}, fmt.Errorf("%w: %s's %s is already %d", ErrNoTarget, id, kind, p.Pitches[i].Grade)
	}
	before, vis := slices.Clone(p.Pitches), c.visible(p)
	p.Pitches[i].Grade = grade
	p.Dirty = true
	return Change{Kind: ChangePitch, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}, Pitch: kind.String()},
		Before: Snapshot{Pitches: before, Visible: vis}, After: Snapshot{Pitches: slices.Clone(p.Pitches), Visible: c.visible(p)}}, nil
}

// SetBats changes a player's batting hand.
func (c *Context) SetBats(id domain.PlayerID, bats domain.Hand) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	if bats == p.Bats || bats == domain.HandUnknown {
		return Change{}, fmt.Errorf("%w: %s already bats %s", ErrNoTarget, id, bats)
	}
	before := p.Bats.String()
	p.Bats, p.Dirty = bats, true
	return Change{Kind: ChangeBats, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}},
		Before: Snapshot{Bats: before}, After: Snapshot{Bats: bats.String()}}, nil
}

// SetPositions replaces a player's position ratings; the player must stay
// valid.
func (c *Context) SetPositions(id domain.PlayerID, pos []domain.PositionRating) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	next := p.Clone()
	next.Positions = slices.Clone(pos)
	if err := next.Validate(); err != nil {
		return Change{}, fmt.Errorf("offseason: positions of %s: %w", id, err)
	}
	before, vis := slices.Clone(p.Positions), c.visible(p)
	p.Positions, p.Dirty = next.Positions, true
	return Change{Kind: ChangePositions, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}},
		Before: Snapshot{Positions: before, Visible: vis}, After: Snapshot{Positions: slices.Clone(p.Positions), Visible: c.visible(p)}}, nil
}

// SetRole replaces a player's positions and, when pitches isn't nil, their
// repertoire, in one step (a position player taking the mound needs both
// at once to stay valid: E19.4's Mound Audition). Kind positions, with
// the pitches in Before/After when they changed. At most Caps.Pitches.
func (c *Context) SetRole(id domain.PlayerID, pos []domain.PositionRating, pitches []domain.PitchType) (Change, error) {
	p, err := c.player(id)
	if err != nil {
		return Change{}, err
	}
	next := p.Clone()
	next.Positions = slices.Clone(pos)
	if pitches != nil {
		next.Pitches = slices.Clone(pitches)
	}
	if len(next.Pitches) > c.Caps.Pitches {
		return Change{}, fmt.Errorf("%w: %s would throw %d pitches", ErrPitchCap, id, len(next.Pitches))
	}
	if err := next.Validate(); err != nil {
		return Change{}, fmt.Errorf("offseason: role of %s: %w", id, err)
	}
	before := Snapshot{Positions: slices.Clone(p.Positions), Visible: c.visible(p)}
	after := Snapshot{Positions: slices.Clone(next.Positions)}
	if pitches != nil {
		before.Pitches, after.Pitches = slices.Clone(p.Pitches), slices.Clone(next.Pitches)
	}
	p.Positions, p.Pitches, p.Dirty = next.Positions, next.Pitches, true
	after.Visible = c.visible(p)
	return Change{Kind: ChangePositions, PlayerID: id, Targets: Targets{Players: []domain.PlayerID{id}}, Before: before, After: after}, nil
}

// SetLineup replaces a team's batting order (the same nine players); the
// team must stay valid.
func (c *Context) SetLineup(team domain.TeamID, lineup [domain.LineupSize]domain.LineupSlot) (Change, error) {
	t := c.League.Team(team)
	if t == nil {
		return Change{}, fmt.Errorf("%w: unknown team %s", ErrNoTarget, team)
	}
	same := func(a, b [domain.LineupSize]domain.LineupSlot) bool {
		x, y := make([]domain.PlayerID, 0, len(a)), make([]domain.PlayerID, 0, len(b))
		for i := range a {
			x, y = append(x, a[i].PlayerID), append(y, b[i].PlayerID)
		}
		slices.Sort(x)
		slices.Sort(y)
		return slices.Equal(x, y)
	}
	if !same(t.Lineup, lineup) {
		return Change{}, fmt.Errorf("offseason: lineup of %s: not the same nine players", team)
	}
	if lineup == t.Lineup {
		return Change{}, fmt.Errorf("%w: %s's lineup doesn't change", ErrNoTarget, team)
	}
	next := t.Clone()
	next.Lineup = lineup
	if err := next.Validate(); err != nil {
		return Change{}, fmt.Errorf("offseason: lineup of %s: %w", team, err)
	}
	before := slices.Clone(t.Lineup[:])
	t.Lineup, t.Dirty = lineup, true
	return Change{Kind: ChangeLineup, Before: Snapshot{Lineup: before}, After: Snapshot{Lineup: slices.Clone(t.Lineup[:])}}, nil
}
