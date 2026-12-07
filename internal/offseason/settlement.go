package offseason

import (
	"math/rand/v2"

	"baseball-sim/internal/domain"
)

// Settlements (E21.2, M5 plan §8.6): an upheld Grievance pays its
// plaintiff one Settlement item in its Reveal block, after its drawn item,
// always at the defendant's expense. Dismissed Grievances and defendants
// get nothing.

// Grievance is an upheld Grievance as the Settlement step sees it.
type Grievance struct {
	Plaintiff, Defendant domain.TeamID
	Stakes               string
}

// Targets.Params keys every Settlement change carries, for the Offseason
// page (E23.1): the Grievance it settles.
const (
	ParamStakes    = "stakes"
	ParamDefendant = "defendant"
	ParamReason    = "reason"
)

// SettlementStep is Steps.Settlement: Upheld is the season's upheld
// Grievances by plaintiff, Items the registry its Settlement items
// (PoolSettlement) come from.
type SettlementStep struct {
	Items  *Registry
	Upheld map[domain.TeamID]Grievance
}

var (
	_ TeamStep = (*SettlementStep)(nil)
	_ Skipper  = (*SettlementStep)(nil)
)

// Name is the step's name in errors.
func (*SettlementStep) Name() string { return "settlement" }

// Apply pays team's Settlement if it won its Grievance: one Settlement
// item drawn uniformly (one IntN from r) among the eligible ones, sorted by
// ID, with c.Defendant set to the defendant while it applies. If the drawn
// one changes nothing, the others are tried in ID order (Injunction is
// always eligible, so a winning plaintiff always gets one). Every change
// gets the item's ID and the Grievance's stakes and defendant in its
// Targets.Params.
func (s *SettlementStep) Apply(c *Context, team domain.TeamID, r *rand.Rand) ([]Change, error) {
	g, ok := s.Upheld[team]
	if !ok || s.Items == nil {
		return nil, nil
	}
	prevDef, prevItems := c.Defendant, c.Items
	c.Defendant, c.Items = g.Defendant, s.Items
	defer func() { c.Defendant, c.Items = prevDef, prevItems }()

	var eligible []Item
	for _, id := range s.Items.Pool(PoolSettlement) {
		if it, _ := s.Items.Get(id); it.Eligible(c, team) {
			eligible = append(eligible, it)
		}
	}
	if len(eligible) == 0 {
		return nil, nil
	}
	k := r.IntN(len(eligible))
	try := append([]Item{eligible[k]}, append(eligible[:k:k], eligible[k+1:]...)...)
	for _, it := range try {
		changes, err := applyItem(c, it, team)
		if err != nil {
			return nil, err
		}
		if len(changes) == 0 {
			continue
		}
		for i := range changes {
			changes[i].ItemID = it.Meta().ID
			markGrievance(&changes[i], g)
		}
		return changes, nil
	}
	return nil, nil
}

// Skipped is the settlement_skipped row of an upheld plaintiff the Hopper
// takes this Reveal: its verdict stands, it gets no Settlement.
func (s *SettlementStep) Skipped(_ *Context, team domain.TeamID) []Change {
	g, ok := s.Upheld[team]
	if !ok {
		return nil
	}
	ch := Change{Kind: ChangeSettlementSkipped, TeamID: team, OtherTeamID: g.Defendant,
		Targets: Targets{Team: g.Defendant, Params: map[string]any{ParamReason: "hopper"}}}
	markGrievance(&ch, g)
	return []Change{ch}
}

// markGrievance records the Grievance a change settles.
func markGrievance(ch *Change, g Grievance) {
	if ch.Targets.Params == nil {
		ch.Targets.Params = map[string]any{}
	}
	ch.Targets.Params[ParamStakes] = g.Stakes
	ch.Targets.Params[ParamDefendant] = string(g.Defendant)
}
