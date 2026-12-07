package offseason

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// The Reveal (E19.6, M5 plan §2): Sunday's draw of one candidate per team
// and every change at once, from last place to the champion.

// TeamCandidates is one team's Saturday candidates, slot order.
type TeamCandidates struct {
	TeamID     domain.TeamID
	Candidates []Candidate // E18.4; empty for a team the Audit marked HopperCalls
}

// Draw is one team's Sunday draw.
type Draw struct {
	TeamID      domain.TeamID
	RevealOrder int    // 1 = last place ... n = champion
	FinalRank   int    // 1 = champion
	Slot        int    // the candidate drawn (its Candidate.Slot, 1..3); 0 when Hoppered
	ItemID      string // the drawn item; "" when Hoppered
	AppliedID   string // the item that changed something (a fallback may differ); "" when none did
	Hoppered    bool
}

// Fallback reports whether a candidate other than the drawn one applied.
func (d Draw) Fallback() bool { return d.AppliedID != "" && d.AppliedID != d.ItemID }

// TeamStep is an extra stage in each team's block (Settlements, team
// abilities).
type TeamStep interface {
	Name() string
	// Apply runs for team after its item; returning no changes is fine. It
	// sets Source and ItemID on its changes; the Reveal sets the rest.
	Apply(c *Context, team domain.TeamID, r *rand.Rand) ([]Change, error)
}

// Skipper is a TeamStep that records, for a Hoppered team it doesn't run
// for, why it skipped (E21.2: an upheld plaintiff's settlement_skipped
// row). The changes get the step's Source.
type Skipper interface {
	Skipped(c *Context, team domain.TeamID) []Change
}

// HopperStep is the Hopper (E22.1).
type HopperStep interface {
	// Hoppered lists the teams reset this Reveal, sorted; they skip their
	// item and Settlement.
	Hoppered(c *Context) []domain.TeamID
	// Apply resets them, after every team's block.
	Apply(c *Context, teams []domain.TeamID, r *rand.Rand) ([]Change, error)
}

// Steps are the Reveal's extension points; nil fields are no-ops.
type Steps struct {
	Settlement  TeamStep   // E21.2
	TeamAbility TeamStep   // E21.3-E21.5
	Hopper      HopperStep // E22.1
}

// RevealResult is everything the Reveal did.
type RevealResult struct {
	Draws   []Draw   // reveal order
	Changes []Change // Seq 1..len, in reveal order
}

// Stream names (M5 plan §3.3): one per team and stage, so a change in one
// team's block never moves another team's draws.
const (
	streamDraw        = "offseason.draw:"
	streamSettlement  = "offseason.settlement:"
	streamTeamAbility = "offseason.team_ability:"
	streamHopper      = "offseason.hopper"
)

// stream is a fresh named stream of seed: streams are memoized per RNG, so
// a new one per call keeps every block independent.
func stream(seed uint64, name string) *rand.Rand { return rng.New(seed).Stream(name) }

// DrawStream is the stream a team's Sunday draw comes from
// (offseason.draw:<team>): one IntN(len(candidates)).
func DrawStream(seed uint64, team domain.TeamID) *rand.Rand {
	return stream(seed, streamDraw+string(team))
}

// Reveal draws and applies every team's item, then the steps. cands must
// cover every team in c.League; FinalRanks must be 1..n with no repeats.
//
// Each team, last place first, gets a block: its item (unless Hoppered),
// its Settlement (unless Hoppered), its team ability. The item is drawn
// uniformly from its candidates; if the drawn one no longer applies
// (ineligible, or ErrNoTarget from ChooseTargets or Apply), the others are
// tried in slot order, and if none applies the block records one
// ChangeNone row for the drawn item. The draw is never redone. Then the
// Hopper resets the Hoppered teams (reveal order n+1). Any error other
// than ErrNoTarget aborts the Reveal: the caller rolls back.
func Reveal(c *Context, reg *Registry, cands []TeamCandidates, steps Steps) (RevealResult, error) {
	order, err := revealOrder(c.League, cands)
	if err != nil {
		return RevealResult{}, err
	}
	byTeam := make(map[domain.TeamID][]Candidate, len(cands))
	for _, tc := range cands {
		byTeam[tc.TeamID] = tc.Candidates
	}
	var hoppered []domain.TeamID
	if steps.Hopper != nil {
		hoppered = slices.Clone(steps.Hopper.Hoppered(c))
		slices.Sort(hoppered)
		for _, id := range hoppered {
			if c.League.Team(id) == nil {
				return RevealResult{}, fmt.Errorf("offseason: reveal: the Hopper names unknown team %s", id)
			}
		}
	}

	var res RevealResult
	for i, t := range order {
		d := Draw{TeamID: t.ID, RevealOrder: i + 1, FinalRank: t.FinalRank, Hoppered: slices.Contains(hoppered, t.ID)}
		var block []Change
		if !d.Hoppered {
			changes, err := revealItem(c, reg, &d, byTeam[t.ID])
			if err != nil {
				return RevealResult{}, err
			}
			block = append(block, changes...)
			if steps.Settlement != nil {
				changes, err := runStep(c, steps.Settlement, t.ID, streamSettlement, SourceSettlement)
				if err != nil {
					return RevealResult{}, err
				}
				block = append(block, changes...)
			}
		} else if sk, ok := steps.Settlement.(Skipper); ok {
			skipped := sk.Skipped(c, t.ID)
			for j := range skipped {
				skipped[j].Source = SourceSettlement
			}
			block = append(block, skipped...)
		}
		if steps.TeamAbility != nil {
			changes, err := runStep(c, steps.TeamAbility, t.ID, streamTeamAbility, SourceTeamAbility)
			if err != nil {
				return RevealResult{}, err
			}
			block = append(block, changes...)
		}
		for j := range block {
			block[j].RevealOrder = d.RevealOrder
			if block[j].TeamID == "" {
				block[j].TeamID = t.ID
			}
		}
		res.Draws = append(res.Draws, d)
		res.Changes = append(res.Changes, block...)
	}
	changes, err := applyHopper(c, steps.Hopper, hoppered, len(order)+1)
	if err != nil {
		return RevealResult{}, err
	}
	res.Changes = append(res.Changes, changes...)
	return finishReveal(c, res)
}

// RevealHopperOnly is a Reveal with nothing but the Hopper: no items,
// Settlements or team abilities, and no draws (E22.2's baseline,
// `simcli seasons --offseason off`). The Hopper resets the teams it names
// exactly as in Reveal, with the same stream and reveal order n+1, so a
// baseline run's resets are the full Reveal's. A nil step changes nothing.
func RevealHopperOnly(c *Context, h HopperStep) (RevealResult, error) {
	var hoppered []domain.TeamID
	if h != nil {
		hoppered = slices.Clone(h.Hoppered(c))
		slices.Sort(hoppered)
		for _, id := range hoppered {
			if c.League.Team(id) == nil {
				return RevealResult{}, fmt.Errorf("offseason: reveal: the Hopper names unknown team %s", id)
			}
		}
	}
	changes, err := applyHopper(c, h, hoppered, len(c.League.Teams)+1)
	if err != nil {
		return RevealResult{}, err
	}
	return finishReveal(c, RevealResult{Changes: changes})
}

// applyHopper resets the Hoppered teams after every team's block, at
// reveal order order.
func applyHopper(c *Context, h HopperStep, hoppered []domain.TeamID, order int) ([]Change, error) {
	if len(hoppered) == 0 {
		return nil, nil
	}
	changes, err := h.Apply(c, hoppered, stream(c.Seed, streamHopper))
	if err != nil {
		return nil, fmt.Errorf("offseason: reveal: the Hopper: %w", err)
	}
	for j := range changes {
		changes[j].RevealOrder, changes[j].Source = order, SourceHopper
		if changes[j].TeamID == "" {
			return nil, fmt.Errorf("offseason: reveal: the Hopper: change %d has no team", j+1)
		}
	}
	return changes, nil
}

// finishReveal numbers the changes and checks them and the league.
func finishReveal(c *Context, res RevealResult) (RevealResult, error) {
	var errs []error
	for i := range res.Changes {
		ch := &res.Changes[i]
		ch.Seq = i + 1
		if !ch.Kind.Valid() {
			errs = append(errs, fmt.Errorf("change %d (team %s): unknown kind %q", ch.Seq, ch.TeamID, ch.Kind))
		}
		if !ch.Source.Valid() {
			errs = append(errs, fmt.Errorf("change %d (team %s): unknown source %q", ch.Seq, ch.TeamID, ch.Source))
		}
	}
	if err := c.League.Validate(c.Caps); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return RevealResult{}, fmt.Errorf("offseason: reveal: %w", err)
	}
	return res, nil
}

// revealOrder checks the ranks and candidates and returns the teams last
// place first.
func revealOrder(l *League, cands []TeamCandidates) ([]*Team, error) {
	var errs []error
	n := len(l.Teams)
	seen := map[int]domain.TeamID{}
	for _, t := range l.Teams {
		switch prev, dup := seen[t.FinalRank]; {
		case t.FinalRank < 1 || t.FinalRank > n:
			errs = append(errs, fmt.Errorf("team %s: final rank %d, want 1..%d", t.ID, t.FinalRank, n))
		case dup:
			errs = append(errs, fmt.Errorf("teams %s and %s: both final rank %d", prev, t.ID, t.FinalRank))
		default:
			seen[t.FinalRank] = t.ID
		}
	}
	count := map[domain.TeamID]int{}
	for _, tc := range cands {
		if l.Team(tc.TeamID) == nil {
			errs = append(errs, fmt.Errorf("candidates for unknown team %s", tc.TeamID))
		}
		count[tc.TeamID]++
	}
	for _, t := range l.Teams {
		if count[t.ID] != 1 {
			errs = append(errs, fmt.Errorf("team %s: %d candidate lists, want 1", t.ID, count[t.ID]))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("offseason: reveal: %w", err)
	}
	order := slices.Clone(l.Teams)
	slices.SortFunc(order, func(a, b *Team) int { return cmp.Compare(b.FinalRank, a.FinalRank) })
	return order, nil
}

// revealItem draws d's item and applies it or a fallback, filling d.
func revealItem(c *Context, reg *Registry, d *Draw, cands []Candidate) ([]Change, error) {
	if len(cands) == 0 {
		return nil, fmt.Errorf("offseason: reveal: team %s has no candidates and isn't Hoppered", d.TeamID)
	}
	drawn := DrawStream(c.Seed, d.TeamID).IntN(len(cands))
	d.Slot, d.ItemID = cands[drawn].Slot, cands[drawn].ItemID
	try := []Candidate{cands[drawn]}
	try = append(try, slices.Delete(slices.Clone(cands), drawn, drawn+1)...)
	slices.SortStableFunc(try[1:], func(a, b Candidate) int { return cmp.Compare(a.Slot, b.Slot) })
	for _, cand := range try {
		it, ok := reg.Get(cand.ItemID)
		if !ok {
			return nil, fmt.Errorf("offseason: reveal: team %s: unknown item %q", d.TeamID, cand.ItemID)
		}
		changes, err := applyItem(c, it, d.TeamID)
		if err != nil {
			return nil, fmt.Errorf("offseason: reveal: team %s: item %s: %w", d.TeamID, cand.ItemID, err)
		}
		if len(changes) == 0 {
			continue
		}
		d.AppliedID = cand.ItemID
		for i := range changes {
			changes[i].Source, changes[i].ItemID = SourceItem, cand.ItemID
		}
		return changes, nil
	}
	return []Change{{Kind: ChangeNone, Source: SourceItem, ItemID: d.ItemID, TeamID: d.TeamID}}, nil
}

// applyItem runs one item as Saturday previewed it (ItemStream). No
// changes and no error means it didn't apply. An Apply that returns
// ErrNoTarget is rolled back here too, so a careless item can't
// half-apply (E19.1's harness checks items don't need it).
func applyItem(c *Context, it Item, team domain.TeamID) ([]Change, error) {
	id := it.Meta().ID
	if !it.Eligible(c, team) {
		return nil, nil
	}
	t, err := it.ChooseTargets(c, team, ItemStream(c.Seed, team, id))
	if errors.Is(err, ErrNoTarget) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	backup := c.League.Clone()
	changes, err := it.Apply(c, team, t)
	if errors.Is(err, ErrNoTarget) || (err == nil && len(changes) == 0) {
		c.League.restore(backup)
		return nil, nil
	}
	return changes, err
}

// restore puts l back to backup (a Clone of it) in place, so pointers into
// l stay valid. Items never add or remove teams or players.
func (l *League) restore(backup *League) {
	for i, t := range backup.Teams {
		*l.Teams[i] = *t
	}
	for id, p := range backup.Players { // assignment only: order can't matter
		*l.Players[id] = *p
	}
	if l.Gear != nil {
		*l.Gear = *backup.Gear
	}
}

// runStep runs a TeamStep with its own stream; changes without a Source
// get the step's.
func runStep(c *Context, s TeamStep, team domain.TeamID, prefix string, src Source) ([]Change, error) {
	changes, err := s.Apply(c, team, stream(c.Seed, prefix+string(team)))
	if err != nil {
		return nil, fmt.Errorf("offseason: reveal: team %s: %s: %w", team, s.Name(), err)
	}
	for i := range changes {
		if changes[i].Source == "" {
			changes[i].Source = src
		}
	}
	return changes, nil
}
