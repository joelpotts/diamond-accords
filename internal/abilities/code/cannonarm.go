// Not cannon_arm.go: Go reads an _arm suffix as a build constraint
// (GOARCH=arm) and would skip the file everywhere else.

package code

import (
	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// Cannon Arm (E9.3): an outfielder whose arm makes runners think twice.
// On a ball the owner fields from the outfield, the owner throws harder
// and straighter, and every runner already on base runs more carefully
// for the play. A throw from the owner that puts a runner out is a big
// play.
//
// It's code because it changes opponents: the runner penalty goes on the
// runners on base when the ball is put in play, by ID, so the
// batter-runner is never penalized.
//
// With the MVP table (E2.4) the play is decided before BallInPlay, so the
// modifiers only change plays from E2b.4 (throws and advancement). The
// only outfield assist the MVP table makes is a runner doubled off on a
// line drive.
const cannonArmID = "cannon_arm"

// Cannon Arm's numbers.
const (
	cannonArmStrength = 15
	cannonArmAccuracy = 10
	cannonArmRunners  = -10 // BaseRunning, each runner on base
)

func init() {
	abilities.Register(cannonArmID, newCannonArm, abilities.Meta{
		Name:         "Cannon Arm",
		Description:  "Fields the ball in the outfield with a stronger, straighter throw. Runners think twice about the extra base.",
		Faction:      "OmniDyne",
		Origin:       "OmniDyne arm hardware. Technically, legally, not a weapon (Article VI).",
		Version:      "1",
		Owner:        abilities.OwnerFielder,
		Importance:   2,
		NarrationKey: "ability.cannon_arm.trigger",
	})
}

func newCannonArm(owner domain.PlayerID, _ int, _ map[string]any, _ kit.Scaled) (abilities.CodeHook, error) {
	return &cannonArm{owner: owner}, nil
}

type cannonArm struct {
	owner domain.PlayerID
}

func (*cannonArm) Phases() []hooks.Phase {
	return []hooks.Phase{hooks.PhaseBallInPlay, hooks.PhaseOnEvent}
}

// EventTypes: outs, to spot an outfield assist.
func (*cannonArm) EventTypes() []string { return []string{string(events.TypeOut)} }

func (h *cannonArm) Handle(hc *hooks.Context) error {
	if !isOutfielder(hc, h.owner) {
		return nil
	}
	switch hc.Phase {
	case hooks.PhaseBallInPlay:
		if hc.Actors.Fielder == h.owner {
			h.fire(hc)
		}
	case hooks.PhaseOnEvent:
		if out, ok := hc.Event.Payload.(events.Out); ok && isAssist(out, h.owner) {
			h.announce(hc)
		}
	}
	return nil
}

// fire adds the owner's arm boost and the penalty on each runner on base.
func (h *cannonArm) fire(hc *hooks.Context) {
	src := "ability:" + cannonArmID
	id := cannonArmID + ":" + string(h.owner)
	hc.AddModifier(kit.SelfModifier(id+":strength", src, h.owner, "ArmStrength", mods.OpAdd, cannonArmStrength, mods.ThisPitch))
	hc.AddModifier(kit.SelfModifier(id+":accuracy", src, h.owner, "ArmAccuracy", mods.OpAdd, cannonArmAccuracy, mods.ThisPitch))
	for _, r := range hc.State.Bases { // value array: always in base order
		if r.PlayerID == "" {
			continue
		}
		hc.AddModifier(mods.Modifier{
			ID: id + ":runner", Target: mods.Target{Who: mods.Player(r.PlayerID), Attr: "BaseRunning"},
			Op: mods.OpAdd, Amount: cannonArmRunners, Duration: mods.ThisPitch, Stacking: mods.Replace, Source: src,
		})
	}
}

func (h *cannonArm) announce(hc *hooks.Context) {
	kit.Announce(hc, kit.Announcement{
		AbilityID: cannonArmID, Name: "Cannon Arm", Version: "1", Owner: h.owner, Polarity: "positive",
		Trigger: "OnEvent(out)", NarrationKey: "ability.cannon_arm.trigger", Importance: 2,
		Effects: []events.AbilityEffect{
			{Attr: "ArmStrength", Op: "add", Amount: cannonArmStrength, Duration: "ThisPitch", Target: "self"},
			{Attr: "ArmAccuracy", Op: "add", Amount: cannonArmAccuracy, Duration: "ThisPitch", Target: "self"},
			{Attr: "BaseRunning", Op: "add", Amount: cannonArmRunners, Duration: "ThisPitch", Target: "opponent"},
		},
	})
}

// isAssist: the owner started the play and a throw put someone out: more
// than one fielder took part (E2b.4's throws, e.g. 8-2), or the catch came
// with a second out (a runner doubled off).
func isAssist(out events.Out, owner domain.PlayerID) bool {
	if len(out.FielderIDs) == 0 || out.FielderIDs[0] != owner {
		return false
	}
	return len(out.FielderIDs) > 1 || out.OutsOnPlay > 1
}

// isOutfielder: the owner's team is in the field with the owner in left,
// center or right.
func isOutfielder(hc *hooks.Context, owner domain.PlayerID) bool {
	d := hc.State.Defense[hc.State.Fielding()]
	return d[domain.PosLF] == owner || d[domain.PosCF] == owner || d[domain.PosRF] == owner
}
