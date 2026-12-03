package abilities

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/hooks"
)

// CodeHook is what a code ability implements (E9.2): when it runs and what
// it does. The registry supplies the rest of hooks.Hook (its ID,
// ability:<id>:<owner>; its source, ability:<id>; its version and
// priority, from Meta), so a code ability can't get them wrong. Add
// EventTypes() []string (hooks.EventFilter) to use PhaseOnEvent.
type CodeHook interface {
	Phases() []hooks.Phase
	Handle(hc *hooks.Context) error
}

// Factory builds one player's code ability for one game. It must be
// deterministic and side-effect free (a replay builds it again), and keep
// per-game state in the hook it returns, never in package variables.
// side is the owner's team: 0 away, 1 home. params are the player's
// ability params. scaled are the owner's Leadership, Stamina and
// Durability at game start (E24.4); zero unless Meta.ScalesWith names
// them.
type Factory func(owner domain.PlayerID, side int, params map[string]any, scaled kit.Scaled) (CodeHook, error)

// Meta describes a code ability, like a data ability's definition does.
type Meta struct {
	Name, Description string
	Faction, Origin   string // internal only, as for data abilities
	Version           string // bump it on any change to what it does
	Owner             string // batter, pitcher, fielder, runner or any
	DrawFor           []string
	Polarity          string // positive (default) or negative
	Importance        int    // its announcements'; 0 means 1
	Priority          int    // its hook's; 0 means 100
	NarrationKey      string // ability.<id>.trigger
	// ScalesWith are the attributes it scales with (kit.ScalingAttrs, E24.4):
	// what E19.2's requires_scaled and E20.1's Prototype check read.
	ScalesWith []string
}

type codeAbility struct {
	id   string
	meta Meta
	new  Factory
}

var code = struct {
	sync.RWMutex
	m map[string]codeAbility
}{m: map[string]codeAbility{}}

// CodeFactory is the hook factory name of code ability id (E8.5).
func CodeFactory(id string) string { return "abilities.code." + id }

// Register adds a code ability. Call it from an init in
// internal/abilities/code. A duplicate or an invalid Meta panics: both
// are programming errors.
func Register(id string, f Factory, meta Meta) {
	if err := meta.normalize(id); err != nil {
		panic("abilities: Register " + id + ": " + err.Error())
	}
	code.Lock()
	if _, dup := code.m[id]; dup {
		code.Unlock()
		panic("abilities: code ability " + id + " registered twice")
	}
	ca := codeAbility{id: id, meta: meta, new: f}
	code.m[id] = ca
	code.Unlock()
	hooks.Register(CodeFactory(id), meta.Version, ca.build)
}

func (m *Meta) normalize(id string) error {
	var errs []error
	if !idRE.MatchString(id) {
		errs = append(errs, fmt.Errorf("id %q: want %s", id, idRE))
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Description) == "" || m.Version == "" {
		errs = append(errs, errors.New("name, description and version are required"))
	}
	if !slices.Contains(Factions, m.Faction) || strings.TrimSpace(m.Origin) == "" {
		errs = append(errs, errors.New("a lore faction and an origin are required"))
	}
	switch m.Owner {
	case OwnerBatter, OwnerPitcher, OwnerFielder, OwnerRunner, OwnerAny:
	default:
		errs = append(errs, fmt.Errorf("owner %q", m.Owner))
	}
	for _, a := range m.ScalesWith {
		if !slices.Contains(kit.ScalingAttrs, a) {
			errs = append(errs, fmt.Errorf("scales with %q: want one of %s", a, strings.Join(kit.ScalingAttrs, ", ")))
		}
	}
	m.ScalesWith = slices.Compact(slices.Sorted(slices.Values(m.ScalesWith)))
	if m.Polarity == "" {
		m.Polarity = "positive"
	}
	if m.Polarity != "positive" && m.Polarity != "negative" {
		errs = append(errs, fmt.Errorf("polarity %q", m.Polarity))
	}
	if m.Importance == 0 {
		m.Importance = 1
	}
	if m.Priority == 0 {
		m.Priority = 100
	}
	if len(m.DrawFor) == 0 {
		d := Def{Owner: m.Owner}
		d.normalize()
		m.DrawFor = d.DrawFor
	}
	return errors.Join(errs...)
}

// build is the code ability's hooks factory: the owner, side and params
// come from the spec, the owner's scaling attributes from the setup.
func (ca codeAbility) build(s hooks.Spec, env hooks.BuildEnv) (hooks.Hook, error) {
	owner, _ := s.Params["owner"].(string)
	side, ok := s.Params["side"].(float64)
	if owner == "" || !ok {
		return nil, fmt.Errorf("spec %s: owner and side are required", s.ID)
	}
	params, _ := s.Params["params"].(map[string]any)
	var scaled kit.Scaled
	if len(ca.meta.ScalesWith) > 0 {
		a, ok := env.Attrs[domain.PlayerID(owner)]
		if !ok {
			return nil, fmt.Errorf("%s: no setup attributes for %s", ca.id, owner)
		}
		scaled = kit.ScaledOf(a)
	}
	inner, err := ca.new(domain.PlayerID(owner), int(side), params, scaled)
	if err != nil {
		return nil, err
	}
	h := &codeHook{inner: inner, id: HookID(ca.id, domain.PlayerID(owner)), ability: ca}
	if f, ok := inner.(hooks.EventFilter); ok {
		return &filteredCodeHook{codeHook: h, f: f}, nil
	}
	return h, nil
}

// codeHook gives a CodeHook its identity.
type codeHook struct {
	inner   CodeHook
	id      string
	ability codeAbility
}

func (h *codeHook) ID() string                     { return h.id }
func (h *codeHook) Phases() []hooks.Phase          { return h.inner.Phases() }
func (h *codeHook) Priority() int                  { return h.ability.meta.Priority }
func (h *codeHook) Version() string                { return h.ability.meta.Version }
func (h *codeHook) Source() string                 { return "ability:" + h.ability.id }
func (h *codeHook) Handle(hc *hooks.Context) error { return h.inner.Handle(hc) }

// filteredCodeHook is a codeHook whose ability listens for events.
type filteredCodeHook struct {
	*codeHook
	f hooks.EventFilter
}

func (h *filteredCodeHook) EventTypes() []string { return h.f.EventTypes() }

// CodeIDs lists the registered code abilities, sorted.
func CodeIDs() []string {
	code.RLock()
	defer code.RUnlock()
	return slices.Sorted(maps.Keys(code.m))
}

// CodeMeta is a registered code ability's Meta.
func CodeMeta(id string) (Meta, bool) {
	code.RLock()
	defer code.RUnlock()
	ca, ok := code.m[id]
	return ca.meta, ok
}

// ---------------------------------------------------------------- the registry

// Kinds of ability.
const (
	KindData = "data"
	KindCode = "code"
)

// Info is what every ability has, whichever kind: for the generator (E9.3)
// and the abilities table.
type Info struct {
	ID, Kind          string
	Name, Description string
	Owner             string
	DrawFor           []string
	Polarity          string
	Version           string
}

// Registry is every ability, data and code, under one set of IDs (§8.4).
type Registry struct {
	catalog *Catalog
}

// NewRegistry combines the data catalog with the registered code
// abilities. An ID used by both is an error.
func NewRegistry(c *Catalog) (*Registry, error) {
	if c == nil {
		c = &Catalog{byID: map[string]*Def{}, defs: map[string]json.RawMessage{}}
	}
	var clash []string
	for _, id := range CodeIDs() {
		if _, ok := c.Get(id); ok {
			clash = append(clash, id)
		}
	}
	if len(clash) > 0 {
		return nil, fmt.Errorf("abilities: both a data and a code ability: %s", strings.Join(clash, ", "))
	}
	return &Registry{catalog: c}, nil
}

// IDs lists every ability, sorted.
func (r *Registry) IDs() []string {
	ids := append(r.catalog.IDs(), CodeIDs()...)
	slices.Sort(ids)
	return ids
}

// Info describes an ability.
func (r *Registry) Info(id string) (Info, bool) {
	if d, ok := r.catalog.Get(id); ok {
		return Info{ID: id, Kind: KindData, Name: d.Name, Description: d.Description, Owner: d.Owner,
			DrawFor: d.DrawFor, Polarity: d.Polarity, Version: fmt.Sprint(d.Version)}, true
	}
	if m, ok := CodeMeta(id); ok {
		return Info{ID: id, Kind: KindCode, Name: m.Name, Description: m.Description, Owner: m.Owner,
			DrawFor: m.DrawFor, Polarity: m.Polarity, Version: m.Version}, true
	}
	return Info{}, false
}

// ScalesWith lists the attributes an ability scales with (E24.4), sorted:
// a data ability's limit_from and amount_from, a code ability's
// Meta.ScalesWith. Nil for an unknown ability or one that doesn't scale.
func (r *Registry) ScalesWith(id string) []string {
	if d, ok := r.catalog.Get(id); ok {
		return d.ScalesWith()
	}
	if m, ok := CodeMeta(id); ok && len(m.ScalesWith) > 0 {
		return slices.Clone(m.ScalesWith)
	}
	return nil
}

// RosterAttrs are both teams' players' attributes, by ID: what
// hooks.BuildEnv.Attrs wants (E24.4).
func RosterAttrs(away, home engine.TeamSnapshot) map[domain.PlayerID]domain.Attributes {
	out := make(map[domain.PlayerID]domain.Attributes, len(away.Players)+len(home.Players))
	for _, ts := range []engine.TeamSnapshot{away, home} {
		for id, p := range ts.Players {
			out[id] = p.Attrs
		}
	}
	return out
}

// Drawable lists, sorted, the abilities the player generator may give a
// draw group (DrawPosition or DrawPitcher): those whose draw_for has it.
// Negative abilities are never drawn (boons only, README assumption 14).
func (r *Registry) Drawable(group string) []string {
	var ids []string
	for _, id := range r.IDs() {
		info, _ := r.Info(id)
		if info.Polarity != "negative" && slices.Contains(info.DrawFor, group) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Spec is the hook spec for owner's copy of an ability (on side 0 away, 1
// home), and the definition it names (data abilities only). Hooks are
// always built from specs (E8.5): hooks.BuildAll.
func (r *Registry) Spec(ref domain.AbilityRef, owner domain.PlayerID, side int) (hooks.Spec, json.RawMessage, error) {
	if _, ok := r.catalog.Get(ref.ID); ok {
		return r.catalog.Spec(ref.ID, owner, ref.Params)
	}
	m, ok := CodeMeta(ref.ID)
	if !ok {
		return hooks.Spec{}, nil, fmt.Errorf("abilities: player %s has unknown ability %q", owner, ref.ID)
	}
	p := map[string]any{"owner": string(owner), "side": side}
	if len(ref.Params) > 0 {
		p["params"] = ref.Params
	}
	return hooks.Spec{
		ID: HookID(ref.ID, owner), Kind: hooks.KindAbility, Factory: CodeFactory(ref.ID), Version: m.Version,
		Priority: m.Priority, Params: p,
	}, nil, nil
}

// PlanRoster is the hook specs for both teams' abilities, and the
// definitions they name: what a game stores (E8.5). Players come in lineup
// order, away then home; an unknown ability fails, naming the player.
func (r *Registry) PlanRoster(away, home engine.TeamSnapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	var specs []hooks.Spec
	defs := map[string]json.RawMessage{}
	var errs []error
	for side, ts := range []engine.TeamSnapshot{away, home} {
		for _, slot := range ts.Lineup() {
			for _, ref := range ts.Players[slot.PlayerID].Abilities {
				spec, def, err := r.Spec(ref, slot.PlayerID, side)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				specs = append(specs, spec)
				if def != nil {
					defs[spec.Definition] = def
				}
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}
	return specs, defs, nil
}

// BuildRoster builds both teams' ability hooks, through the same specs a
// stored game uses: for tools that play games without storing them
// (simcli, calibration).
func (r *Registry) BuildRoster(away, home engine.TeamSnapshot) ([]hooks.Hook, error) {
	specs, defs, err := r.PlanRoster(away, home)
	if err != nil || len(specs) == 0 {
		return nil, err
	}
	for i, s := range specs {
		if s.Definition != "" {
			if specs[i].DefinitionHash, err = hooks.DefinitionHash(defs[s.Definition]); err != nil {
				return nil, err
			}
		}
	}
	m, err := hooks.NewManifest(specs)
	if err != nil {
		return nil, err
	}
	return hooks.BuildAll(m, hooks.BuildEnv{Definitions: defs, Attrs: RosterAttrs(away, home)})
}
