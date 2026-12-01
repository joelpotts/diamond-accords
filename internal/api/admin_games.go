package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/games"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
)

// GameService starts and runs games (games.Service; fakes in tests).
type GameService interface {
	CreateExhibition(ctx context.Context, req games.ExhibitionRequest) (games.Started, error)
	Run(ctx context.Context, id string, mode runner.Mode, pace *float64) (games.Started, error)
	Replay(ctx context.Context, id string, mode runner.Mode, pace *float64) (games.Started, error)
	Runners() []runner.Status
}

func (s *server) gameRoutes() {
	if s.deps.Games == nil {
		return
	}
	s.admin("POST /api/v1/admin/exhibition", s.createExhibition)
	s.admin("POST /api/v1/admin/games/{id}/run", s.runGame)
	s.admin("POST /api/v1/admin/games/{id}/replay", s.replayGame)
	s.admin("GET /api/v1/admin/runners", s.listRunners)
}

// Seed is a game seed in JSON: a string (uint64 seeds exceed JavaScript's
// 2^53) or, for convenience, a number.
type Seed uint64

// UnmarshalJSON accepts "123" or 123.
func (s *Seed) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseUint(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		return fmt.Errorf("seed %s: want a whole number from 0 to 2^64-1", b)
	}
	*s = Seed(v)
	return nil
}

type exhibitionRequest struct {
	AwayTeamID string   `json:"awayTeamId"`
	HomeTeamID string   `json:"homeTeamId"`
	Seed       *Seed    `json:"seed"`
	Mode       string   `json:"mode"`
	Pace       *float64 `json:"pace"`
	// Events overrides the global events config for this game (E10.5): a
	// partial block (see docs/flavor.md) or the string "off".
	Events json.RawMessage `json:"events"`
}

type exhibitionResponse struct {
	GameID    string `json:"gameId"`
	Status    string `json:"status"`
	Mode      string `json:"mode"`
	Seed      string `json:"seed"`
	StreamURL string `json:"streamUrl"`
	GameURL   string `json:"gameUrl"`
}

type startedResponse struct {
	GameID string `json:"gameId"`
	Status string `json:"status"`
	Mode   string `json:"mode"`
}

func (s *server) createExhibition(w http.ResponseWriter, r *http.Request) {
	var req exhibitionRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("request body: %v", err))
		return
	}
	if req.AwayTeamID == "" || req.HomeTeamID == "" {
		httpx.WriteError(w, r, httpx.BadRequest("awayTeamId and homeTeamId are required"))
		return
	}
	in := games.ExhibitionRequest{AwayTeamID: req.AwayTeamID, HomeTeamID: req.HomeTeamID, Mode: runner.Mode(req.Mode), Pace: req.Pace, Events: req.Events}
	if req.Seed != nil {
		seed := uint64(*req.Seed)
		in.Seed = &seed
	}
	started, err := s.deps.Games.CreateExhibition(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, gameError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, exhibitionResponse{
		GameID: started.GameID, Status: started.Status, Mode: string(started.Mode),
		Seed:      strconv.FormatUint(started.Seed, 10),
		StreamURL: "/api/v1/stream/games/" + started.GameID, GameURL: "/api/v1/games/" + started.GameID,
	})
}

// modeAndPace reads ?mode= and ?pace=.
func modeAndPace(r *http.Request) (runner.Mode, *float64, error) {
	q := r.URL.Query()
	var pace *float64
	if s := q.Get("pace"); s != "" {
		p, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return "", nil, httpx.BadRequest("pace %q: want a number >= 0", s)
		}
		pace = &p
	}
	return runner.Mode(q.Get("mode")), pace, nil
}

// runGame starts a stored game. A season game goes through the season
// scheduler (E11.7: its claim, setup and team-order rules, E11.4); any
// other game is run by the game service (E3.5).
func (s *server) runGame(w http.ResponseWriter, r *http.Request) {
	if s.forceRunSeasonGame(w, r) {
		return
	}
	s.startGame(w, r, s.deps.Games.Run)
}

func (s *server) replayGame(w http.ResponseWriter, r *http.Request) {
	s.startGame(w, r, s.deps.Games.Replay)
}

func (s *server) startGame(w http.ResponseWriter, r *http.Request,
	start func(context.Context, string, runner.Mode, *float64) (games.Started, error)) {
	mode, pace, err := modeAndPace(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	started, err := start(r.Context(), r.PathValue("id"), mode, pace)
	if err != nil {
		httpx.WriteError(w, r, gameError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, startedResponse{GameID: started.GameID, Status: started.Status, Mode: string(started.Mode)})
}

type runnerDTO struct {
	GameID    string    `json:"gameId"`
	Mode      string    `json:"mode"`
	State     string    `json:"state"`
	LastSeq   int64     `json:"lastSeq"`
	Pace      float64   `json:"pace"`
	StartedAt time.Time `json:"startedAt"`
}

func (s *server) listRunners(w http.ResponseWriter, _ *http.Request) {
	out := []runnerDTO{}
	for _, st := range s.deps.Games.Runners() {
		out = append(out, runnerDTO{
			GameID: st.GameID, Mode: string(st.Mode), State: string(st.State),
			LastSeq: st.LastSeq, Pace: st.Pace, StartedAt: st.StartedAt.UTC(),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// gameError maps the service's errors onto API errors.
func gameError(err error) error {
	conflict := func(code, msg string) error { return httpx.Errorf(http.StatusConflict, code, "%s", msg) }
	switch {
	case errors.Is(err, games.ErrTeamNotFound), errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("%s", clean(err))
	case errors.Is(err, games.ErrSameTeam), errors.Is(err, games.ErrBadMode), errors.Is(err, games.ErrBadPace), errors.Is(err, games.ErrBadEvents):
		return httpx.BadRequest("%s", clean(err))
	case errors.Is(err, games.ErrInvalidRoster):
		return httpx.Errorf(http.StatusUnprocessableEntity, "invalid_roster", "%s", clean(err))
	case errors.Is(err, runner.ErrAtCapacity):
		return httpx.Errorf(http.StatusServiceUnavailable, "at_capacity", "the server is running as many games as it can; try again later")
	case errors.Is(err, runner.ErrShuttingDown):
		return httpx.Unavailable("the server is shutting down")
	case errors.Is(err, runner.ErrAlreadyRunning):
		return conflict("already_running", "the game is already running")
	case errors.Is(err, games.ErrGameFinal):
		return conflict("game_final", "the game is already final")
	case errors.Is(err, games.ErrGameFailed):
		return conflict("game_failed", "the game failed; replay it with POST .../replay once the cause is understood")
	case errors.Is(err, games.ErrGameAborted):
		return conflict("game_aborted", "the game was aborted")
	case errors.Is(err, games.ErrNotRunning):
		return conflict("not_running", clean(err))
	case errors.Is(err, games.ErrSeasonClosed):
		return conflict("season_closed", "the game's season is closed and its standings are final; it can't be replayed")
	case errors.Is(err, store.ErrNotFailed):
		return conflict("not_failed", "only a failed game can be replayed")
	}
	return err
}

// clean drops the package prefix from an error message.
func clean(err error) string {
	msg := err.Error()
	for _, p := range []string{"games: ", "store: "} {
		msg = strings.TrimPrefix(msg, p)
	}
	return msg
}
