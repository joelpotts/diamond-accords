package gear

import (
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
)

// The gear moments hook (E20.3): in a game with Custom or Prototype gear,
// it watches for each such piece's first useful moment (by its primary
// bonus) and emits one gear_moment custom event for it, which narration
// voices from gear.<slot> or gear.<slot>.stolen. At most one per piece
// per game; it draws no randomness and reads only events and its params.
const (
	MomentsHookID  = "gear"
	MomentsFactory = "gear.moments"
	MomentsVersion = "1"
	MomentsPrio    = 200
	MomentSubtype  = "gear_moment"
)

// Moments: what counts as a piece helping, by its primary bonus.
const (
	MomentBatHit   = "bat_hit"  // the holder's first hit or home run as batter
	MomentEye      = "eye"      // the holder's first walk, hit or home run
	MomentRunning  = "running"  // the holder's first stolen base or run scored
	MomentFielding = "fielding" // the first out whose fielders include the holder
	MomentCatching = "catching" // the first strikeout by the holder's team while they catch
	MomentPitching = "pitching" // the holder's first strikeout as pitcher
)

// stolenSources are the item sources that make a piece read as stolen.
var stolenSources = []string{"the_heist", "repossession", "seized_property"}

// IsStolen reports whether a holder got a piece by taking it.
func IsStolen(source string) bool { return slices.Contains(stolenSources, source) }

// MomentFor is a piece's moment by its primary bonus (Primary: the largest,
// ties by key). Framing and Blocking count as catching only for the
// catcher (else fielding). Clutch and Consistency count as batting.
func MomentFor(bonuses map[string]int, catcher bool) string {
	switch Primary(bonuses) {
	case "Contact", "Power", "Gap", "Bunting", "Clutch", "Consistency":
		return MomentBatHit
	case "Eye", "AvoidK":
		return MomentEye
	case "Speed", "BaseRunning", "Stealing":
		return MomentRunning
	case "Framing", "Blocking":
		if catcher {
			return MomentCatching
		}
		return MomentFielding
	case "Velocity", "Movement", "Control", "Composure", "Holding":
		return MomentPitching
	}
	return MomentFielding // Hands, Range, Reaction, ArmStrength, ArmAccuracy
}

// Ref is a piece's name as narration says it: "the Hover-Cleats MK-II" for
// a Prototype or Standard name, a Custom's possessive name as it is.
func Ref(name string, rarity Rarity) string {
	if rarity == Custom {
		return name
	}
	return "the " + name
}

// MomentPiece is one piece the hook watches (a param entry).
type MomentPiece struct {
	PlayerID domain.PlayerID `json:"playerId"`
	Side     string          `json:"side"` // away or home
	Serial   string          `json:"serial"`
	Name     string          `json:"name"`
	Ref      string          `json:"ref"`
	Rarity   Rarity          `json:"rarity"`
	Slot     Slot            `json:"slot"`
	Moment   string          `json:"moment"`
	Stolen   bool            `json:"stolen"`
}

// MomentsSpec is the hook's spec for pieces (in player-ID then slot order);
// ok is false with none.
func MomentsSpec(pieces []MomentPiece) (hooks.Spec, bool) {
	if len(pieces) == 0 {
		return hooks.Spec{}, false
	}
	list := make([]any, len(pieces))
	for i, p := range pieces {
		list[i] = map[string]any{"playerId": string(p.PlayerID), "side": p.Side, "serial": p.Serial, "name": p.Name,
			"ref": p.Ref, "rarity": string(p.Rarity), "slot": string(p.Slot), "moment": p.Moment, "stolen": p.Stolen}
	}
	return hooks.Spec{ID: MomentsHookID, Kind: hooks.KindGear, Factory: MomentsFactory, Version: MomentsVersion,
		Priority: MomentsPrio, Params: map[string]any{"pieces": list}}, true
}

func init() { hooks.Register(MomentsFactory, MomentsVersion, buildMoments) }

func buildMoments(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
	raw, ok := s.Params["pieces"].([]any)
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("spec %s: want a non-empty pieces list", s.ID)
	}
	h := &moments{}
	for i, r := range raw {
		m, ok := r.(map[string]any)
		str := func(k string) string { v, _ := m[k].(string); return v }
		stolen, _ := m["stolen"].(bool)
		p := MomentPiece{PlayerID: domain.PlayerID(str("playerId")), Side: str("side"), Serial: str("serial"), Name: str("name"),
			Ref: str("ref"), Rarity: Rarity(str("rarity")), Slot: Slot(str("slot")), Moment: str("moment"), Stolen: stolen}
		valid := []string{MomentBatHit, MomentEye, MomentRunning, MomentFielding, MomentCatching, MomentPitching}
		if !ok || p.PlayerID == "" || p.Serial == "" || (p.Side != "away" && p.Side != "home") ||
			!slices.Contains(valid, p.Moment) || p.Slot.order() < 0 || (p.Rarity != Custom && p.Rarity != Prototype) {
			return nil, fmt.Errorf("spec %s: piece %d: %v", s.ID, i+1, r)
		}
		h.pieces = append(h.pieces, p)
	}
	h.done = make([]bool, len(h.pieces))
	return h, nil
}

// moments keeps, per game, which pieces have had their moment.
type moments struct {
	pieces []MomentPiece
	done   []bool
}

func (*moments) ID() string            { return MomentsHookID }
func (*moments) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseOnEvent} }
func (*moments) Priority() int         { return MomentsPrio }
func (*moments) Version() string       { return MomentsVersion }
func (*moments) Source() string        { return "gear" }

// EventTypes are the events a moment can follow.
func (*moments) EventTypes() []string {
	return []string{"hit", "home_run", "walk", "stolen_base", "run_scored", "out", "strikeout"}
}

// matches reports whether e is p's moment. fielding is the side in the
// field (the team not at bat).
func matches(p MomentPiece, e events.Payload, fielding string) bool {
	switch p.Moment {
	case MomentBatHit, MomentEye:
		switch v := e.(type) {
		case events.Hit:
			return v.BatterID == p.PlayerID
		case events.HomeRun:
			return v.BatterID == p.PlayerID
		case events.Walk:
			return p.Moment == MomentEye && v.BatterID == p.PlayerID
		}
	case MomentRunning:
		switch v := e.(type) {
		case events.StolenBase:
			return v.RunnerID == p.PlayerID
		case events.RunScored:
			return v.RunnerID == p.PlayerID
		}
	case MomentFielding:
		if v, ok := e.(events.Out); ok {
			return slices.Contains(v.FielderIDs, p.PlayerID)
		}
	case MomentCatching:
		_, ok := e.(events.Strikeout)
		return ok && fielding == p.Side
	case MomentPitching:
		if v, ok := e.(events.Strikeout); ok {
			return v.PitcherID == p.PlayerID
		}
	}
	return false
}

// Handle emits one gear_moment for each piece whose moment this event is,
// the first time only.
func (h *moments) Handle(hc *hooks.Context) error {
	if hc.Event == nil {
		return nil
	}
	fielding := "home"
	if hc.Actors.Batting == 1 {
		fielding = "away"
	}
	for i, p := range h.pieces {
		if h.done[i] || !matches(p, hc.Event.Payload, fielding) {
			continue
		}
		h.done[i] = true
		key := "gear." + string(p.Slot)
		if p.Stolen {
			key += ".stolen"
		}
		importance := 1
		if p.Rarity == Prototype {
			importance = 2
		}
		hc.Emit(hooks.CustomEvent{
			Subtype: MomentSubtype, NarrationKey: key, Importance: importance, Tags: []string{"gear", "gear:" + string(p.Rarity)},
			Payload: events.GearMoment{Serial: p.Serial, Name: p.Name, Ref: p.Ref, Rarity: string(p.Rarity), Slot: string(p.Slot),
				PlayerID: p.PlayerID, Side: p.Side, Stolen: p.Stolen}.Fields(),
		})
	}
	return nil
}
