package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/league"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
)

// SeasonAdmin creates and operates seasons (league.Admin; fakes in tests).
type SeasonAdmin interface {
	CreateSeason(ctx context.Context, override []byte) (league.SeasonCreated, error)
	Start(ctx context.Context, season string) (behind int, err error)
	Pause(ctx context.Context, season string) error
	Resume(ctx context.Context, season string) error
	SetPace(ctx context.Context, season string, pace float64) error
	FastForward(ctx context.Context, season string, through int) (int, error)
	ForceRun(ctx context.Context, gameID string, mode runner.Mode) error
	Status(ctx context.Context, season string) (league.SeasonStatus, error)
	FailedGames(ctx context.Context, season string) ([]league.FailedGame, error)
}

var _ SeasonAdmin = (*league.Admin)(nil)

// CodeInvalidState is a request the season or game can't take in its
// current status (409).
const CodeInvalidState = "invalid_state"

func (s *server) seasonRoutes() {
	if s.deps.Seasons == nil {
		return
	}
	s.admin("POST /api/v1/admin/seasons", s.createSeason)
	s.admin("POST /api/v1/admin/seasons/{id}/start", s.startSeason)
	s.admin("POST /api/v1/admin/seasons/{id}/pause", s.pauseSeason)
	s.admin("POST /api/v1/admin/seasons/{id}/resume", s.resumeSeason)
	s.admin("POST /api/v1/admin/seasons/{id}/speed", s.seasonSpeed)
	s.admin("POST /api/v1/admin/seasons/{id}/fast-forward", s.fastForwardSeason)
	s.admin("GET /api/v1/admin/seasons/{id}/status", s.seasonStatus)
	s.admin("GET /api/v1/admin/games", s.listAdminGames)
}

// readBody reads a small JSON body ("" when empty).
func readBody(r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		return nil, httpx.BadRequest("request body: %v", err)
	}
	return b, nil
}

// decodeBody decodes an optional JSON body into v, rejecting unknown fields.
func decodeBody(r *http.Request, v any) error {
	b, err := readBody(r)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return httpx.BadRequest("request body: %v", err)
	}
	return nil
}

func (s *server) createSeason(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	created, err := s.deps.Seasons.CreateSeason(r.Context(), body)
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.NewSeasonCreated(created))
}

func (s *server) startSeason(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	behind, err := s.deps.Seasons.Start(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.SeasonControl{ID: id, Status: league.StatusRunning, GamesBehind: &behind})
}

func (s *server) pauseSeason(w http.ResponseWriter, r *http.Request) {
	s.control(w, r, s.deps.Seasons.Pause, league.StatusPaused)
}

func (s *server) resumeSeason(w http.ResponseWriter, r *http.Request) {
	s.control(w, r, s.deps.Seasons.Resume, league.StatusRunning)
}

func (s *server) control(w http.ResponseWriter, r *http.Request, fn func(context.Context, string) error, status string) {
	id := r.PathValue("id")
	if err := fn(r.Context(), id); err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.SeasonControl{ID: id, Status: status})
}

func (s *server) seasonSpeed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PaceMultiplier *float64 `json:"paceMultiplier"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if body.PaceMultiplier == nil {
		httpx.WriteError(w, r, httpx.BadRequest("paceMultiplier is required"))
		return
	}
	id := r.PathValue("id")
	if err := s.deps.Seasons.SetPace(r.Context(), id, *body.PaceMultiplier); err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.SeasonControl{ID: id, PaceMultiplier: body.PaceMultiplier})
}

func (s *server) fastForwardSeason(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ThroughGameDay int `json:"throughGameDay"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	id := r.PathValue("id")
	n, err := s.deps.Seasons.FastForward(r.Context(), id, body.ThroughGameDay)
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, dto.FastForwardAccepted{ID: id, ThroughGameDay: body.ThroughGameDay, Games: n})
}

func (s *server) seasonStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.deps.Seasons.Status(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.NewSeasonStatus(st))
}

// listAdminGames is GET /admin/games?status=failed[&seasonId=]: the games
// that broke and wait for an admin. failed is the only status listed.
func (s *server) listAdminGames(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("status") != "failed" {
		httpx.WriteError(w, r, httpx.BadRequest("status: only status=failed is supported"))
		return
	}
	failed, err := s.deps.Seasons.FailedGames(r.Context(), q.Get("seasonId"))
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return
	}
	out := struct {
		Games []dto.FailedGame `json:"games"`
	}{Games: make([]dto.FailedGame, 0, len(failed))}
	for _, g := range failed {
		out.Games = append(out.Games, dto.NewFailedGame(g))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// forceRunSeasonGame runs a season game through the scheduler (E11.4's
// claim and setup). handled is false for anything that isn't a season
// game, which E3.5's run handles.
func (s *server) forceRunSeasonGame(w http.ResponseWriter, r *http.Request) (handled bool) {
	if s.deps.Seasons == nil {
		return false
	}
	mode, _, err := modeAndPace(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return true
	}
	if mode != "" && mode != runner.ModeLive && mode != runner.ModeFast {
		httpx.WriteError(w, r, httpx.BadRequest("mode %q: want live or fast", mode))
		return true
	}
	id := r.PathValue("id")
	err = s.deps.Seasons.ForceRun(r.Context(), id, mode)
	if errors.Is(err, league.ErrNotSeasonGame) || errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		httpx.WriteError(w, r, seasonError(err))
		return true
	}
	if mode == "" {
		mode = runner.ModeLive
	}
	httpx.WriteJSON(w, http.StatusAccepted, startedResponse{GameID: id, Status: store.StatusInProgress, Mode: string(mode)})
	return true
}

// seasonError maps the league's errors onto API errors.
func seasonError(err error) error {
	msg := strings.TrimPrefix(clean(err), "league: ")
	switch {
	case errors.Is(err, league.ErrCycleManaged):
		return httpx.Errorf(http.StatusConflict, "cycle_managed", "%s", msg)
	case errors.Is(err, league.ErrInvalidConfig):
		return httpx.Errorf(http.StatusUnprocessableEntity, "invalid_config", "%s", strings.TrimPrefix(msg, "league: "))
	case errors.Is(err, league.ErrBadPace), errors.Is(err, league.ErrBadFastForward):
		return httpx.Errorf(http.StatusUnprocessableEntity, "invalid_value", "%s", msg)
	case errors.Is(err, league.ErrBadTransition), errors.Is(err, league.ErrTeamBusy), errors.Is(err, league.ErrGameNotScheduled):
		return httpx.Errorf(http.StatusConflict, CodeInvalidState, "%s", msg)
	case errors.Is(err, league.ErrNotSeasonGame):
		return httpx.BadRequest("%s", msg)
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("%s", msg)
	}
	return gameError(err)
}
