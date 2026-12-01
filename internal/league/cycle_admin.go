package league

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The admin controls of the weekly cycle (E16.5).

var (
	// ErrDevOnly is Advance outside APP_ENV=dev.
	ErrDevOnly = errors.New("league: advancing the cycle is for APP_ENV=dev only")
	// ErrNothingToDo: no failing step to retry, the step isn't due, or
	// nothing can advance now. The message says which.
	ErrNothingToDo = errors.New("league: nothing to do")
)

// AdvanceResult says what Advance did.
type AdvanceResult struct {
	Action string     // "fast_forward" or "step"
	Games  int        // fast_forward: games sent to fast mode
	Step   StepName   // step: the step that ran
	State  CycleState // the state after it
}

// Advance does the next thing now (dev only, CycleDeps.Dev): while the
// season has games left it fast-forwards them (the close follows when they
// finish); otherwise it runs the next step at once, ignoring its time but
// never the order. A next season advanced early starts at the current slot.
// Seeds come from season numbers, so advancing moves only times.
func (c *Cycle) Advance(ctx context.Context) (AdvanceResult, error) {
	if !c.d.Dev {
		return AdvanceResult{}, ErrDevOnly
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.plan(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	if p == nil {
		return AdvanceResult{}, fmt.Errorf("%w: the league has no weekly cycle", ErrNothingToDo)
	}
	if !p.retryAt.IsZero() {
		return AdvanceResult{}, fmt.Errorf("%w: the %s step is failing; retry it first", ErrNothingToDo, p.step)
	}
	now := c.clock.Now()
	if p.step == StepClose && !p.seasonDone {
		if p.seasonStatus == StatusPaused {
			return AdvanceResult{}, fmt.Errorf("%w: %s is paused; resume it first", ErrNothingToDo, p.current.ID)
		}
		if c.d.Scheduler == nil {
			return AdvanceResult{}, fmt.Errorf("%w: no scheduler to fast-forward %s", ErrNothingToDo, p.current.ID)
		}
		n, err := c.d.Scheduler.FastForward(ctx, p.current.ID, 0)
		if err != nil {
			return AdvanceResult{}, err
		}
		c.log.Info("admin action", "action", "cycle advance", "actor", "admin", "season_id", p.current.ID, "fast_forward_games", n)
		return AdvanceResult{Action: "fast_forward", Games: n}, nil
	}
	if p.step == StepNextSeason {
		p.startsAt = slotStart(p.base, now)
	}
	if _, err := c.execute(ctx, p, now); err != nil {
		if errors.Is(err, ErrSeasonNotOver) {
			return AdvanceResult{}, fmt.Errorf("%w: %s still has games to play", ErrNothingToDo, p.current.ID)
		}
		return AdvanceResult{}, err
	}
	c.log.Info("admin action", "action", "cycle advance", "actor", "admin", "season_id", p.key, "step", string(p.step))
	return AdvanceResult{Action: "step", Step: p.step, State: p.to}, nil
}

// Retry runs the failing step now, in any environment, if it is due apart
// from its backoff; otherwise ErrNothingToDo. A step that fails again is
// recorded as usual and returned wrapped in ErrStepFailed.
func (c *Cycle) Retry(ctx context.Context) (StepName, CycleState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.plan(ctx)
	if err != nil {
		return "", "", err
	}
	if p == nil || p.retryAt.IsZero() {
		return "", "", fmt.Errorf("%w: no step is failing", ErrNothingToDo)
	}
	now := c.clock.Now()
	p.retryAt = time.Time{}
	if !p.due(now) {
		return "", "", fmt.Errorf("%w: the %s step isn't due yet (%s)", ErrNothingToDo, p.step, p.waitingFor(now))
	}
	c.log.Info("admin action", "action", "cycle retry", "actor", "admin", "season_id", p.key, "step", string(p.step))
	if _, err := c.execute(ctx, p, now); err != nil {
		if errors.Is(err, ErrSeasonNotOver) {
			return "", "", fmt.Errorf("%w: %s still has games to play", ErrNothingToDo, p.current.ID)
		}
		return "", "", err
	}
	return p.step, p.to, nil
}

// slotStart is the start of the playing slot now falls in (the next one if
// it is a rest day).
func slotStart(base SeasonConfig, now time.Time) time.Time {
	now = now.UTC()
	slot := base.SlotLength.D()
	if slot <= 0 {
		return now
	}
	day := now.Truncate(24 * time.Hour)
	t := day.Add(now.Sub(day) / slot * slot)
	for i := 0; base.IsRestDay(t) && i < 10000; i++ {
		t = t.Add(slot)
	}
	return t
}
