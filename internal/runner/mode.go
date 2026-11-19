package runner

import (
	"context"
	"errors"
	"fmt"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/narration"
)

// Mode is how a game runs (§10.3). Modes are wiring presets: they choose
// which ports are real and which are no-ops, and whether waits happen. The
// loop itself only differs in pacing.
//
//	mode      paced  broadcast  persisted  used by
//	live      yes    yes        yes        season games, exhibitions
//	fast      no     no         yes        backfills, catch-up, recovery
//	headless  no     no         no         simcli, calibration
type Mode string

// Modes.
const (
	ModeLive     Mode = "live"
	ModeFast     Mode = "fast"
	ModeHeadless Mode = "headless"
)

// ErrNotPaced is returned by SetSpeed on a fast or headless game: it can't
// be switched to live mid-game.
var ErrNotPaced = errors.New("runner: game is not paced (fast or headless mode)")

// ParseMode reads "live", "fast" or "headless" (e.g. ?mode= on the admin
// endpoint).
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case ModeLive, ModeFast, ModeHeadless:
		return m, nil
	}
	return "", fmt.Errorf("runner: mode %q: want live, fast or headless", s)
}

// String returns the mode's name.
func (m Mode) String() string { return string(m) }

// UnmarshalText validates the mode when decoding JSON or config.
func (m *Mode) UnmarshalText(b []byte) error {
	p, err := ParseMode(string(b))
	if err != nil {
		return err
	}
	*m = p
	return nil
}

// paced reports whether the mode waits between events.
func (m Mode) paced() bool { return m == ModeLive }

// ForMode returns d with the ports the mode doesn't use replaced by
// no-ops: fast drops the publisher; headless drops the publisher and the
// lifecycle, and the sink unless the caller set a *CollectSink.
func (d Deps) ForMode(m Mode) Deps {
	switch m {
	case ModeFast:
		d.Publisher = NopPublisher{}
	case ModeHeadless:
		d.Publisher = NopPublisher{}
		d.Lifecycle = NopLifecycle{}
		if _, collect := d.Sink.(*CollectSink); !collect {
			d.Sink = NopSink{}
		}
	}
	return d
}

// RunHeadless plays a whole game unpaced, touching no database or hub, and
// returns its result and every narrated envelope. simcli and calibration
// use it to run the same code path as the server. nopts zero means
// narration.DefaultOptions(); nopts.Logger, if set, is also the runner's.
func RunHeadless(ctx context.Context, setup engine.Setup, lib narration.LibrarySource, nopts narration.Options) (GameResult, []events.Envelope, error) {
	sink := &CollectSink{}
	deps := Deps{Sink: sink, Narration: lib, NarrationOptions: nopts, Logger: nopts.Logger}
	r, err := New(setup, deps, Options{Mode: ModeHeadless})
	if err != nil {
		return GameResult{}, nil, err
	}
	res, err := r.Run(ctx)
	return res, sink.Events, err
}
