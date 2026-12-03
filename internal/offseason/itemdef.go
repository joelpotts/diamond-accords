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
)

// MaxEffectAdd caps a data item effect's add.
const MaxEffectAdd = 10

// ItemDef is a data item (content/items/*.yaml): attribute raises for
// targets it picks. Anything else needs a code item.
type ItemDef struct {
	ID          string   `yaml:"id"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Kind        Kind     `yaml:"kind"`
	Pool        string   `yaml:"pool"`
	Tags        []string `yaml:"tags"`
	Faction     string   `yaml:"faction"` // internal only
	Origin      string   `yaml:"origin"`  // internal only
	Version     int      `yaml:"version"`
	Target      Pick     `yaml:"target"`
	Effects     []Effect `yaml:"effects"`
}

// Pick is how a data item chooses targets.
type Pick struct {
	Pick     string `yaml:"pick"`     // random | stat | attr | role | everyone
	Among    Among  `yaml:"among"`    // all | position | pitcher | catcher (default all)
	Stat     string `yaml:"stat"`     // pick stat: a PlayerMetricKeys() key
	Attr     string `yaml:"attr"`     // pick attr: an attribute key
	Order    string `yaml:"order"`    // pick stat/attr: lowest | highest
	Count    int    `yaml:"count"`    // 1-9 (not for everyone; default 1)
	Fallback string `yaml:"fallback"` // pick stat only: random when every candidate's stat is 0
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

func (d *ItemDef) normalize() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.Target.Among == "" {
		d.Target.Among = AmongAll
	}
	if d.Target.Count == 0 && d.Target.Pick != PickEveryone {
		d.Target.Count = 1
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
	t := d.Target
	amongs := map[string][]Among{
		PickRandom:   {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickStat:     {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickAttr:     {AmongAll, AmongPosition, AmongPitcher, AmongCatcher},
		PickRole:     {AmongPitcher, AmongCatcher},
		PickEveryone: {AmongAll, AmongPosition},
	}
	if ok, known := amongs[t.Pick]; !known {
		add("target.pick %q: want random, stat, attr, role or everyone", t.Pick)
	} else if !slices.Contains(ok, t.Among) {
		add("target.among %q: not with pick %s", t.Among, t.Pick)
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
	case t.Pick == PickEveryone && t.Count != 0:
		add("target.count: not with pick everyone")
	case t.Pick != PickEveryone && (t.Count < 1 || t.Count > domain.LineupSize):
		add("target.count %d: want 1 to %d", t.Count, domain.LineupSize)
	}
	if t.Fallback != "" && (t.Fallback != PickRandom || t.Pick != PickStat) {
		add("target.fallback %q: only random, and only with pick stat", t.Fallback)
	}
	if n := len(d.Effects); n < 1 || n > 4 {
		add("effects: %d, want 1 to 4", n)
	}
	seen := map[string]bool{}
	for i, e := range d.Effects {
		def, ok := domain.AttrByKey(e.Attr)
		switch {
		case !ok:
			add("effect %d: attribute %q: unknown", i+1, e.Attr)
		case def.ID == domain.VsLHP || def.ID == domain.VsRHP:
			add("effect %d: %s runs -15 to 15: a data item can't raise it", i+1, e.Attr)
		}
		if e.Add < 1 || e.Add > MaxEffectAdd {
			add("effect %d: add %d: want 1 to %d (boons only)", i+1, e.Add, MaxEffectAdd)
		}
		if seen[e.Attr] {
			add("effect %d: %s twice", i+1, e.Attr)
		}
		seen[e.Attr] = true
	}
	return errors.Join(errs...)
}

// dataItem is a loaded data item.
type dataItem struct {
	def   *ItemDef
	attrs []domain.AttrID
}

var _ Item = (*dataItem)(nil)

func newDataItem(d *ItemDef) *dataItem {
	it := &dataItem{def: d}
	for _, e := range d.Effects {
		def, _ := domain.AttrByKey(e.Attr)
		it.attrs = append(it.attrs, def.ID)
	}
	return it
}

func (it *dataItem) Meta() Meta { return it.def.meta() }

// Eligible: some candidate has headroom in some effect attribute.
func (it *dataItem) Eligible(c *Context, team domain.TeamID) bool {
	return len(c.WithHeadroom(c.Members(team, it.def.Target.Among), it.attrs)) > 0
}

// order is the candidates in preference order.
func (it *dataItem) order(c *Context, team domain.TeamID, r *rand.Rand) []domain.PlayerID {
	t := it.def.Target
	members := c.Members(team, t.Among)
	switch t.Pick {
	case PickRandom:
		return Shuffled(r, members)
	case PickStat:
		if t.Fallback == PickRandom && c.StatAllZero(members, t.Stat) {
			return Shuffled(r, members)
		}
		return c.ByStat(team, t.Among, t.Stat, t.Order)
	case PickAttr:
		def, _ := domain.AttrByKey(t.Attr)
		return c.ByAttr(team, t.Among, def.ID, t.Order)
	}
	return members // role, everyone
}

// ChooseTargets takes the first count candidates with headroom (every one
// for pick everyone).
func (it *dataItem) ChooseTargets(c *Context, team domain.TeamID, r *rand.Rand) (Targets, error) {
	ps := c.WithHeadroom(it.order(c, team, r), it.attrs)
	if len(ps) == 0 {
		return Targets{}, ErrNoTarget
	}
	if it.def.Target.Pick != PickEveryone {
		ps = ps[:min(len(ps), it.def.Target.Count)]
	}
	return Targets{Players: ps}, nil
}

// Apply raises each target; one change per player that moved.
func (it *dataItem) Apply(c *Context, _ domain.TeamID, t Targets) ([]Change, error) {
	adds := make([]AttrAdd, len(it.attrs))
	for i, a := range it.attrs {
		adds[i] = AttrAdd{Attr: a, Amount: it.def.Effects[i].Add}
	}
	var out []Change
	for _, p := range t.Players {
		if ch, ok := c.Raise(p, adds); ok {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return nil, ErrNoTarget
	}
	return out, nil
}
