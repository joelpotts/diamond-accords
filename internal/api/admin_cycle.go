package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/league"
)

// CycleAdmin is the weekly cycle's admin side (league.Cycle; fakes in tests).
type CycleAdmin interface {
	Status(ctx context.Context) (league.CycleStatus, error)
	Advance(ctx context.Context) (league.AdvanceResult, error)
	Retry(ctx context.Context) (league.StepName, league.CycleState, error)
}

var _ CycleAdmin = (*league.Cycle)(nil)

// cycleRoutes are the admin cycle controls (E16.5) and the public cycle
// read (E23.1). They are always registered: without a cycle (a random
// league) the statuses say {"enabled": false} and the actions are 404.
func (s *server) cycleRoutes() {
	s.admin("GET /api/v1/admin/cycle", s.cycleStatus)
	s.admin("POST /api/v1/admin/cycle/advance", s.advanceCycle)
	s.admin("POST /api/v1/admin/cycle/retry", s.retryCycle)
	s.handle("GET /api/v1/cycle", s.publicCycle)
}

// publicCycle is GET /cycle (E23.1): the cycle's state, season and step
// times, without failures or history. {"enabled": false} without a cycle.
func (s *server) publicCycle(w http.ResponseWriter, r *http.Request) {
	out := dto.PublicCycle{}
	if s.deps.Cycle != nil {
		st, err := s.deps.Cycle.Status(r.Context())
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		out = dto.NewPublicCycle(st)
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *server) cycleStatus(w http.ResponseWriter, r *http.Request) {
	disabled := struct {
		Enabled bool `json:"enabled"`
	}{}
	if s.deps.Cycle == nil {
		httpx.WriteJSON(w, http.StatusOK, disabled)
		return
	}
	st, err := s.deps.Cycle.Status(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !st.Persistent {
		httpx.WriteJSON(w, http.StatusOK, disabled)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.NewCycleStatus(st))
}

func (s *server) advanceCycle(w http.ResponseWriter, r *http.Request) {
	if s.deps.Cycle == nil {
		httpx.WriteError(w, r, httpx.NotFound("this league has no weekly cycle"))
		return
	}
	res, err := s.deps.Cycle.Advance(r.Context())
	if err != nil {
		httpx.WriteError(w, r, cycleError(err))
		return
	}
	if res.Action == "fast_forward" {
		games := res.Games
		httpx.WriteJSON(w, http.StatusAccepted, dto.CycleAdvance{Action: res.Action, Games: &games})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.CycleAdvance{Action: res.Action, Step: string(res.Step), State: string(res.State)})
}

func (s *server) retryCycle(w http.ResponseWriter, r *http.Request) {
	if s.deps.Cycle == nil {
		httpx.WriteError(w, r, httpx.NotFound("this league has no weekly cycle"))
		return
	}
	step, state, err := s.deps.Cycle.Retry(r.Context())
	if err != nil {
		httpx.WriteError(w, r, cycleError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.CycleRetried{Step: string(step), State: string(state)})
}

// cycleError maps the cycle's errors onto API errors.
func cycleError(err error) error {
	// The messages are for an admin: drop the package and sentinel prefixes.
	msg := clean(err)
	for _, p := range []string{"league: ", "nothing to do: "} {
		msg = strings.TrimPrefix(msg, p)
	}
	switch {
	case errors.Is(err, league.ErrDevOnly):
		return httpx.Errorf(http.StatusForbidden, "dev_only", "%s", msg)
	case errors.Is(err, league.ErrNothingToDo):
		return httpx.Errorf(http.StatusConflict, CodeInvalidState, "%s", msg)
	case errors.Is(err, league.ErrStepFailed):
		return httpx.Errorf(http.StatusInternalServerError, "step_failed", "%s", msg)
	}
	return seasonError(err)
}
