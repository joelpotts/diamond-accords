package mods

import (
	"fmt"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/state"
)

// CondEnv is what a modifier's Condition sees: the game state from the
// point of view of the player being evaluated (actor). Ability conditions
// (E9.1) see the same state and actor, plus the event and params.
type CondEnv struct {
	State CondState `expr:"state"`
	Actor CondActor `expr:"actor"`
}

// CondState is the game state for conditions.
type CondState struct {
	Inning                   int
	Half                     string // "top" or "bottom"
	Outs, Balls, Strikes     int
	RunnersOn                int
	RunnersInScoringPosition bool
	BasesLoaded              bool
	RunnerOnFirst            bool // E24.4
	RunnerOnSecond           bool
	RunnerOnThird            bool
	ScoreDiff                int  // the actor's team minus the other
	IsLateAndClose           bool // 7th inning or later, within one run
	// Pressure: the current plate appearance is a pressure PA (E24.1);
	// false between plate appearances.
	Pressure bool
	Wind     WindView
	Park     ParkView
}

// WindView is the wind (E10.1); calm until a hook sets it (the weather hook).
type WindView struct {
	Mph float64
	Dir string // "calm", "out_to_cf", ...
}

// ParkView is the park (E10.1).
type ParkView struct {
	Dome bool
}

// CondActor is the player a condition is evaluated for.
type CondActor struct {
	ID           string
	Side         string // "away" or "home"
	IsHome       bool
	Position     string // fielding position: "P", "C", "1B", ... "RF"
	IsBatter     bool
	IsPitcher    bool // pitching now (the pitcher of the team in the field)
	IsRunner     bool // on base
	IsFielder    bool // on the team in the field (the pitcher too)
	IsInfielder  bool // 1B, 2B, 3B or SS
	IsOutfielder bool // LF, CF or RF
	Base         int  // 1-3 when on base, else 0
	PitchCount   int  // the actor's pitches this game, when they pitch
	PAsVsPitcher int  // the actor's finished plate appearances this game (one pitcher a side: all against them)
}

// NewCondEnv describes the game from actor's point of view. The actor's
// team comes from the lineups.
func NewCondEnv(s *state.GameState, actor domain.PlayerID) CondEnv {
	side, slot := lineupSlot(s, actor)
	runners, base := 0, 0
	for i, r := range s.Bases {
		if !r.Empty() {
			runners++
			if r.PlayerID == actor {
				base = i + 1
			}
		}
	}
	margin := s.Score[state.Home] - s.Score[state.Away]
	env := CondEnv{
		State: CondState{
			Inning: s.Inning, Half: string(s.Half), Outs: s.Outs, Balls: s.Balls, Strikes: s.Strikes,
			RunnersOn: runners, RunnersInScoringPosition: !s.Bases[1].Empty() || !s.Bases[2].Empty(),
			BasesLoaded: runners == 3, RunnerOnFirst: !s.Bases[0].Empty(), RunnerOnSecond: !s.Bases[1].Empty(),
			RunnerOnThird: !s.Bases[2].Empty(), IsLateAndClose: s.Inning >= 7 && margin >= -1 && margin <= 1,
			Pressure: s.Pressure,
			Wind:     WindView{Mph: s.Wind.Mph, Dir: string(s.Wind.Direction())},
			Park:     ParkView{Dome: s.Dome},
		},
	}
	if side < 0 {
		env.Actor.ID = string(actor)
		return env
	}
	env.State.ScoreDiff = s.Score[side] - s.Score[1-side]
	a := CondActor{
		ID: string(actor), Side: "away", IsHome: side == state.Home,
		IsBatter: actor == s.BatterID(), IsPitcher: actor == s.PitcherID(),
		IsRunner: base > 0, IsFielder: side == s.Fielding(), Base: base,
	}
	if a.IsHome {
		a.Side = "home"
	}
	for pos, id := range s.Defense[side] {
		if id == actor && pos != int(domain.PosUnknown) {
			p := domain.Position(pos)
			a.Position = p.String()
			a.IsInfielder = p == domain.Pos1B || p == domain.Pos2B || p == domain.Pos3B || p == domain.PosSS
			a.IsOutfielder = p == domain.PosLF || p == domain.PosCF || p == domain.PosRF
		}
	}
	if s.Pitcher[side].ID == actor {
		a.PitchCount = s.Pitcher[side].PitchCount
	}
	// The actor's team has finished n plate appearances (the other pitcher
	// faced n batters); slot k came up once for every nine, from the k-th.
	if n := s.Pitcher[1-side].BattersFaced; n > slot {
		a.PAsVsPitcher = (n - slot + len(s.Lineups[side]) - 1) / len(s.Lineups[side])
	}
	env.Actor = a
	return env
}

// lineupSlot is the actor's team and batting slot, or -1 if not in a
// lineup.
func lineupSlot(s *state.GameState, actor domain.PlayerID) (side, slot int) {
	for side := range s.Lineups {
		for slot, id := range s.Lineups[side] {
			if id == actor {
				return side, slot
			}
		}
	}
	return -1, -1
}

// compileCondition compiles a condition. Time builtins are disabled: a
// condition must depend only on the game, or replays would differ.
func compileCondition(src string) (*vm.Program, error) {
	p, err := expr.Compile(src,
		expr.Env(CondEnv{}), expr.AsBool(),
		expr.DisableBuiltin("now"), expr.DisableBuiltin("date"),
		expr.DisableBuiltin("duration"), expr.DisableBuiltin("timezone"),
	)
	if err != nil {
		return nil, fmt.Errorf("condition %q: %w", src, err)
	}
	return p, nil
}

// CheckCondition reports whether src compiles, for loaders (E9.1) that
// want errors before a game starts.
func CheckCondition(src string) error {
	_, err := compileCondition(src)
	return err
}

// EnvFunc builds the condition environment for a player (the engine
// supplies it).
type EnvFunc func(actor domain.PlayerID) CondEnv
