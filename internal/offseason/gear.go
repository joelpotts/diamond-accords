package offseason

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/gear"
)

// GearState is the league's gear during one offseason (E20.2): every piece
// in play, held or in the Lost & Found. It lives on League so the Reveal's
// rollback of an item that can't apply rolls its gear back too. Items
// change it only through the Context's gear helpers, which log one event
// per change.
type GearState struct {
	Catalog *gear.Catalog `json:"-"`
	Weights gear.Weights  `json:"-"`
	// Pieces are every piece not melted before this offseason, by serial.
	// A piece melted now stays (RetiredInto set) until it's saved.
	Pieces map[string]*gear.Piece `json:"pieces"`
	// Next is the next number of each type that has pieces; absent: 1.
	Next map[string]int `json:"next"`
	// Fresh are the serials made this offseason (inserted, not updated).
	Fresh []string `json:"fresh,omitempty"`
	// Log is every gear event this offseason, in order: one per ChangeGear
	// row, in the same order as the Reveal's ChangeGear rows.
	Log []GearLog `json:"log,omitempty"`
}

// GearLog is one logged gear event.
type GearLog struct {
	Serial string     `json:"serial"`
	Event  gear.Event `json:"event"`
}

// Clone is a deep copy.
func (g *GearState) Clone() *GearState {
	if g == nil {
		return nil
	}
	c := *g
	c.Pieces = make(map[string]*gear.Piece, len(g.Pieces))
	for s, p := range g.Pieces {
		cp := p.Clone()
		c.Pieces[s] = &cp
	}
	c.Next = maps.Clone(g.Next)
	c.Fresh = slices.Clone(g.Fresh)
	c.Log = slices.Clone(g.Log)
	return &c
}

// Active lists the pieces still in play (not melted), by serial.
func (g *GearState) Active() []*gear.Piece {
	var out []*gear.Piece
	for _, s := range slices.Sorted(maps.Keys(g.Pieces)) {
		if p := g.Pieces[s]; p.RetiredInto == "" {
			out = append(out, p)
		}
	}
	return out
}

// Held lists a player's pieces in slot order.
func (g *GearState) Held(player domain.PlayerID) []*gear.Piece {
	var out []*gear.Piece
	for _, p := range g.Active() {
		if p.Holder == player {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b *gear.Piece) int {
		return slices.Index(gear.Slots, a.Slot) - slices.Index(gear.Slots, b.Slot)
	})
	return out
}

// InSlot is the piece a player holds in a slot, or nil.
func (g *GearState) InSlot(player domain.PlayerID, slot gear.Slot) *gear.Piece {
	for _, p := range g.Held(player) {
		if p.Slot == slot {
			return p
		}
	}
	return nil
}

// LostAndFound lists the pieces without a holder, by serial.
func (g *GearState) LostAndFound() []*gear.Piece {
	var out []*gear.Piece
	for _, p := range g.Active() {
		if p.Holder == "" {
			out = append(out, p)
		}
	}
	return out
}

// GearOf is the team's held pieces, by serial.
func (c *Context) GearOf(team domain.TeamID) []*gear.Piece {
	var out []*gear.Piece
	for _, p := range c.League.Gear.Active() {
		if pl := c.League.Player(p.Holder); pl != nil && pl.TeamID == team {
			out = append(out, p)
		}
	}
	return out
}

// HasGear reports whether gear is loaded: without it, gear items are
// never eligible.
func (c *Context) HasGear() bool {
	return c.League != nil && c.League.Gear != nil && c.League.Gear.Catalog != nil
}

// lineupPos is a player's position in their team's lineup.
func (c *Context) lineupPos(id domain.PlayerID) (domain.Position, bool) {
	p := c.League.Player(id)
	if p == nil {
		return 0, false
	}
	t := c.League.Team(p.TeamID)
	if t == nil {
		return 0, false
	}
	for _, s := range t.Lineup {
		if s.PlayerID == id {
			return s.Position, true
		}
	}
	return 0, false
}

// lineupIndex is a player's batting-order slot (0-8), 9 when not found.
func (c *Context) lineupIndex(id domain.PlayerID) int {
	p := c.League.Player(id)
	if p == nil {
		return domain.LineupSize
	}
	if t := c.League.Team(p.TeamID); t != nil {
		for i, s := range t.Lineup {
			if s.PlayerID == id {
				return i
			}
		}
	}
	return domain.LineupSize
}

// LineupOrder is the team's players in batting order.
func (c *Context) LineupOrder(team domain.TeamID) []domain.PlayerID {
	t := c.League.Team(team)
	if t == nil {
		return nil
	}
	out := make([]domain.PlayerID, 0, domain.LineupSize)
	for _, s := range t.Lineup {
		out = append(out, s.PlayerID)
	}
	return out
}

// CanHand reports whether a type's pieces may be handed to a player
// (its for and positions, by their lineup position).
func (c *Context) CanHand(player domain.PlayerID, t gear.Type) bool {
	pos, ok := c.lineupPos(player)
	return ok && t.HandedTo(pos == domain.PosP, pos)
}

// AbilityUsable reports whether a player could use an ability (their draw
// group may draw it): what decides if a Prototype's ability is attached
// in their games (E20.1).
func (c *Context) AbilityUsable(player domain.PlayerID, id string) bool {
	pos, ok := c.lineupPos(player)
	if !ok || c.Abilities == nil {
		return false
	}
	group := abilities.DrawPosition
	if pos == domain.PosP {
		group = abilities.DrawPitcher
	}
	return slices.Contains(c.Abilities.Drawable(group), id)
}

// PieceScore is a piece's weight for "best-geared" and "least gear":
// rarity rank × 10 + bonus total (Standard = 1, Custom = 2, Prototype = 3).
func PieceScore(p *gear.Piece) int {
	if p == nil {
		return 0
	}
	return (p.Rarity.Rank()+1)*10 + p.Total()
}

// GearScore is the sum of a player's pieces' scores.
func (c *Context) GearScore(player domain.PlayerID) int {
	n := 0
	for _, p := range c.League.Gear.Held(player) {
		n += PieceScore(p)
	}
	return n
}

// weaker orders two holders' pieces in a slot, weakest first: an empty
// slot is the weakest of all.
func weaker(a, b *gear.Piece) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	case gear.Stronger(*b, *a):
		return -1
	case gear.Stronger(*a, *b):
		return 1
	}
	return 0
}

// WeakestHolder is the team's player with the weakest gear in a slot (an
// empty slot first), ties by lineup slot, among the players ok accepts
// (nil: all). "" when nobody qualifies.
func (c *Context) WeakestHolder(team domain.TeamID, slot gear.Slot, ok func(domain.PlayerID) bool) domain.PlayerID {
	var ids []domain.PlayerID
	for _, id := range c.LineupOrder(team) {
		if ok == nil || ok(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	g := c.League.Gear
	slices.SortStableFunc(ids, func(a, b domain.PlayerID) int { return weaker(g.InSlot(a, slot), g.InSlot(b, slot)) })
	return ids[0]
}

// Improves reports whether p would be held by player: their slot is empty
// or p is the stronger piece.
func (c *Context) Improves(player domain.PlayerID, p *gear.Piece) bool {
	held := c.League.Gear.InSlot(player, p.Slot)
	return held == nil || (held.Serial != p.Serial && gear.Stronger(*p, *held))
}

// Prospect is the piece a type would make at its native rarity, without
// names: for comparing before anything is made.
func (c *Context) Prospect(t gear.Type) *gear.Piece {
	g := c.League.Gear
	n := max(g.Next[t.ID], 1)
	serial, _ := gear.Serial(t.ID, min(n, gear.MaxNumber))
	return &gear.Piece{Serial: serial, TypeID: t.ID, Number: n, Slot: t.Slot, Rarity: t.Rarity, Bonuses: t.Bonuses, Ability: t.Ability}
}

// GearNameStream is the stream an item's gear names are drawn from in
// Apply (offseason.gearnames:<team>:<item>): Apply gets no stream, and
// names don't change what an item targets.
func GearNameStream(seed uint64, team domain.TeamID, item string) *rand.Rand {
	return rng.New(seed).Stream("offseason.gearnames:" + string(team) + ":" + item)
}

// MakeGear makes the next piece of a type at rarity for holder (it isn't
// held yet: ReceiveGear gives it), records it as fresh and returns it.
func (c *Context) MakeGear(typeID string, rarity gear.Rarity, holder domain.PlayerID, source string, r *rand.Rand) (*gear.Piece, error) {
	g := c.League.Gear
	pl := c.League.Player(holder)
	if pl == nil {
		return nil, fmt.Errorf("offseason: make gear: no player %s", holder)
	}
	n := max(g.Next[typeID], 1)
	p, err := gear.Make(g.Catalog, typeID, rarity, pl.Player, n, r)
	if err != nil {
		return nil, err
	}
	g.Next[typeID] = n + 1
	p.Holder, p.Source, p.AcquiredSeason, p.CreatedSeason = "", source, c.SeasonNumber, c.SeasonNumber
	g.Pieces[p.Serial] = &p
	g.Fresh = append(g.Fresh, p.Serial)
	return &p, nil
}

// GearSnapshot is a piece in a ChangeGear row's Before/After (Extra): the
// public facts, never hidden attributes. A piece that didn't exist yet
// has no Before.
type GearSnapshot struct {
	Serial       string         `json:"serial"`
	Name         string         `json:"name"`
	Slot         string         `json:"slot"`
	Rarity       string         `json:"rarity"`
	Bonuses      map[string]int `json:"bonuses"`
	Ability      string         `json:"ability,omitempty"`
	HolderPlayer string         `json:"holderPlayerId,omitempty"`
	HolderTeam   string         `json:"holderTeamId,omitempty"`
	Event        string         `json:"event,omitempty"` // After only: the gear_events kind
	Fallback     string         `json:"fallback,omitempty"`
	RetiredInto  string         `json:"retiredInto,omitempty"`
}

func (s GearSnapshot) extra() map[string]any {
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ParseGearSnapshot reads a GearSnapshot back from a stored snapshot.
func ParseGearSnapshot(s Snapshot) (GearSnapshot, bool) {
	if len(s.Extra) == 0 {
		return GearSnapshot{}, false
	}
	b, err := json.Marshal(s.Extra)
	if err != nil {
		return GearSnapshot{}, false
	}
	var out GearSnapshot
	if json.Unmarshal(b, &out) != nil || out.Serial == "" {
		return GearSnapshot{}, false
	}
	return out, true
}

func (c *Context) gearSnapshot(p *gear.Piece) GearSnapshot {
	s := GearSnapshot{Serial: p.Serial, Name: p.Name, Slot: string(p.Slot), Rarity: string(p.Rarity),
		Bonuses: maps.Clone(p.Bonuses), Ability: p.Ability, HolderPlayer: string(p.Holder), RetiredInto: p.RetiredInto}
	if pl := c.League.Player(p.Holder); pl != nil {
		s.HolderTeam = string(pl.TeamID)
	}
	return s
}

func (c *Context) teamOf(id domain.PlayerID) domain.TeamID {
	if pl := c.League.Player(id); pl != nil {
		return pl.TeamID
	}
	return ""
}

// logGear records one gear event for p (already changed) and returns its
// ledger row: before is p's state before (nil for a new piece), from the
// player it left.
func (c *Context) logGear(before *GearSnapshot, p *gear.Piece, kind string, from domain.PlayerID, source string) Change {
	after := c.gearSnapshot(p)
	after.Event = kind
	ev := gear.Event{SeasonNumber: c.SeasonNumber, Kind: kind, FromPlayer: from, ToPlayer: p.Holder,
		FromTeam: c.teamOf(from), ToTeam: c.teamOf(p.Holder), Source: source}
	c.League.Gear.Log = append(c.League.Gear.Log, GearLog{Serial: p.Serial, Event: ev})
	ch := Change{Kind: ChangeGear, PlayerID: p.Holder, Targets: Targets{Gear: []string{p.Serial}}, After: Snapshot{Extra: after.extra()}}
	if ch.PlayerID == "" {
		ch.PlayerID = from
	}
	if before != nil {
		ch.Before = Snapshot{Extra: before.extra()}
	}
	if ft, tt := ev.FromTeam, ev.ToTeam; ft != "" && tt != "" && ft != tt {
		ch.OtherTeamID = ft
	}
	return ch
}

// GiveGear moves (or, for a fresh piece, issues) p to player in its slot,
// with one rule for every gear move (E20.2): an empty slot holds it; a
// full one keeps the stronger piece (gear.Stronger) and sends the weaker,
// whichever arrived, to the Lost & Found with a "lost" event. Every move
// sets the piece's source (the item) and acquired season. kind is the
// gear_events kind of the move (made, claimed, stolen...).
func (c *Context) GiveGear(p *gear.Piece, player domain.PlayerID, kind, source string) ([]Change, error) {
	if c.League.Player(player) == nil {
		return nil, fmt.Errorf("offseason: give gear %s: no player %s", p.Serial, player)
	}
	var before *GearSnapshot
	if !slices.Contains(c.League.Gear.Fresh, p.Serial) || kind != gear.EventMade {
		b := c.gearSnapshot(p)
		before = &b
	}
	from := p.Holder
	held := c.League.Gear.InSlot(player, p.Slot)
	var out []Change
	if held != nil && held.Serial != p.Serial && gear.Stronger(*held, *p) {
		// The arriving piece is the weaker: straight to the Lost & Found.
		p.Holder, p.Source, p.AcquiredSeason = "", source, c.SeasonNumber
		return append(out, c.logGear(before, p, kind, from, source)), nil
	}
	p.Holder, p.Source, p.AcquiredSeason = player, source, c.SeasonNumber
	out = append(out, c.logGear(before, p, kind, from, source))
	if held != nil && held.Serial != p.Serial {
		hb := c.gearSnapshot(held)
		held.Holder, held.Source, held.AcquiredSeason = "", source, c.SeasonNumber
		out = append(out, c.logGear(&hb, held, gear.EventLost, player, source))
	}
	return out, nil
}

// UpgradeGear raises a held piece one rarity for its holder
// (Catalog.Upgrade, an "upgraded" event).
func (c *Context) UpgradeGear(p *gear.Piece, source string, r *rand.Rand) (Change, error) {
	pl := c.League.Player(p.Holder)
	if pl == nil {
		return Change{}, ErrNoTarget
	}
	before := c.gearSnapshot(p)
	up, err := c.League.Gear.Catalog.Upgrade(*p, pl.Player, r)
	if err != nil {
		return Change{}, err
	}
	up.Source, up.AcquiredSeason = source, c.SeasonNumber
	*p = up
	return c.logGear(&before, p, gear.EventUpgraded, "", source), nil
}

// TypeOf is a piece's catalog type.
func (c *Context) TypeOf(p *gear.Piece) (gear.Type, bool) {
	return c.League.Gear.Catalog.Type(p.TypeID)
}

// TypesOf lists the catalog's types of a native rarity (and slot, when
// slot isn't ""), by ID.
func (c *Context) TypesOf(rarity gear.Rarity, slot gear.Slot) []gear.Type {
	var out []gear.Type
	for _, t := range c.League.Gear.Catalog.Types() {
		if t.Rarity == rarity && (slot == "" || t.Slot == slot) {
			out = append(out, t)
		}
	}
	return out
}

// Fits reports whether a new piece of type t at its native rarity can go
// to player: they can be handed it, its ability (a Prototype's) is usable
// by them, and it would be held (empty slot or stronger).
func (c *Context) Fits(player domain.PlayerID, t gear.Type) bool {
	if !c.CanHand(player, t) || (t.Ability != "" && !c.AbilityUsable(player, t.Ability)) {
		return false
	}
	return c.Improves(player, c.Prospect(t))
}

// sortPlayersByScore orders ids by GearScore (desc when best), ties by
// lineup slot.
func (c *Context) sortPlayersByScore(ids []domain.PlayerID, best bool) {
	slices.SortStableFunc(ids, func(a, b domain.PlayerID) int {
		sa, sb := c.GearScore(a), c.GearScore(b)
		if best {
			sa, sb = sb, sa
		}
		return cmp.Or(cmp.Compare(sa, sb), cmp.Compare(c.lineupIndex(a), c.lineupIndex(b)))
	})
}

// BestGeared and LeastGeared are the team's players by gear score, ties by
// lineup slot.
func (c *Context) BestGeared(team domain.TeamID) []domain.PlayerID {
	ids := c.LineupOrder(team)
	c.sortPlayersByScore(ids, true)
	return ids
}

// LeastGeared is BestGeared reversed in score (ties still by lineup slot).
func (c *Context) LeastGeared(team domain.TeamID) []domain.PlayerID {
	ids := c.LineupOrder(team)
	c.sortPlayersByScore(ids, false)
	return ids
}

// RecordGear logs an event an item made by changing a piece directly (the
// Workshop's crafted and melted pieces) and returns its ledger row; from
// is the player it left ("" when it stayed with its holder).
func (c *Context) RecordGear(before GearSnapshot, p *gear.Piece, kind string, from domain.PlayerID, source string) Change {
	return c.logGear(&before, p, kind, from, source)
}

// Snap is a piece's public state now, for RecordGear's before.
func (c *Context) Snap(p *gear.Piece) GearSnapshot { return c.gearSnapshot(p) }
