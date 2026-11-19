package events

// Importance levels drive pacing (E3.1) and UI highlighting.
const (
	Routine   = 0 // routine pitch
	Notable   = 1 // PA outcomes, inning start/end, PA start, runner advance
	Big       = 2 // extra-base hits, runs, errors, double plays, lead changes
	Momentous = 3 // home runs, game end, walk-offs
)

// adjustments raise an event above its type's default importance. Each
// rule sees the event and the state before it, and returns the minimum
// importance it deserves (or -1 when it doesn't apply).
var adjustments = []struct {
	name string
	rule func(ev Event, prev StateSnapshot) int
}{
	{"extra-base hit", func(ev Event, _ StateSnapshot) int {
		if h, ok := ev.Payload.(Hit); ok && h.Kind != Single {
			return Big
		}
		return -1
	}},
	{"double play", func(ev Event, _ StateSnapshot) int {
		if o, ok := ev.Payload.(Out); ok && (o.Kind == OutDP || o.OutsOnPlay >= 2) {
			return Big
		}
		return -1
	}},
	{"pickoff", func(ev Event, _ StateSnapshot) int {
		if p, ok := ev.Payload.(PickoffAttempt); ok && p.Result == PickoffOut {
			return Big
		}
		return -1
	}},
	{"outfield assist", func(ev Event, _ StateSnapshot) int {
		if t, ok := ev.Payload.(Throw); ok && t.Assist {
			return Big
		}
		return -1
	}},
	{"diving catch or stop", func(ev Event, _ StateSnapshot) int {
		if c, ok := ev.Payload.(Catch); ok && c.Diving {
			return Big
		}
		if f, ok := ev.Payload.(Fielded); ok && f.Diving {
			return Big
		}
		return -1
	}},
	{"walk-off", func(ev Event, _ StateSnapshot) int {
		if g, ok := ev.Payload.(GameEnd); ok && g.WalkOff {
			return Momentous
		}
		return -1
	}},
	{"lead change", func(ev Event, prev StateSnapshot) int {
		if leader(prev.Score) != leader(ev.State.Score) {
			return Big
		}
		return -1
	}},
}

// Importance returns an event's importance: its type's default from the
// Catalog, raised by any adjustment that applies. prev is the state before
// the event. A "lead change" is any change in who leads, including a
// tying run or breaking a tie.
func Importance(ev Event, prev StateSnapshot) int {
	imp := Notable
	if info, ok := Lookup(ev.Type); ok {
		imp = info.Importance
	}
	for _, a := range adjustments {
		imp = max(imp, a.rule(ev, prev))
	}
	return imp
}

// leader is -1 when the away team leads, 1 for the home team, 0 when tied.
func leader(s Score) int {
	switch {
	case s.Away > s.Home:
		return -1
	case s.Home > s.Away:
		return 1
	}
	return 0
}
