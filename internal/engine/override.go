package engine

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
)

// Outcome overrides (E8.4). A hook can change a pending outcome through
// Context.Override, in a window the engine opens just before the outcome is
// applied and told:
//
//   - PitchCall: at PitchResolved, on a taken pitch (ball or called strike).
//     The window comes before the pitch is applied and its event emitted.
//   - ContactResult: at ContactMade, on a ball in play. The pitch event waits
//     until the window closes.
//   - BipResult: at FieldingAttempt, before the catch, the hit or the out is
//     told. A home run opens the window too, with the outfielder as the
//     fielder, so a robbery is possible.
//
// A window opens only when a hook that declares the capability (hooks.Overrider)
// runs at the phase and overrides are on, so games without one are untouched.

// overrideRules is the allow-list: kind, current result, then the results a
// hook may ask for. Nothing else is accepted. The extra guards (a fielder
// for an out, the fence margin for a robbery) are in allowed.
var overrideRules = map[hooks.OverrideKind]map[string][]string{
	hooks.OverridePitchCall: {
		"ball":          {"called_strike"},
		"called_strike": {"ball"},
	},
	hooks.OverrideContactResult: {
		"in_play": {"foul"},
	},
	hooks.OverrideBipResult: {
		"single":   {"out"},
		"double":   {"out", "triple"},
		"triple":   {"out", "double"},
		"out":      {"single"},
		"home_run": {"out"},
	},
}

// overridePhase is the phase each kind's window belongs to.
var overridePhase = map[hooks.OverrideKind]hooks.Phase{
	hooks.OverridePitchCall:     hooks.PhasePitchResolved,
	hooks.OverrideContactResult: hooks.PhaseContactMade,
	hooks.OverrideBipResult:     hooks.PhaseFieldingAttempt,
}

// pendingOutcome is an open override window: the outcome on offer and the
// override accepted for it, if any.
type pendingOutcome struct {
	kind      hooks.OverrideKind
	result    string // the current result
	fielder   domain.PlayerID
	overFence float64 // a home run: feet past the fence
	replace   bool    // the BIP resolver can rebuild the play (BipResult)

	chosen *hooks.OutcomeOverride // accepted, applied when the window closes
	by     string                 // the hook that made it
}

// OverrideRecord is an accepted override, for tests and analysis
// (Game.Overrides). The events carry the source and the original result;
// the reason and narration key live only here.
type OverrideRecord struct {
	Seq          int64 // the next event's seq when it was accepted
	HookID       string
	Source       string
	Kind         hooks.OverrideKind
	From, To     string
	Reason       string
	NarrationKey string
}

// overrideTrace is what an applied override leaves on the outcome events.
type overrideTrace struct {
	by, from, to string
}

// Overrides returns the overrides applied so far, oldest first.
func (g *Game) Overrides() []OverrideRecord { return append([]OverrideRecord(nil), g.ovrLog...) }

// overridesOn reports whether a window at ph is worth opening: the switch is
// on and some hook there may override.
func (g *Game) overridesOn(ph hooks.Phase) bool {
	return g.hooks != nil && g.setup.Constants.Hooks.OverridesEnabled && g.hooks.HasOverrider(ph)
}

// allowed applies the allow-list and the guards to a request for the open
// window p.
func (g *Game) allowed(p *pendingOutcome, o hooks.OutcomeOverride) bool {
	if o.Kind != p.kind {
		return false
	}
	ok := false
	for _, to := range overrideRules[p.kind][p.result] {
		ok = ok || to == o.To
	}
	if !ok {
		return false
	}
	if p.kind != hooks.OverrideBipResult {
		return true
	}
	if !p.replace {
		return false
	}
	if o.To == "out" && p.fielder == "" {
		return false // an out needs a fielder to make it
	}
	if p.result == "home_run" && p.overFence > g.setup.Constants.Hooks.RobberyMaxOverFenceFt {
		return false // it cleared the fence by too much to be robbed
	}
	return true
}

// tryOverride is hooks.Call.Override: it accepts at most one override per
// open window and at most MaxOverridesPerHookPerGame per hook, and holds it
// until the window closes.
func (g *Game) tryOverride(hookID string, o hooks.OutcomeOverride) bool {
	p := g.pend
	if p == nil || p.chosen != nil || !g.setup.Constants.Hooks.OverridesEnabled {
		return false
	}
	if g.ovrCount[hookID] >= g.setup.Constants.Hooks.MaxOverridesPerHookPerGame || !g.allowed(p, o) {
		return false
	}
	if g.ovrCount == nil {
		g.ovrCount = map[string]int{}
	}
	g.ovrCount[hookID]++
	p.chosen, p.by = &o, hookID
	return true
}

// discardOverride is hooks.Call.Discard: the call that held the override
// failed, so the outcome stays as it was and the hook's count is given back.
func (g *Game) discardOverride(hookID string) {
	if p := g.pend; p != nil && p.chosen != nil && p.by == hookID {
		p.chosen, p.by = nil, ""
		g.ovrCount[hookID]--
	}
}

// window opens an override window for p, runs the hooks of its phase and
// closes it. It returns the trace of the accepted override and the request,
// or nil when nobody changed anything.
func (g *Game) window(p *pendingOutcome, ev *events.Event, extra ...func(*hooks.Actors)) (*overrideTrace, *hooks.OutcomeOverride) {
	ph := overridePhase[p.kind]
	g.pend = p
	g.dispatchWith(ph, ev, extra...)
	g.pend = nil
	if p.chosen == nil {
		return nil, nil
	}
	return &overrideTrace{by: g.hooks.Source(p.by), from: p.result, to: p.chosen.To}, p.chosen
}

// logOverride records an override that was applied.
func (g *Game) logOverride(p *pendingOutcome, o *hooks.OutcomeOverride, tr *overrideTrace) {
	g.ovrLog = append(g.ovrLog, OverrideRecord{
		Seq: g.em.NextSeq(), HookID: p.by, Source: tr.by, Kind: p.kind, From: tr.from, To: tr.to,
		Reason: o.Reason, NarrationKey: o.NarrationKey,
	})
}

// ovOpts is the emit option every event of an overridden outcome gets.
func ovOpts(tr *overrideTrace) []events.EmitOpt {
	if tr == nil {
		return nil
	}
	return []events.EmitOpt{events.WithTags("overridden")}
}

func (t *overrideTrace) byOf() string {
	if t == nil {
		return ""
	}
	return t.by
}

func (t *overrideTrace) fromOf() string {
	if t == nil {
		return ""
	}
	return t.from
}

// resultName is a ball-in-play result in the words overrides use.
func resultName(r PlayResult) string {
	switch r {
	case ResultSingle:
		return "single"
	case ResultDouble:
		return "double"
	case ResultTriple:
		return "triple"
	case ResultHomeRun:
		return "home_run"
	case ResultOut:
		return "out"
	}
	return "" // reached on error: nothing to override
}

// outfielderAt is who would make the play on a ball that left the park at
// spray degrees: the corner outfielders at the lines, the center fielder
// between.
func (g *Game) outfielderAt(spray float64) domain.PlayerID {
	def := g.s.Defense[g.s.Fielding()]
	switch {
	case spray < -15:
		return def[domain.PosLF]
	case spray > 15:
		return def[domain.PosRF]
	}
	return def[domain.PosCF]
}

// pitchCallWindow offers a taken pitch's call to the hooks before the pitch
// is applied (PitchResolved), with the pitch as the event and the state as it
// was before it. It returns the accepted override, or nil.
func (g *Game) pitchCallWindow(view PitchView, out PitchOutcome, before events.Count) (*overrideTrace, *hooks.OutcomeOverride, *pendingOutcome) {
	after := g.s.Clone()
	_, _ = after.ApplyPitch(out.Result) // a ball or a called strike: no error
	ev := events.Event{Type: events.TypePitch, Seq: g.em.NextSeq(), State: g.snapshot(), SimTime: g.simTime(),
		Payload: events.Pitch{
			BatterID: view.BatterID, PitcherID: view.PitcherID, PitchKind: out.Kind, Result: out.Result,
			Velocity: events.Round1(out.Velocity), InZone: out.InZone,
			Location:    events.Location{X: events.Round1(out.Location.X), Z: events.Round1(out.Location.Z)},
			CountBefore: before, CountAfter: events.Count{Balls: after.Balls, Strikes: after.Strikes}, Bunt: out.Bunt,
		}}
	p := &pendingOutcome{kind: hooks.OverridePitchCall, result: string(out.Result)}
	tr, o := g.window(p, &ev)
	return tr, o, p
}
