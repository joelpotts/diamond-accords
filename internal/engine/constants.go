package engine

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"baseball-sim/internal/domain"
)

// Constants are the tunable numbers behind every model, parsed from
// config/sim.yaml by internal/config/simcfg (the engine never reads files).
// They are part of the engine version (Version), so a game replays only
// with the constants it was played with.
//
// Struct tags give the YAML key (for the loader) and the JSON key (for the
// version hash). Logistic terms follow prob.LogisticAdjust: a base rate for
// two average players and a k per 50 rating points; each field documents
// the rating difference it uses.
type Constants struct {
	Version int            `yaml:"version" json:"version"`
	Pitch   PitchConstants `yaml:"pitch" json:"pitch"`
	BIP     BIPConstants   `yaml:"bip" json:"bip"`
	Chaos   ChaosConstants `yaml:"chaos" json:"chaos"`
	// Pressure is Clutch in pressure plate appearances (E24.1).
	Pressure PressureConstants `yaml:"pressure" json:"pressure"`
	// Form is daily form (E24.3).
	Form  FormConstants `yaml:"form" json:"form"`
	Hooks HookConstants `yaml:"hooks" json:"hooks"`
	// Params are the sim parameters modifiers can target besides player
	// attributes (E8.2), e.g. bip.carry_ft for the wind (E10.3).
	Params map[string]ParamBounds `yaml:"params" json:"params"`
}

// ParamBounds is a sim parameter's value with no modifiers and its range.
type ParamBounds struct {
	Neutral float64 `yaml:"neutral" json:"neutral"`
	Min     float64 `yaml:"min" json:"min"`
	Max     float64 `yaml:"max" json:"max"`
}

// PressureConstants are Clutch in pressure plate appearances (E24.1): in
// one, the batter's Contact, Power and Eye move by (Clutch − 50) × ClutchK
// rating points.
type PressureConstants struct {
	ClutchK float64 `yaml:"clutchK" json:"clutchK"`
}

// FormConstants are daily form (E24.3): each player's per-game offset is
// N(0, sd) clamped to ±ClampSDs × sd and rounded, with
// sd = MaxSD × (1 − Consistency/100). MaxSD 0 turns form off.
type FormConstants struct {
	MaxSD    float64 `yaml:"maxSD" json:"maxSD"`
	ClampSDs float64 `yaml:"clampSDs" json:"clampSDs"`
}

// RattleConstants drive Rattled (E24.2). A pitcher's rattle level R rises
// with hits, walks and HBP, errors behind them, runs and home runs, falls
// by OutRelief per out, and is multiplied by InningCarry after each
// half-inning they pitch. The load L = min(R + RISP with a runner on 2nd or
// 3rd, Max); Control and Movement move by
// CalmBonus − K × L × clamp((100 − Composure)/50, 0, 2). The broadcast
// calls the pitcher rattled when L × shield reaches RattledAt and settled
// when it falls to SettledAt.
type RattleConstants struct {
	Hit         float64 `yaml:"hit" json:"hit"`
	HomeRun     float64 `yaml:"homeRun" json:"homeRun"`
	Walk        float64 `yaml:"walk" json:"walk"` // walks and hit by pitch
	Error       float64 `yaml:"error" json:"error"`
	Run         float64 `yaml:"run" json:"run"`
	OutRelief   float64 `yaml:"outRelief" json:"outRelief"`
	InningCarry float64 `yaml:"inningCarry" json:"inningCarry"`
	RISP        float64 `yaml:"risp" json:"risp"`
	Max         float64 `yaml:"max" json:"max"`
	K           float64 `yaml:"k" json:"k"`
	CalmBonus   float64 `yaml:"calmBonus" json:"calmBonus"`
	RattledAt   float64 `yaml:"rattledAt" json:"rattledAt"`
	SettledAt   float64 `yaml:"settledAt" json:"settledAt"`
}

// HookConstants limit what hooks can ask for (E8.1). E8.3 enforces them
// when custom events are emitted.
type HookConstants struct {
	// MaxEmitsPerInvocation caps the custom events one hook call may emit.
	MaxEmitsPerInvocation int `yaml:"maxEmitsPerInvocation" json:"maxEmitsPerInvocation"`
	// MaxCustomEventDepth caps OnEvent chains: a hook reacting to a custom
	// event another hook emitted, and so on.
	MaxCustomEventDepth int `yaml:"maxCustomEventDepth" json:"maxCustomEventDepth"`
	// OverridesEnabled is the kill switch for outcome overrides (E8.4): off,
	// every Override call returns false (calibration runs).
	OverridesEnabled bool `yaml:"overridesEnabled" json:"overridesEnabled"`
	// MaxOverridesPerHookPerGame caps the overrides one hook may make in a game.
	MaxOverridesPerHookPerGame int `yaml:"maxOverridesPerHookPerGame" json:"maxOverridesPerHookPerGame"`
	// RobberyMaxOverFenceFt: a home run can be turned into an out only if it
	// cleared the fence by no more than this many feet.
	RobberyMaxOverFenceFt float64 `yaml:"robberyMaxOverFenceFt" json:"robberyMaxOverFenceFt"`
}

// ---------------------------------------------------------------- pitch (E2.3)

// PitchConstants drive pitch resolution.
type PitchConstants struct {
	// ZoneRate: P(pitch in the strike zone); diff = pitcher Control − 50.
	// PerBall/PerStrike shift the log-odds by the count: behind in the
	// count the pitcher comes in, ahead he works the edges.
	ZoneRate ZoneTerm `yaml:"zoneRate" json:"zoneRate"`
	// Selection reweights the repertoire's Usage by the count.
	Selection Selection `yaml:"selection" json:"selection"`
	// Velocity maps the Velocity rating onto a fastball band (mph).
	Velocity VelocityBand `yaml:"velocity" json:"velocity"`
	// Location shapes where pitches cross the plate (zone units: |x|,|z| <= 1
	// is the strike zone).
	Location LocationShape `yaml:"location" json:"location"`
	// SwingInZone / SwingOutZone: P(swing); diff = batter Eye − (pitcher
	// Movement + pitch Grade)/2. A good eye swings more at strikes (k > 0)
	// and chases less (k < 0).
	SwingInZone  EyeTerm    `yaml:"swingInZone" json:"swingInZone"`
	SwingOutZone EyeTerm    `yaml:"swingOutZone" json:"swingOutZone"`
	SwingCount   SwingCount `yaml:"swingCount" json:"swingCount"`
	// ContactInZone / ContactOutZone: P(contact | swing); diff = batter
	// Contact − (Movement + Velocity + Grade)/3, plus the platoon term.
	ContactInZone  ContactTerm `yaml:"contactInZone" json:"contactInZone"`
	ContactOutZone ContactTerm `yaml:"contactOutZone" json:"contactOutZone"`
	Platoon        Platoon     `yaml:"platoon" json:"platoon"`
	// FoulShare: share of contact that goes foul. With two strikes it gains
	// a bonus, adjusted by the batter's AvoidK.
	FoulShare FoulShare `yaml:"foulShare" json:"foulShare"`
	// HBP: P(hit by pitch) on a taken pitch outside the zone; diff =
	// pitcher Control − 50 (k < 0: better control hits fewer batters).
	HBP ControlTerm `yaml:"hbp" json:"hbp"`
	// Framing: P(called strike) on a taken borderline ball; diff = catcher
	// Framing − 50.
	Framing FramingTerm `yaml:"framing" json:"framing"`
	// Rattle: the pitcher's rattle level and its Control/Movement shift
	// (E24.2, replaces the old runners-in-scoring-position Composure rule).
	Rattle RattleConstants `yaml:"rattle" json:"rattle"`
	// ContactQuality scores fair contact 0..1 for the ball-in-play model.
	ContactQuality ContactQuality `yaml:"contactQuality" json:"contactQuality"`
}

// ZoneTerm is the zone-rate logistic term with count shifts.
type ZoneTerm struct {
	Base      float64 `yaml:"base" json:"base"`
	KControl  float64 `yaml:"kControl" json:"kControl"`
	PerBall   float64 `yaml:"perBall" json:"perBall"`     // log-odds per ball in the count
	PerStrike float64 `yaml:"perStrike" json:"perStrike"` // log-odds per strike in the count
}

// Selection multiplies pitch Usage by the count.
type Selection struct {
	AheadBreaking  float64 `yaml:"aheadBreaking" json:"aheadBreaking"`   // non-fastballs when strikes > balls
	BehindFastball float64 `yaml:"behindFastball" json:"behindFastball"` // fastballs when balls > strikes
}

// VelocityBand maps the 1-100 Velocity rating linearly onto Min..Max mph.
type VelocityBand struct {
	Min float64 `yaml:"min" json:"min"`
	Max float64 `yaml:"max" json:"max"`
	SD  float64 `yaml:"sd" json:"sd"` // pitch-to-pitch noise
}

// LocationShape describes misses outside the zone.
type LocationShape struct {
	OutOfZoneSD      float64 `yaml:"outOfZoneSD" json:"outOfZoneSD"`           // how far outside a ball lands
	BorderlineMargin float64 `yaml:"borderlineMargin" json:"borderlineMargin"` // within this of the edge: borderline
	InsideShare      float64 `yaml:"insideShare" json:"insideShare"`           // balls missing inside (HBP risk)
}

// ControlTerm is a logistic term adjusted by the pitcher's Control.
type ControlTerm struct {
	Base     float64 `yaml:"base" json:"base"`
	KControl float64 `yaml:"kControl" json:"kControl"`
}

// EyeTerm is a logistic term adjusted by the batter's Eye.
type EyeTerm struct {
	Base float64 `yaml:"base" json:"base"`
	KEye float64 `yaml:"kEye" json:"kEye"`
}

// SwingCount shifts swing log-odds by the situation.
type SwingCount struct {
	TwoStrikesInZone  float64 `yaml:"twoStrikesInZone" json:"twoStrikesInZone"`   // protect the plate
	TwoStrikesOutZone float64 `yaml:"twoStrikesOutZone" json:"twoStrikesOutZone"` // chase more with two strikes
	ThreeZero         float64 `yaml:"threeZero" json:"threeZero"`                 // take on 3-0
	Aggressiveness    float64 `yaml:"aggressiveness" json:"aggressiveness"`       // per unit of (Traits.Aggressiveness − 0.5)
}

// ContactTerm is a logistic term adjusted by the batter's Contact.
type ContactTerm struct {
	Base     float64 `yaml:"base" json:"base"`
	KContact float64 `yaml:"kContact" json:"kContact"`
}

// Platoon adds to the contact diff: K × the batter's split against the
// pitcher's hand (VsLHP/VsRHP), minus SameHandPenalty rating points for a
// same-side matchup (plus it for opposite sides).
type Platoon struct {
	K               float64 `yaml:"k" json:"k"`
	SameHandPenalty float64 `yaml:"sameHandPenalty" json:"sameHandPenalty"`
}

// FoulShare is the share of contact that goes foul.
type FoulShare struct {
	Base                 float64 `yaml:"base" json:"base"`
	TwoStrikeAvoidKBonus float64 `yaml:"twoStrikeAvoidKBonus" json:"twoStrikeAvoidKBonus"`
	KAvoidK              float64 `yaml:"kAvoidK" json:"kAvoidK"` // two strikes: diff = batter AvoidK − 50
}

// FramingTerm turns borderline balls into strikes.
type FramingTerm struct {
	StrikeRate float64 `yaml:"strikeRate" json:"strikeRate"`
	KFraming   float64 `yaml:"kFraming" json:"kFraming"`
}

// ContactQuality scores fair contact: 0.5 + SD noise + KDiff × (batter
// Contact − (Movement + Grade)/2)/50 − LocationPenalty × distance from the
// middle of the zone, clamped to 0..1.
type ContactQuality struct {
	SD              float64 `yaml:"sd" json:"sd"`
	KDiff           float64 `yaml:"kDiff" json:"kDiff"`
	LocationPenalty float64 `yaml:"locationPenalty" json:"locationPenalty"`
}

// ---------------------------------------------------------------- ball in play (E2.4)

// Batted-ball vocabulary used by the outcome table.
var (
	HitTypes  = []string{"ground_ball", "line_drive", "fly_ball", "pop_up"}
	Qualities = []string{"weak", "topped", "under", "flare", "solid", "barrel"}
)

// BIPConstants drive the ball-in-play model.
type BIPConstants struct {
	// Model picks how a ball in play is decided (E2b.1): "table", the
	// outcome table fed the generated batted ball; or "physics", where the
	// home runs come from the trajectory and the park's fences (E2b.2) and
	// the rest from the table until the fielder race (E2b.3).
	Model string `yaml:"model" json:"model"`
	// BattedBall generates exit velocity, launch angle and spray (E2b.1).
	BattedBall BattedBallConstants `yaml:"battedBall" json:"battedBall"`
	// Trajectory flies it (E2b.2): carry and grounders' speed.
	Trajectory TrajectoryConstants `yaml:"trajectory" json:"trajectory"`
	// Outcomes: P(single, double, triple, home run) per hit type × quality;
	// the rest is an out. Every combination must be present.
	Outcomes []OutcomeRow `yaml:"outcomes" json:"outcomes"`
	Zones    ZoneClasses  `yaml:"zones" json:"zones"`
	Fielding Fielding     `yaml:"fielding" json:"fielding"`
	Errors   ErrorRates   `yaml:"errors" json:"errors"`
	Advance  Advance      `yaml:"advance" json:"advance"`
	// Running decides the runners in physics mode (E2b.4); Advance is the
	// table mode's.
	Running RunningConstants `yaml:"running" json:"running"`
}

// RunningConstants: how runners and throws race (E2b.4). Times in seconds
// from contact. Nobody coaches the bases (README assumption 4): a
// runner's decision reads only the play, the outs and the base.
type RunningConstants struct {
	// JumpS: a runner's start on a grounder or a hit, negative for the
	// lead he already has; on a fly ball with fewer than two outs he goes
	// only part way until it lands.
	JumpS float64 `yaml:"jumpS" json:"jumpS"`
	// GroundJumpS: the start on a grounder, read off the bat before
	// committing (with two outs they go on contact: JumpS).
	GroundJumpS float64 `yaml:"groundJumpS" json:"groundJumpS"`
	// BaseS: base to base at average Speed, × (1 − SpeedK·(Speed − 50)/50).
	BaseS  float64 `yaml:"baseS" json:"baseS"`
	SpeedK float64 `yaml:"speedK" json:"speedK"`
	// TurnS: rounding a base to take another, × (1 − TurnK·(BaseRunning − 50)/50).
	TurnS float64 `yaml:"turnS" json:"turnS"`
	TurnK float64 `yaml:"turnK" json:"turnK"`
	// TagUpS: from the catch to leaving the base on a tag-up.
	TagUpS float64 `yaml:"tagUpS" json:"tagUpS"`
	// ReturnS: back to the base after a caught line drive.
	ReturnS float64 `yaml:"returnS" json:"returnS"`
	// ReadSD: the noise in a runner's read of the race, seconds, at
	// BaseRunning 1 and 100 (linear between).
	ReadSD [2]float64 `yaml:"readSD" json:"readSD"`
	// GoMargin: he goes when he reads the throw arriving this much after
	// him, by the base he's going to and the outs (0, 1, 2).
	GoSecond [3]float64 `yaml:"goSecond" json:"goSecond"`
	GoThird  [3]float64 `yaml:"goThird" json:"goThird"`
	GoHome   [3]float64 `yaml:"goHome" json:"goHome"`
	// ArmRead: how much of the real arm a runner reads into the throw, 0
	// (an average arm) to 1 (exactly).
	ArmRead float64 `yaml:"armRead" json:"armRead"`
	// TagS: applying a tag (tag plays only).
	TagS float64 `yaml:"tagS" json:"tagS"`
	// Throws: longer than RelayFt go through the cutoff man, RelayS more.
	RelayFt float64 `yaml:"relayFt" json:"relayFt"`
	RelayS  float64 `yaml:"relayS" json:"relayS"`
	// LeadRunnerMargin: an infielder goes for the lead runner only when
	// his throw would beat him by this much; else the sure out at first.
	LeadRunnerMargin float64 `yaml:"leadRunnerMargin" json:"leadRunnerMargin"`
	// PivotS: the turn on a double play, base − k·(Hands − 50)/50.
	PivotS LinearTerm `yaml:"pivotS" json:"pivotS"`
}

// BIP models.
const (
	BIPModelTable   = "table"
	BIPModelPhysics = "physics" // E2b.2: home runs from the fences
)

// TrajectoryConstants turn a batted ball into a flight (E2b.2). The flight
// itself is the trajectory package's table; these are the conditions and
// grounders.
type TrajectoryConstants struct {
	// ParkK: the park's carry is 1 + ParkK·(HRFactor − 1), multiplying
	// every fly ball's distance (plus the wind's bip.carry_ft, E10.3).
	ParkK float64 `yaml:"parkK" json:"parkK"`
	// A grounder leaves its first bounce at GroundSpeedK × EV·cos(LA) and
	// slows by GroundDecelFtS2 (for E2b.3's fielder race).
	GroundSpeedK    float64 `yaml:"groundSpeedK" json:"groundSpeedK"`
	GroundDecelFtS2 float64 `yaml:"groundDecelFtS2" json:"groundDecelFtS2"`
}

// BattedBallConstants generate the ball off the bat (E2b.1, plan §6.4):
// exit velocity, launch angle and spray, then the hit type and quality
// bucket they fall in.
type BattedBallConstants struct {
	EV      EVTerms     `yaml:"ev" json:"ev"`
	LA      LATerms     `yaml:"la" json:"la"`
	Spray   SprayTerms  `yaml:"spray" json:"spray"`
	HitType HitTypeCuts `yaml:"hitType" json:"hitType"`
	Quality QualityCuts `yaml:"quality" json:"quality"`
}

// EVTerms: EV ~ TruncNormal(mean, SD, Min, Max), mph, with
//
//	mean = Base + PowerK·(Power−50)/50 + ContactK·(contact quality−0.5) − PitchK·(pitch grade−50)/50
type EVTerms struct {
	Base     float64 `yaml:"base" json:"base"`
	SD       float64 `yaml:"sd" json:"sd"`
	Min      float64 `yaml:"min" json:"min"`
	Max      float64 `yaml:"max" json:"max"`
	PowerK   float64 `yaml:"powerK" json:"powerK"`
	ContactK float64 `yaml:"contactK" json:"contactK"`
	PitchK   float64 `yaml:"pitchK" json:"pitchK"`
}

// LATerms: LA ~ TruncNormal(mean, sd, Min, Max), degrees, with
//
//	mean = Base + TendencyK·((1 − Traits.GroundBallPct) − 0.5) + PitchKind[kind] + HighK·(height − 2.5 ft)
//	sd   = SD · (1 + WeakWiden·(1 − contact quality)) · (1 − GapK·(Gap − 50)/50)
//
// Gap hitters keep the ball in a narrower band: more line drives.
type LATerms struct {
	Base      float64            `yaml:"base" json:"base"`
	SD        float64            `yaml:"sd" json:"sd"`
	Min       float64            `yaml:"min" json:"min"`
	Max       float64            `yaml:"max" json:"max"`
	TendencyK float64            `yaml:"tendencyK" json:"tendencyK"`
	WeakWiden float64            `yaml:"weakWiden" json:"weakWiden"`
	GapK      float64            `yaml:"gapK" json:"gapK"`
	HighK     float64            `yaml:"highK" json:"highK"`         // degrees per foot above the zone's middle
	PitchKind map[string]float64 `yaml:"pitchKind" json:"pitchKind"` // by pitch kind (Sinker, ...): degrees
}

// SprayTerms: spray ~ TruncNormal(mean, SD, −45, 45), degrees (negative is
// left field), with side −1 for a right-handed batter, +1 for a left:
//
//	mean = side·PullK·Traits.PullPct − side·LateK·(1 − contact quality)
type SprayTerms struct {
	SD    float64 `yaml:"sd" json:"sd"`
	PullK float64 `yaml:"pullK" json:"pullK"`
	LateK float64 `yaml:"lateK" json:"lateK"`
}

// HitTypeCuts are the launch angles between hit types: a ground ball
// below GroundBall, a line drive below LineDrive, a fly ball up to and
// including FlyBall, a pop-up above.
type HitTypeCuts struct {
	GroundBall float64 `yaml:"groundBall" json:"groundBall"`
	LineDrive  float64 `yaml:"lineDrive" json:"lineDrive"`
	FlyBall    float64 `yaml:"flyBall" json:"flyBall"`
}

// QualityCuts bucket a batted ball by EV and LA, checked in order: barrel,
// solid, flare, under, topped, else weak.
type QualityCuts struct {
	// Barrel: EV >= BarrelEV with LA in a window that starts at BarrelLA
	// and widens by BarrelWiden degrees per mph above BarrelEV on each
	// side, up to BarrelMaxLA.
	BarrelEV    float64    `yaml:"barrelEV" json:"barrelEV"`
	BarrelLA    [2]float64 `yaml:"barrelLA" json:"barrelLA"`
	BarrelWiden float64    `yaml:"barrelWiden" json:"barrelWiden"`
	BarrelMaxLA [2]float64 `yaml:"barrelMaxLA" json:"barrelMaxLA"`
	SolidEV     float64    `yaml:"solidEV" json:"solidEV"` // and LA in SolidLA
	SolidLA     [2]float64 `yaml:"solidLA" json:"solidLA"`
	FlareEV     float64    `yaml:"flareEV" json:"flareEV"` // FlareEV <= EV < SolidEV, LA in FlareLA
	FlareLA     [2]float64 `yaml:"flareLA" json:"flareLA"`
	UnderLA     float64    `yaml:"underLA" json:"underLA"`   // LA above: under
	ToppedLA    float64    `yaml:"toppedLA" json:"toppedLA"` // LA below: topped
}

// OutcomeRow is one row of the outcome table.
type OutcomeRow struct {
	HitType string  `yaml:"hitType" json:"hitType"`
	Quality string  `yaml:"quality" json:"quality"`
	Single  float64 `yaml:"single" json:"single"`
	Double  float64 `yaml:"double" json:"double"`
	Triple  float64 `yaml:"triple" json:"triple"`
	HR      float64 `yaml:"hr" json:"hr"`
}

// ZoneClasses multiply hit chances by where the ball goes; averaged over
// where balls actually go they are about 1.
type ZoneClasses struct {
	GroundHoleShare float64 `yaml:"groundHoleShare" json:"groundHoleShare"` // grounders through a hole, at the mean exit velocity
	// HoleEVK: log-odds of a hole per 10 mph of exit velocity above
	// bip.battedBall.ev.base (E2b.1): hard grounders find holes.
	HoleEVK         float64 `yaml:"holeEVK" json:"holeEVK"`
	InfieldRoutine  float64 `yaml:"infieldRoutine" json:"infieldRoutine"`
	InfieldHole     float64 `yaml:"infieldHole" json:"infieldHole"`
	OutfieldRoutine float64 `yaml:"outfieldRoutine" json:"outfieldRoutine"`
	OutfieldGap     float64 `yaml:"outfieldGap" json:"outfieldGap"`
	OutfieldLine    float64 `yaml:"outfieldLine" json:"outfieldLine"`
	// Where the zones are (E2b.2, plan §9.2). Outfield: the spray angles
	// between left_line | left_field | left_center_gap | center |
	// right_center_gap | right_field | right_line.
	Outfield [6]float64 `yaml:"outfield" json:"outfield"`
	// An air ball landing short of InfieldAirFt is played on the infield.
	InfieldAirFt float64 `yaml:"infieldAirFt" json:"infieldAirFt"`
	// A grounder slower than InfieldInEV mph, or rolling less than
	// InfieldInFt, stays on the infield grass: infield_in.
	InfieldInEV float64 `yaml:"infieldInEV" json:"infieldInEV"`
	InfieldInFt float64 `yaml:"infieldInFt" json:"infieldInFt"`
	// Depth: a ball in play landing within WarningTrackFt of the fence
	// (or off it) is on the warning_track; a home run landing more than
	// UpperDeckFt past it is in the upper_deck.
	WarningTrackFt float64 `yaml:"warningTrackFt" json:"warningTrackFt"`
	UpperDeckFt    float64 `yaml:"upperDeckFt" json:"upperDeckFt"`
}

// Fielding shifts outs vs hits by the fielder: diff = Range − 50 (and
// Hands − 50 on grounders).
type Fielding struct {
	KRange float64 `yaml:"kRange" json:"kRange"`
	KHands float64 `yaml:"kHands" json:"kHands"`

	// The fielder race (E2b.3, bip.model physics). Positions are where
	// each fielder starts every play, polar from home plate: [distance ft,
	// spray °]. Nobody moves them: no shifts, no depth (README assumption 4).
	Positions map[string][2]float64 `yaml:"positions" json:"positions"`
	// Reaction: seconds before moving, base − k·(Reaction − 50)/50.
	Reaction LinearTerm `yaml:"reaction" json:"reaction"`
	// Running speed, ft/s: base + rangeK·(Range − 50)/50 + speedK·(Speed − 50)/50.
	Infield  SpeedTerms `yaml:"infield" json:"infield"`
	Outfield SpeedTerms `yaml:"outfield" json:"outfield"`
	// How fast they get up to speed from a standstill, ft/s²: infielders
	// (a quick first step) and outfielders.
	AccelFtS2 [2]float64 `yaml:"accelFtS2" json:"accelFtS2"`
	// Margins, seconds: a catch is routine with ComfortMargin to spare, a
	// dive within DiveWindow late; a throw within CloseMargin of the
	// runner is a close play.
	ComfortMargin float64 `yaml:"comfortMargin" json:"comfortMargin"`
	DiveWindow    float64 `yaml:"diveWindow" json:"diveWindow"`
	CloseMargin   float64 `yaml:"closeMargin" json:"closeMargin"`
	// Catch chances: Routine with comfortMargin to spare (a drop is an
	// error), falling to AtZero with no time to spare and to Dive at the
	// start of a dive (down to DiveEnd at the end of the window); then
	// shifted by HandsK per 50 Hands. DiveStop is a diving stop on a
	// grounder.
	Catch CatchTerms `yaml:"catch" json:"catch"`
	// ReachFt: an infielder can catch a liner passing this low.
	ReachFt float64 `yaml:"reachFt" json:"reachFt"`
	// InfieldFlyFt: an infield fly (E2b.7) can be taken by an outfielder
	// standing in the infield: it comes down within this distance.
	InfieldFlyFt float64 `yaml:"infieldFlyFt" json:"infieldFlyFt"`
	// InfieldDepthFt: a grounder past this distance is through the infield.
	InfieldDepthFt float64 `yaml:"infieldDepthFt" json:"infieldDepthFt"`
	// Retrieving a hit: picking it up takes PickupS; a ball nobody reaches
	// rolls on at RollFtS until a fielder gets there; one off the wall
	// comes back after CaromS.
	PickupS float64 `yaml:"pickupS" json:"pickupS"`
	RollFtS float64 `yaml:"rollFtS" json:"rollFtS"`
	CaromS  float64 `yaml:"caromS" json:"caromS"`
	// The batter-runner: home to first from Slowest (Speed 1) to Fastest
	// (Speed 100) seconds; each extra base takes BaseS more; they take one
	// only with ExtraBaseMarginS to spare.
	HomeToFirst      [2]float64 `yaml:"homeToFirst" json:"homeToFirst"`
	BaseS            float64    `yaml:"baseS" json:"baseS"`
	ExtraBaseMarginS float64    `yaml:"extraBaseMarginS" json:"extraBaseMarginS"`
	// The throw: Transfer seconds to get rid of it (base − k·(Hands −
	// 50)/50), then Throw ft/s (base + k·(ArmStrength − 50)/50).
	Transfer LinearTerm `yaml:"transfer" json:"transfer"`
	Throw    LinearTerm `yaml:"throw" json:"throw"`
	// OutfieldTransfer: an outfielder's release, the crow hop (E2b.4).
	OutfieldTransfer LinearTerm `yaml:"outfieldTransfer" json:"outfieldTransfer"`
}

// LinearTerm is base + k·(rating − 50)/50 (the sign is the caller's).
type LinearTerm struct {
	Base float64 `yaml:"base" json:"base"`
	K    float64 `yaml:"k" json:"k"`
}

// SpeedTerms are a fielder's running speed by Range and Speed.
type SpeedTerms struct {
	Base   float64 `yaml:"base" json:"base"`
	RangeK float64 `yaml:"rangeK" json:"rangeK"`
	SpeedK float64 `yaml:"speedK" json:"speedK"`
}

// CatchTerms are the catch chances by margin (see Fielding.Catch).
type CatchTerms struct {
	Routine  float64 `yaml:"routine" json:"routine"`
	AtZero   float64 `yaml:"atZero" json:"atZero"`
	Dive     float64 `yaml:"dive" json:"dive"`
	DiveEnd  float64 `yaml:"diveEnd" json:"diveEnd"`
	DiveStop float64 `yaml:"diveStop" json:"diveStop"`
	HandsK   float64 `yaml:"handsK" json:"handsK"`
}

// ErrorRates turn some outs into errors: fielding errors by Hands,
// throwing errors on grounders by ArmAccuracy (k < 0: better is fewer).
type ErrorRates struct {
	Base          float64 `yaml:"base" json:"base"`
	KHands        float64 `yaml:"kHands" json:"kHands"`
	KArm          float64 `yaml:"kArm" json:"kArm"`
	ThrowingShare float64 `yaml:"throwingShare" json:"throwingShare"` // of grounder errors
}

// Advance holds runner advancement chances; diff = runner (Speed +
// BaseRunning)/2 − 50 through KSpeed.
type Advance struct {
	SingleScoreFrom2nd  float64 `yaml:"singleScoreFrom2nd" json:"singleScoreFrom2nd"`
	SingleFirstToThird  float64 `yaml:"singleFirstToThird" json:"singleFirstToThird"`
	DoubleScoreFrom1st  float64 `yaml:"doubleScoreFrom1st" json:"doubleScoreFrom1st"`
	GroundScoreFrom3rd  float64 `yaml:"groundScoreFrom3rd" json:"groundScoreFrom3rd"` // < 2 outs
	GroundSecondToThird float64 `yaml:"groundSecondToThird" json:"groundSecondToThird"`
	GapBonus            float64 `yaml:"gapBonus" json:"gapBonus"` // log-odds bonus on gap and line hits
	KSpeed              float64 `yaml:"kSpeed" json:"kSpeed"`
	// DoublePlay: with a runner on first and < 2 outs, a grounder to an
	// infielder; diff = (fielder Hands + ArmStrength)/2 − batter Speed.
	DoublePlay ControlTerm `yaml:"doublePlay" json:"doublePlay"`
	// ForceAtSecond: when there's no double play, the out is the runner
	// forced at second (batter safe) rather than the batter at first.
	ForceAtSecond float64 `yaml:"forceAtSecond" json:"forceAtSecond"`
	// SacFly: P(runner on third tags and scores) on a fly out by depth.
	SacFly           SacFly  `yaml:"sacFly" json:"sacFly"`
	TagSecondToThird float64 `yaml:"tagSecondToThird" json:"tagSecondToThird"` // deep flies
	LineDoubledOff   float64 `yaml:"lineDoubledOff" json:"lineDoubledOff"`
}

// SacFly chances by fly-ball depth.
type SacFly struct {
	Deep    float64 `yaml:"deep" json:"deep"`
	Medium  float64 `yaml:"medium" json:"medium"`
	Shallow float64 `yaml:"shallow" json:"shallow"`
	// A fly out is deep from DeepFt and medium from MediumFt (its flight's
	// distance, E2b.2).
	DeepFt   float64 `yaml:"deepFt" json:"deepFt"`
	MediumFt float64 `yaml:"mediumFt" json:"mediumFt"`
}

// ---------------------------------------------------------------- validation

// Validate checks ranges and reports every problem with its key path, e.g.
// "pitch.zoneRate.base: 1.2, want a probability in (0, 1)".
func (c Constants) Validate() error {
	var v validator
	if c.Version < 1 {
		v.add("version", "%d, want >= 1", c.Version)
	}

	if c.Hooks.MaxEmitsPerInvocation < 1 {
		v.add("hooks.maxEmitsPerInvocation", "%d, want >= 1", c.Hooks.MaxEmitsPerInvocation)
	}
	if c.Hooks.MaxCustomEventDepth < 1 {
		v.add("hooks.maxCustomEventDepth", "%d, want >= 1", c.Hooks.MaxCustomEventDepth)
	}
	if c.Hooks.MaxOverridesPerHookPerGame < 0 {
		v.add("hooks.maxOverridesPerHookPerGame", "%d, want >= 0", c.Hooks.MaxOverridesPerHookPerGame)
	}
	v.finite("hooks.robberyMaxOverFenceFt", c.Hooks.RobberyMaxOverFenceFt)
	if c.Hooks.RobberyMaxOverFenceFt < 0 {
		v.add("hooks.robberyMaxOverFenceFt", "%v, want >= 0", c.Hooks.RobberyMaxOverFenceFt)
	}

	for _, k := range slices.Sorted(maps.Keys(c.Params)) {
		b := c.Params[k]
		v.finite("params."+k+".neutral", b.Neutral)
		if !(b.Min <= b.Neutral && b.Neutral <= b.Max) {
			v.add("params."+k, "min %v <= neutral %v <= max %v doesn't hold", b.Min, b.Neutral, b.Max)
		}
		if _, clash := domain.AttrByKey(k); clash {
			v.add("params."+k, "is an attribute name")
		}
	}

	p := c.Pitch
	v.prob("pitch.zoneRate.base", p.ZoneRate.Base)
	v.finite("pitch.zoneRate.kControl", p.ZoneRate.KControl)
	v.finite("pitch.zoneRate.perBall", p.ZoneRate.PerBall)
	v.finite("pitch.zoneRate.perStrike", p.ZoneRate.PerStrike)
	v.positive("pitch.selection.aheadBreaking", p.Selection.AheadBreaking)
	v.positive("pitch.selection.behindFastball", p.Selection.BehindFastball)
	v.positive("pitch.velocity.min", p.Velocity.Min)
	if !(p.Velocity.Max > p.Velocity.Min) {
		v.add("pitch.velocity.max", "%v, want more than min (%v)", p.Velocity.Max, p.Velocity.Min)
	}
	v.sd("pitch.velocity.sd", p.Velocity.SD)
	v.sd("pitch.location.outOfZoneSD", p.Location.OutOfZoneSD)
	v.unit("pitch.location.borderlineMargin", p.Location.BorderlineMargin)
	v.unit("pitch.location.insideShare", p.Location.InsideShare)
	v.prob("pitch.swingInZone.base", p.SwingInZone.Base)
	v.finite("pitch.swingInZone.kEye", p.SwingInZone.KEye)
	v.prob("pitch.swingOutZone.base", p.SwingOutZone.Base)
	v.finite("pitch.swingOutZone.kEye", p.SwingOutZone.KEye)
	v.finite("pitch.swingCount.twoStrikesInZone", p.SwingCount.TwoStrikesInZone)
	v.finite("pitch.swingCount.twoStrikesOutZone", p.SwingCount.TwoStrikesOutZone)
	v.finite("pitch.swingCount.threeZero", p.SwingCount.ThreeZero)
	v.finite("pitch.swingCount.aggressiveness", p.SwingCount.Aggressiveness)
	v.prob("pitch.contactInZone.base", p.ContactInZone.Base)
	v.finite("pitch.contactInZone.kContact", p.ContactInZone.KContact)
	v.prob("pitch.contactOutZone.base", p.ContactOutZone.Base)
	v.finite("pitch.contactOutZone.kContact", p.ContactOutZone.KContact)
	v.finite("pitch.platoon.k", p.Platoon.K)
	v.finite("pitch.platoon.sameHandPenalty", p.Platoon.SameHandPenalty)
	v.prob("pitch.foulShare.base", p.FoulShare.Base)
	v.unit("pitch.foulShare.twoStrikeAvoidKBonus", p.FoulShare.TwoStrikeAvoidKBonus)
	if p.FoulShare.Base+p.FoulShare.TwoStrikeAvoidKBonus >= 1 {
		v.add("pitch.foulShare", "base + twoStrikeAvoidKBonus = %v, want < 1", p.FoulShare.Base+p.FoulShare.TwoStrikeAvoidKBonus)
	}
	v.finite("pitch.foulShare.kAvoidK", p.FoulShare.KAvoidK)
	v.prob("pitch.hbp.base", p.HBP.Base)
	v.finite("pitch.hbp.kControl", p.HBP.KControl)
	v.prob("pitch.framing.strikeRate", p.Framing.StrikeRate)
	v.finite("pitch.framing.kFraming", p.Framing.KFraming)
	v.rattle(p.Rattle)
	v.sd("pitch.contactQuality.sd", p.ContactQuality.SD)
	v.finite("pitch.contactQuality.kDiff", p.ContactQuality.KDiff)
	v.finite("pitch.contactQuality.locationPenalty", p.ContactQuality.LocationPenalty)

	b := c.BIP
	switch b.Model {
	case BIPModelTable, BIPModelPhysics:
	default:
		v.add("bip.model", "%q, want table or physics", b.Model)
	}
	t := b.Trajectory
	if !(t.ParkK >= 0 && t.ParkK <= 3) {
		v.add("bip.trajectory.parkK", "%v, want 0..3", t.ParkK)
	}
	v.positive("bip.trajectory.groundSpeedK", t.GroundSpeedK)
	v.positive("bip.trajectory.groundDecelFtS2", t.GroundDecelFtS2)
	v.battedBall(b.BattedBall)
	v.outcomes(b.Outcomes)
	z := b.Zones
	v.prob("bip.zones.groundHoleShare", z.GroundHoleShare)
	for i, a := range z.Outfield {
		if a <= -45 || a >= 45 || i > 0 && !(a > z.Outfield[i-1]) {
			v.add(fmt.Sprintf("bip.zones.outfield[%d]", i), "%v, want ascending inside (-45, 45)", a)
		}
	}
	for name, x := range map[string]float64{"infieldAirFt": z.InfieldAirFt, "infieldInEV": z.InfieldInEV, "infieldInFt": z.InfieldInFt,
		"warningTrackFt": z.WarningTrackFt, "upperDeckFt": z.UpperDeckFt} {
		v.positive("bip.zones."+name, x)
	}
	v.finite("bip.zones.holeEVK", z.HoleEVK)
	for name, x := range map[string]float64{"infieldRoutine": z.InfieldRoutine, "infieldHole": z.InfieldHole,
		"outfieldRoutine": z.OutfieldRoutine, "outfieldGap": z.OutfieldGap, "outfieldLine": z.OutfieldLine} {
		v.positive("bip.zones."+name, x)
	}
	v.finite("bip.fielding.kRange", b.Fielding.KRange)
	v.finite("bip.fielding.kHands", b.Fielding.KHands)
	v.race(b.Fielding)
	v.running(b.Running)
	v.chaos(c.Chaos)
	v.finite("form.maxSD", c.Form.MaxSD)
	if c.Form.MaxSD < 0 {
		v.add("form.maxSD", "%v, want >= 0 (0 turns form off)", c.Form.MaxSD)
	}
	v.positive("form.clampSDs", c.Form.ClampSDs)
	v.finite("pressure.clutchK", c.Pressure.ClutchK)
	if c.Pressure.ClutchK < 0 {
		v.add("pressure.clutchK", "%v, want >= 0 (0 turns Clutch off)", c.Pressure.ClutchK)
	}
	v.prob("bip.errors.base", b.Errors.Base)
	v.finite("bip.errors.kHands", b.Errors.KHands)
	v.finite("bip.errors.kArm", b.Errors.KArm)
	v.unit("bip.errors.throwingShare", b.Errors.ThrowingShare)
	a := b.Advance
	for name, x := range map[string]float64{
		"singleScoreFrom2nd": a.SingleScoreFrom2nd, "singleFirstToThird": a.SingleFirstToThird,
		"doubleScoreFrom1st": a.DoubleScoreFrom1st, "groundScoreFrom3rd": a.GroundScoreFrom3rd,
		"groundSecondToThird": a.GroundSecondToThird, "doublePlay.base": a.DoublePlay.Base,
		"sacFly.deep": a.SacFly.Deep, "sacFly.medium": a.SacFly.Medium, "sacFly.shallow": a.SacFly.Shallow,
	} {
		v.prob("bip.advance."+name, x)
	}
	if !(a.SacFly.MediumFt > 0 && a.SacFly.MediumFt <= a.SacFly.DeepFt) {
		v.add("bip.advance.sacFly", "mediumFt %v, deepFt %v: want 0 < mediumFt <= deepFt", a.SacFly.MediumFt, a.SacFly.DeepFt)
	}
	v.unit("bip.advance.forceAtSecond", a.ForceAtSecond)
	v.unit("bip.advance.tagSecondToThird", a.TagSecondToThird)
	v.unit("bip.advance.lineDoubledOff", a.LineDoubledOff)
	v.finite("bip.advance.gapBonus", a.GapBonus)
	v.finite("bip.advance.kSpeed", a.KSpeed)
	v.finite("bip.advance.doublePlay.kControl", a.DoublePlay.KControl)

	// Map iteration above only decides which errors exist; sort for a
	// stable message.
	slices.SortFunc(v.errs, func(a, b error) int {
		switch {
		case a.Error() < b.Error():
			return -1
		case a.Error() > b.Error():
			return 1
		}
		return 0
	})
	return errors.Join(v.errs...)
}

// Outcome returns the table row for a hit type and quality. Validate
// guarantees it exists.
func (b BIPConstants) Outcome(hitType, quality string) OutcomeRow {
	for _, r := range b.Outcomes {
		if r.HitType == hitType && r.Quality == quality {
			return r
		}
	}
	return OutcomeRow{}
}

// validator collects range errors with their key paths.
type validator struct{ errs []error }

func (v *validator) rattle(r RattleConstants) {
	nonNeg := []struct {
		name string
		x    float64
	}{
		{"hit", r.Hit}, {"homeRun", r.HomeRun}, {"walk", r.Walk}, {"error", r.Error}, {"run", r.Run},
		{"outRelief", r.OutRelief}, {"risp", r.RISP}, {"k", r.K}, {"calmBonus", r.CalmBonus},
	}
	for _, f := range nonNeg {
		path := "pitch.rattle." + f.name
		v.finite(path, f.x)
		if f.x < 0 {
			v.add(path, "%v, want >= 0", f.x)
		}
	}
	for _, f := range []struct {
		name string
		x    float64
	}{{"inningCarry", r.InningCarry}, {"max", r.Max}, {"rattledAt", r.RattledAt}, {"settledAt", r.SettledAt}} {
		v.finite("pitch.rattle."+f.name, f.x)
	}
	if !(r.InningCarry >= 0 && r.InningCarry <= 1) {
		v.add("pitch.rattle.inningCarry", "%v, want a value in [0, 1]", r.InningCarry)
	}
	if !(r.Max > 0) {
		v.add("pitch.rattle.max", "%v, want a number > 0", r.Max)
	}
	if !(r.SettledAt > 0 && r.SettledAt < r.RattledAt && r.RattledAt <= r.Max) {
		v.add("pitch.rattle", "settledAt %v, rattledAt %v, max %v: want 0 < settledAt < rattledAt <= max", r.SettledAt, r.RattledAt, r.Max)
	}
}

func (v *validator) add(path, format string, args ...any) {
	v.errs = append(v.errs, fmt.Errorf("%s: "+format, append([]any{path}, args...)...))
}

func (v *validator) finite(path string, x float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		v.add(path, "%v, want a finite number", x)
	}
}

// prob: a probability strictly inside (0, 1), as logit needs.
func (v *validator) prob(path string, x float64) {
	if !(x > 0 && x < 1) {
		v.add(path, "%v, want a probability in (0, 1)", x)
	}
}

// unit: a share or shift in [0, 1).
func (v *validator) unit(path string, x float64) {
	if !(x >= 0 && x < 1) {
		v.add(path, "%v, want a value in [0, 1)", x)
	}
}

// positive: a multiplier or bound > 0.
func (v *validator) positive(path string, x float64) {
	if !(x > 0) || math.IsInf(x, 0) {
		v.add(path, "%v, want a number > 0", x)
	}
}

// sd: a standard deviation, > 0.
func (v *validator) sd(path string, x float64) {
	if !(x > 0) || math.IsInf(x, 0) {
		v.add(path, "%v, want a standard deviation > 0", x)
	}
}

// outcomes: exactly one row per hit type × quality, each probability in
// [0, 1] and summing to at most 1 (the rest is an out).
func (v *validator) outcomes(rows []OutcomeRow) {
	seen := map[[2]string]bool{}
	for i, r := range rows {
		path := fmt.Sprintf("bip.outcomes[%d]", i)
		if !slices.Contains(HitTypes, r.HitType) || !slices.Contains(Qualities, r.Quality) {
			v.add(path, "unknown hit type %q or quality %q", r.HitType, r.Quality)
			continue
		}
		key := [2]string{r.HitType, r.Quality}
		if seen[key] {
			v.add(path, "%s/%s appears twice", r.HitType, r.Quality)
		}
		seen[key] = true
		sum := 0.0
		for _, x := range []float64{r.Single, r.Double, r.Triple, r.HR} {
			if !(x >= 0 && x <= 1) {
				v.add(path, "%s/%s: probability %v outside [0, 1]", r.HitType, r.Quality, x)
			}
			sum += x
		}
		if sum > 1+1e-9 {
			v.add(path, "%s/%s: hit probabilities sum to %v, want <= 1", r.HitType, r.Quality, sum)
		}
	}
	for _, h := range HitTypes {
		for _, q := range Qualities {
			if !seen[[2]string{h, q}] {
				v.add("bip.outcomes", "missing row %s/%s", h, q)
			}
		}
	}
}

// battedBall checks the batted-ball generator (E2b.1).
func (v *validator) battedBall(bb BattedBallConstants) {
	e, l, sp := bb.EV, bb.LA, bb.Spray
	v.sd("bip.battedBall.ev.sd", e.SD)
	v.sd("bip.battedBall.la.sd", l.SD)
	v.sd("bip.battedBall.spray.sd", sp.SD)
	for name, x := range map[string]float64{
		"ev.base": e.Base, "ev.powerK": e.PowerK, "ev.contactK": e.ContactK, "ev.pitchK": e.PitchK,
		"la.base": l.Base, "la.tendencyK": l.TendencyK, "la.highK": l.HighK,
		"spray.pullK": sp.PullK, "spray.lateK": sp.LateK,
	} {
		v.finite("bip.battedBall."+name, x)
	}
	if !(e.Min >= 0 && e.Min < e.Max) || e.Base < e.Min || e.Base > e.Max {
		v.add("bip.battedBall.ev", "min %v, base %v, max %v: want 0 <= min <= base <= max", e.Min, e.Base, e.Max)
	}
	if !(l.Min >= -90 && l.Min < l.Max && l.Max <= 90) {
		v.add("bip.battedBall.la", "min %v, max %v: want -90 <= min < max <= 90", l.Min, l.Max)
	}
	if !(l.WeakWiden >= 0) {
		v.add("bip.battedBall.la.weakWiden", "%v, want >= 0", l.WeakWiden)
	}
	if !(l.GapK >= 0 && l.GapK < 1) {
		v.add("bip.battedBall.la.gapK", "%v, want a value in [0, 1)", l.GapK)
	}
	for kind, x := range l.PitchKind {
		var k domain.PitchKind
		if err := k.UnmarshalText([]byte(kind)); err != nil || k == domain.PitchUnknown {
			v.add("bip.battedBall.la.pitchKind."+kind, "unknown pitch kind")
		}
		v.finite("bip.battedBall.la.pitchKind."+kind, x)
	}
	h := bb.HitType
	if !(h.GroundBall < h.LineDrive && h.LineDrive < h.FlyBall) {
		v.add("bip.battedBall.hitType", "%v, %v, %v: want ascending", h.GroundBall, h.LineDrive, h.FlyBall)
	}
	q := bb.Quality
	if !(q.BarrelMaxLA[0] <= q.BarrelLA[0] && q.BarrelLA[0] <= q.BarrelLA[1] && q.BarrelLA[1] <= q.BarrelMaxLA[1]) || !(q.BarrelWiden >= 0) {
		v.add("bip.battedBall.quality.barrelLA", "window %v inside %v, widening %v >= 0", q.BarrelLA, q.BarrelMaxLA, q.BarrelWiden)
	}
	if !(q.FlareEV < q.SolidEV && q.SolidEV <= q.BarrelEV) {
		v.add("bip.battedBall.quality", "flareEV %v < solidEV %v <= barrelEV %v", q.FlareEV, q.SolidEV, q.BarrelEV)
	}
	if !(q.SolidLA[0] <= q.SolidLA[1] && q.FlareLA[0] <= q.FlareLA[1] && q.ToppedLA <= q.UnderLA) {
		v.add("bip.battedBall.quality", "LA bands must be ordered: solidLA %v, flareLA %v, toppedLA %v <= underLA %v",
			q.SolidLA, q.FlareLA, q.ToppedLA, q.UnderLA)
	}
}

// race checks the fielder race's constants (E2b.3).
func (v *validator) race(f Fielding) {
	for _, pos := range []string{"P", "C", "1B", "2B", "SS", "3B", "LF", "CF", "RF"} {
		p, ok := f.Positions[pos]
		if !ok {
			v.add("bip.fielding.positions", "missing %s", pos)
			continue
		}
		if !(p[0] >= -60 && p[0] <= 420 && p[1] >= -45 && p[1] <= 45) {
			v.add("bip.fielding.positions."+pos, "%v: want [-60..420 ft, -45..45°]", p)
		}
	}
	if len(f.Positions) != 9 {
		v.add("bip.fielding.positions", "%d positions, want the 9", len(f.Positions))
	}
	for name, x := range map[string]float64{
		"reaction.base": f.Reaction.Base, "accelFtS2[0]": f.AccelFtS2[0], "accelFtS2[1]": f.AccelFtS2[1], "infield.base": f.Infield.Base, "outfield.base": f.Outfield.Base,
		"comfortMargin": f.ComfortMargin, "diveWindow": f.DiveWindow, "closeMargin": f.CloseMargin,
		"reachFt": f.ReachFt, "infieldDepthFt": f.InfieldDepthFt, "infieldFlyFt": f.InfieldFlyFt, "pickupS": f.PickupS, "rollFtS": f.RollFtS,
		"caromS": f.CaromS, "baseS": f.BaseS, "transfer.base": f.Transfer.Base, "throw.base": f.Throw.Base,
		"outfieldTransfer.base": f.OutfieldTransfer.Base,
	} {
		v.positive("bip.fielding."+name, x)
	}
	for name, x := range map[string]float64{
		"reaction.k": f.Reaction.K, "infield.rangeK": f.Infield.RangeK, "infield.speedK": f.Infield.SpeedK,
		"outfield.rangeK": f.Outfield.RangeK, "outfield.speedK": f.Outfield.SpeedK, "catch.handsK": f.Catch.HandsK,
		"extraBaseMarginS": f.ExtraBaseMarginS, "transfer.k": f.Transfer.K, "throw.k": f.Throw.K,
	} {
		v.finite("bip.fielding."+name, x)
	}
	c := f.Catch
	for name, x := range map[string]float64{"routine": c.Routine, "atZero": c.AtZero, "dive": c.Dive, "diveEnd": c.DiveEnd, "diveStop": c.DiveStop} {
		v.prob("bip.fielding.catch."+name, x)
	}
	if !(c.DiveEnd <= c.Dive && c.Dive <= c.AtZero && c.AtZero <= c.Routine) {
		v.add("bip.fielding.catch", "want diveEnd <= dive <= atZero <= routine")
	}
	if h := f.HomeToFirst; !(h[1] > 0 && h[1] <= h[0]) {
		v.add("bip.fielding.homeToFirst", "%v: want [slowest, fastest] seconds, slowest >= fastest > 0", h)
	}
}

// running checks the runners' constants (E2b.4).
func (v *validator) running(r RunningConstants) {
	for name, x := range map[string]float64{"baseS": r.BaseS, "returnS": r.ReturnS, "relayFt": r.RelayFt, "pivotS.base": r.PivotS.Base} {
		v.positive("bip.running."+name, x)
	}
	v.finite("bip.running.jumpS", r.JumpS) // negative: a lead
	v.finite("bip.running.groundJumpS", r.GroundJumpS)
	for name, x := range map[string]float64{"turnS": r.TurnS, "tagUpS": r.TagUpS, "tagS": r.TagS, "relayS": r.RelayS,
		"readSD[0]": r.ReadSD[0], "readSD[1]": r.ReadSD[1]} {
		if !(x >= 0) || math.IsInf(x, 0) {
			v.add("bip.running."+name, "%v, want >= 0", x)
		}
	}
	for name, xs := range map[string][3]float64{"goSecond": r.GoSecond, "goThird": r.GoThird, "goHome": r.GoHome} {
		for i, x := range xs {
			v.finite(fmt.Sprintf("bip.running.%s[%d]", name, i), x)
		}
	}
	v.finite("bip.running.leadRunnerMargin", r.LeadRunnerMargin)
	if !(r.ArmRead >= 0 && r.ArmRead <= 1) {
		v.add("bip.running.armRead", "%v, want 0..1", r.ArmRead)
	}
	if !(r.SpeedK >= 0 && r.SpeedK < 1 && r.TurnK >= 0 && r.TurnK < 1) {
		v.add("bip.running", "speedK %v and turnK %v: want 0..1", r.SpeedK, r.TurnK)
	}
	v.finite("bip.running.pivotS.k", r.PivotS.K)
}

// ChaosConstants drive the running game around a pitch (E2b.5) and bunts
// (E2b.6). Attempts read only the players' attributes: no manager decides
// anything (README assumption 4).
type ChaosConstants struct {
	Steal   StealTerms   `yaml:"steal" json:"steal"`
	Pickoff PickoffTerms `yaml:"pickoff" json:"pickoff"`
	Bunt    BuntTerms    `yaml:"bunt" json:"bunt"`
	WPPB    WPPBTerms    `yaml:"wpPb" json:"wpPb"`
}

// StealTerms: P(attempt) = sigmoid(logit(BaseAttempt) + KStealing·(Stealing−50)/50
// + KSpeed·(Speed−50)/50 − KArm·(catcher ArmStrength−50)/50 − KHold·(pitcher
// Holding−50)/50). The race, in seconds: the runner's Jump (by Stealing,
// worse against Holding, HoldK) plus Run (by Speed) against the delivery
// (by Holding) plus FlightS plus the catcher's Pop (by ArmStrength and
// Hands) plus TagS, with NoiseS of luck. ThirdS shortens the throw to
// third. A wild throw (ThrowError, by ArmAccuracy) gives him another base.
type StealTerms struct {
	BaseAttempt float64    `yaml:"baseAttempt" json:"baseAttempt"`
	KStealing   float64    `yaml:"kStealing" json:"kStealing"`
	KSpeed      float64    `yaml:"kSpeed" json:"kSpeed"`
	KArm        float64    `yaml:"kArm" json:"kArm"`
	KHold       float64    `yaml:"kHold" json:"kHold"`
	AllowHome   bool       `yaml:"allowHome" json:"allowHome"`
	Jump        LinearTerm `yaml:"jump" json:"jump"`
	HoldK       float64    `yaml:"holdK" json:"holdK"`
	Run         LinearTerm `yaml:"run" json:"run"`
	Delivery    LinearTerm `yaml:"delivery" json:"delivery"`
	FlightS     float64    `yaml:"flightS" json:"flightS"`
	Pop         LinearTerm `yaml:"pop" json:"pop"`
	PopHandsK   float64    `yaml:"popHandsK" json:"popHandsK"`
	ThirdS      float64    `yaml:"thirdS" json:"thirdS"`
	TagS        float64    `yaml:"tagS" json:"tagS"`
	NoiseS      float64    `yaml:"noiseS" json:"noiseS"`
	ThrowError  float64    `yaml:"throwError" json:"throwError"`
	KAccuracy   float64    `yaml:"kAccuracy" json:"kAccuracy"`
}

// PickoffTerms: P(attempt) = sigmoid(logit(BaseAttempt) + KLead·(runner
// Stealing−50)/50 + KHold·(Holding−50)/50); P(out) = Success shifted by
// KSuccess·(Holding − BaseRunning)/50; Error: a wild throw.
type PickoffTerms struct {
	BaseAttempt float64 `yaml:"baseAttempt" json:"baseAttempt"`
	KLead       float64 `yaml:"kLead" json:"kLead"`
	KHold       float64 `yaml:"kHold" json:"kHold"`
	Success     float64 `yaml:"success" json:"success"`
	KSuccess    float64 `yaml:"kSuccess" json:"kSuccess"`
	Error       float64 `yaml:"error" json:"error"`
}

// BuntTerms: P(attempt) = sigmoid(logit(BaseAttempt) + KBunting·(Bunting−50)/50
// + KSpeed·(Speed−50)/50). Squared around, he still takes a ball out of the
// zone PullBack of the time (by Eye, KEye). Then miss, foul, pop-up or fair
// (Miss, Foul, Pop shifted by KExec·(Bunting − pitch)/50, and out of the
// zone by OutZone). A fair bunt is EV ~ N(EV), LA ~ N(LA), a pop-up LA ~
// N(PopLA), spray within ±SprayMax. Fielders react FieldDelayS later on a
// bunt; the batter gets HeadStartS out of the box.
type BuntTerms struct {
	BaseAttempt float64    `yaml:"baseAttempt" json:"baseAttempt"`
	KBunting    float64    `yaml:"kBunting" json:"kBunting"`
	KSpeed      float64    `yaml:"kSpeed" json:"kSpeed"`
	PullBack    float64    `yaml:"pullBack" json:"pullBack"`
	KEye        float64    `yaml:"kEye" json:"kEye"`
	Miss        float64    `yaml:"miss" json:"miss"`
	Foul        float64    `yaml:"foul" json:"foul"`
	Pop         float64    `yaml:"pop" json:"pop"`
	KExec       float64    `yaml:"kExec" json:"kExec"`
	OutZone     float64    `yaml:"outZone" json:"outZone"`
	EV          [2]float64 `yaml:"ev" json:"ev"`
	LA          [2]float64 `yaml:"la" json:"la"`
	PopLA       [2]float64 `yaml:"popLa" json:"popLa"`
	SprayMax    float64    `yaml:"sprayMax" json:"sprayMax"`
	FieldDelayS float64    `yaml:"fieldDelayS" json:"fieldDelayS"`
	HeadStartS  float64    `yaml:"headStartS" json:"headStartS"`
}

// WPPBTerms: with runners on, a pitch not swung at gets away with P = Base
// × KindK[kind] × (1 + WildK·feet out of the zone), shifted by
// KBlocking·(catcher Blocking−50)/50. It's a wild pitch when it was in the
// dirt (under DirtFt) or more than WideFt out of the zone, else a passed
// ball.
type WPPBTerms struct {
	Base      float64            `yaml:"base" json:"base"`
	KBlocking float64            `yaml:"kBlocking" json:"kBlocking"`
	KindK     map[string]float64 `yaml:"kindK" json:"kindK"`
	WildK     float64            `yaml:"wildK" json:"wildK"`
	DirtFt    float64            `yaml:"dirtFt" json:"dirtFt"`
	WideFt    float64            `yaml:"wideFt" json:"wideFt"`
}

// chaos checks the running game's constants (E2b.5, E2b.6).
func (v *validator) chaos(c ChaosConstants) {
	for name, x := range map[string]float64{
		"steal.baseAttempt": c.Steal.BaseAttempt, "pickoff.baseAttempt": c.Pickoff.BaseAttempt, "pickoff.success": c.Pickoff.Success,
		"pickoff.error": c.Pickoff.Error, "bunt.baseAttempt": c.Bunt.BaseAttempt, "bunt.pullBack": c.Bunt.PullBack,
		"bunt.miss": c.Bunt.Miss, "bunt.foul": c.Bunt.Foul, "bunt.pop": c.Bunt.Pop, "steal.throwError": c.Steal.ThrowError,
		"wpPb.base": c.WPPB.Base,
	} {
		v.prob("chaos."+name, x)
	}
	if c.Bunt.Miss+c.Bunt.Foul+c.Bunt.Pop >= 1 {
		v.add("chaos.bunt", "miss + foul + pop = %v, want < 1 (the rest is fair)", c.Bunt.Miss+c.Bunt.Foul+c.Bunt.Pop)
	}
	for name, x := range map[string]float64{
		"steal.jump.base": c.Steal.Jump.Base, "steal.run.base": c.Steal.Run.Base, "steal.delivery.base": c.Steal.Delivery.Base,
		"steal.pop.base": c.Steal.Pop.Base, "bunt.ev[0]": c.Bunt.EV[0], "bunt.ev[1]": c.Bunt.EV[1], "bunt.la[1]": c.Bunt.LA[1],
		"bunt.popLa[1]": c.Bunt.PopLA[1], "bunt.sprayMax": c.Bunt.SprayMax, "wpPb.dirtFt": c.WPPB.DirtFt, "wpPb.wideFt": c.WPPB.WideFt,
	} {
		v.positive("chaos."+name, x)
	}
	for kind, x := range c.WPPB.KindK {
		var k domain.PitchKind
		if err := k.UnmarshalText([]byte(kind)); err != nil || k == domain.PitchUnknown {
			v.add("chaos.wpPb.kindK."+kind, "unknown pitch kind")
		}
		v.positive("chaos.wpPb.kindK."+kind, x)
	}
}
