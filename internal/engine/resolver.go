package engine

import (
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
)

// Streams hands out the game's named random streams (*rng.RNG). Resolvers
// draw only from these, by name (rng.Pitch, rng.Swing, ...).
type Streams interface {
	Stream(name string) *rand.Rand
}

// PitchResolver decides one pitch: what was thrown, where, and what the
// batter did with it (E2.3). The engine applies the result.
type PitchResolver interface {
	ResolvePitch(v PitchView, streams Streams) PitchOutcome
}

// BIPResolver decides a ball in play: the batted ball, the result and the
// runner moves (E2.4). The engine validates and applies the moves.
type BIPResolver interface {
	ResolveBIP(v PlayView, c ContactInfo, streams Streams) PlayOutcome
}

// BattedBallGenerator is a BIPResolver that can generate the ball off the
// bat on its own (E10.3): the engine then fires ContactMade with it, so
// hooks see the exit velocity, launch angle and spray and can add
// modifiers (the wind's bip.carry_ft) before ResolveBIP flies it. The
// engine passes it back in ContactInfo.Batted; the draws must be the ones
// ResolveBIP would have taken itself, so games are the same either way.
type BattedBallGenerator interface {
	GenerateBattedBall(v PlayView, c ContactInfo, streams Streams) BattedBall
}

// OutcomeReplacer is a BIPResolver that can rebuild a play's outcome for an
// outcome override (E8.4). It returns cur with the batter's result changed
// to to ("single", "double", "triple" or "out") and everything that follows
// recomputed by the normal rules: runner moves, fielders, out kind. fielder
// makes the play when to is "out". Draws come from the same streams as a
// normal play (the running stream for hits that move runners), none for an
// out. The engine only asks for transitions it allows.
type OutcomeReplacer interface {
	ReplaceOutcome(v PlayView, cur PlayOutcome, to string, fielder domain.PlayerID, streams Streams) (PlayOutcome, error)
}

// ChaosResolver is the running game around a pitch (E2b.5, E2b.6). Nobody
// decides anything (no manager, README assumption 4): attempts are rolled
// from the players' attributes alone, never the score, inning, count,
// outs or batter.
type ChaosResolver interface {
	// PrePitch rolls, before a pitch, whether a runner steals, the pitcher
	// throws over, or the batter squares around to bunt. Always the same
	// number of draws from the chaos stream.
	PrePitch(v PitchView, streams Streams) PrePitch
	// Pickoff resolves a throw over to a base.
	Pickoff(v PitchView, base int, streams Streams) PickoffOutcome
	// Steal resolves a steal of base from+1 after the pitch: the race.
	Steal(v PitchView, from int, pitch PitchOutcome, streams Streams) StealOutcome
	// GetAway reports a pitch not swung at that got away with runners on:
	// a wild pitch (wild true) or a passed ball.
	GetAway(v PitchView, pitch PitchOutcome, streams Streams) (away, wild bool)
}

// PrePitch is what the chaos roll asked for before a pitch: at most one.
type PrePitch struct {
	StealFrom   int  // the base a runner steals from, 0 for none
	PickoffBase int  // the base the pitcher throws to, 0 for none
	Bunt        bool // the batter squares around
}

// PickoffOutcome is a pickoff throw's result.
type PickoffOutcome struct {
	Out, Error bool
	ReceiverID domain.PlayerID
}

// StealOutcome is a steal's result: safe (maybe on a wild throw, a base
// more) or out.
type StealOutcome struct {
	Out, Error bool
	TaggerID   domain.PlayerID
}

// PlayerSource is how resolvers read players. Every attribute a roll uses
// must come through Eff, never Player(id).Attrs: Eff is where modifiers
// apply (E8.2), and tests swap in a stub to prove nothing bypasses it.
type PlayerSource interface {
	// Player returns a player for identity, hands, traits and repertoire.
	// The value shares slices with the game's copy: read, never modify.
	Player(id domain.PlayerID) domain.Player
	// Eff is a player's effective attribute: the base value changed by
	// active modifiers (E8.2), clamped to the attribute's range, unrounded.
	Eff(id domain.PlayerID, attr domain.AttrID) float64
	// Param is a sim parameter's effective value (config/sim.yaml params,
	// e.g. "bip.carry_ft"): its neutral value changed by modifiers.
	Param(key string) float64
}

// Roster is the game's PlayerSource: both teams' players.
type Roster struct {
	players map[domain.PlayerID]*rosterEntry
	mods    *mods.Table // nil without hooks: base values
	params  map[string]mods.ParamDef
}

// rosterEntry is a player with the facts modifiers need, looked up once.
type rosterEntry struct {
	p    domain.Player
	side int // state.Away or state.Home
	slot int // 0-17, for the modifier table's cache
	form int // daily form offset (E24.3)
}

// Player returns a player (see PlayerSource).
func (r *Roster) Player(id domain.PlayerID) domain.Player {
	if e := r.players[id]; e != nil {
		return e.p
	}
	return domain.Player{}
}

// Eff is the base attribute (with daily form, E24.3) changed by the
// active modifiers. There is no fatigue.
func (r *Roster) Eff(id domain.PlayerID, attr domain.AttrID) float64 {
	e := r.players[id]
	if e == nil {
		return 0
	}
	base := e.base(attr)
	if r.mods == nil {
		return float64(base)
	}
	return r.mods.Attr(mods.Ref{ID: id, Side: e.side, Slot: e.slot}, attr, base)
}

// Peek is Eff without marking the modifiers as having changed a roll (no
// *_active tag, no debug entry): for engine bookkeeping such as E24.2's
// rattled check, which changes no roll.
func (r *Roster) Peek(id domain.PlayerID, attr domain.AttrID) float64 {
	e := r.players[id]
	if e == nil {
		return 0
	}
	base := e.base(attr)
	if r.mods == nil {
		return float64(base)
	}
	return r.mods.Peek(mods.Ref{ID: id, Side: e.side, Slot: e.slot}, attr, base)
}

// Param is a sim parameter's effective value.
func (r *Roster) Param(key string) float64 {
	if r.mods == nil {
		return r.params[key].Neutral
	}
	return r.mods.Param(key)
}

var _ PlayerSource = (*Roster)(nil)

// PitchView is what the pitch resolver sees.
type PitchView struct {
	Inning         int
	Half           events.Half
	Outs           int
	Balls, Strikes int
	Bases          [3]domain.PlayerID // "" when empty
	BatterID       domain.PlayerID
	PitcherID      domain.PlayerID
	CatcherID      domain.PlayerID
	BattingSide    domain.Hand // switch hitters resolved (state.BattingSide)
	PitchCount     int         // display only: never feeds a probability
	Players        PlayerSource
	Defense        state.Alignment // the fielding team, by position (E2b.5: who covers a base)
	// Take: a runner is stealing, so the batter takes the pitch (E2b.5).
	// Bunt: the batter squared around (E2b.6).
	Take, Bunt bool
	// Pressure: this is a pressure plate appearance (E24.1).
	Pressure bool
	// ClutchShift is added to the batter's effective Contact, Power and Eye:
	// (effective Clutch − 50) × pressure.clutchK in a pressure PA, else 0.
	ClutchShift float64
	// PitcherShift is added to the pitcher's effective Control and Movement
	// (E24.2, Rattled): calmBonus − k × load × shield. Set only on the view
	// handed to the pitch model; 0 on the running game's views.
	PitcherShift float64
}

// clutched reports whether the pressure shift applies to an attribute:
// the batter's Contact, Power and Eye (E24.1).
func clutched(attr domain.AttrID) bool {
	return attr == domain.Contact || attr == domain.Power || attr == domain.Eye
}

// BatterEff is the batter's effective attribute with the pressure shift
// (E24.1): Contact, Power and Eye get ClutchShift, unclamped and unrounded
// like the Composure shift; any other attribute is Eff.
func (v PitchView) BatterEff(attr domain.AttrID) float64 {
	e := v.Players.Eff(v.BatterID, attr)
	if clutched(attr) {
		e += v.ClutchShift
	}
	return e
}

// ContactInfo describes contact on a fair ball, handed from the pitch
// resolver to the ball-in-play resolver.
type ContactInfo struct {
	Quality   float64 // 0..1
	PitchKind domain.PitchKind
	Grade     float64 // the pitch's grade, 1-100 (E2b.1); 0 when unknown
	Velocity  float64 // mph
	// Batted is the ball off the bat when the engine had it generated
	// first (BattedBallGenerator); nil means ResolveBIP generates it.
	Batted    *BattedBall
	Location  events.Location
	BatterID  domain.PlayerID
	PitcherID domain.PlayerID
	// Bunt: a bunt in play (E2b.6), popped up when BuntPop.
	Bunt, BuntPop bool
}

// PitchOutcome is one resolved pitch. Contact is set when Result is
// in_play.
type PitchOutcome struct {
	Kind     domain.PitchKind
	Intent   string // zone, edge or chase
	Location events.Location
	InZone   bool
	Velocity float64 // mph
	Result   events.PitchResult
	Contact  *ContactInfo
	Bunt     bool // the batter bunted at it (E2b.6)
}

// PlayView is what the ball-in-play resolver sees.
type PlayView struct {
	Inning      int
	Half        events.Half
	Outs        int
	Bases       [3]domain.PlayerID
	BatterID    domain.PlayerID
	PitcherID   domain.PlayerID
	BattingSide domain.Hand
	Defense     state.Alignment // the fielding team, by position
	Park        domain.Park
	Players     PlayerSource
	InfieldFly  bool // the rule is on (E2b.7)
	// Pressure and ClutchShift are the pitch view's (E24.1).
	Pressure    bool
	ClutchShift float64
}

// BatterEff is PitchView.BatterEff for a ball in play.
func (v PlayView) BatterEff(attr domain.AttrID) float64 {
	e := v.Players.Eff(v.BatterID, attr)
	if clutched(attr) {
		e += v.ClutchShift
	}
	return e
}

// PlayResult is the batter's result on a ball in play.
type PlayResult uint8

// Ball-in-play results.
const (
	ResultSingle PlayResult = iota + 1
	ResultDouble
	ResultTriple
	ResultHomeRun
	ResultOut            // OutKind says how
	ResultReachedOnError // ErrorKind says how; runs are unearned
)

// BattedBall describes the ball off the bat (rounded to 0.1 by the engine).
type BattedBall struct {
	ExitVelo    float64
	LaunchAngle float64
	Spray       float64 // degrees; negative is left field
	Distance    float64 // feet (home runs)
	HitType     events.HitType
	Quality     events.Quality
	Zone        string
	Bunt        bool // E2b.6
}

// PlayOutcome is a resolved ball in play. Moves must include the batter
// (From 0) and list the lead runner first; the engine applies the
// third-out and walk-off rules.
type PlayOutcome struct {
	BattedBall BattedBall
	// OverFenceFt: for a home run, how far past the fence the flight landed
	// (E8.4: a robbery needs it small); zero otherwise.
	OverFenceFt float64
	Result      PlayResult
	OutKind     events.OutKind   // when Result is ResultOut
	SacFly      bool             // a fly out on which a runner tags and scores
	SacBunt     bool             // a bunt out that moved a runner up (E2b.6)
	InfieldFly  bool             // the batter is out on an infield fly (E2b.7)
	ErrorKind   events.ErrorKind // when Result is ResultReachedOnError
	FielderIDs  []domain.PlayerID
	Moves       []state.RunnerMove
	// Fielding is how the play was made (E2b.3, the fielder race); nil
	// with the outcome table.
	Fielding *FieldingInfo
	// Throws on the play with a runner at stake (E2b.4), in order.
	Throws []ThrowInfo
}

// ThrowInfo is one throw for its throw event (E2b.4).
type ThrowInfo struct {
	FielderID  domain.PlayerID
	ReceiverID domain.PlayerID
	ToBase     int
	RunnerID   domain.PlayerID
	Out        bool
	Relay      bool
	Assist     bool
	Margin     events.Margin
}

// FieldingInfo is the fielder race's account of a play, for its events:
// diving_play, then catch or fielded.
type FieldingInfo struct {
	FielderID domain.PlayerID // who caught or fielded it; "" for a hit nobody got to in time
	Caught    bool            // in the air: a catch rather than a fielded
	DiverID   domain.PlayerID // who dove for it, "" for nobody
	DiveMade  bool
	Margin    events.Margin // close_play, off_wall or ""
}
