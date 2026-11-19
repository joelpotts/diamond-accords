package gameevents

import (
	"fmt"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// The wind hook (E10.3): on every ball in the air it turns the current
// wind into feet of carry, the sim parameter bip.carry_ft that the
// trajectory adds to the ball's distance (E2b.2). A tailwind carries the
// ball farther, a headwind knocks it down, a crosswind does little.
//
// It reads the wind now (state.Wind), never a value from game start: a
// wind shift (E10.6) changes it between half-innings. It draws no random
// numbers.
const (
	WindHookID         = "wind"
	WindFactory        = "gameevents.wind"
	WindFactoryVersion = "1"
	WindPriority       = 30
	// WindSource is the carry modifier's source: events it changed get
	// the wind_active tag (E9.4), and abilities can look for it.
	WindSource = "wind"
	// CarryParam is the sim parameter the carry goes into.
	CarryParam = "bip.carry_ft"
)

func init() { hooks.Register(WindFactory, WindFactoryVersion, buildWind) }

// WindParams tune the wind (E10.5 sets them per season).
type WindParams struct {
	FtPerMph float64 `json:"ftPerMph"` // feet of carry per mph of tailwind
	MinLADeg float64 `json:"minLaDeg"` // balls hit lower than this (grounders) get none
}

// DefaultWindParams: 3 ft per mph, so 15 mph straight out adds 45 ft to a
// fly to center; grounders (under 10°) are left alone.
func DefaultWindParams() WindParams { return WindParams{FtPerMph: 3, MinLADeg: 10} }

// WindSpec is the wind hook's spec.
func WindSpec(p WindParams) hooks.Spec {
	return hooks.Spec{
		ID: WindHookID, Kind: hooks.KindGlobal, Factory: WindFactory, Version: WindFactoryVersion,
		Priority: WindPriority, Params: map[string]any{"ftPerMph": p.FtPerMph, "minLaDeg": p.MinLADeg},
	}
}

func buildWind(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
	ft, okFt := s.Params["ftPerMph"].(float64)
	la, okLA := s.Params["minLaDeg"].(float64)
	if !okFt || !okLA || ft < 0 || ft > 10 || la < -90 || la > 90 {
		return nil, fmt.Errorf("spec %s: want ftPerMph 0..10 and minLaDeg -90..90", s.ID)
	}
	return &wind{p: WindParams{FtPerMph: ft, MinLADeg: la}}, nil
}

type wind struct{ p WindParams }

func (*wind) ID() string            { return WindHookID }
func (*wind) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseContactMade} }
func (*wind) Priority() int         { return WindPriority }
func (*wind) Version() string       { return WindFactoryVersion }

// Carry is the wind's carry on a ball, in feet: ftPerMph × the mph of
// tailwind along its spray angle (negative into a headwind), 0 for a ball
// hit lower than minLaDeg, in calm or under a dome.
func (p WindParams) Carry(w events.Wind, dome bool, launchAngle, spray float64) float64 {
	if dome || launchAngle < p.MinLADeg {
		return 0
	}
	return p.FtPerMph * w.Mph * w.Dir.Toward(spray)
}

// Handle adds this ball's carry as a modifier for the pitch: the
// trajectory reads it right after (ContactMade comes before the flight).
func (h *wind) Handle(hc *hooks.Context) error {
	if hc.Event == nil {
		return nil // a resolver that doesn't show the ball first: nothing to carry
	}
	b, ok := hc.Event.Payload.(events.BallInPlay)
	if !ok {
		return nil
	}
	w := events.Wind{Mph: hc.State.Wind.Mph, Dir: hc.State.Wind.Direction()}
	carry := h.p.Carry(w, hc.State.Dome, b.LaunchAngle, b.Spray)
	if carry == 0 {
		return nil
	}
	hc.AddModifier(mods.Modifier{
		ID: "wind", Source: WindSource, Target: mods.Target{Who: mods.All(), Attr: CarryParam},
		Op: mods.OpAdd, Amount: carry, Duration: mods.ThisPitch,
	})
	return nil
}
