package state

import (
	"fmt"

	"baseball-sim/internal/domain"
)

// Wind is the wind now (E10.1). It starts calm; the weather hook sets it at
// game start, and a hook may change it between half-innings (E10.6).
type Wind struct {
	Mph float64
	Dir domain.WindDir
}

// Wind limits.
const (
	MaxWindMph  = 40.0
	CalmUnder   = 3.0 // mph: under this the wind is calm
	windNoneDir = ""  // the zero Wind, before any is set: calm
)

// Calm is no wind.
var Calm = Wind{Dir: domain.WindCalm}

// Direction is the wind's direction, calm for the zero Wind.
func (w Wind) Direction() domain.WindDir {
	if w.Dir == windNoneDir {
		return domain.WindCalm
	}
	return w.Dir
}

// Validate checks a wind for a park: 0..40 mph, a known direction, calm
// exactly when under 3 mph, and calm under a dome.
func (w Wind) Validate(dome bool) error {
	switch {
	case !(w.Mph >= 0 && w.Mph <= MaxWindMph):
		return fmt.Errorf("wind %v mph, want 0..%v", w.Mph, MaxWindMph)
	case !w.Dir.Valid():
		return fmt.Errorf("wind direction %q", w.Dir)
	case (w.Mph < CalmUnder) != (w.Dir == domain.WindCalm):
		return fmt.Errorf("wind %v mph %s: calm exactly when under %v mph", w.Mph, w.Dir, CalmUnder)
	case dome && w.Dir != domain.WindCalm:
		return fmt.Errorf("wind %v mph %s under a dome: a dome is always calm", w.Mph, w.Dir)
	}
	return nil
}
