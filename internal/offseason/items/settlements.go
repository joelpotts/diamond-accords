package items

import (
	"cmp"
	"maps"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
)

// The Settlements (M5 plan §8.6, E21.2): one is paid to each upheld
// Grievance's plaintiff (the receiving team) in its Reveal block, always
// involving the defendant (Context.Defendant, set by offseason's
// SettlementStep). Never candidates: kind settlement is pool settlement.
// The plaintiff never loses anything; only the defendant may (Punitive
// Damages, Seized Property), within floors.
func init() {
	meta := func(id, name, desc, origin string, tags ...string) offseason.Base {
		return offseason.Base{M: offseason.Meta{ID: id, Name: name, Description: desc, Kind: offseason.KindSettlement,
			Tags: tags, Faction: "Litigrate", Origin: origin, Version: 1}}
	}
	offseason.Register(damagesAwarded{meta("damages_awarded", "Damages Awarded",
		"A plaintiff's batter is awarded a defendant's best trait.",
		"Litigrate's damages schedule is a single page. The page says: whatever they had.", "contact")})
	offseason.Register(injunction{meta(InjunctionItemID, "Injunction",
		"Next season, the plaintiff's pitcher is calmer against the defendant.",
		"A Litigrate clerk stamps the order in triplicate and hands one copy to the mound.", "composure")})
	offseason.Register(punitiveDamages{meta("punitive_damages", "Punitive Damages ⚖",
		"Up to 4 points of one attribute change hands.",
		"Litigrate calculates punitive damages by weight. The defendant is asked to step on the scale.", "underdog")})
	offseason.Register(intellectualProperty{meta("intellectual_property", "Intellectual Property",
		"The plaintiff copies one of the defendant's abilities.",
		"Litigrate rules that a technique, once seen, is in the public domain of whoever sued first.", "oddity")})
	offseason.Register(outOfCourt{meta("out_of_court_settlement", "Out-of-Court Settlement",
		"A quiet upgrade, no questions asked.",
		"Both sides sign an agreement nobody reads, and an envelope changes hands under a Litigrate table.", "team")})
	offseason.Register(seizedProperty{meta("seized_property", "Seized Property ⚖",
		"The plaintiff takes a piece of the defendant's gear.",
		"Litigrate bailiffs arrive with a court order and a very large duffel bag.", "gear")})
}

// InjunctionItemID is the Injunction Settlement's item ID; it grants the
// team ability teamabilities.InjunctionID.
const InjunctionItemID = "injunction"

// PunitiveMax is the most points Punitive Damages moves.
const PunitiveMax = 4

// engineAttrs are the standard attributes the engine reads, in registry
// order: 1-100 (not platoon) and not ability-only (Leadership, Stamina,
// Durability: gear.InertAttrs).
func engineAttrs() []domain.AttrDef {
	var out []domain.AttrDef
	for _, d := range domain.AllAttrs() {
		if d.Min == 1 && d.Max == 100 && !d.AbilityOnly {
			out = append(out, d)
		}
	}
	return out
}

// defendant is the Settlement's defendant, "" outside a Settlement.
func defendant(c *offseason.Context, team domain.TeamID) domain.TeamID {
	if c.Defendant == "" || c.Defendant == team || c.League.Team(c.Defendant) == nil {
		return ""
	}
	return c.Defendant
}

// byOverall is a team's players by visible Overall, highest or lowest
// first, ties by lineup slot.
func byOverall(c *offseason.Context, team domain.TeamID, order string) []domain.PlayerID {
	ids := c.LineupOrder(team)
	ovr := make(map[domain.PlayerID]int, len(ids))
	for _, id := range ids {
		ovr[id] = ratings.Derive(c.Weights, c.League.Player(id).Player).Overall
	}
	slices.SortStableFunc(ids, func(a, b domain.PlayerID) int {
		if order == offseason.OrderHighest {
			return cmp.Compare(ovr[b], ovr[a])
		}
		return cmp.Compare(ovr[a], ovr[b])
	})
	return ids
}

// first is ids[0], or "".
func first(ids []domain.PlayerID) domain.PlayerID {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// onTeam reports whether player is on team now.
func onTeam(c *offseason.Context, player domain.PlayerID, team domain.TeamID) bool {
	p := c.League.Player(player)
	return p != nil && p.TeamID == team
}

// --- Damages Awarded ----------------------------------------------------

type damagesAwarded struct{ offseason.Base }

// damages is the award: the plaintiff's worst batter by OPS (target), the
// defendant's best (source), and the first of the source's attributes
// (by value, high first, ties by key) where min(source value, the
// target's Ceiling) beats the target's value, with that value.
func damages(c *offseason.Context, team domain.TeamID) (target, source domain.PlayerID, attr domain.AttrDef, value int, ok bool) {
	def := defendant(c, team)
	if def == "" {
		return "", "", domain.AttrDef{}, 0, false
	}
	target = first(c.ByStat(team, offseason.AmongAll, "ops", offseason.OrderLowest))
	source = first(c.ByStat(def, offseason.AmongAll, "ops", offseason.OrderHighest))
	if target == "" || source == "" {
		return "", "", domain.AttrDef{}, 0, false
	}
	sp, tp := c.League.Player(source), c.League.Player(target)
	attrs := engineAttrs()
	slices.SortStableFunc(attrs, func(a, b domain.AttrDef) int {
		return cmp.Or(cmp.Compare(sp.Attrs.Get(b.ID), sp.Attrs.Get(a.ID)), cmp.Compare(a.Key, b.Key))
	})
	for _, a := range attrs {
		if v := min(sp.Attrs.Get(a.ID), c.Ceiling(target, a.ID)); v > tp.Attrs.Get(a.ID) {
			return target, source, a, v, true
		}
	}
	return "", "", domain.AttrDef{}, 0, false
}

func (damagesAwarded) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, _, _, ok := damages(c, team)
	return ok
}

// ChooseTargets draws nothing: the award is fixed by the stats.
func (damagesAwarded) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	target, source, a, _, ok := damages(c, team)
	if !ok {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: []domain.PlayerID{target}, Team: c.Defendant, Others: []domain.PlayerID{source}, Attrs: []string{a.Key}}, nil
}

// Apply recomputes the award now and sets the target's attribute.
func (damagesAwarded) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	target, source, a, v, ok := damages(c, team)
	if !ok || len(t.Players) != 1 || target != t.Players[0] || len(t.Attrs) != 1 || t.Attrs[0] != a.Key {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.SetAttrs(target, []offseason.AttrValue{{Attr: a.ID, Value: v}}, true, team)
	if err != nil {
		return nil, err
	}
	ch.OtherTeamID = c.Defendant
	ch.Targets.Team, ch.Targets.Others, ch.Targets.Attrs = c.Defendant, []domain.PlayerID{source}, []string{a.Key}
	return []offseason.Change{ch}, nil
}

// --- Injunction -----------------------------------------------------------

type injunction struct{ offseason.Base }

// Eligible always, in a numbered season's Settlement (the grant is for
// the next season number).
func (injunction) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return defendant(c, team) != "" && c.SeasonNumber > 0
}

func (injunction) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	def := defendant(c, team)
	if def == "" || c.SeasonNumber == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Team: def}, nil
}

// Apply changes no player: its one change asks the Revealer to grant the
// team ability InjunctionItemID to the plaintiff for the next season,
// against the defendant.
func (injunction) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if def := defendant(c, team); def == "" || def != t.Team {
		return nil, offseason.ErrNoTarget
	}
	return []offseason.Change{{Kind: offseason.ChangeTeamAbility, OtherTeamID: t.Team,
		Targets: offseason.Targets{Team: t.Team, Ability: InjunctionItemID, Params: map[string]any{"against": string(t.Team)}},
		After:   offseason.Snapshot{Extra: map[string]any{"teamAbility": InjunctionItemID, "seasonNumber": c.SeasonNumber + 1}}}}, nil
}

// --- Punitive Damages ⚖ --------------------------------------------------

type punitiveDamages struct{ offseason.Base }

// punitive is the donor (the defendant's best player by Overall), the
// receiver (the plaintiff's worst), and how many points each engine-read
// attribute can move (key order): min(PunitiveMax, what the donor can lose
// above max(min, generated − growth cap), what the receiver can gain up to
// its Ceiling). Only attributes with at least 1.
func punitive(c *offseason.Context, team domain.TeamID) (donor, receiver domain.PlayerID, moves map[string]int, keys []string) {
	def := defendant(c, team)
	if def == "" {
		return "", "", nil, nil
	}
	donor, receiver = first(byOverall(c, def, offseason.OrderHighest)), first(byOverall(c, team, offseason.OrderLowest))
	if donor == "" || receiver == "" {
		return "", "", nil, nil
	}
	dp, rp := c.League.Player(donor), c.League.Player(receiver)
	moves = map[string]int{}
	for _, a := range engineAttrs() {
		give := dp.Attrs.Get(a.ID) - max(a.Min, dp.Generated.Get(a.ID)-c.Caps.AttrGrowth)
		take := c.Ceiling(receiver, a.ID) - rp.Attrs.Get(a.ID)
		if n := min(PunitiveMax, give, take); n >= 1 {
			moves[a.Key] = n
		}
	}
	keys = slices.Sorted(maps.Keys(moves))
	return donor, receiver, moves, keys
}

func (punitiveDamages) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, _, keys := punitive(c, team)
	return len(keys) > 0
}

// ChooseTargets draws the attribute uniformly among the movable ones, by
// key (one IntN).
func (punitiveDamages) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	donor, receiver, _, keys := punitive(c, team)
	if len(keys) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	k := keys[r.IntN(len(keys))]
	return offseason.Targets{Players: []domain.PlayerID{receiver}, Team: c.Defendant, Others: []domain.PlayerID{donor}, Attrs: []string{k}}, nil
}

// Apply moves the points now possible: the receiver's row, then the
// donor's (on the defendant's team, in the plaintiff's block).
func (punitiveDamages) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	donor, receiver, moves, _ := punitive(c, team)
	if len(t.Attrs) != 1 || len(t.Players) != 1 || len(t.Others) != 1 || t.Players[0] != receiver || t.Others[0] != donor {
		return nil, offseason.ErrNoTarget
	}
	n := moves[t.Attrs[0]]
	def0, ok := domain.AttrByKey(t.Attrs[0])
	a := def0.ID
	if n < 1 || !ok {
		return nil, offseason.ErrNoTarget
	}
	def := c.Defendant
	got, err := c.SetAttrs(receiver, []offseason.AttrValue{{Attr: a, Value: c.League.Player(receiver).Attrs.Get(a) + n}}, true, team)
	if err != nil {
		return nil, err
	}
	got.OtherTeamID = def
	got.Targets.Team, got.Targets.Others, got.Targets.Attrs = def, []domain.PlayerID{donor}, t.Attrs
	lost, err := c.SetAttrs(donor, []offseason.AttrValue{{Attr: a, Value: c.League.Player(donor).Attrs.Get(a) - n}}, false, team)
	if err != nil {
		return nil, err
	}
	lost.TeamID, lost.OtherTeamID = def, team
	lost.Targets.Team, lost.Targets.Others, lost.Targets.Attrs = team, []domain.PlayerID{receiver}, t.Attrs
	return []offseason.Change{got, lost}, nil
}

// --- Intellectual Property ------------------------------------------------

type intellectualProperty struct{ offseason.Base }

// ipPair is a defendant's ability a plaintiff player may copy.
type ipPair struct {
	ref    domain.AbilityRef // the first holder's, in the defendant's lineup order
	player domain.PlayerID
	slot   int
}

// ipPairs are (ability, plaintiff player) pairs: abilities the defendant's
// players hold (never gear abilities) that the player may be given
// (Receivable: their draw group, not held), by ability ID then the
// player's lineup slot.
func ipPairs(c *offseason.Context, team domain.TeamID) []ipPair {
	def := defendant(c, team)
	if def == "" {
		return nil
	}
	refs := map[string]domain.AbilityRef{}
	for _, id := range c.LineupOrder(def) {
		for _, a := range c.League.Player(id).Abilities {
			if _, seen := refs[a.ID]; !seen {
				refs[a.ID] = a
			}
		}
	}
	var out []ipPair
	for _, aid := range slices.Sorted(maps.Keys(refs)) {
		for slot, p := range c.LineupOrder(team) {
			if len(c.Receivable(p, []string{aid})) > 0 {
				out = append(out, ipPair{ref: refs[aid], player: p, slot: slot})
			}
		}
	}
	return out
}

func (intellectualProperty) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(ipPairs(c, team)) > 0
}

// ChooseTargets draws one pair uniformly (one IntN).
func (intellectualProperty) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	pairs := ipPairs(c, team)
	if len(pairs) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	p := pairs[r.IntN(len(pairs))]
	return offseason.Targets{Players: []domain.PlayerID{p.player}, Team: c.Defendant, Ability: p.ref.ID}, nil
}

// Apply copies the ability (with its holder's params) to the player, who
// forgets their oldest at the cap. The defendant keeps theirs.
func (it intellectualProperty) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if len(t.Players) != 1 || !onTeam(c, t.Players[0], team) {
		return nil, offseason.ErrNoTarget
	}
	i := slices.IndexFunc(ipPairs(c, team), func(p ipPair) bool { return p.player == t.Players[0] && p.ref.ID == t.Ability })
	if i < 0 {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.GiveAbilityRef(t.Players[0], ipPairs(c, team)[i].ref, it.M.ID)
	if err != nil {
		return nil, err
	}
	ch.OtherTeamID, ch.Targets.Team = c.Defendant, c.Defendant
	return []offseason.Change{ch}, nil
}

// --- Out-of-Court Settlement ----------------------------------------------

type outOfCourt struct{ offseason.Base }

// paramUpgrade is the Targets.Params key naming the upgrade item applied.
const paramUpgrade = "settlementUpgrade"

// upgrades are the §8.1 upgrade items (kind upgrade, candidate pool)
// eligible for team, by ID.
func upgrades(c *offseason.Context, team domain.TeamID) []offseason.Item {
	if c.Items == nil || defendant(c, team) == "" {
		return nil
	}
	var out []offseason.Item
	for _, id := range c.Items.Pool(offseason.PoolCandidate) {
		if it, _ := c.Items.Get(id); it.Meta().Kind == offseason.KindUpgrade && it.Eligible(c, team) {
			out = append(out, it)
		}
	}
	return out
}

func (outOfCourt) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(upgrades(c, team)) > 0
}

// ChooseTargets draws the upgrade uniformly (one IntN), then lets it
// choose its own targets from the same stream.
func (outOfCourt) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	ups := upgrades(c, team)
	if len(ups) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	up := ups[r.IntN(len(ups))]
	t, err := up.ChooseTargets(c, team, r)
	if err != nil {
		return offseason.Targets{}, err
	}
	t.Params = maps.Clone(t.Params)
	if t.Params == nil {
		t.Params = map[string]any{}
	}
	t.Params[paramUpgrade] = up.Meta().ID
	return t, nil
}

// Apply applies the chosen upgrade as a normal item; its changes name it
// in Targets.Params.
func (outOfCourt) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	id, _ := t.Params[paramUpgrade].(string)
	up, ok := c.Items.Get(id)
	if !ok || up.Meta().Kind != offseason.KindUpgrade {
		return nil, offseason.ErrNoTarget
	}
	inner := t
	inner.Params = maps.Clone(t.Params)
	delete(inner.Params, paramUpgrade)
	if len(inner.Params) == 0 {
		inner.Params = nil
	}
	changes, err := up.Apply(c, team, inner)
	if err != nil {
		return nil, err
	}
	for i := range changes {
		if changes[i].Targets.Params == nil {
			changes[i].Targets.Params = map[string]any{}
		}
		changes[i].Targets.Params[paramUpgrade] = id
	}
	return changes, nil
}

// --- Seized Property ⚖ ----------------------------------------------------

type seizedProperty struct{ offseason.Base }

// seizable are the defendant's pieces (by serial) that some plaintiff
// player may be handed.
func seizable(c *offseason.Context, team domain.TeamID) []*gear.Piece {
	def := defendant(c, team)
	if def == "" || !c.HasGear() {
		return nil
	}
	var out []*gear.Piece
	for _, p := range c.GearOf(def) {
		if receiverFor(c, team, p) != "" {
			out = append(out, p)
		}
	}
	return out
}

func (seizedProperty) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(seizable(c, team)) > 0
}

// ChooseTargets draws one of the defendant's pieces uniformly (by serial);
// the plaintiff's weakest holder in its slot gets it.
func (seizedProperty) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	t, err := takeTargets(c, team, seizable(c, team), r)
	t.Team = c.Defendant
	return t, err
}

// Apply hands the piece over with the full-slot rule (a "seized" event).
func (it seizedProperty) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	def := defendant(c, team)
	changes, err := applyTake(c, team, t, gear.EventSeized, it.M.ID, func(p *gear.Piece) bool {
		return def != "" && onTeam(c, p.Holder, def)
	})
	for i := range changes {
		changes[i].OtherTeamID = def
	}
	return changes, err
}
