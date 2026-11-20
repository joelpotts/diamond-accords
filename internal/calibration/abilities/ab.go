package abilities

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"baseball-sim/internal/engine/events"
)

// Game is one played game of an experiment: its events (kept only long
// enough to read them), who carries the ability, and on which side.
type Game struct {
	Events []events.Event
	Holder Holder
}

// Player plays game i of an experiment: with the ability on the holder, or
// without it. Both calls for the same i must use the same seed and the same
// teams, differing only by the ability. It may be called from several
// goroutines at once.
type Player func(ctx context.Context, i int, with bool) (Game, error)

// ABSpec is one ability's A/B experiment.
type ABSpec struct {
	Ability Ability
	// N is the number of paired games.
	N int
	// Workers play games in parallel; 0 means all CPUs. It never changes
	// the result.
	Workers int
	Play    Player
	// WE prices the plate appearances; nil leaves WPA at 0.
	WE     *WinExpectancy
	Config Config
}

// RunAB plays N games with the ability and the same N without it, and
// reports what the ability changed. The pairing (the same seeds) removes
// most of the variance: an ability that changes nothing gives identical
// games, so every delta is exactly 0. The result is the same for any
// number of workers.
func RunAB(ctx context.Context, spec ABSpec) (AbilityResult, error) {
	if spec.N < 1 {
		return AbilityResult{}, errors.New("abilities: A/B needs at least one game")
	}
	workers := spec.Workers
	if workers < 1 {
		workers = runtime.GOMAXPROCS(0)
	}
	with, without := make([]Rec, spec.N), make([]Rec, spec.N)
	errs := make([]error, spec.N)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				errs[i] = spec.pair(ctx, i, &with[i], &without[i])
			}
		}()
	}
	for i := range spec.N {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return AbilityResult{}, err
	}
	for i, err := range errs {
		if err != nil {
			return AbilityResult{}, fmt.Errorf("abilities: %s, game %d: %w", spec.Ability.ID, i, err)
		}
	}
	return analyze(spec.Ability, with, without, spec.Config), nil
}

func (s ABSpec) pair(ctx context.Context, i int, with, without *Rec) error {
	for _, side := range []struct {
		with bool
		out  *Rec
	}{{true, with}, {false, without}} {
		g, err := s.Play(ctx, i, side.with)
		if err != nil {
			return err
		}
		*side.out = Extract(g.Events, g.Holder, s.Ability.ID, s.WE)
		if !side.out.Complete {
			return errors.New("the game has no game_end")
		}
	}
	return nil
}
