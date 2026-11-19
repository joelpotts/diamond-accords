package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store"
)

// GameReader is the store as the game pages read it (*store.Store).
type GameReader interface {
	LiveGames(ctx context.Context) ([]store.GameInfo, error)
	// GameInfo returns store.ErrNotFound for an unknown game.
	GameInfo(ctx context.Context, id string) (store.GameInfo, error)
	LatestState(ctx context.Context, id string) (*events.StateSnapshot, error)
	EventsBoxScore(ctx context.Context, id string) (store.EventsScore, error)
	StoredBoxScore(ctx context.Context, g store.GameInfo) (stats.BoxScore, error)
	PlayerNames(ctx context.Context, ids []string) (map[string]store.PlayerName, error)
	GameLineups(ctx context.Context, id string) (*events.LineupsAnnounced, error)
	VisibleRatings(ctx context.Context, ids []string) (map[string]ratings.Visible, error)
	LastSeq(ctx context.Context, id string) (int64, error)
	ListEventsAfter(ctx context.Context, gameID string, after int64, limit int) ([]events.Envelope, error)
	FirstSeqOfInning(ctx context.Context, gameID string, inning int) (int64, error)
}

var _ GameReader = (*store.Store)(nil)

// LiveStateProvider gives a running game's latest Live Board state
// (*realtime.Hub). Optional: without it the stored state is used.
type LiveStateProvider interface {
	LiveView(gameID string) (realtime.LiveGameView, bool)
}

var _ LiveStateProvider = (*realtime.Hub)(nil)

// boxCacheTTL absorbs bursts of viewers on a game in progress: its box
// score is scored from up to ~800 events, at most once per this long.
const boxCacheTTL = 2 * time.Second

func (s *server) gameReadRoutes() {
	if s.deps.GameReader == nil {
		return
	}
	s.handle("GET /api/v1/games/live", s.liveGames)
	s.handle("GET /api/v1/games/{id}", s.getGame)
	s.handle("GET /api/v1/games/{id}/boxscore", s.getBoxScore)
	s.handle("GET /api/v1/games/{id}/events", s.gameEvents)
}

func (s *server) liveGames(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	gs, err := s.deps.GameReader.LiveGames(ctx)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.LiveGames{Games: make([]dto.LiveGame, 0, len(gs))}
	for _, g := range gs {
		if s.deps.LiveState != nil {
			if v, ok := s.deps.LiveState.LiveView(g.ID); ok {
				out.Games = append(out.Games, dto.NewLiveGame(g, &v, nil))
				continue
			}
		}
		st, err := s.deps.GameReader.LatestState(ctx, g.ID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		out.Games = append(out.Games, dto.NewLiveGame(g, nil, st))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// game looks a game up, writing the 404 or 500 itself when it fails.
func (s *server) game(w http.ResponseWriter, r *http.Request) (store.GameInfo, bool) {
	g, err := s.deps.GameReader.GameInfo(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.WriteError(w, r, httpx.NotFound("game not found"))
		return g, false
	case err != nil:
		httpx.WriteError(w, r, err)
		return g, false
	}
	return g, true
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	g, ok := s.game(w, r)
	if !ok {
		return
	}
	gr := s.deps.GameReader
	final := g.Status == store.StatusFinal && g.Final != nil
	var box *stats.BoxScore
	var state *events.StateSnapshot
	var asOf int64
	if !final && g.Status != store.StatusScheduled {
		sc, err := s.boxes.get(ctx, gr, g.ID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		box, state, asOf = &sc.Box, sc.State, sc.LastSeq
	}
	lineups, err := gr.GameLineups(ctx, g.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ids := dto.LineupIDs(lineups)
	if final {
		ids = append(ids, string(g.Final.Decisions.W), string(g.Final.Decisions.L))
		if asOf, err = gr.LastSeq(ctx, g.ID); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	names, err := gr.PlayerNames(ctx, nonEmpty(ids))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	vis, err := gr.VisibleRatings(ctx, dto.LineupIDs(lineups))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.NewGame(g, box, state, names)
	out.AsOfSeq, out.Lineups = asOf, dto.NewLineups(lineups, names, vis)
	writeGameJSON(w, r, final, out)
}

func (s *server) getBoxScore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	g, ok := s.game(w, r)
	if !ok {
		return
	}
	final := g.Status == store.StatusFinal && g.Final != nil
	var box stats.BoxScore
	var asOf int64
	var err error
	if final {
		if box, err = s.deps.GameReader.StoredBoxScore(ctx, g); err == nil {
			asOf, err = s.deps.GameReader.LastSeq(ctx, g.ID)
		}
	} else {
		var sc store.EventsScore
		sc, err = s.boxes.get(ctx, s.deps.GameReader, g.ID)
		box, asOf = sc.Box, sc.LastSeq
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	names, err := s.deps.GameReader.PlayerNames(ctx, dto.PlayerIDs(box))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.NewBoxScore(g, box, !final, names)
	out.AsOfSeq = asOf
	writeGameJSON(w, r, final, out)
}

// writeGameJSON sends v. A final game never changes, so its responses are
// cacheable for an hour with an ETag (a matching If-None-Match gets 304);
// anything else is no-store.
func writeGameJSON(w http.ResponseWriter, r *http.Request, final bool, v any) {
	if !final {
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, v)
		return
	}
	body, err := json.Marshal(v)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	h := w.Header()
	h.Set("Cache-Control", "public, max-age=3600")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

func nonEmpty(ids []string) []string {
	out := ids[:0]
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

// boxCache holds in-progress games' box scores for boxCacheTTL.
type boxCache struct {
	mu      sync.Mutex
	entries map[string]boxEntry
	now     func() time.Time
}

type boxEntry struct {
	at    time.Time
	score store.EventsScore
}

func (c *boxCache) get(ctx context.Context, gr GameReader, id string) (store.EventsScore, error) {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	c.mu.Lock()
	e, ok := c.entries[id]
	c.mu.Unlock()
	if ok && now().Sub(e.at) < boxCacheTTL {
		return e.score, nil
	}
	sc, err := gr.EventsBoxScore(ctx, id)
	if err != nil {
		return store.EventsScore{}, err
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]boxEntry{}
	}
	t := now()
	for k, old := range c.entries { // drop stale entries as we go
		if t.Sub(old.at) >= boxCacheTTL {
			delete(c.entries, k)
		}
	}
	c.entries[id] = boxEntry{at: t, score: sc}
	c.mu.Unlock()
	return sc, nil
}
