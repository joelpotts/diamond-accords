package offseason

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
)

// Data item picks: how a data item chooses its targets.
const (
	PickRandom   = "random"   // a random player of among
	PickStat     = "stat"     // by a player metric of the audited season
	PickAttr     = "attr"     // by an attribute
	PickRole     = "role"     // the pitcher or the catcher
	PickEveryone = "everyone" // every player of among with headroom
	PickRest     = "rest"     // every player an earlier change of the item didn't pick (E19.2)
)

// MaxEffectAdd caps a data item effect's add.
const MaxEffectAdd = 10

// ItemDef is a data item (content/items/*.yaml): attribute raises for
// targets it picks. Anything else needs a code item. An item is one
// change (target and effects at the top level) or a list of changes
// (E19.2), applied in order.
type ItemDef struct {
	ID          string      `yaml:"id"`
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Kind        Kind        `yaml:"kind"`
	Pool        string      `yaml:"pool"`
	Tags        []string    `yaml:"tags"`
	Faction     string      `yaml:"faction"` // internal only
	Origin      string      `yaml:"origin"`  // internal only
	Version     int         `yaml:"version"`
	Target      *Pick       `yaml:"target"`  // one change: its target ...
	Effects     []Effect    `yaml:"effects"` // ... and its effects
	Changes     []ChangeDef `yaml:"changes"` // or several changes

	mixed bool // both forms were written (an error)
}

// ChangeDef is one change of a data item: a target and its effects.
type ChangeDef struct {
	Target  Pick     `yaml:"target"`
	Effects []Effect `yaml:"effects"`
}

// Pick is how a data item chooses targets.
type Pick struct {
	Pick     string `yaml:"pick"`     // random | stat | attr | role | everyone | rest
	Among    Among  `yaml:"among"`    // all | position | pitcher | catcher (default all)
	Stat     string `yaml:"stat"`     // pick stat: a PlayerMetricKeys() key
	Attr     string `yaml:"attr"`     // pick attr: an attribute key
	Order    string `yaml:"order"`    // pick stat/attr: lowest | highest
	Count    int    `yaml:"count"`    // 1-9 (not for everyone or rest; default 1)
	Fallback string `yaml:"fallback"` // pick stat only: random when every candidate's stat is 0
	// RequiresScaled keeps only candidates holding an ability that scales
	// with this attribute (Leadership, Stamina or Durability; E24.4). With
	// none, the change is skipped (E19.2).
	RequiresScaled string `yaml:"requires_scaled"`
}

// Effect is one attribute raise of a data item.
type Effect struct {
	Attr string `yaml:"attr"`
	Add  int    `yaml:"add"`
}

func (d *ItemDef) meta() Meta {
	return Meta{ID: d.ID, Name: d.Name, Description: d.Description, Kind: d.Kind, Pool: d.Pool, Tags: d.Tags,
		Faction: d.Faction, Origin: d.Origin, Version: d.Version}
}

// shorthand reports whether the item is written as one change at the top
// level (target and effects) rather than a changes list.
func (d *ItemDef) shorthand() bool { return d.Target != nil || len(d.Effects) > 0 }

func (d *ItemDef) normalize() {
	if d.Version == 0 {
		d.Version = 1
	}
	d.mixed = d.shorthand() && len(d.Changes) > 0
	if d.shorthand() && len(d.Changes) == 0 {
		var t Pick
		if d.Target != nil {
			t = *d.Target
		}
		d.Changes = []ChangeDef{{Target: t, Effects: d.Effects}}
	}
	for i := range d.Changes {
		t := &d.Changes[i].Target
		if t.Among == "" {
			t.Among = AmongAll
		}
		if t.Count == 0 && t.Pick != PickEveryone && t.Pick != PickRest {
			t.Count = 1
		}
	}
	m := d.meta()
	m.normalize()
	d.Pool = m.Pool
}

// validate reports every problem with a normalized definition.
func (d *ItemDef) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if err := d.meta().validate(); err != nil {
		errs = append(errs, err)
	}
	if d.Kind != KindUpgrade && d.Kind != KindTeam {
		add("kind %q: a data item is upgrade or team (anything else needs code)", d.Kind)
	}
	switch {
	case d.mixed:
		add("both target/effects and changes: want one or the other")
	case len(d.Changes) == 0:
		add("no change: want target and effects, or changes")
	case len(d.Changes) > 4:
		add("changes: %d, want 1 to 4", len(d.Changes))
	}
	for i, ch := range d.Changes {
		prefix := ""
		if !d.shorthand() {
			prefix = fmt.Sprintf("change %d: ", i+1)
		}
		for _, err := range ch.validate(i) {
			errs = append(errs, fmt.Errorf("%s%w", prefix, err))
		}
	}
	return errors.Join(errs...)
}

func (ch ChangeDef) validate(index int) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	t := ch.Target
	amongs := map[string][]Among{
		PickRandom:   {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickStat:     {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickAttr:     {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickRole:     {AmongPitcher, AmongCatcher},
		PickEveryone: {AmongAll, AmongPosition},
		PickRest:     {AmongAll},
	}
	if ok, known := amongs[t.Pick]; !known {
		add("target.pick %q: want random, stat, attr, role, everyone or rest", t.Pick)
	} else if !slices.Contains(ok, t.Among) {
		add("target.among %q: not with pick %s", t.Among, t.Pick)
	}
	if t.Pick == PickRest && index == 0 {
		add("target.pick rest: not in an item's first change (there's no earlier pick)")
	}
	if t.Pick == PickStat {
		if _, ok := PlayerMetric(t.Stat); !ok {
			add("target.stat %q: not a player metric", t.Stat)
		}
	} else if t.Stat != "" {
		add("target.stat: only with pick stat")
	}
	if t.Pick == PickAttr {
		if _, ok := domain.AttrByKey(t.Attr); !ok {
			add("target.attr %q: unknown attribute", t.Attr)
		}
	} else if t.Attr != "" {
		add("target.attr: only with pick attr")
	}
	switch {
	case t.Pick == PickStat || t.Pick == PickAttr:
		if t.Order != OrderLowest && t.Order != OrderHighest {
			add("target.order %q: want lowest or highest", t.Order)
		}
	case t.Order != "":
		add("target.order: only with pick stat or attr")
	}
	switch {
	case (t.Pick == PickEveryone || t.Pick == PickRest) && t.Count != 0:
		add("target.count: not with pick %s", t.Pick)
	case t.Pick != PickEveryone && t.Pick != PickRest && (t.Count < 1 || t.Count > domain.LineupSize):
		add("target.count %d: want 1 to %d", t.Count, domain.LineupSize)
	}
	if t.Fallback != "" && (t.Fallback != PickRandom || t.Pick != PickStat) {
		add("target.fallback %q: only random, and only with pick stat", t.Fallback)
	}
	if t.RequiresScaled != "" {
		if def, ok := domain.AttrByKey(t.RequiresScaled); !ok || !def.AbilityOnly {
			add("target.requires_scaled %q: want Leadership, Stamina or Durability", t.RequiresScaled)
		}
		if index == 0 {
			add("target.requires_scaled: not in an item's first change (it decides eligibility)")
		}
	}
	if n := len(ch.Effects); n < 1 || n > 4 {
		add("effects: %d, want 1 to 4", n)
	}
	seen := map[string]bool{}
	for i, e := range ch.Effects {
		def, ok := domain.AttrByKey(e.Attr)
		switch {
		case !ok:
			add("effect %d: attribute %q: unknown", i+1, e.Attr)
		case def.ID == domain.VsLHP || def.ID == domain.VsRHP:
			add("effect %d: %s runs -15 to 15: a data item can't raise it", i+1, e.Attr)
		case def.AbilityOnly && t.RequiresScaled == "":
			add("effect %d: %s only matters to a player whose abilities scale with it: add requires_scaled: %s", i+1, e.Attr, e.Attr)
		}
		if e.Add < 1 || e.Add > MaxEffectAdd {
			add("effect %d: add %d: want 1 to %d (boons only)", i+1, e.Add, MaxEffectAdd)
		}
		if seen[e.Attr] {
			add("effect %d: %s twice", i+1, e.Attr)
		}
		seen[e.Attr] = true
	}
	return errs
}

// dataItem is a loaded data item.
type dataItem struct {
	def  *ItemDef
	adds [][]AttrAdd // per change, in effect order
}

var _ Item = (*dataItem)(nil)

func newDataItem(d *ItemDef) *dataItem {
	it := &dataItem{def: d}
	for _, ch := range d.Changes {
		var adds []AttrAdd
		for _, e := range ch.Effects {
			def, _ := domain.AttrByKey(e.Attr)
			adds = append(adds, AttrAdd{Attr: def.ID, Amount: e.Add})
		}
		it.adds = append(it.adds, adds)
	}
	return it
}

func (it *dataItem) Meta() Meta { return it.def.meta() }

// blocked: every attribute of adds is at its cap for p.
func (c *Context) blocked(p domain.PlayerID, adds []AttrAdd) bool {
	return !slices.ContainsFunc(adds, func(a AttrAdd) bool { return c.Headroom(p, a.Attr) > 0 })
}

// fits: every attribute of adds gets its full amount for p.
func (c *Context) fits(p domain.PlayerID, adds []AttrAdd) bool {
	return !slices.ContainsFunc(adds, func(a AttrAdd) bool { return c.Headroom(p, a.Attr) < a.Amount })
}

// candidates is change i's candidates in preference order: one shuffle
// for a random pick (drawn from r), a ranking for stat and attr, batting
// order otherwise; only holders of a scaling ability with requires_scaled;
// for rest, the players earlier changes didn't pick.
func (it *dataItem) candidates(c *Context, team domain.TeamID, i int, r *rand.Rand, picked []domain.PlayerID) []domain.PlayerID {
	t := it.def.Changes[i].Target
	members := c.Members(team, t.Among)
	var order []domain.PlayerID
	switch t.Pick {
	case PickRandom:
		order = Shuffled(r, members)
	case PickStat:
		if t.Fallback == PickRandom && c.StatAllZero(members, t.Stat) {
			order = Shuffled(r, members)
		} else {
			order = c.ByStat(team, t.Among, t.Stat, t.Order)
		}
	case PickAttr:
		def, _ := domain.AttrByKey(t.Attr)
		order = c.ByAttr(team, t.Among, def.ID, t.Order)
	case PickRest:
		order = slices.DeleteFunc(members, func(p domain.PlayerID) bool { return slices.Contains(picked, p) })
	default:
		order = members // role, everyone
	}
	if t.RequiresScaled != "" {
		def, _ := domain.AttrByKey(t.RequiresScaled)
		order = slices.DeleteFunc(order, func(p domain.PlayerID) bool { return !c.ScalesWith(p, def.ID) })
	}
	return order
}

// pick chooses change i's targets from its candidates (E19.2 rule 1.4):
// everyone and rest take every unblocked candidate; the others take, up
// to count, the candidates that get every amount in full (pass 1), then
// fill up with the first unblocked ones, which get clamped amounts (pass
// 2). Blocked candidates are never picked.
func (it *dataItem) pick(c *Context, i int, cands []domain.PlayerID) []domain.PlayerID {
	t, adds := it.def.Changes[i].Target, it.adds[i]
	if t.Pick == PickEveryone || t.Pick == PickRest {
		return slices.DeleteFunc(slices.Clone(cands), func(p domain.PlayerID) bool { return c.blocked(p, adds) })
	}
	var out []domain.PlayerID
	for _, p := range cands {
		if len(out) < t.Count && c.fits(p, adds) {
			out = append(out, p)
		}
	}
	for _, p := range cands {
		if len(out) < t.Count && !slices.Contains(out, p) && !c.blocked(p, adds) {
			out = append(out, p)
		}
	}
	// Keep the candidates' order, so pass 2's picks don't jump ahead.
	slices.SortStableFunc(out, func(a, b domain.PlayerID) int { return slices.Index(cands, a) - slices.Index(cands, b) })
	return out
}

// Eligible: the first change has an unblocked candidate.
func (it *dataItem) Eligible(c *Context, team domain.TeamID) bool {
	adds := it.adds[0]
	return slices.ContainsFunc(c.Members(team, it.def.Changes[0].Target.Among), func(p domain.PlayerID) bool { return !c.blocked(p, adds) })
}

// ChooseTargets picks each change's targets in order (one shuffle per
// random change, from r). The first change must find someone; a later one
// that finds nobody (requires_scaled with no holder, everyone capped) is
// skipped. Targets.Changes holds each change's players, Targets.Players
// every target once, in order.
func (it *dataItem) ChooseTargets(c *Context, team domain.TeamID, r *rand.Rand) (Targets, error) {
	var t Targets
	var picked []domain.PlayerID
	for i := range it.def.Changes {
		ps := it.pick(c, i, it.candidates(c, team, i, r, picked))
		if i == 0 && len(ps) == 0 {
			return Targets{}, ErrNoTarget
		}
		t.Changes = append(t.Changes, ps)
		for _, p := range ps {
			if !slices.Contains(picked, p) {
				picked = append(picked, p)
			}
		}
	}
	t.Players = picked
	return t, nil
}

// Apply raises each change's targets, and returns one change per player
// that moved: an item's changes to one player are one ledger row (and one
// attributes version when saved), listing only the attributes that moved.
func (it *dataItem) Apply(c *Context, _ domain.TeamID, t Targets) ([]Change, error) {
	if len(t.Changes) != len(it.adds) {
		if len(it.adds) != 1 || len(t.Players) == 0 {
			return nil, ErrNoTarget
		}
		t.Changes = [][]domain.PlayerID{t.Players} // a one-change item's targets from before E19.2
	}
	byPlayer := map[domain.PlayerID]int{}
	var out []Change
	for i, ps := range t.Changes {
		for _, p := range ps {
			ch, ok := c.Raise(p, it.adds[i])
			if !ok {
				continue
			}
			j, seen := byPlayer[p]
			if !seen {
				byPlayer[p] = len(out)
				out = append(out, ch)
				continue
			}
			prev := &out[j]
			for k, v := range ch.Before.Attrs {
				if _, had := prev.Before.Attrs[k]; !had {
					prev.Before.Attrs[k] = v
				}
			}
			for k, v := range ch.After.Attrs {
				prev.After.Attrs[k] = v
			}
			prev.After.Visible = ch.After.Visible
		}
	}
	if len(out) == 0 {
		return nil, ErrNoTarget
	}
	return out, nil
}
