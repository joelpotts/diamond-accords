package items

import (
	"cmp"
	"maps"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
)

// The gear items (M5 plan §8.7, E20.2): pieces are made, upgraded,
// crafted, claimed, stolen, repossessed and handed down. Every move goes
// through Context.GiveGear's full-slot rule, so the weaker piece is the
// one that lands in the Lost & Found. Names are drawn in Apply from
// offseason.GearNameStream; every target is chosen in ChooseTargets.
func init() {
	reg := func(it offseason.Item) { offseason.Register(it) }
	meta := func(id, name, desc, faction, origin string, tags ...string) offseason.Base {
		return offseason.Base{M: offseason.Meta{ID: id, Name: name, Description: desc, Kind: offseason.KindGear,
			Tags: tags, Faction: faction, Origin: origin, Version: 1}}
	}
	reg(equipmentGrant{meta("equipment_grant", "Equipment Grant", "A player gets a brand-new piece of gear.",
		"Accord League", "The league office ships one crate per club, unlabelled, and never takes it back.", "gear", "contact", "defense")})
	reg(sponsorPrototype{meta("sponsor_prototype", "Sponsor Prototype", "A player is handed something experimental.",
		"OmniDyne", "OmniDyne's field-testing budget is larger than most clubs' payrolls, and the waivers are thicker.", "gear", "oddity")})
	reg(theWorkshop{meta("the_workshop", "The Workshop", "Two pieces of the team's gear go in. One better piece comes out.",
		"Chrome Mongrels", "The Mongrels' garage takes anything with a bolt in it and asks no questions about where it came from.", "gear", "oddity")})
	reg(customFitting{meta("custom_fitting", "Custom Fitting", "One piece of the team's gear is refitted, one rarity up.",
		"Aurelian", "An Aurelian tailor measures the player twice, the gear once, and bills both.", "gear", "team")})
	reg(lostAndFoundClaim{meta("lost_and_found_claim", "Lost & Found Claim", "The team claims something from the Lost & Found.",
		"Runoffs", "The Runoffs run the bin under the bleachers and accept a signature as proof of ownership.", "gear", "underdog")})
	reg(theHeist{meta("the_heist", "The Heist", "A piece of gear goes missing from a team above. It turns up here.",
		"Phreak Show", "The Phreak Show insists it found the door open. There is no door.", "gear", "underdog")})
	reg(repossession{meta("repossession", "Repossession", "The best piece of the team directly above changes hands.",
		"Gulp", "Gulp Financial finds a missed payment on every contract, eventually.", "gear", "underdog")})
	reg(handMeDown{meta("hand_me_down", "Hand-Me-Down", "The best-equipped player passes a piece to a teammate.",
		"Order of the Horsehide", "The Order considers keeping two good gloves a vanity and a third a sin.", "gear", "team")})
}

// parseRarity is a rarity from Targets.Params.
func paramString(t offseason.Targets, key string) string {
	s, _ := t.Params[key].(string)
	return s
}

// --- Equipment Grant ---------------------------------------------------

type equipmentGrant struct{ offseason.Base }

// grantPairs are the team's (player, type) pairs of a native rarity where
// a new piece would be held: players in lineup order, types by ID. Pairs
// with an empty slot come first; only when there are none, pairs where
// the new piece beats what the player holds.
func grantPairs(c *offseason.Context, team domain.TeamID, rarity gear.Rarity) map[domain.PlayerID][]gear.Type {
	empty, better := map[domain.PlayerID][]gear.Type{}, map[domain.PlayerID][]gear.Type{}
	for _, p := range c.LineupOrder(team) {
		for _, t := range c.TypesOf(rarity, "") {
			if !c.Fits(p, t) {
				continue
			}
			if c.League.Gear.InSlot(p, t.Slot) == nil {
				empty[p] = append(empty[p], t)
			} else {
				better[p] = append(better[p], t)
			}
		}
	}
	if len(empty) > 0 {
		return empty
	}
	return better
}

func (equipmentGrant) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return c.HasGear() && len(grantPairs(c, team, gear.Standard)) > 0
}

// chooseGrant draws the rarity (one RollRarity), then a player (one IntN
// over those with a pair, lineup order) and a type (one IntN over theirs,
// by ID). A rarity nobody can take falls back to Standard without a draw.
func chooseGrant(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	if !c.HasGear() {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	rarity := gear.RollRarity(r, c.League.Gear.Weights)
	pairs := grantPairs(c, team, rarity)
	if len(pairs) == 0 {
		pairs = grantPairs(c, team, gear.Standard)
	}
	var players []domain.PlayerID
	for _, p := range c.LineupOrder(team) {
		if len(pairs[p]) > 0 {
			players = append(players, p)
		}
	}
	if len(players) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	p := players[r.IntN(len(players))]
	t := pairs[p][r.IntN(len(pairs[p]))]
	return offseason.Targets{Players: []domain.PlayerID{p}, Params: map[string]any{"type": t.ID, "rarity": string(t.Rarity)}}, nil
}

func (equipmentGrant) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	return chooseGrant(c, team, r)
}

// applyMake makes the chosen type for the chosen player and gives it, if
// it still fits.
func applyMake(c *offseason.Context, team domain.TeamID, t offseason.Targets, source string) ([]offseason.Change, error) {
	if !c.HasGear() || len(t.Players) != 1 {
		return nil, offseason.ErrNoTarget
	}
	p := t.Players[0]
	ty, ok := c.League.Gear.Catalog.Type(paramString(t, "type"))
	if !ok || c.League.Player(p) == nil || c.League.Player(p).TeamID != team || !c.Fits(p, ty) {
		return nil, offseason.ErrNoTarget
	}
	piece, err := c.MakeGear(ty.ID, ty.Rarity, p, source, offseason.GearNameStream(c.Seed, team, source))
	if err != nil {
		return nil, err
	}
	return c.GiveGear(piece, p, gear.EventMade, source)
}

func (it equipmentGrant) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	return applyMake(c, team, t, it.M.ID)
}

// --- Sponsor Prototype -------------------------------------------------

type sponsorPrototype struct{ offseason.Base }

func prototypePairs(c *offseason.Context, team domain.TeamID) (ps []domain.PlayerID, ts []gear.Type) {
	if !c.HasGear() {
		return nil, nil
	}
	for _, p := range c.LineupOrder(team) {
		for _, t := range c.TypesOf(gear.Prototype, "") {
			if c.Fits(p, t) {
				ps, ts = append(ps, p), append(ts, t)
			}
		}
	}
	return ps, ts
}

func (sponsorPrototype) Eligible(c *offseason.Context, team domain.TeamID) bool {
	ps, _ := prototypePairs(c, team)
	return len(ps) > 0
}

// ChooseTargets draws one pair uniformly (players in lineup order, types
// by ID).
func (sponsorPrototype) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	ps, ts := prototypePairs(c, team)
	if len(ps) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	i := r.IntN(len(ps))
	return offseason.Targets{Players: []domain.PlayerID{ps[i]}, Params: map[string]any{"type": ts[i].ID, "rarity": string(gear.Prototype)}}, nil
}

func (it sponsorPrototype) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	return applyMake(c, team, t, it.M.ID)
}

// --- The Workshop ------------------------------------------------------

type theWorkshop struct{ offseason.Base }

// weakestTwo are the team's two weakest pieces, the stronger first (A, B).
func weakestTwo(c *offseason.Context, team domain.TeamID) (a, b *gear.Piece, ok bool) {
	ps := c.GearOf(team)
	if len(ps) < 2 {
		return nil, nil, false
	}
	slices.SortStableFunc(ps, func(x, y *gear.Piece) int {
		switch {
		case gear.Stronger(*y, *x):
			return -1
		case gear.Stronger(*x, *y):
			return 1
		}
		return 0
	})
	return ps[1], ps[0], true
}

func (theWorkshop) Eligible(c *offseason.Context, team domain.TeamID) bool {
	if !c.HasGear() {
		return false
	}
	if len(c.GearOf(team)) >= 2 {
		return true
	}
	return equipmentGrant{}.Eligible(c, team)
}

// ChooseTargets takes the two weakest pieces (no draw); with fewer than
// two it chooses an Equipment Grant instead (Params.fallback).
func (theWorkshop) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	if !c.HasGear() {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	a, b, ok := weakestTwo(c, team)
	if !ok {
		t, err := chooseGrant(c, team, r)
		if err != nil {
			return t, err
		}
		t.Params["fallback"] = "equipment_grant"
		return t, nil
	}
	return offseason.Targets{Gear: []string{a.Serial, b.Serial}}, nil
}

// CraftBonuses is the Workshop's bonus rule: the per-attribute maximum of
// both pieces, trimmed to the result's rarity. Keep the two largest (ties
// by key); over 7, lower the smaller (dropping it at 0); a Custom with one
// attribute left gains extra (an upgrade.attr) at +2; under 5, raise the
// larger to 5.
func CraftBonuses(a, b map[string]int, rarity gear.Rarity, extra string) map[string]int {
	m := maps.Clone(a)
	for k, v := range b {
		m[k] = max(m[k], v)
	}
	keys := slices.Sorted(maps.Keys(m))
	slices.SortStableFunc(keys, func(x, y string) int { return cmp.Compare(m[y], m[x]) })
	if len(keys) > 2 {
		keys = keys[:2]
	}
	out := map[string]int{}
	for _, k := range keys {
		out[k] = m[k]
	}
	if len(keys) == 2 {
		if over := gear.Total(out) - 7; over > 0 {
			out[keys[1]] -= over
			if out[keys[1]] <= 0 {
				delete(out, keys[1])
				keys = keys[:1]
			}
		}
	}
	if rarity == gear.Custom && len(out) == 1 && extra != "" && out[extra] == 0 {
		out[extra] = 2
		if over := gear.Total(out) - 7; over > 0 {
			out[keys[0]] -= over
		}
	}
	if total := gear.Total(out); total < 5 {
		out[keys[0]] += 5 - total
	}
	return out
}

func (it theWorkshop) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if !c.HasGear() {
		return nil, offseason.ErrNoTarget
	}
	if paramString(t, "fallback") == "equipment_grant" {
		changes, err := applyMake(c, team, t, it.M.ID)
		for i := range changes {
			changes[i].After.Extra["fallback"] = "equipment_grant"
		}
		return changes, err
	}
	g := c.League.Gear
	if len(t.Gear) != 2 {
		return nil, offseason.ErrNoTarget
	}
	a, b := g.Pieces[t.Gear[0]], g.Pieces[t.Gear[1]]
	if a == nil || b == nil || a.RetiredInto != "" || b.RetiredInto != "" {
		return nil, offseason.ErrNoTarget
	}
	for _, p := range []*gear.Piece{a, b} {
		if pl := c.League.Player(p.Holder); pl == nil || pl.TeamID != team {
			return nil, offseason.ErrNoTarget
		}
	}
	ta, _ := c.TypeOf(a)
	tb, _ := c.TypeOf(b)
	rarity := gear.Rarities[min(max(a.Rarity.Rank(), b.Rarity.Rank())+1, len(gear.Rarities)-1)]
	extra := ta.Upgrade.Attr
	if extra == "" {
		extra = tb.Upgrade.Attr
	}
	holder := c.League.Player(a.Holder)
	beforeA, beforeB := c.Snap(a), c.Snap(b)
	a.Bonuses = CraftBonuses(a.Bonuses, b.Bonuses, rarity, extra)
	if rarity == gear.Prototype {
		switch {
		case a.Ability != "":
		case b.Ability != "":
			a.Ability = b.Ability
		case ta.Rarity == gear.Prototype:
			a.Ability = ta.Ability
		default:
			a.Ability = ta.Upgrade.Ability
		}
	}
	r := offseason.GearNameStream(c.Seed, team, it.M.ID)
	if rarity != a.Rarity || rarity != gear.Standard {
		switch rarity {
		case gear.Custom:
			a.Name = g.Catalog.CustomName(ta, holder.Player, r)
		case gear.Prototype:
			a.Name = g.Catalog.PrototypeName(ta, r)
		}
		if a.MadeFor == "" {
			a.MadeFor = a.Holder
		}
	}
	a.Rarity, a.Source, a.AcquiredSeason = rarity, it.M.ID, c.SeasonNumber
	from := b.Holder
	b.Holder, b.RetiredInto, b.Source = "", a.Serial, it.M.ID
	return []offseason.Change{
		c.RecordGear(beforeA, a, gear.EventCrafted, "", it.M.ID),
		c.RecordGear(beforeB, b, gear.EventMelted, from, it.M.ID),
	}, nil
}

// --- Custom Fitting ----------------------------------------------------

type customFitting struct{ offseason.Base }

func fittable(c *offseason.Context, team domain.TeamID) []*gear.Piece {
	if !c.HasGear() {
		return nil
	}
	var out []*gear.Piece
	for _, p := range c.GearOf(team) {
		if p.Rarity != gear.Prototype {
			out = append(out, p)
		}
	}
	return out
}

func (customFitting) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(fittable(c, team)) > 0
}

// ChooseTargets draws one of the team's Standard and Custom pieces (by
// serial).
func (customFitting) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	ps := fittable(c, team)
	if len(ps) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Gear: []string{ps[r.IntN(len(ps))].Serial}}, nil
}

func (it customFitting) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if !c.HasGear() || len(t.Gear) != 1 {
		return nil, offseason.ErrNoTarget
	}
	p := c.League.Gear.Pieces[t.Gear[0]]
	if p == nil || p.RetiredInto != "" || p.Rarity == gear.Prototype || c.League.Player(p.Holder) == nil || c.League.Player(p.Holder).TeamID != team {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.UpgradeGear(p, it.M.ID, offseason.GearNameStream(c.Seed, team, it.M.ID))
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ch}, nil
}

// --- Taking a piece: the Lost & Found Claim, the Heist, Repossession ----

// receiverFor is the team's weakest holder in p's slot among those who
// can be handed p's type.
func receiverFor(c *offseason.Context, team domain.TeamID, p *gear.Piece) domain.PlayerID {
	t, ok := c.TypeOf(p)
	if !ok {
		return ""
	}
	return c.WeakestHolder(team, p.Slot, func(id domain.PlayerID) bool { return c.CanHand(id, t) })
}

// improving keeps the pieces the team's receiver for them would hold.
func improving(c *offseason.Context, team domain.TeamID, ps []*gear.Piece) []*gear.Piece {
	var out []*gear.Piece
	for _, p := range ps {
		if rc := receiverFor(c, team, p); rc != "" && c.Improves(rc, p) {
			out = append(out, p)
		}
	}
	return out
}

// takeTargets draws one of ps (by serial) and names its receiver.
func takeTargets(c *offseason.Context, team domain.TeamID, ps []*gear.Piece, r *rand.Rand) (offseason.Targets, error) {
	if len(ps) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	p := ps[r.IntN(len(ps))]
	rc := receiverFor(c, team, p)
	if rc == "" {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Gear: []string{p.Serial}, Players: []domain.PlayerID{rc}}, nil
}

// applyTake gives the chosen piece to the chosen receiver, if the piece is
// still where from says (from(p) false: ErrNoTarget).
func applyTake(c *offseason.Context, team domain.TeamID, t offseason.Targets, kind, source string, from func(*gear.Piece) bool) ([]offseason.Change, error) {
	if !c.HasGear() || len(t.Gear) != 1 || len(t.Players) != 1 {
		return nil, offseason.ErrNoTarget
	}
	p := c.League.Gear.Pieces[t.Gear[0]]
	rc := t.Players[0]
	if p == nil || p.RetiredInto != "" || !from(p) {
		return nil, offseason.ErrNoTarget
	}
	if pl := c.League.Player(rc); pl == nil || pl.TeamID != team {
		return nil, offseason.ErrNoTarget
	}
	ty, ok := c.TypeOf(p)
	if !ok || !c.CanHand(rc, ty) {
		return nil, offseason.ErrNoTarget
	}
	return c.GiveGear(p, rc, kind, source)
}

type lostAndFoundClaim struct{ offseason.Base }

func claimable(c *offseason.Context, team domain.TeamID) []*gear.Piece {
	if !c.HasGear() {
		return nil
	}
	return improving(c, team, c.League.Gear.LostAndFound())
}

func (lostAndFoundClaim) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(claimable(c, team)) > 0
}

// ChooseTargets draws one Lost & Found piece that would improve its
// receiver's slot (by serial).
func (lostAndFoundClaim) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	return takeTargets(c, team, claimable(c, team), r)
}

func (it lostAndFoundClaim) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	return applyTake(c, team, t, gear.EventClaimed, it.M.ID, func(p *gear.Piece) bool { return p.Holder == "" })
}

type theHeist struct{ offseason.Base }

// heistable are the pieces held by teams that finished above, by serial:
// those that would improve the receiver's slot, or all of them when none
// would.
func heistable(c *offseason.Context, team domain.TeamID) []*gear.Piece {
	if !c.HasGear() {
		return nil
	}
	above := c.Above(team)
	var all []*gear.Piece
	for _, p := range c.League.Gear.Active() {
		if pl := c.League.Player(p.Holder); pl != nil && slices.Contains(above, pl.TeamID) {
			all = append(all, p)
		}
	}
	if better := improving(c, team, all); len(better) > 0 {
		return better
	}
	return all
}

func (theHeist) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return len(heistable(c, team)) > 0
}

// ChooseTargets draws one piece of a team above (by serial); the
// receiver's weakest holder in its slot gets it.
func (theHeist) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	t, err := takeTargets(c, team, heistable(c, team), r)
	if err == nil {
		t.Team = c.League.Player(c.League.Gear.Pieces[t.Gear[0]].Holder).TeamID
	}
	return t, err
}

func (it theHeist) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	return applyTake(c, team, t, gear.EventStolen, it.M.ID, func(p *gear.Piece) bool {
		pl := c.League.Player(p.Holder)
		return pl != nil && pl.TeamID == t.Team && slices.Contains(c.Above(team), t.Team)
	})
}

type repossession struct{ offseason.Base }

// DirectlyAbove is the team one place better in its division's final order
// (league final rank within the division); "" for a division leader or a
// team without a rank.
func DirectlyAbove(c *offseason.Context, team domain.TeamID) domain.TeamID {
	me := c.League.Team(team)
	if me == nil || me.FinalRank == 0 {
		return ""
	}
	var best *offseason.Team
	for _, t := range c.League.Teams {
		if t.DivisionID == me.DivisionID && t.FinalRank > 0 && t.FinalRank < me.FinalRank && (best == nil || t.FinalRank > best.FinalRank) {
			best = t
		}
	}
	if best == nil {
		return ""
	}
	return best.ID
}

// strongestOf is a team's strongest piece, or nil.
func strongestOf(c *offseason.Context, team domain.TeamID) *gear.Piece {
	var best *gear.Piece
	for _, p := range c.GearOf(team) {
		if best == nil || gear.Stronger(*p, *best) {
			best = p
		}
	}
	return best
}

func (repossession) Eligible(c *offseason.Context, team domain.TeamID) bool {
	above := DirectlyAbove(c, team)
	return c.HasGear() && above != "" && strongestOf(c, above) != nil
}

// ChooseTargets takes the strongest piece of the team directly above (no
// draw); the receiver's weakest holder in its slot gets it.
func (repossession) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	above := DirectlyAbove(c, team)
	if !c.HasGear() || above == "" {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	p := strongestOf(c, above)
	if p == nil {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	t, err := takeTargets(c, team, []*gear.Piece{p}, r)
	t.Team = above
	return t, err
}

func (it repossession) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	return applyTake(c, team, t, gear.EventRepossessed, it.M.ID, func(p *gear.Piece) bool {
		pl := c.League.Player(p.Holder)
		return pl != nil && pl.TeamID == t.Team && t.Team == DirectlyAbove(c, team)
	})
}

// --- Hand-Me-Down ------------------------------------------------------

type handMeDown struct{ offseason.Base }

// handDown is the giver, receiver and piece: the best-geared player
// passes the least-geared other player the piece that gains them the most
// (PieceScore difference over what they hold in its slot), ties by slot.
func handDown(c *offseason.Context, team domain.TeamID) (giver, receiver domain.PlayerID, piece *gear.Piece) {
	if !c.HasGear() {
		return "", "", nil
	}
	best := c.BestGeared(team)
	if len(best) < 2 {
		return "", "", nil
	}
	giver = best[0]
	for _, id := range c.LeastGeared(team) {
		if id != giver {
			receiver = id
			break
		}
	}
	gain := 0
	for _, p := range c.League.Gear.Held(giver) { // slot order: ties go to the earlier slot
		ty, ok := c.TypeOf(p)
		if !ok || !c.CanHand(receiver, ty) || !c.Improves(receiver, p) {
			continue
		}
		if d := offseason.PieceScore(p) - offseason.PieceScore(c.League.Gear.InSlot(receiver, p.Slot)); d > gain {
			gain, piece = d, p
		}
	}
	return giver, receiver, piece
}

func (handMeDown) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, p := handDown(c, team)
	return p != nil
}

// ChooseTargets draws nothing: the giver, receiver and piece are fixed by
// the gear scores.
func (handMeDown) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	giver, receiver, p := handDown(c, team)
	if p == nil {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Gear: []string{p.Serial}, Players: []domain.PlayerID{receiver}, Params: map[string]any{"giver": string(giver)}}, nil
}

func (it handMeDown) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	giver := domain.PlayerID(paramString(t, "giver"))
	return applyTake(c, team, t, gear.EventHandedDown, it.M.ID, func(p *gear.Piece) bool {
		return p.Holder == giver && giver != "" && len(t.Players) == 1 && c.Improves(t.Players[0], p)
	})
}
