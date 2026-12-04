package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// beat is what the next call to Next does.
type beat uint8

const (
	beatGameStart beat = iota // game_start, lineups_announced
	beatHalfStart             // inning_start
	beatPAStart               // plate_appearance_start
	beatPitch                 // one pitch and its consequences
	beatHalfEnd               // inning_end
	beatGameEnd               // game_end
	beatDone                  // Next returns ErrGameOver
)

// Game is a game in progress. It is not safe for concurrent use: a game
// runs on one goroutine (§10.5).
type Game struct {
	setup   Setup
	s       state.GameState
	next    beat
	rng     *rng.RNG
	em      *events.Emitter
	roster  *Roster
	teams   [2]TeamSnapshot
	park    domain.Park
	catcher [2]domain.PlayerID
	hooks   *hooks.Dispatcher // nil without hooks: dispatch is then free
	mods    *mods.Table       // nil without hooks: attributes are base values
	phase   hooks.Phase       // the last phase dispatched, for modifier diagnostics
	depth   int               // custom-event depth: 0 for engine events, +1 per hook-emitted level
	active  []string          // this beat's *_active tags: the sources of modifiers that changed its rolls (E9.4)
	// tagSets are tag slices already handed to events (never changed),
	// reused when a beat's tags match one; scratch builds new sets.
	tagSets   []tagSet
	scratch   []string
	activeOpt events.EmitOpt // WithSortedTags(active)
	// The wind (E10.1): the envelope's copy, from the last weather_report
	// (shared by every event until it changes), and the hook whose
	// game-start wind is still to be reported.
	windSnap       *events.Wind
	pendingWeather string
	// Outcome overrides (E8.4): the open window, how many each hook has made,
	// and the log of applied ones.
	pend     *pendingOutcome
	ovrCount map[string]int
	ovrLog   []OverrideRecord
	// rattle is each pitcher's rattle level (E24.2), by side.
	rattle [2]rattle
	// form is each lineup player's daily form (E24.3), away then home.
	form []PlayerForm
}

// tagSet is a sorted tag slice and its emit option, made once.
type tagSet struct {
	tags []string
	opt  events.EmitOpt
}

// New validates the setup and returns a game ready to simulate.
func New(setup Setup) (*Game, error) {
	if err := setup.validate(); err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	g := &Game{
		setup: setup,
		rng:   rng.New(setup.Seed),
		teams: [2]TeamSnapshot{setup.Away, setup.Home},
		park:  setup.Park,
	}
	if g.park.Name == "" {
		g.park = setup.Home.Team.Park
	}

	players := make(map[domain.PlayerID]*rosterEntry, 2*domain.LineupSize)
	g.s = state.GameState{Innings: setup.Rules.Innings, Inning: 1, Half: state.Top, Seq: 1, Dome: g.park.Dome}
	for side, ts := range g.teams {
		for i, slot := range ts.Lineup() {
			players[slot.PlayerID] = &rosterEntry{p: ts.Players[slot.PlayerID], side: side, slot: side*domain.LineupSize + i}
		}
		for i, slot := range ts.Lineup() {
			g.s.Lineups[side][i] = slot.PlayerID
			g.s.Defense[side][slot.Position] = slot.PlayerID
		}
		g.s.Pitcher[side].ID = ts.Pitcher()
		g.catcher[side] = g.s.Defense[side][domain.PosC]
	}
	params := make(map[string]mods.ParamDef, len(setup.Constants.Params))
	for k, b := range setup.Constants.Params {
		params[k] = mods.ParamDef{Neutral: b.Neutral, Min: b.Min, Max: b.Max}
	}
	g.roster = &Roster{players: players, params: params}
	g.drawForm() // E24.3: before any roll, from its own stream
	g.em = events.NewEmitter(setup.GameID, g.snapshot, g.simTime)
	if len(setup.Hooks) > 0 {
		set, err := hooks.NewSet(setup.Hooks)
		if err != nil {
			return nil, fmt.Errorf("engine: %w", err)
		}
		g.hooks = hooks.NewDispatcher(set, g.rng.Stream)
		g.mods = mods.NewTable(params, g.condEnv, g.modifierFailed)
		// Record the modifiers behind the *_active tags (E9.4), or all of
		// them for the debug rule.
		debug := setup.Rules.DebugModifiers
		g.mods.Track(func(source string) (bool, string) {
			tag := activeTag(source)
			return debug || tag != "", tag
		})
		g.roster.mods = g.mods
	}
	return g, nil
}

// Modifiers returns the active modifiers (E8.2), in application order.
func (g *Game) Modifiers() []mods.Active {
	if g.mods == nil {
		return nil
	}
	return g.mods.Active()
}

// Diagnostics are the hook failures so far (E8.1): the engine does no I/O,
// so the runner logs them.
func (g *Game) Diagnostics() []hooks.Diagnostic {
	if g.hooks == nil {
		return nil
	}
	return g.hooks.Diagnostics()
}

// Version returns the engine version the game runs with.
func (g *Game) Version() string { return g.setup.Version }

// State returns a deep copy of the current state.
func (g *Game) State() state.GameState { return g.s.Clone() }

// Next advances the game by one beat and returns its events (always at
// least one). After game_end it returns ErrGameOver.
func (g *Game) Next() ([]events.Event, error) {
	if g.next == beatDone {
		return nil, ErrGameOver
	}
	g.active, g.activeOpt = nil, nil // not [:0]: emitted events share the slice
	if err := g.step(); err != nil {
		g.em.Drain() // discard a half-emitted beat
		return nil, err
	}
	g.s.Seq = g.em.NextSeq()
	evs := g.em.Drain()
	if len(evs) == 0 {
		return nil, fmt.Errorf("engine: beat %d emitted no events", g.next)
	}
	return evs, nil
}

func (g *Game) step() error {
	switch g.next {
	case beatGameStart:
		g.gameStart()
	case beatHalfStart:
		return g.halfStart()
	case beatPAStart:
		g.paStart()
	case beatPitch:
		return g.pitch()
	case beatHalfEnd:
		g.halfEnd()
	case beatGameEnd:
		g.gameEnd()
	}
	return nil
}

// dispatch runs the hooks for a phase, with the batter and pitcher due up
// as actors plus any extra (fielder, runner) the caller sets.
func (g *Game) dispatch(ph hooks.Phase, extra ...func(*hooks.Actors)) {
	g.dispatchWith(ph, nil, extra...)
}

// dispatchWith is dispatch with an event for the hooks to see: the ball
// in play, for the ball-in-play phases (E9.1 conditions read it).
func (g *Game) dispatchWith(ph hooks.Phase, ev *events.Event, extra ...func(*hooks.Actors)) {
	if g.hooks == nil || !g.hooks.Has(ph) {
		return
	}
	a := g.actors()
	for _, f := range extra {
		f(&a)
	}
	g.phase = ph
	g.hooks.Run(g.call(ph, ev, a))
	g.mods.Invalidate()
}

// emit emits an engine event, then runs the OnEvent hooks that want it.
func (g *Game) emit(p events.Payload, opts ...events.EmitOpt) {
	if g.hooks == nil {
		g.em.Emit(p, opts...)
		g.observeRattle(p)
		return
	}
	g.record(p, opts...)
	g.observeRattle(p)
	if last := g.em.Last(); g.hooks.WantsEvent(last.Type, last.Payload) {
		// A copy: hooks may emit more events, which can move the buffer.
		e := *last
		g.onEvent(&e)
	}
}

// record emits an event in a game with hooks, counted against NEvents
// modifiers. It tags the event with what shaped this beat's rolls
// (ability_active:<id>, wind_active, flavor_active:<id>; E9.4): every
// event of a pitch and its play carries the modifiers its rolls read. With
// the debug rule, the event also lists the modifiers its own rolls read.
func (g *Game) record(p events.Payload, opts ...events.EmitOpt) {
	applied := g.mods.TakeApplied()
	changed := false
	for _, a := range applied {
		tag := a.Tag
		if tag == "" || slices.Contains(g.active, tag) || changed && slices.Contains(g.scratch, tag) {
			continue
		}
		if !changed {
			g.scratch = append(g.scratch[:0], g.active...)
			changed = true
		}
		g.scratch = append(g.scratch, tag)
	}
	if changed {
		// Copy on write: emitted events share g.active, so a new set is a
		// new slice, unless it equals one already handed out.
		slices.Sort(g.scratch)
		g.active, g.activeOpt = g.tagSet(g.scratch)
	}
	if g.activeOpt != nil {
		opts = append(opts, g.activeOpt)
	}
	if g.setup.Rules.DebugModifiers && len(applied) > 0 {
		opts = append(opts, events.WithDebug(debugInfo(applied)))
	}
	g.em.Emit(p, opts...)
	g.mods.EventEmitted()
}

// tagSet returns a shared copy of tags (sorted), reusing one of the last
// few sets: consecutive pitches usually read the same modifiers.
func (g *Game) tagSet(tags []string) ([]string, events.EmitOpt) {
	for _, ts := range g.tagSets {
		if slices.Equal(ts.tags, tags) {
			return ts.tags, ts.opt
		}
	}
	ts := tagSet{tags: slices.Clone(tags)}
	ts.opt = events.WithSortedTags(ts.tags)
	if len(g.tagSets) == 8 {
		copy(g.tagSets, g.tagSets[1:])
		g.tagSets = g.tagSets[:7]
	}
	g.tagSets = append(g.tagSets, ts)
	return ts.tags, ts.opt
}

// activeTag is the analytics tag for a modifier source: abilities, team
// abilities (E21.3), the wind and flavor events only, never per-player
// IDs, so tags stay few.
func activeTag(source string) string {
	switch {
	case strings.HasPrefix(source, "ability:"):
		return "ability_active:" + strings.TrimPrefix(source, "ability:")
	case strings.HasPrefix(source, "team:"):
		return "team_active:" + strings.TrimPrefix(source, "team:")
	case source == "wind":
		return "wind_active"
	case strings.HasPrefix(source, "flavor:"):
		return "flavor_active:" + strings.TrimPrefix(source, "flavor:")
	}
	return ""
}

// emitCustom emits a hook's custom event one level deeper than the call
// that asked for it, then runs the OnEvent hooks that want it, unless the
// chain is deeper than hooks.maxCustomEventDepth.
func (g *Game) emitCustom(hookID string, c events.Custom, importance int, tags []string) {
	g.depth++
	defer func() { g.depth-- }()
	opts := []events.EmitOpt{events.WithSource(g.hooks.Source(hookID)), events.WithImportance(importance)}
	// The state after the previous event: a custom event changes nothing,
	// and the engine may have moved on (the next batter is due) without an
	// event saying so yet.
	if prev, ok := g.em.PrevState(); ok {
		opts = append(opts, events.WithState(prev))
	}
	if len(tags) > 0 {
		opts = append(opts, events.WithTags(tags...))
	}
	g.record(c, opts...)
	last := g.em.Last()
	if !g.hooks.WantsEvent(last.Type, last.Payload) {
		return
	}
	if limit := g.setup.Constants.Hooks.MaxCustomEventDepth; g.depth > limit {
		g.hooks.Report(hooks.Diagnostic{
			HookID: hookID, Phase: hooks.PhaseOnEvent, EventType: "custom:" + c.Subtype, Seq: last.Seq,
			Message: fmt.Sprintf("custom event at depth %d, over maxCustomEventDepth %d: its OnEvent hooks were skipped", g.depth, limit),
		})
		return
	}
	e := *last
	g.onEvent(&e)
}

// maxCustomPayload caps a custom event's payload, in bytes of JSON.
const maxCustomPayload = 2048

// customEvent turns an Emit or Interrupt request into a payload, its
// importance and tags, validated.
func customEvent(r hooks.Request) (events.Custom, int, []string, error) {
	var (
		c          events.Custom
		importance int
		tags       []string
		fields     map[string]any
	)
	switch r.Kind {
	case hooks.RequestEmit:
		e := r.Emit
		fields = e.Payload
		c = events.Custom{Subtype: e.Subtype, NarrationKey: e.NarrationKey, DisplayMsHint: e.DisplayMsHint}
		importance, tags = e.Importance, e.Tags
	case hooks.RequestInterrupt:
		in := r.Interrupt
		if in.DelayMs <= 0 {
			return c, 0, nil, fmt.Errorf("interrupt: delay %d ms, want more than 0", in.DelayMs)
		}
		sub := in.Subtype
		if sub == "" {
			sub = "delay"
		}
		fields = in.Payload
		if in.Reason != "" {
			fields = maps.Clone(fields)
			if fields == nil {
				fields = map[string]any{}
			}
			fields["reason"] = in.Reason
		}
		c = events.Custom{Subtype: sub, NarrationKey: in.NarrationKey, DelayMs: in.DelayMs}
		importance, tags = in.Importance, in.Tags
		if importance == 0 {
			importance = 1
		}
	}
	if len(fields) > 0 {
		norm, err := hooks.NormalizeJSON(fields)
		if err != nil {
			return c, 0, nil, fmt.Errorf("custom %q: payload: %w", c.Subtype, err)
		}
		c.Fields = norm.(map[string]any)
	}
	var errs []error
	if err := c.Validate(); err != nil {
		errs = append(errs, err)
	}
	if importance < 0 || importance > 3 {
		errs = append(errs, fmt.Errorf("importance %d, want 0-3", importance))
	}
	if slices.Contains(tags, "") {
		errs = append(errs, errors.New("empty tag"))
	}
	if b, err := json.Marshal(c); err != nil {
		errs = append(errs, err)
	} else if len(b) > maxCustomPayload {
		errs = append(errs, fmt.Errorf("payload is %d bytes, over %d", len(b), maxCustomPayload))
	}
	if err := errors.Join(errs...); err != nil {
		return c, 0, nil, fmt.Errorf("custom %q: %w", c.Subtype, err)
	}
	return c, importance, tags, nil
}

func debugInfo(applied []mods.Applied) *events.Debug {
	d := &events.Debug{Modifiers: make([]events.AppliedModifier, len(applied))}
	for i, a := range applied {
		d.Modifiers[i] = events.AppliedModifier{ID: a.ID, Source: a.Source, Attr: a.Attr, Op: a.Op.String(), Amount: a.Amount}
	}
	return d
}

// onEvent runs the OnEvent hooks for ev.
func (g *Game) onEvent(ev *events.Event) {
	a := g.actors()
	eventActors(ev.Payload, &a)
	g.phase = hooks.PhaseOnEvent
	g.hooks.Run(g.call(hooks.PhaseOnEvent, ev, a))
	g.mods.Invalidate()
}

func (g *Game) actors() hooks.Actors {
	return hooks.Actors{Batter: g.s.BatterID(), Pitcher: g.s.PitcherID(), Batting: g.s.Batting()}
}

func withFielder(id domain.PlayerID) func(*hooks.Actors) {
	return func(a *hooks.Actors) { a.Fielder = id }
}

func withRunner(id domain.PlayerID) func(*hooks.Actors) {
	return func(a *hooks.Actors) { a.Runner = id }
}

// eventActors fills the fielder and runner an event names.
func eventActors(p events.Payload, a *hooks.Actors) {
	switch e := p.(type) {
	case events.Fielded:
		a.Fielder = e.FielderID
	case events.Error:
		a.Fielder = e.FielderID
	case events.Hit:
		a.Fielder = e.FielderID
	case events.BallInPlay:
		a.Fielder = e.FielderID
	case events.Out:
		if len(e.FielderIDs) > 0 {
			a.Fielder = e.FielderIDs[0]
		}
	case events.RunnerAdvance:
		a.Runner = e.RunnerID
	case events.RunScored:
		a.Runner = e.RunnerID
	}
}

func (g *Game) call(ph hooks.Phase, ev *events.Event, a hooks.Actors) hooks.Call {
	c := hooks.Call{
		Phase: ph, Event: ev, Actors: a, Seq: g.em.NextSeq(),
		View:  func() state.GameState { return g.s.Clone() }, // not g.s.Clone: that would copy g.s now
		Apply: g.applyRequests,
		Owned: g.mods.OwnedBy,
	}
	if p := g.pend; p != nil && overridePhase[p.kind] == ph {
		// An override window (E8.4). OnEvent calls from a custom event
		// emitted inside it have another phase, so they never get here.
		c.Pending = &hooks.Pending{Kind: p.kind, Result: p.result}
		c.Override, c.Discard = g.tryOverride, g.discardOverride
	}
	return c
}

// applyRequests applies one hook call's requests, in call order: flags,
// modifiers, custom events and pauses. Custom events are emitted here, so
// they follow the event or point in the game that triggered the call. An
// invalid request is dropped and reported; the others still apply.
func (g *Game) applyRequests(hookID string, reqs []hooks.Request) error {
	var errs []error
	emitted, dropped := 0, 0
	phase := g.phase // a custom event below may run OnEvent hooks and move g.phase
	for _, r := range reqs {
		switch r.Kind {
		case hooks.RequestWind:
			if err := g.setWind(hookID, phase, r.Wind); err != nil {
				errs = append(errs, err)
			}
		case hooks.RequestFlag:
			if g.s.Flags == nil {
				g.s.Flags = map[string]any{}
			}
			g.s.Flags[hookID+"/"+r.FlagKey] = r.FlagValue
		case hooks.RequestModifier:
			m := r.Modifier
			if m.Source == "" {
				m.Source = g.hooks.Source(hookID)
			}
			if err := g.mods.Add(m, hookID, g.em.NextSeq()); err != nil {
				errs = append(errs, err)
			}
		case hooks.RequestRemoveModifier:
			g.mods.Remove(r.Modifier.ID, hookID)
		case hooks.RequestEmit, hooks.RequestInterrupt:
			if emitted >= g.setup.Constants.Hooks.MaxEmitsPerInvocation {
				dropped++
				continue
			}
			c, importance, tags, err := customEvent(r)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			emitted++
			g.emitCustom(hookID, c, importance, tags)
		}
	}
	if dropped > 0 {
		errs = append(errs, fmt.Errorf("%d custom events over maxEmitsPerInvocation (%d) dropped",
			dropped, g.setup.Constants.Hooks.MaxEmitsPerInvocation))
	}
	return errors.Join(errs...)
}

// setWind applies a hook's SetWind (E10.1): only between plate
// appearances, and only a valid wind for the park. At game start the
// weather_report waits for the lineups; later it follows the call.
func (g *Game) setWind(hookID string, phase hooks.Phase, w state.Wind) error {
	switch phase {
	case hooks.PhaseGameStart, hooks.PhaseInningStart, hooks.PhaseInningEnd:
	default:
		return fmt.Errorf("SetWind at %s: only at GameStart, InningStart or InningEnd", phase)
	}
	if err := w.Validate(g.s.Dome); err != nil {
		return fmt.Errorf("SetWind: %w", err)
	}
	g.s.Wind = w
	g.mods.Invalidate() // conditions may read the wind
	if phase == hooks.PhaseGameStart && g.next == beatGameStart {
		g.pendingWeather = hookID
		return nil
	}
	g.emitWeather(hookID)
	return nil
}

// emitWeather reports the wind, from the hook that set it. Envelopes show
// the wind (state.wind) from its report on.
func (g *Game) emitWeather(hookID string) {
	g.windSnap = &events.Wind{Mph: g.s.Wind.Mph, Dir: g.s.Wind.Direction()}
	opts := []events.EmitOpt{events.WithSource(g.hooks.Source(hookID))}
	// Like a custom event, the state after the previous event (the engine
	// may have moved on without an event saying so yet), with the new wind.
	if prev, ok := g.em.PrevState(); ok {
		prev.Wind = g.windSnap
		opts = append(opts, events.WithState(prev))
	}
	g.record(events.WeatherReport{WindMph: g.s.Wind.Mph, WindDir: g.s.Wind.Direction(), Dome: g.s.Dome}, opts...)
	if last := g.em.Last(); g.hooks.WantsEvent(last.Type, last.Payload) {
		e := *last
		g.onEvent(&e)
	}
}

// modifierFailed reports a modifier whose condition errored during a roll.
func (g *Game) modifierFailed(a *mods.Active, err error) {
	g.hooks.Report(hooks.Diagnostic{
		HookID: a.Owner, Phase: g.phase, Seq: g.em.NextSeq(), ModifierID: a.ID, Message: err.Error(),
	})
}

// condEnv is what a modifier's condition sees, for actor.
func (g *Game) condEnv(actor domain.PlayerID) mods.CondEnv { return mods.NewCondEnv(&g.s, actor) }

// expire ends the modifiers whose duration ends here (E8.2).
func (g *Game) expire(kind mods.DurationKind) {
	if g.mods != nil {
		g.mods.Expire(kind)
	}
}

func (g *Game) snapshot() events.StateSnapshot {
	s := &g.s
	return events.StateSnapshot{
		Inning: s.Inning, Half: s.Half, Outs: s.Outs, Balls: s.Balls, Strikes: s.Strikes,
		Bases:      events.Bases(s.Runners()),
		Score:      events.Score{Away: s.Score[state.Away], Home: s.Score[state.Home]},
		BatterID:   s.BatterID(),
		PitcherID:  s.PitcherID(),
		PitchCount: s.Pitcher[s.Fielding()].PitchCount,
		Wind:       g.windSnap,
	}
}

func (g *Game) simTime() events.SimTime {
	return events.SimTime{Inning: g.s.Inning, Half: g.s.Half, PitchOfPA: g.s.PitchOfPA}
}

// ---------------------------------------------------------------- game flow

func (g *Game) gameStart() {
	g.dispatch(hooks.PhaseGameStart)
	g.emit(events.GameStart{
		AwayTeamID: g.teams[state.Away].Team.ID, HomeTeamID: g.teams[state.Home].Team.ID,
		ParkName: g.park.Name, Seed: g.setup.Seed, EngineVersion: g.setup.Version,
	})
	g.emit(events.LineupsAnnounced{Away: g.lineup(state.Away), Home: g.lineup(state.Home)})
	if g.pendingWeather != "" {
		g.emitWeather(g.pendingWeather) // the wind a GameStart hook set (E10.1)
		g.pendingWeather = ""
	}
	g.next = beatHalfStart
}

func (g *Game) lineup(side int) events.TeamLineup {
	ts := g.teams[side]
	tl := events.TeamLineup{TeamID: ts.Team.ID}
	for _, slot := range ts.Lineup() {
		p := ts.Players[slot.PlayerID]
		display, short := p.FirstName+" "+p.LastName, p.LastName
		if p.Nickname != "" {
			display = fmt.Sprintf("%s %q %s", p.FirstName, p.Nickname, p.LastName)
			short = p.Nickname
		}
		tl.Entries = append(tl.Entries, events.LineupEntry{
			PlayerID: p.ID, DisplayName: display, ShortName: short,
			Position: slot.Position, Bats: p.Bats, Throws: p.Throws,
		})
	}
	return tl
}

func (g *Game) halfStart() error {
	if limit := g.setup.Rules.MaxInnings; limit > 0 && g.s.Inning > limit {
		return fmt.Errorf("%w: inning %d", ErrInningCap, g.s.Inning)
	}
	g.dispatch(hooks.PhaseInningStart)
	g.emit(events.InningStart{Inning: g.s.Inning, Half: g.s.Half})
	g.next = beatPAStart
	return nil
}

func (g *Game) paStart() {
	// Pressure (E24.1) is decided once, before the PA-start hooks, and holds
	// for the whole plate appearance.
	g.s.Pressure = g.s.IsPressure()
	// Rattled (E24.2): before the PA-start hooks, so only their custom
	// events can sit between it and plate_appearance_start.
	g.checkRattled()
	g.dispatch(hooks.PhasePlateAppearanceStart)
	b := g.s.Batting()
	g.emit(events.PlateAppearanceStart{
		BatterID: g.s.BatterID(), PitcherID: g.s.PitcherID(), LineupSlot: g.s.BatterIdx[b] + 1,
	})
	g.next = beatPitch
}

func (g *Game) halfEnd() {
	// A plate appearance cut short by the third out (a caught stealing, a
	// pickoff) never reaches endPA, and the batter leads off next time: his
	// ThisPA modifiers must not follow him into the next inning.
	g.expire(mods.DurPA)
	g.expire(mods.DurInning) // before the InningEnd hooks, as for ThisPA
	g.s.Pressure = false
	g.dispatch(hooks.PhaseInningEnd)
	runs, hits, errs := g.s.HalfRuns, g.s.HalfHits, g.s.HalfErrors
	lob := g.s.EndHalf()
	g.emit(events.InningEnd{Inning: g.s.Inning, Half: g.s.Half, Runs: runs, Hits: hits, Errors: errs, LeftOnBase: lob})
	g.rattle[g.s.Fielding()].halfEnd(g.setup.Constants.Pitch.Rattle)
	if g.s.GameOverAfterHalf() {
		g.s.Over = true
		g.next = beatGameEnd
		return
	}
	g.s.StartNextHalf(g.setup.Rules.ExtraInningRunner)
	g.next = beatHalfStart
}

func (g *Game) gameEnd() {
	g.dispatch(hooks.PhaseGameEnd)
	winner := g.teams[state.Home].Team.ID
	if g.s.Score[state.Away] > g.s.Score[state.Home] {
		winner = g.teams[state.Away].Team.ID
	}
	g.emit(events.GameEnd{
		Away: g.s.Score[state.Away], Home: g.s.Score[state.Home], Innings: g.s.Inning,
		WinnerTeamID: winner, WalkOff: g.s.WalkOff,
	})
	g.next = beatDone
}

// ---------------------------------------------------------------- pitches

func (g *Game) pitchView() PitchView {
	s := &g.s
	batter, pitcher := g.roster.Player(s.BatterID()), g.roster.Player(s.PitcherID())
	return PitchView{
		Inning: s.Inning, Half: s.Half, Outs: s.Outs, Balls: s.Balls, Strikes: s.Strikes,
		Bases: s.Runners(), BatterID: batter.ID, PitcherID: pitcher.ID,
		CatcherID:   g.catcher[s.Fielding()],
		BattingSide: state.BattingSide(batter.Bats, pitcher.Throws),
		PitchCount:  s.Pitcher[s.Fielding()].PitchCount,
		Players:     g.roster,
		Defense:     s.Defense[s.Fielding()],
		Pressure:    s.Pressure,
		ClutchShift: g.clutchShift(batter.ID),
	}
}

// clutchShift is the pressure shift on the batter's Contact, Power and Eye
// (E24.1): (effective Clutch − 50) × pressure.clutchK in a pressure PA,
// else 0. Read per pitch, so a ThisPitch Clutch modifier counts.
func (g *Game) clutchShift(batter domain.PlayerID) float64 {
	if !g.s.Pressure {
		return 0
	}
	return ClutchShift(g.roster.Eff(batter, domain.Clutch), g.setup.Constants.Pressure.ClutchK)
}

// ClutchShift is the pressure shift for an effective Clutch (E24.1):
// (clutch − 50) × k. Symmetric around 50, so the league average is
// unchanged.
func ClutchShift(clutch, k float64) float64 { return (clutch - 50) * k }

func (g *Game) pitch() error {
	g.dispatch(hooks.PhaseBeforePitch)
	view := g.pitchView()
	// The running game (E2b.5, E2b.6): rolled after the BeforePitch hooks,
	// so their modifiers count.
	var pre PrePitch
	if g.setup.Chaos != nil {
		pre = g.setup.Chaos.PrePitch(view, g.rng)
		if pre.PickoffBase > 0 {
			if g.pickoff(view, pre.PickoffBase) {
				g.expire(mods.DurPitch)
				return nil // the half or the game is over; this batter's turn carries over
			}
			view = g.pitchView()
		}
		view.Take, view.Bunt = pre.StealFrom > 0, pre.Bunt
	}
	// Rattled (E24.2): only the pitch model reads the shift, so only its
	// view carries it (a Composure modifier is then "active" on the pitch,
	// not on a pickoff, steal or wild pitch).
	view.PitcherShift = g.pitcherShift(view.PitcherID)
	out := g.setup.Pitch.ResolvePitch(view, g.rng)
	if out.Result == events.ResultInPlay && out.Contact == nil {
		return fmt.Errorf("engine: pitch resolver returned in_play without contact")
	}

	before := events.Count{Balls: g.s.Balls, Strikes: g.s.Strikes}

	// Override windows (E8.4). A taken pitch's call is offered before the
	// pitch is applied and told (so PitchResolved runs first, with the pitch
	// as the pending event); a ball in play's contact is offered at
	// ContactMade, which then runs before the pitch is told. Without a hook
	// that can override, none of this happens and the order is the usual one.
	var (
		ov                *overrideTrace
		pitchResolvedDone bool
		contact           ContactInfo
		pview             PlayView
		contactDone       bool
	)
	if (out.Result == events.ResultBall || out.Result == events.ResultCalledStrike) && g.overridesOn(hooks.PhasePitchResolved) {
		tr, o, p := g.pitchCallWindow(view, out, before)
		pitchResolvedDone = true
		if tr != nil {
			out.Result = events.PitchResult(o.To)
			g.logOverride(p, o, tr)
			ov = tr
		}
	}
	applied := out.Result
	bunt := out.Bunt
	foulBunt := func() {
		if bunt && applied == events.ResultFoul && g.s.Strikes == 2 {
			applied = events.ResultSwingingStrike // a foul bunt with two strikes is strike three
		}
	}
	foulBunt()
	end, err := g.s.ApplyPitch(applied)
	if err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	g.s.PitchOfPA++
	g.s.Pitcher[g.s.Fielding()].PitchCount++
	if out.Result == events.ResultInPlay && g.overridesOn(hooks.PhaseContactMade) {
		var tr *overrideTrace
		contact, pview, tr = g.contactMade(view, *out.Contact, true)
		contactDone = true
		if tr != nil { // in play becomes a foul ball
			out.Result, out.Contact, ov = events.ResultFoul, nil, tr
			applied = out.Result
			foulBunt()
			if end, err = g.s.ApplyPitch(applied); err != nil {
				return fmt.Errorf("engine: %w", err)
			}
		}
	}
	pitchEv := events.Pitch{
		BatterID: view.BatterID, PitcherID: view.PitcherID, PitchKind: out.Kind, Result: out.Result,
		Velocity: events.Round1(out.Velocity), InZone: out.InZone,
		Location:    events.Location{X: events.Round1(out.Location.X), Z: events.Round1(out.Location.Z)},
		CountBefore: before, CountAfter: events.Count{Balls: g.s.Balls, Strikes: g.s.Strikes}, Bunt: out.Bunt,
		OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf(),
	}
	g.emit(pitchEv, ovOpts(ov)...)
	if !pitchResolvedDone {
		g.dispatch(hooks.PhasePitchResolved)
	}

	switch end {
	case state.PAContinues:
		switch {
		case pre.StealFrom > 0:
			g.steal(pre.StealFrom, out)
		case g.setup.Chaos != nil && (out.Result == events.ResultBall || out.Result == events.ResultCalledStrike) && g.s.Runners() != [3]domain.PlayerID{}:
			g.getAway(out)
		}
		g.expire(mods.DurPitch)
		switch {
		case g.s.Over:
			g.endPA() // a walk-off on a steal of home or a wild pitch ends his turn too
		case g.s.Outs == 3:
			g.next = beatHalfEnd // caught stealing for the third out: the batter leads off next time
		}
		return nil
	case state.PAStrikeout:
		g.s.Outs++
		g.s.Pitcher[g.s.Fielding()].OutsRecorded++
		g.emit(events.Strikeout{
			BatterID: view.BatterID, PitcherID: view.PitcherID,
			Swinging:     applied == events.ResultSwingingStrike,
			OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf(),
		}, ovOpts(ov)...)
		if pre.StealFrom > 0 && g.s.Outs < 3 {
			g.steal(pre.StealFrom, out) // strike him out, throw him out
		}
	case state.PAWalk, state.PAHitByPitch:
		// A runner who was stealing is forced or holds: no steal.
		play := state.Play{Moves: state.ForcedMoves(g.s.Bases)}
		plan, err := g.s.PlanPlay(play, view.BatterID)
		if err != nil {
			return fmt.Errorf("engine: forced advance: %w", err)
		}
		if end == state.PAWalk {
			g.emit(events.Walk{BatterID: view.BatterID, PitcherID: view.PitcherID,
				OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf()}, ovOpts(ov)...)
		} else {
			g.emit(events.HitByPitch{BatterID: view.BatterID, PitcherID: view.PitcherID})
		}
		g.applyPlan(plan)
	case state.PAInPlay:
		if !contactDone {
			contact, pview, _ = g.contactMade(view, *out.Contact, false)
		}
		if err := g.ballInPlay(view, pview, contact); err != nil {
			return err
		}
	}
	g.expire(mods.DurPitch)
	g.endPA()
	return nil
}

// allUp moves every runner up one base, lead runner first.
func allUp(bases [3]domain.PlayerID) []state.RunnerMove {
	var m []state.RunnerMove
	for b := 3; b >= 1; b-- {
		if bases[b-1] != "" {
			m = append(m, state.RunnerMove{From: b, To: b + 1})
		}
	}
	return m
}

// runnerPlay applies runner moves outside a ball in play (steals,
// pickoffs, wild pitches): no RBI, and unearned when an error or passed
// ball caused them.
func (g *Game) runnerPlay(moves []state.RunnerMove, unearned bool) {
	plan, err := g.s.PlanPlay(state.Play{Moves: moves, NoRBI: true, Unearned: unearned}, g.s.BatterID())
	if err != nil {
		panic(fmt.Sprintf("engine: runner play %v: %v", moves, err)) // the moves come from the state itself
	}
	g.applyPlan(plan)
}

// throwingError charges a throwing error to id (a pickoff or steal throw
// that got away).
func (g *Game) throwingError(id domain.PlayerID) {
	g.s.Errors[g.s.Fielding()]++
	g.s.HalfErrors++
	g.emit(events.Error{FielderID: id, Kind: events.ErrorThrowing})
}

// pickoff throws over to base (E2b.5): safe, out, or a wild throw that
// moves every runner up. It reports whether that ended the half or game.
func (g *Game) pickoff(v PitchView, base int) bool {
	res := g.setup.Chaos.Pickoff(v, base, g.rng)
	p := events.PickoffAttempt{PitcherID: v.PitcherID, RunnerID: v.Bases[base-1], Base: base, ReceiverID: res.ReceiverID, Result: events.PickoffSafe}
	switch {
	case res.Out:
		p.Result = events.PickoffOut
		g.emit(p)
		g.runnerPlay([]state.RunnerMove{{From: base, To: base, Out: true}}, false)
	case res.Error:
		p.Result = events.PickoffError
		g.emit(p)
		g.throwingError(v.PitcherID)
		g.runnerPlay(allUp(g.s.Runners()), true)
	default:
		g.emit(p)
	}
	switch {
	case g.s.Over:
		g.endPA() // a walk-off on a wild throw ends his turn too
	case g.s.Outs == 3:
		g.next = beatHalfEnd
	default:
		return false
	}
	return true
}

// steal resolves a steal from base from after the pitch (E2b.5).
func (g *Game) steal(from int, pitch PitchOutcome) {
	v := g.pitchView()
	runner := v.Bases[from-1]
	if runner == "" {
		return
	}
	res := g.setup.Chaos.Steal(v, from, pitch, g.rng)
	to := from + 1
	if res.Out {
		g.emit(events.CaughtStealing{RunnerID: runner, From: from, To: to, CatcherID: v.CatcherID, TaggerID: res.TaggerID})
		g.runnerPlay([]state.RunnerMove{{From: from, To: to, Out: true}}, false)
		return
	}
	extra := res.Error && to < 4 && (to == 3 || v.Bases[to] == "")
	g.emit(events.StolenBase{RunnerID: runner, From: from, To: to, CatcherID: v.CatcherID, Error: extra})
	if !extra {
		g.runnerPlay([]state.RunnerMove{{From: from, To: to}}, false)
		return
	}
	g.throwingError(v.CatcherID)
	g.runnerPlay([]state.RunnerMove{{From: from, To: to + 1}}, true)
}

// getAway: a pitch not swung at gets by the catcher (E2b.5): a wild pitch
// or a passed ball, every runner up one.
func (g *Game) getAway(pitch PitchOutcome) {
	v := g.pitchView()
	away, wild := g.setup.Chaos.GetAway(v, pitch, g.rng)
	if !away {
		return
	}
	if wild {
		g.emit(events.WildPitch{PitcherID: v.PitcherID, CatcherID: v.CatcherID})
	} else {
		g.emit(events.PassedBall{CatcherID: v.CatcherID, PitcherID: v.PitcherID})
	}
	g.runnerPlay(allUp(v.Bases), !wild)
}

// outIn reports whether runner is put out in the plan's steps.
func outIn(plan state.Plan, runner domain.PlayerID) bool {
	for _, st := range plan.Steps {
		if st.Move.Out && st.Runner.PlayerID == runner {
			return true
		}
	}
	return false
}

// sacrificed: a bunt out that moved a runner up and lost no runner.
func sacrificed(plan state.Plan) bool {
	moved := false
	for _, st := range plan.Steps {
		if st.Move.From >= 1 && st.Move.Out {
			return false
		}
		if st.Move.From >= 1 && st.Move.To > st.Move.From {
			moved = true
		}
	}
	return moved
}

// endPA closes the plate appearance and picks the next beat.
func (g *Game) endPA() {
	// Expire before the PlateAppearanceEnd hooks run, so a ThisPA modifier
	// they add covers the next plate appearance.
	g.expire(mods.DurPA)
	g.dispatch(hooks.PhasePlateAppearanceEnd)
	g.s.EndPA()
	g.s.Pressure = false
	switch {
	case g.s.Over:
		g.next = beatGameEnd // walk-off
	case g.s.Outs == 3:
		g.next = beatHalfEnd
	default:
		g.next = beatPAStart
	}
}

// applyPlan applies a validated play move by move, emitting runner_advance
// after each move and run_scored after each run, so every event carries the
// state after it.
func (g *Game) applyPlan(plan state.Plan) {
	for _, st := range plan.Steps {
		g.s.ApplyMove(st)
		g.emit(events.RunnerAdvance{RunnerID: st.Runner.PlayerID, From: st.Move.From, To: st.Move.To, Out: st.Move.Out})
		if st.Run != nil {
			g.s.ScoreRun()
			g.dispatch(hooks.PhaseRunScored, withRunner(st.Run.RunnerID))
			g.emit(events.RunScored{
				RunnerID: st.Run.RunnerID, ResponsiblePitcherID: st.Run.ResponsiblePitcherID,
				BatterID: st.Run.BatterID, Earned: st.Run.Earned,
			})
		}
	}
	if plan.WalkOff {
		g.s.FinishWalkOff()
	}
}

// ---------------------------------------------------------------- balls in play

// contactMade generates the ball off the bat and runs the ContactMade hooks
// (E10.3): with a resolver that generates the ball first, hooks see it (a
// pending ball_in_play without its zone and fielder) and their modifiers
// apply to its flight. With window set, they may override the contact (E8.4):
// the trace is non-nil when the ball becomes a foul, and the rest is moot.
func (g *Game) contactMade(pv PitchView, contact ContactInfo, window bool) (ContactInfo, PlayView, *overrideTrace) {
	s := &g.s
	view := PlayView{
		Inning: s.Inning, Half: s.Half, Outs: s.Outs, Bases: s.Runners(),
		BatterID: pv.BatterID, PitcherID: pv.PitcherID, BattingSide: pv.BattingSide,
		Defense: s.Defense[s.Fielding()], Park: g.park, Players: g.roster, InfieldFly: g.setup.Rules.InfieldFly,
		Pressure: pv.Pressure, ClutchShift: pv.ClutchShift,
	}
	var (
		pending *events.Event
		tr      *overrideTrace
	)
	if gen, ok := g.setup.BIP.(BattedBallGenerator); ok {
		bb := gen.GenerateBattedBall(view, contact, g.rng)
		contact.Batted = &bb
		if g.hooks != nil && g.hooks.Has(hooks.PhaseContactMade) {
			pending = &events.Event{Type: events.TypeBallInPlay, Seq: g.em.NextSeq(), State: g.snapshot(), SimTime: g.simTime(),
				Payload: events.BallInPlay{
					BatterID: pv.BatterID, PitcherID: pv.PitcherID, ExitVelo: events.Round1(bb.ExitVelo),
					LaunchAngle: events.Round1(bb.LaunchAngle), Spray: events.Round1(bb.Spray), HitType: bb.HitType, Quality: bb.Quality,
					Bunt: bb.Bunt,
				}}
		}
		if pending == nil {
			return contact, view, nil
		}
	}
	if window {
		p := &pendingOutcome{kind: hooks.OverrideContactResult, result: "in_play"}
		var o *hooks.OutcomeOverride
		if tr, o = g.window(p, pending); tr != nil {
			g.logOverride(p, o, tr)
		}
		return contact, view, tr
	}
	if pending != nil {
		g.dispatchWith(hooks.PhaseContactMade, pending)
	} else {
		g.dispatch(hooks.PhaseContactMade)
	}
	return contact, view, nil
}

// planBIP validates a ball-in-play outcome and plans its moves, before
// anything is emitted, so a bad outcome leaves no half-told play behind.
func (g *Game) planBIP(pv PitchView, out PlayOutcome) (state.Plan, error) {
	if !hasBatterMove(out.Moves) {
		return state.Plan{}, fmt.Errorf("engine: ball-in-play outcome has no batter move")
	}
	if (out.Result == ResultOut || out.Result == ResultReachedOnError) && len(out.FielderIDs) == 0 {
		return state.Plan{}, fmt.Errorf("engine: out or error without a fielder")
	}
	play := state.Play{
		Moves:    out.Moves,
		HomeRun:  out.Result == ResultHomeRun,
		Unearned: out.Result == ResultReachedOnError,
		NoRBI:    out.Result == ResultReachedOnError || (out.Result == ResultOut && out.OutKind == events.OutDP),
	}
	plan, err := g.s.PlanPlay(play, pv.BatterID)
	if err != nil {
		return plan, fmt.Errorf("engine: ball-in-play outcome: %w", err)
	}
	return plan, nil
}

func (g *Game) ballInPlay(pv PitchView, view PlayView, contact ContactInfo) error {
	s := &g.s
	out := g.setup.BIP.ResolveBIP(view, contact, g.rng)

	plan, err := g.planBIP(pv, out)
	if err != nil {
		return err
	}

	bb := out.BattedBall
	fielder := domain.PlayerID("")
	if len(out.FielderIDs) > 0 {
		fielder = out.FielderIDs[0]
	}
	bip := events.BallInPlay{
		BatterID: pv.BatterID, PitcherID: pv.PitcherID,
		ExitVelo: events.Round1(bb.ExitVelo), LaunchAngle: events.Round1(bb.LaunchAngle), Spray: events.Round1(bb.Spray),
		HitType: bb.HitType, Quality: bb.Quality, Zone: bb.Zone, FielderID: fielder, Bunt: bb.Bunt,
	}
	if g.hooks != nil && g.hooks.Has(hooks.PhaseBallInPlay) {
		// The ball in play as it's about to be emitted, so hooks can read it.
		pending := events.Event{Type: events.TypeBallInPlay, Seq: g.em.NextSeq(), Payload: bip, State: g.snapshot(), SimTime: g.simTime()}
		g.dispatchWith(hooks.PhaseBallInPlay, &pending, withFielder(fielder))
	}
	g.emit(bip)
	// FieldingAttempt, once, for the fielder who made the play. The fielder
	// race (E2b.3) runs inside the resolver, so a modifier meant to change it
	// belongs at ContactMade. Hooks see the ball in play. This is also the
	// BipResult override window (E8.4): when a hook can override, a home run
	// opens it too, with the outfielder it would have been robbed by.
	var ov *overrideTrace
	fa, replacer := fielder, g.setup.BIP
	rep, canReplace := replacer.(OutcomeReplacer)
	window := g.overridesOn(hooks.PhaseFieldingAttempt) && canReplace && resultName(out.Result) != ""
	if fa == "" && window && out.Result == ResultHomeRun {
		fa = g.outfielderAt(bb.Spray)
	}
	if fa != "" && g.hooks != nil && g.hooks.Has(hooks.PhaseFieldingAttempt) {
		ev := &events.Event{
			Type: events.TypeBallInPlay, Seq: g.em.NextSeq() - 1, Payload: bip, State: g.snapshot(), SimTime: g.simTime(),
		}
		if !window {
			g.dispatchWith(hooks.PhaseFieldingAttempt, ev, withFielder(fa))
		} else {
			p := &pendingOutcome{
				kind: hooks.OverrideBipResult, result: resultName(out.Result), fielder: fa,
				overFence: out.OverFenceFt, replace: true,
			}
			tr, o := g.window(p, ev, withFielder(fa))
			if tr != nil {
				repl, rerr := rep.ReplaceOutcome(view, out, o.To, fa, g.rng)
				var rplan state.Plan
				if rerr == nil {
					rplan, rerr = g.planBIP(pv, repl)
				}
				if rerr != nil {
					g.hooks.Report(hooks.Diagnostic{HookID: p.by, Phase: hooks.PhaseFieldingAttempt, Seq: g.em.NextSeq(),
						Message: fmt.Sprintf("override %s to %s dropped: %v", tr.from, o.To, rerr)})
				} else {
					out, plan, ov = repl, rplan, tr
					bb = out.BattedBall
					fielder = ""
					if len(out.FielderIDs) > 0 {
						fielder = out.FielderIDs[0]
					}
					g.logOverride(p, o, tr)
				}
			}
		}
	}
	if fi := out.Fielding; fi != nil {
		// The fielder race (E2b.3): a dive, then the catch or the stop.
		if fi.DiverID != "" {
			g.emit(events.DivingPlay{FielderID: fi.DiverID, Position: g.positionOf(fi.DiverID), Made: fi.DiveMade})
		}
		diving := fi.DiverID != "" && fi.DiveMade && fi.DiverID == fi.FielderID
		switch {
		case fi.Caught:
			g.emit(events.Catch{FielderID: fi.FielderID, Position: g.positionOf(fi.FielderID), Diving: diving})
		case fi.FielderID != "":
			g.emit(events.Fielded{FielderID: fi.FielderID, Position: g.positionOf(fi.FielderID), Diving: diving, Margin: fi.Margin})
		}
	} else if out.Result == ResultOut || out.Result == ResultReachedOnError {
		g.emit(events.Fielded{FielderID: fielder, Position: g.positionOf(fielder)})
	}
	for _, t := range out.Throws {
		if t.Out && !outIn(plan, t.RunnerID) {
			// The play ended first (a walk-off, the third out elsewhere):
			// the out doesn't count.
			t.Out, t.Assist = false, false
		}
		g.emit(events.Throw{FielderID: t.FielderID, ReceiverID: t.ReceiverID, ToBase: t.ToBase, RunnerID: t.RunnerID, Out: t.Out,
			Relay: t.Relay, Assist: t.Assist, Margin: t.Margin})
	}
	if out.Result == ResultReachedOnError {
		s.Errors[s.Fielding()]++
		s.HalfErrors++
		g.emit(events.Error{FielderID: fielder, Kind: out.ErrorKind})
	}

	switch out.Result {
	case ResultSingle, ResultDouble, ResultTriple:
		s.Hits[s.Batting()]++
		s.HalfHits++
		g.emit(events.Hit{BatterID: pv.BatterID, Kind: hitKind(out.Result), FielderID: fielder, Zone: bb.Zone, Bunt: bb.Bunt,
			OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf()}, ovOpts(ov)...)
	case ResultHomeRun:
		s.Hits[s.Batting()]++
		s.HalfHits++
		g.emit(events.HomeRun{BatterID: pv.BatterID, Distance: float64(int(bb.Distance + 0.5)), Zone: bb.Zone, RBI: plan.Runs})
	case ResultOut:
		switch {
		case out.SacFly && plan.Runs > 0:
			g.emit(events.Sacrifice{BatterID: pv.BatterID, Kind: events.SacrificeFly,
				OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf()}, ovOpts(ov)...)
		case out.SacBunt && sacrificed(plan):
			g.emit(events.Sacrifice{BatterID: pv.BatterID, Kind: events.SacrificeBunt,
				OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf()}, ovOpts(ov)...)
		default:
			g.emit(events.Out{
				BatterID: pv.BatterID, Kind: out.OutKind, FielderIDs: append([]domain.PlayerID(nil), out.FielderIDs...),
				Zone: bb.Zone, OutsOnPlay: plan.Outs, Bunt: bb.Bunt, InfieldFly: out.InfieldFly,
				OverriddenBy: ov.byOf(), OverriddenFrom: ov.fromOf(),
			}, ovOpts(ov)...)
		}
	case ResultReachedOnError:
		// The error event above is the outcome.
	default:
		return fmt.Errorf("engine: unknown ball-in-play result %d", out.Result)
	}
	g.dispatch(hooks.PhasePlayResolved, withFielder(fielder))
	g.applyPlan(plan)
	return nil
}

func hitKind(r PlayResult) events.HitKind {
	switch r {
	case ResultDouble:
		return events.Double
	case ResultTriple:
		return events.Triple
	}
	return events.Single
}

func hasBatterMove(moves []state.RunnerMove) bool {
	for _, m := range moves {
		if m.From == state.Batter {
			return true
		}
	}
	return false
}

// positionOf is the fielding team's position for a player.
func (g *Game) positionOf(id domain.PlayerID) domain.Position {
	for pos, p := range g.s.Defense[g.s.Fielding()] {
		if p == id && pos != 0 {
			return domain.Position(pos)
		}
	}
	return domain.PosUnknown
}
