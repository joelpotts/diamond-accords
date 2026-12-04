package events

import (
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
)

// TypeInfo describes one event type. It drives decoding (New), default
// category and importance, and the generated docs (Description, Example).
type TypeInfo struct {
	Type        Type
	Category    Category
	Importance  int // default; see Importance for the adjustments
	Description string
	// New allocates the payload for decoding; nil for reserved types whose
	// payload a later story defines.
	New func() Payload
	// Example is a representative payload for docs, fixtures and tests.
	Example func() Payload
	// Story owns a reserved type's payload, e.g. "E2b.5".
	Story string
	// Notes is extra Markdown for docs/events.md, after the payload table.
	Notes string
}

// Reserved reports whether the type's payload isn't defined yet.
func (i TypeInfo) Reserved() bool { return i.New == nil }

func mvp[T Payload](cat Category, importance int, desc string, example T) TypeInfo {
	return TypeInfo{
		Type: example.EventType(), Category: cat, Importance: importance, Description: desc,
		New:     func() Payload { return any(new(T)).(Payload) },
		Example: func() Payload { return example },
	}
}

// Catalog lists every event type in documentation order (§7.2, revised
// 2026-11-05: no pitching changes, substitutions or intentional walks;
// 2026-11-06: no rain, so no suspended or resumed games).
var Catalog = []TypeInfo{
	mvp(CategoryGame, 1, "First event of every game (seq 1).", GameStart{
		AwayTeamID: "t_3", HomeTeamID: "t_1", ParkName: "Panama City Park", Seed: 18446744073709551557,
		EngineVersion: "0.2.0+990c8001d96a",
	}),
	mvp(CategoryGame, 1, "Both batting orders, with names and handedness to cache for the game.", LineupsAnnounced{
		Away: TeamLineup{TeamID: "t_3", Entries: []LineupEntry{
			{PlayerID: "p_1042", DisplayName: "Diego Rivera", ShortName: "Rivera", Position: domain.PosSS, Bats: domain.HandR, Throws: domain.HandR},
			{PlayerID: "p_2210", DisplayName: "Sam \"Moonshot\" Okafor", ShortName: "Moonshot", Position: domain.PosP, Bats: domain.HandL, Throws: domain.HandL},
		}},
		Home: TeamLineup{TeamID: "t_1", Entries: []LineupEntry{
			{PlayerID: "p_3307", DisplayName: "Ana Lindqvist", ShortName: "Lindqvist", Position: domain.PosCF, Bats: domain.HandS, Throws: domain.HandR},
		}},
	}),
	mvp(CategoryGame, 1, "The wind: at game start, after the lineups, and when a hook changes it between half-innings (E10.1). Its source is the hook that set it.",
		WeatherReport{WindMph: 12, WindDir: domain.WindOutToCF}),
	mvp(CategoryGame, 1, "A half-inning begins.", InningStart{Inning: 6, Half: Top}),
	mvp(CategoryGame, 1, "A half-inning ends, with its line-score totals.", InningEnd{
		Inning: 6, Half: Top, Runs: 2, Hits: 3, Errors: 0, LeftOnBase: 1,
	}),
	mvp(CategoryGame, 3, "The game is over.", GameEnd{Away: 3, Home: 4, Innings: 9, WinnerTeamID: "t_1", WalkOff: true}),

	mvp(CategoryAtBat, 1, "The pitcher crossed the rattled threshold (E24.2); no values are exposed. Checked at the start of each plate appearance, it comes right before the plate_appearance_start.", PitcherRattled{PitcherID: "p_2210"}),
	mvp(CategoryAtBat, 1, "A rattled pitcher settled down again (E24.2); no values are exposed. Like pitcher_rattled, right before a plate_appearance_start.", PitcherSettled{PitcherID: "p_2210"}),
	mvp(CategoryAtBat, 1, "A batter comes up.", PlateAppearanceStart{BatterID: "p_1042", PitcherID: "p_2210", LineupSlot: 3}),

	mvp(CategoryPitch, 0, "One pitch and its result. Routine pitches have importance 0.", Pitch{
		BatterID: "p_1042", PitcherID: "p_2210", PitchKind: domain.PitchSlider, Result: ResultInPlay, Velocity: 86.4,
		InZone: true, Location: Location{X: -0.3, Z: 2.4},
		CountBefore: Count{Balls: 1, Strikes: 2}, CountAfter: Count{Balls: 1, Strikes: 2},
	}),
	mvp(CategoryPitch, 1, "The pitcher throws over to a base before a pitch (E2b.5); not a pitch. A pickoff (out) has importance 2.", PickoffAttempt{
		PitcherID: "p_2210", RunnerID: "p_1001", Base: 1, ReceiverID: "p_4403", Result: PickoffSafe,
	}),

	withNotes(mvp(CategoryPlay, 1, "A batted ball leaves the bat; the outcome follows in its own event.", BallInPlay{
		BatterID: "p_1042", PitcherID: "p_2210", ExitVelo: 103.4, LaunchAngle: 18.2, Spray: -22.5,
		HitType: LineDrive, Quality: QualitySolid, Zone: "left_center_gap", FielderID: "p_3307",
	}), ballInPlayNotes),
	mvp(CategoryPlay, 0, "A fielder gets to the ball. Diving stops have importance 2.", Fielded{FielderID: "p_4410", Position: domain.PosSS, Margin: MarginClosePlay}),
	mvp(CategoryPlay, 1, "A throw with a runner at stake (E2b.4): to a base other than first, or a close play at first. Outfield assists have importance 2.", Throw{
		FielderID: "p_3307", ReceiverID: "p_4402", ToBase: 4, RunnerID: "p_1001", Out: true, Assist: true, Margin: MarginClosePlayAtPlate,
	}),
	mvp(CategoryPlay, 0, "A ball caught in the air (E2b.3): the out follows. Diving catches have importance 2.", Catch{
		FielderID: "p_3307", Position: domain.PosCF, Diving: true,
	}),
	mvp(CategoryPlay, 2, "A fielding or throwing error.", Error{FielderID: "p_3307", Kind: ErrorThrowing}),
	mvp(CategoryPlay, 2, "A fielder dives for a ball he'd otherwise not reach (E2b.3), made or not. A catch or a fielded follows when he gets it.", DivingPlay{
		FielderID: "p_4410", Position: domain.PosSS, Made: true,
	}),

	mvp(CategoryOutcome, 1, "Strike three.", Strikeout{BatterID: "p_1042", PitcherID: "p_2210", Swinging: true}),
	mvp(CategoryOutcome, 1, "Ball four. Every walk is four pitched balls; there are no intentional walks.", Walk{
		BatterID: "p_1042", PitcherID: "p_2210",
	}),
	mvp(CategoryOutcome, 1, "The batter is hit by a pitch and takes first, like a walk.", HitByPitch{
		BatterID: "p_1042", PitcherID: "p_2210",
	}),
	mvp(CategoryOutcome, 1, "A single, double or triple. Doubles and triples have importance 2.", Hit{
		BatterID: "p_1042", Kind: Double, FielderID: "p_3307", Zone: "left_center_gap",
	}),
	mvp(CategoryOutcome, 3, "A home run.", HomeRun{BatterID: "p_1042", Distance: 431, Zone: "left_field", RBI: 2}),
	mvp(CategoryOutcome, 1, "The batter is out on a ball in play. Double plays have importance 2.", Out{
		BatterID: "p_1042", Kind: OutDP, FielderIDs: []domain.PlayerID{"p_4410", "p_4402", "p_4403"},
		Zone: "shortstop", OutsOnPlay: 2,
	}),
	mvp(CategoryOutcome, 1, "A sacrifice fly: an out that scores a run.", Sacrifice{BatterID: "p_1042", Kind: SacrificeFly}),

	mvp(CategoryRunning, 1, "A runner moves, or is put out trying.", RunnerAdvance{RunnerID: "p_1001", From: 1, To: 3}),
	mvp(CategoryRunning, 2, "A run scores.", RunScored{
		RunnerID: "p_1001", ResponsiblePitcherID: "p_2210", BatterID: "p_1042", Earned: true,
	}),
	withNotes(mvp(CategoryRunning, 2, "A stolen base (E2b.5), after the pitch; the runner_advance follows.", StolenBase{
		RunnerID: "p_1001", From: 1, To: 2, CatcherID: "p_4402",
	}), runningNotes),
	mvp(CategoryRunning, 2, "A runner caught stealing (E2b.5): the out follows as a runner_advance.", CaughtStealing{
		RunnerID: "p_1001", From: 1, To: 2, CatcherID: "p_4402", TaggerID: "p_4410",
	}),
	mvp(CategoryRunning, 1, "A wild pitch (E2b.5), charged to the pitcher: every runner moves up one base.", WildPitch{
		PitcherID: "p_2210", CatcherID: "p_4402",
	}),
	mvp(CategoryRunning, 1, "A passed ball (E2b.5), charged to the catcher: every runner moves up one base.", PassedBall{
		CatcherID: "p_4402", PitcherID: "p_2210",
	}),

	withNotes(mvp(CategoryCustom, 1, "An event from a hook or an ability (E8.3), with a subtype.", Custom{
		Subtype: "flavor_event", NarrationKey: "flavor.escaped_specimen", DelayMs: 8000,
		Fields: map[string]any{"eventId": "escaped_specimen", "name": "Escaped Specimen", "kind": "action", "phase": "start"},
	}), customNotes),
}

const ballInPlayNotes = `How the numbers are made (E2b.1, plan §6.4): ` + "`exitVelo`" + `, ` + "`launchAngle`" + ` and ` + "`spray`" + ` are drawn from the batter's Power and tendencies, the contact quality of the swing and the pitch, each from a truncated normal (` + "`bip.battedBall`" + ` in ` + "`config/sim.yaml`" + `). ` + "`hitType`" + ` and ` + "`quality`" + ` are then read off them:

- **Hit type** by launch angle: ` + "`ground_ball`" + ` below 10°, ` + "`line_drive`" + ` below 25°, ` + "`fly_ball`" + ` up to 50°, ` + "`pop_up`" + ` above.
- **Quality**, checked in order: ` + "`barrel`" + ` (98+ mph, in a launch window of 26–30° that widens with speed up to 8–50°), ` + "`solid`" + ` (95+ mph, 8–40°), ` + "`flare`" + ` (75–95 mph, 10–30°), ` + "`under`" + ` (above 30°), ` + "`topped`" + ` (below 10°), else ` + "`weak`" + `.
- **Spray:** a right-handed batter pulls to left field (negative), a left-handed one to right; within 15° of center is straightaway.
- **Zone** (E2b.2) from the spray and where the ball came down: infield zones for grounders and short air balls; ` + "`left_line`" + `, ` + "`left_field`" + `, ` + "`left_center_gap`" + `, ` + "`center`" + `, ` + "`right_center_gap`" + `, ` + "`right_field`" + `, ` + "`right_line`" + ` for the rest; ` + "`warning_track`" + ` within 15 ft of the fence or off it. A ` + "`home_run`" + `'s ` + "`distance`" + ` is how far its flight carried (the park's fences and carry, and the wind, decide it), and its zone the outfield band it cleared, or ` + "`upper_deck`" + ` 50 ft past the fence.

The fields and values are the same as before E2b.1; only how they're generated changed.`

const runningNotes = `The running game (E2b.5): before each pitch a runner may take off, the pitcher may throw over, or the batter may square around to bunt (E2b.6), rolled from the players' attributes alone (nobody decides anything; the score, inning, count and outs never matter). The order in a batch:

- **A pickoff** comes before the pitch: ` + "`pickoff_attempt`" + `, then a ` + "`runner_advance`" + ` if he's out, or an ` + "`error`" + ` (throwing, on the pitcher) and every runner up one. It isn't a pitch. A pickoff for the third out ends the half-inning, and the batter leads off next time with a fresh count.
- **A steal** comes after the ` + "`pitch`" + ` (the batter takes it): ` + "`stolen_base`" + ` or ` + "`caught_stealing`" + `, then the ` + "`runner_advance`" + `. After strike three it follows the ` + "`strikeout`" + `: strike him out, throw him out. On ball four or a hit batsman there's no steal. A wild throw (` + "`stolen_base.error`" + `, an ` + "`error`" + ` on the catcher) gives him another base.
- **A wild pitch or passed ball** follows a ` + "`pitch`" + ` not swung at, with runners on: every runner up one.
- An ` + "`error`" + ` is the plate appearance's outcome only after a ` + "`ball_in_play`" + `; between pitches it's the running game's.

Not in v1: the dropped third strike (the batter never runs to first), balks, defensive indifference (every successful steal is a ` + "`stolen_base`" + `), double steals and steals of home (` + "`chaos.steal.allowHome`" + `, off).`

func withNotes(info TypeInfo, notes string) TypeInfo {
	info.Notes = notes
	return info
}

const customNotes = `Custom events never change the game state: ` + "`state`" + ` is the state after the previous event. Their ` + "`source`" + ` is ` + "`hook:<id>`" + ` or ` + "`ability:<id>`" + `, never ` + "`engine`" + `, and the hook sets the importance (0-3) and any tags.

- **Subtypes:** ` + "`delay`" + ` (a pause, E8.3), ` + "`flavor_event`" + ` (E10.4: a flavor event, from ` + "`hook:flavor`" + `; its fields are below, plus any variants the event picked as string fields of their own, e.g. ` + "`specimen`" + `, E10.6), ` + "`ability_triggered`" + ` (E9.4), ` + "`crowd_frenzy`" + ` (E9.3). Others are allowed if they match the pattern.
- **Where they appear:** right after the event, or the point in the game, whose hook emitted them, before any later engine event.
- **Pauses:** a hook's ` + "`Interrupt`" + ` becomes a custom event with ` + "`delayMs`" + ` (subtype ` + "`delay`" + ` unless it names one). The runner shows it for that long, scaled by the pace (0 in fast mode), capped per event and per game (` + "`RUNNER_PACING_MAX_DELAY_MS`" + `, ` + "`RUNNER_PACING_MAX_TOTAL_DELAY_MS`" + `).
- **Limits:** a hook call may emit at most ` + "`hooks.maxEmitsPerInvocation`" + ` events (` + "`config/sim.yaml`" + `), the payload is at most 2 KB, and hooks reacting to custom events stop after ` + "`hooks.maxCustomEventDepth`" + ` levels.
- **Narration** tries ` + "`narrationKey`" + `, then ` + "`custom.<subtype>`" + `, then ` + "`custom`" + `.
- Stats and box scores ignore custom events.`

var byType = func() map[Type]TypeInfo {
	m := make(map[Type]TypeInfo, len(Catalog))
	for _, info := range Catalog {
		if _, dup := m[info.Type]; dup {
			panic(fmt.Sprintf("events: %s registered twice", info.Type))
		}
		m[info.Type] = info
	}
	return m
}()

// Lookup returns the catalog entry for t.
func Lookup(t Type) (TypeInfo, bool) {
	info, ok := byType[t]
	return info, ok
}

// MVP returns the catalog entries that have payloads, in catalog order.
func MVP() []TypeInfo {
	return slices.DeleteFunc(slices.Clone(Catalog), TypeInfo.Reserved)
}

// ExampleState is the post-event state used by examples: top of the sixth,
// one out, 1-2 count, a runner on first, away team up 3-2.
func ExampleState() StateSnapshot {
	return StateSnapshot{
		Inning: 6, Half: Top, Outs: 1, Balls: 1, Strikes: 2,
		Bases: Bases{"p_1001", "", ""}, Score: Score{Away: 3, Home: 2},
		BatterID: "p_1042", PitcherID: "p_2210", PitchCount: 87,
	}
}

// ExampleEvent wraps a type's example payload in a full envelope, as the
// engine would emit it. Used by the generated docs, the NDJSON fixture and
// tests. It panics for reserved types.
func ExampleEvent(info TypeInfo, seq int64) Event {
	if info.Reserved() {
		panic("events: no example for reserved type " + string(info.Type))
	}
	st := ExampleState()
	ev := Event{
		GameID: "2026-S1-G0457", Seq: seq, Type: info.Type, Category: info.Category,
		SimTime: SimTime{Inning: st.Inning, Half: st.Half, PitchOfPA: 4},
		Payload: info.Example(), State: st, Source: SourceEngine,
	}
	ev.Importance = Importance(ev, st)
	return ev
}
