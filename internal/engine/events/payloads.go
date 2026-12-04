package events

import (
	"reflect"

	"baseball-sim/internal/domain"
)

// Payloads of the MVP event types. Each is an immutable value: don't keep
// a slice or map from engine state in one (pass a fresh copy), or a later
// state change would rewrite an event already emitted.
//
// The doc tag on every field feeds docs/events.md and the TypeScript types
// (go generate); a test checks none is missing.

// Event types.
const (
	// Game flow.
	TypeGameStart        Type = "game_start"
	TypeLineupsAnnounced Type = "lineups_announced"
	TypeWeatherReport    Type = "weather_report"
	TypeInningStart      Type = "inning_start"
	TypeInningEnd        Type = "inning_end"
	TypeGameEnd          Type = "game_end"

	// At-bat.
	TypePlateAppearanceStart Type = "plate_appearance_start"
	TypePitcherRattled       Type = "pitcher_rattled" // E24.2
	TypePitcherSettled       Type = "pitcher_settled" // E24.2

	// Pitch.
	TypePitch          Type = "pitch"
	TypePickoffAttempt Type = "pickoff_attempt"

	// Ball in play.
	TypeBallInPlay Type = "ball_in_play"
	TypeFielded    Type = "fielded"
	TypeThrow      Type = "throw"
	TypeCatch      Type = "catch"
	TypeError      Type = "error"
	TypeDivingPlay Type = "diving_play"

	// Outcomes.
	TypeStrikeout  Type = "strikeout"
	TypeWalk       Type = "walk"
	TypeHitByPitch Type = "hit_by_pitch"
	TypeHit        Type = "hit"
	TypeHomeRun    Type = "home_run"
	TypeOut        Type = "out"
	TypeSacrifice  Type = "sacrifice"

	// Running.
	TypeRunnerAdvance  Type = "runner_advance"
	TypeRunScored      Type = "run_scored"
	TypeStolenBase     Type = "stolen_base"
	TypeCaughtStealing Type = "caught_stealing"
	TypeWildPitch      Type = "wild_pitch"
	TypePassedBall     Type = "passed_ball"

	// Custom.
	TypeCustom Type = "custom" // reserved: E8.3
)

// GameStart opens every game (seq 1).
type GameStart struct {
	AwayTeamID    domain.TeamID `json:"awayTeamId" doc:"visiting team"`
	HomeTeamID    domain.TeamID `json:"homeTeamId" doc:"home team"`
	ParkName      string        `json:"parkName" doc:"ballpark"`
	Seed          uint64        `json:"seed,string" doc:"game seed; a string because it can exceed JavaScript's 2^53"`
	EngineVersion string        `json:"engineVersion" doc:"engine version the game is played with (code version + constants hash)"`
}

// LineupsAnnounced carries both batting orders, with the display names and
// handedness clients cache for the rest of the game. Each team's pitcher is
// the entry at position P; he bats like everyone else.
type LineupsAnnounced struct {
	Away TeamLineup `json:"away" doc:"visiting team's lineup"`
	Home TeamLineup `json:"home" doc:"home team's lineup"`
}

// TeamLineup is one team's batting order.
type TeamLineup struct {
	TeamID  domain.TeamID `json:"teamId" doc:"team"`
	Entries []LineupEntry `json:"entries" doc:"the nine batters in batting order"`
}

// LineupEntry is one batter in a lineup.
type LineupEntry struct {
	PlayerID    domain.PlayerID `json:"playerId" doc:"player"`
	DisplayName string          `json:"displayName" doc:"full name for display, e.g. \"Diego Rivera\""`
	ShortName   string          `json:"shortName" doc:"last name, or the nickname when the player has one"`
	Position    domain.Position `json:"position" doc:"fielding position"`
	Bats        domain.Hand     `json:"bats" doc:"L, R or S"`
	Throws      domain.Hand     `json:"throws" doc:"L or R"`
}

// WeatherReport is the wind (E10.1): at game start, after the lineups, and
// whenever a hook changes it between half-innings. In the Sprawl the wind
// is the only weather. Its source is the hook that set the wind
// (hook:weather at game start).
type WeatherReport struct {
	WindMph float64        `json:"windMph" doc:"wind speed, mph (whole numbers from the weather hook)"`
	WindDir domain.WindDir `json:"windDir" doc:"where it blows: calm, out_to_lf/cf/rf, in_from_lf/cf/rf, l_to_r or r_to_l"`
	Dome    bool           `json:"dome" doc:"the park is a dome, so always calm"`
}

// InningStart opens a half-inning.
type InningStart struct {
	Inning int  `json:"inning" doc:"inning number, from 1"`
	Half   Half `json:"half" doc:"top or bottom"`
}

// InningEnd closes a half-inning with its line-score totals.
type InningEnd struct {
	Inning     int  `json:"inning" doc:"inning number"`
	Half       Half `json:"half" doc:"top or bottom"`
	Runs       int  `json:"runs" doc:"runs scored in the half-inning"`
	Hits       int  `json:"hits" doc:"hits in the half-inning"`
	Errors     int  `json:"errors" doc:"errors by the fielding team in the half-inning"`
	LeftOnBase int  `json:"leftOnBase" doc:"runners stranded"`
}

// GameEnd closes the game.
type GameEnd struct {
	Away         int           `json:"away" doc:"visiting team's final runs"`
	Home         int           `json:"home" doc:"home team's final runs"`
	Innings      int           `json:"innings" doc:"innings played"`
	WinnerTeamID domain.TeamID `json:"winnerTeamId" doc:"winning team (there are no ties)"`
	WalkOff      bool          `json:"walkOff" doc:"the home team won in its last at-bat"`
}

// PlateAppearanceStart opens a plate appearance.
type PlateAppearanceStart struct {
	BatterID   domain.PlayerID `json:"batterId" doc:"batter"`
	PitcherID  domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	LineupSlot int             `json:"lineupSlot" doc:"batter's place in the order, 1-9"`
}

// PitcherRattled: the pitcher crossed the rattled threshold (E24.2), right
// before a plate_appearance_start. No values are exposed.
type PitcherRattled struct {
	PitcherID domain.PlayerID `json:"pitcherId" doc:"the pitcher"`
}

// PitcherSettled: a rattled pitcher fell back below the settled threshold
// (E24.2), right before a plate_appearance_start. No values are exposed.
type PitcherSettled struct {
	PitcherID domain.PlayerID `json:"pitcherId" doc:"the pitcher"`
}

// PitchResult is what happened on a pitch.
type PitchResult string

// Pitch results.
const (
	ResultBall           PitchResult = "ball"
	ResultCalledStrike   PitchResult = "called_strike"
	ResultSwingingStrike PitchResult = "swinging_strike"
	ResultFoul           PitchResult = "foul"
	ResultInPlay         PitchResult = "in_play"
	ResultHBP            PitchResult = "hbp"
)

// Count is balls and strikes.
type Count struct {
	Balls   int `json:"balls" doc:"0-3"`
	Strikes int `json:"strikes" doc:"0-2"`
}

// Location is where a pitch crossed the plate, in feet: X from the middle
// of the plate (negative = third-base side), Z above the ground.
type Location struct {
	X float64 `json:"x" doc:"feet from the middle of the plate; negative is the third-base side"`
	Z float64 `json:"z" doc:"feet above the ground"`
}

// Pitch is one pitch and its result.
type Pitch struct {
	BatterID       domain.PlayerID  `json:"batterId" doc:"batter"`
	PitcherID      domain.PlayerID  `json:"pitcherId" doc:"pitcher"`
	PitchKind      domain.PitchKind `json:"pitchKind" doc:"pitch type"`
	Result         PitchResult      `json:"result" doc:"what happened"`
	Velocity       float64          `json:"velocity" doc:"mph, rounded to 0.1"`
	InZone         bool             `json:"inZone" doc:"crossed the strike zone"`
	Location       Location         `json:"location" doc:"where it crossed the plate"`
	CountBefore    Count            `json:"countBefore" doc:"count before the pitch"`
	CountAfter     Count            `json:"countAfter" doc:"count after the pitch (unchanged when the PA ends)"`
	Bunt           bool             `json:"bunt,omitempty" doc:"the batter squared around to bunt (E2b.6); a foul bunt with two strikes is strike three"`
	OverriddenBy   string           `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string           `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// HitType is the shape of a batted ball.
type HitType string

// Hit types.
const (
	GroundBall HitType = "ground_ball"
	LineDrive  HitType = "line_drive"
	FlyBall    HitType = "fly_ball"
	PopUp      HitType = "pop_up"
)

// Quality is how well the ball was struck.
type Quality string

// Contact qualities, worst to best: weak contact, a topped grounder, a
// ball hit under (lazy fly), a flare (bloop), solid contact, a barrel.
const (
	QualityWeak   Quality = "weak"
	QualityTopped Quality = "topped"
	QualityUnder  Quality = "under"
	QualityFlare  Quality = "flare"
	QualitySolid  Quality = "solid"
	QualityBarrel Quality = "barrel"
)

// BallInPlay is a batted ball leaving the bat, before its outcome.
type BallInPlay struct {
	BatterID    domain.PlayerID `json:"batterId" doc:"batter"`
	PitcherID   domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	ExitVelo    float64         `json:"exitVelo" doc:"exit velocity, mph, rounded to 0.1"`
	LaunchAngle float64         `json:"launchAngle" doc:"degrees above horizontal, rounded to 0.1"`
	Spray       float64         `json:"spray" doc:"degrees from straightaway center; negative is left field"`
	HitType     HitType         `json:"hitType" doc:"shape of the batted ball"`
	Quality     Quality         `json:"quality" doc:"how well it was struck"`
	Zone        string          `json:"zone" doc:"field zone, e.g. left_center_gap"`
	FielderID   domain.PlayerID `json:"fielderId" doc:"fielder the ball is hit toward"`
	Bunt        bool            `json:"bunt,omitempty" doc:"a bunt (E2b.6)"`
}

// Fielded is a fielder getting to the ball.
type Fielded struct {
	FielderID domain.PlayerID `json:"fielderId" doc:"fielder"`
	Position  domain.Position `json:"position" doc:"fielder's position"`
	Diving    bool            `json:"diving,omitempty" doc:"a diving stop (E2b.3)"`
	Margin    Margin          `json:"margin,omitempty" doc:"close_play: the throw and the runner within a step of each other; off_wall: played off the wall (E2b.3)"`
}

// Margin is how close a fielding play was (E2b.3).
type Margin string

// Margins.
const (
	MarginClosePlay        Margin = "close_play"
	MarginClosePlayAtPlate Margin = "close_play_at_plate"
	MarginOffWall          Margin = "off_wall"
)

// Throw is a throw on a play with a runner at stake (E2b.4): to a base other
// than first, or a close play at first. The routine throw on a ground out
// is told by the out itself.
type Throw struct {
	FielderID  domain.PlayerID `json:"fielderId" doc:"who threw it"`
	ReceiverID domain.PlayerID `json:"receiverId" doc:"who took it at the base"`
	ToBase     int             `json:"toBase" doc:"1-3, or 4 for home"`
	RunnerID   domain.PlayerID `json:"runnerId" doc:"the runner it was for"`
	Out        bool            `json:"out" doc:"it got him"`
	Relay      bool            `json:"relay,omitempty" doc:"through the cutoff man"`
	Assist     bool            `json:"assist,omitempty" doc:"an outfield assist: an outfielder's throw got the runner"`
	Margin     Margin          `json:"margin,omitempty" doc:"close_play, or close_play_at_plate at home: throw and runner within a step"`
}

// Catch is a fly ball, line drive or pop-up caught in the air (E2b.3). The
// out follows in its own event; a dropped ball is a fielded and an error.
type Catch struct {
	FielderID domain.PlayerID `json:"fielderId" doc:"fielder"`
	Position  domain.Position `json:"position" doc:"fielder's position"`
	Diving    bool            `json:"diving,omitempty" doc:"a diving catch"`
}

// DivingPlay is a fielder diving for a ball (E2b.3): on a ball he'd
// otherwise not reach. A catch or a fielded follows when he gets it.
type DivingPlay struct {
	FielderID domain.PlayerID `json:"fielderId" doc:"fielder"`
	Position  domain.Position `json:"position" doc:"fielder's position"`
	Made      bool            `json:"made" doc:"he came up with it"`
}

// ErrorKind is the kind of error.
type ErrorKind string

// Error kinds.
const (
	ErrorFielding ErrorKind = "fielding"
	ErrorThrowing ErrorKind = "throwing"
)

// Error is a fielding or throwing error.
type Error struct {
	FielderID domain.PlayerID `json:"fielderId" doc:"fielder charged with the error"`
	Kind      ErrorKind       `json:"kind" doc:"fielding or throwing"`
}

// Strikeout ends a plate appearance with strike three.
type Strikeout struct {
	BatterID       domain.PlayerID `json:"batterId" doc:"batter"`
	PitcherID      domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	Swinging       bool            `json:"swinging" doc:"swinging (true) or called (false) strike three"`
	OverriddenBy   string          `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string          `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// Walk is ball four. There are no intentional walks.
type Walk struct {
	BatterID       domain.PlayerID `json:"batterId" doc:"batter"`
	PitcherID      domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	OverriddenBy   string          `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string          `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// HitByPitch sends the batter to first like a walk.
type HitByPitch struct {
	BatterID  domain.PlayerID `json:"batterId" doc:"batter"`
	PitcherID domain.PlayerID `json:"pitcherId" doc:"pitcher"`
}

// HitKind is the kind of base hit (home runs are their own event).
type HitKind string

// Hit kinds.
const (
	Single HitKind = "single"
	Double HitKind = "double"
	Triple HitKind = "triple"
)

// Hit is a single, double or triple.
type Hit struct {
	BatterID       domain.PlayerID `json:"batterId" doc:"batter"`
	Kind           HitKind         `json:"kind" doc:"single, double or triple"`
	FielderID      domain.PlayerID `json:"fielderId" doc:"fielder who retrieved the ball"`
	Zone           string          `json:"zone" doc:"field zone"`
	Bunt           bool            `json:"bunt,omitempty" doc:"a bunt single (E2b.6)"`
	OverriddenBy   string          `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string          `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// HomeRun is a home run.
type HomeRun struct {
	BatterID domain.PlayerID `json:"batterId" doc:"batter"`
	Distance float64         `json:"distance" doc:"feet, rounded to 1"`
	Zone     string          `json:"zone" doc:"where it left the park"`
	RBI      int             `json:"rbi" doc:"runs batted in, 1-4"`
}

// OutKind is how an out was made.
type OutKind string

// Out kinds.
const (
	OutGround OutKind = "ground"
	OutFly    OutKind = "fly"
	OutLine   OutKind = "line"
	OutPop    OutKind = "pop"
	OutForce  OutKind = "force"
	OutTag    OutKind = "tag"
	OutDP     OutKind = "dp"
)

// Out is a batter's out on a ball in play.
type Out struct {
	BatterID       domain.PlayerID   `json:"batterId" doc:"batter"`
	Kind           OutKind           `json:"kind" doc:"how the out was made"`
	FielderIDs     []domain.PlayerID `json:"fielderIds" doc:"fielders involved, in order (e.g. 6-4-3)"`
	Zone           string            `json:"zone" doc:"field zone"`
	OutsOnPlay     int               `json:"outsOnPlay" doc:"outs recorded on the play, 1-3"`
	Bunt           bool              `json:"bunt,omitempty" doc:"on a bunt (E2b.6)"`
	InfieldFly     bool              `json:"infieldFly,omitempty" doc:"an infield fly: the batter is out whether or not it's caught (E2b.7)"`
	OverriddenBy   string            `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string            `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// SacrificeKind is the kind of sacrifice.
type SacrificeKind string

// Sacrifice kinds.
const (
	SacrificeFly  SacrificeKind = "fly"
	SacrificeBunt SacrificeKind = "bunt" // E2b.6
)

// Sacrifice is a sacrifice: a fly out that scores a run, or a bunt out
// that moves a runner up (E2b.6). Not an at-bat.
type Sacrifice struct {
	BatterID       domain.PlayerID `json:"batterId" doc:"batter"`
	Kind           SacrificeKind   `json:"kind" doc:"fly or bunt"`
	OverriddenBy   string          `json:"overriddenBy,omitempty" doc:"source of an outcome override (E8.4), e.g. ability:human_vacuum; the event also has the tag overridden"`
	OverriddenFrom string          `json:"overriddenFrom,omitempty" doc:"the result before the override (E8.4)"`
}

// PickoffResult is how a pickoff throw ended (E2b.5).
type PickoffResult string

// Pickoff results.
const (
	PickoffSafe  PickoffResult = "safe"
	PickoffOut   PickoffResult = "out"
	PickoffError PickoffResult = "error"
)

// PickoffAttempt is the pitcher throwing over to a base before a pitch
// (E2b.5). It isn't a pitch. Runner moves follow as runner_advance.
type PickoffAttempt struct {
	PitcherID  domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	RunnerID   domain.PlayerID `json:"runnerId" doc:"runner thrown at"`
	Base       int             `json:"base" doc:"1-3"`
	ReceiverID domain.PlayerID `json:"receiverId" doc:"who took the throw"`
	Result     PickoffResult   `json:"result" doc:"safe, out, or error: a wild throw (every runner moves up)"`
}

// StolenBase is a successful steal (E2b.5), after the pitch. A runner_advance
// follows; Error marks a wild throw that let him take another base.
type StolenBase struct {
	RunnerID  domain.PlayerID `json:"runnerId" doc:"runner"`
	From      int             `json:"from" doc:"base he left, 1-2 (3 when steals of home are on)"`
	To        int             `json:"to" doc:"base he stole"`
	CatcherID domain.PlayerID `json:"catcherId" doc:"catcher"`
	Error     bool            `json:"error,omitempty" doc:"the throw got away and he took another base (a throwing error on the catcher)"`
}

// CaughtStealing is a runner thrown out stealing (E2b.5). With strike
// three just before, it's a strike-'em-out-throw-'em-out double play.
type CaughtStealing struct {
	RunnerID  domain.PlayerID `json:"runnerId" doc:"runner"`
	From      int             `json:"from" doc:"base he left"`
	To        int             `json:"to" doc:"base he was out at"`
	CatcherID domain.PlayerID `json:"catcherId" doc:"catcher"`
	TaggerID  domain.PlayerID `json:"taggerId" doc:"who applied the tag"`
}

// WildPitch is a pitch that got away, charged to the pitcher (E2b.5):
// every runner moves up one base (runner_advance follows).
type WildPitch struct {
	PitcherID domain.PlayerID `json:"pitcherId" doc:"pitcher"`
	CatcherID domain.PlayerID `json:"catcherId" doc:"catcher"`
}

// PassedBall is a catchable pitch the catcher let by (E2b.5): every runner
// moves up one base.
type PassedBall struct {
	CatcherID domain.PlayerID `json:"catcherId" doc:"catcher"`
	PitcherID domain.PlayerID `json:"pitcherId" doc:"pitcher"`
}

// Base numbers for RunnerAdvance: 0 is the batter (or home plate as a
// starting point), 1-3 the bases, 4 home.
const (
	BaseBatter = 0
	BaseHome   = 4
)

// RunnerAdvance is a runner moving (or being put out moving).
type RunnerAdvance struct {
	RunnerID domain.PlayerID `json:"runnerId" doc:"runner"`
	From     int             `json:"from" doc:"0 = batter, 1-3 = base"`
	To       int             `json:"to" doc:"1-3 = base, 4 = home"`
	Out      bool            `json:"out" doc:"put out trying to reach To"`
}

// RunScored is a run crossing the plate.
type RunScored struct {
	RunnerID             domain.PlayerID `json:"runnerId" doc:"runner who scored"`
	ResponsiblePitcherID domain.PlayerID `json:"responsiblePitcherId" doc:"pitcher charged with the run"`
	BatterID             domain.PlayerID `json:"batterId,omitempty" doc:"batter credited with the RBI; absent when there is none"`
	Earned               bool            `json:"earned" doc:"earned run"`
}

func (GameStart) EventType() Type            { return TypeGameStart }
func (WeatherReport) EventType() Type        { return TypeWeatherReport }
func (LineupsAnnounced) EventType() Type     { return TypeLineupsAnnounced }
func (InningStart) EventType() Type          { return TypeInningStart }
func (InningEnd) EventType() Type            { return TypeInningEnd }
func (GameEnd) EventType() Type              { return TypeGameEnd }
func (PlateAppearanceStart) EventType() Type { return TypePlateAppearanceStart }
func (Pitch) EventType() Type                { return TypePitch }
func (BallInPlay) EventType() Type           { return TypeBallInPlay }
func (Fielded) EventType() Type              { return TypeFielded }
func (Error) EventType() Type                { return TypeError }
func (Catch) EventType() Type                { return TypeCatch }
func (Throw) EventType() Type                { return TypeThrow }
func (PickoffAttempt) EventType() Type       { return TypePickoffAttempt }
func (StolenBase) EventType() Type           { return TypeStolenBase }
func (CaughtStealing) EventType() Type       { return TypeCaughtStealing }
func (WildPitch) EventType() Type            { return TypeWildPitch }
func (PassedBall) EventType() Type           { return TypePassedBall }
func (PitcherRattled) EventType() Type       { return TypePitcherRattled }
func (PitcherSettled) EventType() Type       { return TypePitcherSettled }
func (DivingPlay) EventType() Type           { return TypeDivingPlay }
func (Strikeout) EventType() Type            { return TypeStrikeout }
func (Walk) EventType() Type                 { return TypeWalk }
func (HitByPitch) EventType() Type           { return TypeHitByPitch }
func (Hit) EventType() Type                  { return TypeHit }
func (HomeRun) EventType() Type              { return TypeHomeRun }
func (Out) EventType() Type                  { return TypeOut }
func (Sacrifice) EventType() Type            { return TypeSacrifice }
func (RunnerAdvance) EventType() Type        { return TypeRunnerAdvance }
func (RunScored) EventType() Type            { return TypeRunScored }

// derefPayload turns the *T the catalog allocates for decoding into the
// plain T the engine emits, so decoded and emitted events compare equal.
func derefPayload(p Payload) Payload {
	return reflect.ValueOf(p).Elem().Interface().(Payload)
}

// Enum lists the values of a string enum, for docs and TypeScript.
type Enum struct {
	Name   string
	Type   reflect.Type
	Values []string
}

// Enums are the string enums used in envelopes and payloads.
var Enums = []Enum{
	enum[Category]("Category", CategoryGame, CategoryAtBat, CategoryPitch, CategoryPlay, CategoryOutcome, CategoryRunning, CategoryCustom),
	enum[Half]("Half", Top, Bottom),
	enum[PitchResult]("PitchResult", ResultBall, ResultCalledStrike, ResultSwingingStrike, ResultFoul, ResultInPlay, ResultHBP),
	enum[HitType]("HitType", GroundBall, LineDrive, FlyBall, PopUp),
	enum[Quality]("Quality", QualityWeak, QualityTopped, QualityUnder, QualityFlare, QualitySolid, QualityBarrel),
	enum[ErrorKind]("ErrorKind", ErrorFielding, ErrorThrowing),
	enum[Margin]("Margin", MarginClosePlay, MarginClosePlayAtPlate, MarginOffWall),
	enum[HitKind]("HitKind", Single, Double, Triple),
	enum[OutKind]("OutKind", OutGround, OutFly, OutLine, OutPop, OutForce, OutTag, OutDP),
	enum[SacrificeKind]("SacrificeKind", SacrificeFly, SacrificeBunt),
	enum[PickoffResult]("PickoffResult", PickoffSafe, PickoffOut, PickoffError),
	enum[domain.WindDir]("WindDir", append([]domain.WindDir{domain.WindCalm}, domain.WindDirs...)...),
}

func enum[T ~string](name string, values ...T) Enum {
	e := Enum{Name: name, Type: reflect.TypeFor[T]()}
	for _, v := range values {
		e.Values = append(e.Values, string(v))
	}
	return e
}
