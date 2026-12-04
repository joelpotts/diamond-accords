package narration

import (
	"baseball-sim/internal/engine/events"
)

// outKeyNames maps payload out kinds to key names.
var outKeyNames = map[events.OutKind]string{
	events.OutGround: "groundout", events.OutFly: "flyout", events.OutLine: "lineout",
	events.OutPop: "popout", events.OutForce: "force", events.OutTag: "tag", events.OutDP: "double_play",
}

// subKeys are the valid second parts of keys per event type, e.g.
// "hit.double".
var subKeys = func() map[events.Type]map[string]bool {
	set := func(xs ...string) map[string]bool {
		m := map[string]bool{}
		for _, x := range xs {
			m[x] = true
		}
		return m
	}
	outs := []string{}
	for _, n := range outKeyNames {
		outs = append(outs, n)
	}
	return map[events.Type]map[string]bool{
		events.TypePitch:     set(enumValues("PitchResult")...),
		events.TypeHit:       set(enumValues("HitKind")...),
		events.TypeOut:       set(outs...),
		events.TypeStrikeout: set("swinging", "looking"),
		events.TypeSacrifice: set("fly", "bunt"),
		// A runner put out on the bases; the batter's own out (already told
		// by the outcome line, so its line just counts the outs).
		events.TypeRunnerAdvance: set("out", "batter_out"),
		// A pickoff throw's result (E2b.5).
		events.TypePickoffAttempt: set(enumValues("PickoffResult")...),
	}
}()

// CandidateKeys are the keys that can narrate an event, most specific
// first. Fallbacks (fallback.<type>) come after all of them.
func CandidateKeys(ev events.Event) []string {
	t := string(ev.Type)
	switch p := ev.Payload.(type) {
	case events.Custom:
		// The hook's own key first, then the subtype's, then any custom.
		keys := make([]string, 0, 3)
		if p.NarrationKey != "" {
			keys = append(keys, p.NarrationKey)
		}
		return append(keys, t+"."+p.Subtype, t)
	case events.Pitch:
		return []string{t + "." + string(p.Result), t}
	case events.Hit:
		return []string{t + "." + string(p.Kind), t}
	case events.Out:
		return []string{t + "." + outKeyNames[p.Kind], t}
	case events.Strikeout:
		if p.Swinging {
			return []string{t + ".swinging", t}
		}
		return []string{t + ".looking", t}
	case events.Sacrifice:
		return []string{t + "." + string(p.Kind), t}
	case events.PickoffAttempt:
		return []string{t + "." + string(p.Result), t}
	case events.RunnerAdvance:
		switch {
		case p.Out && p.From == 0:
			return []string{t + ".batter_out", t}
		case p.Out:
			return []string{t + ".out", t}
		}
	}
	return []string{t}
}

// FallbackKey is the guaranteed key for an event type.
func FallbackKey(t events.Type) string { return "fallback." + string(t) }

// GearSlots are the slots of gear.<slot>[.stolen] keys (E20.3): the gear
// moments hook narrates a gear_moment from gear.<slot>, or
// gear.<slot>.stolen for a stolen piece, before custom.gear_moment.
var GearSlots = []string{"bat", "glove", "kit"}
