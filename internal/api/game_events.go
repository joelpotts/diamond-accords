package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/store"
)

// Event log paging (E6.5).
const (
	eventsDefaultLimit = 200
	eventsMaxLimit     = 1000
)

// eventsPage is GET /games/{id}/events.
type eventsPage struct {
	GameID string            `json:"gameId"`
	Events []events.Envelope `json:"events"`
	// NextAfter is the last seq returned (pass it as ?after= for the next
	// page); null when the page is empty.
	NextAfter  *int64 `json:"nextAfter"`
	HasMore    bool   `json:"hasMore"`
	GameStatus string `json:"gameStatus"`
}

// gameEvents is GET /api/v1/games/{id}/events?after=&limit=&inning=: the
// stored log, a page at a time, cursor-based on seq. Each event is the
// envelope exactly as the game stream sends it (the same encoder).
func (s *server) gameEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	after, err := intParam(q.Get("after"), "after", 0, 0, -1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	limit, err := intParam(q.Get("limit"), "limit", eventsDefaultLimit, 1, eventsMaxLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	inning, err := intParam(q.Get("inning"), "inning", 0, 1, -1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	g, ok := s.game(w, r)
	if !ok {
		return
	}
	gr := s.deps.GameReader
	if inning > 0 {
		first, err := gr.FirstSeqOfInning(ctx, g.ID, int(inning))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if first == 0 { // not reached: start after the last event (an empty page)
			if first, err = gr.LastSeq(ctx, g.ID); err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			first++
		}
		after = first - 1
	}
	evs, err := gr.ListEventsAfter(ctx, g.ID, after, int(limit)+1)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	page := eventsPage{GameID: g.ID, Events: evs, GameStatus: g.Status}
	if len(evs) > int(limit) {
		page.Events, page.HasMore = evs[:limit], true
	}
	if page.Events == nil {
		page.Events = []events.Envelope{}
	}
	if n := len(page.Events); n > 0 {
		last := page.Events[n-1].Seq
		page.NextAfter = &last
	}
	if g.Status != store.StatusFinal {
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, page)
		return
	}
	// A final game's log never changes: any page is immutable.
	etag := fmt.Sprintf(`W/"%s-%d-%d-%d"`, g.ID, after, limit, len(page.Events))
	h := w.Header()
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body, err := json.Marshal(page)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

// intParam parses an optional integer query parameter: def when absent,
// else it must be a whole number from lo to hi (hi < 0: no maximum).
func intParam(v, name string, def, lo, hi int64) (int64, error) {
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < lo || (hi >= 0 && n > hi) {
		if hi >= 0 {
			return 0, httpx.BadRequest("%s %q: want a whole number from %d to %d", name, v, lo, hi)
		}
		return 0, httpx.BadRequest("%s %q: want a whole number of at least %d", name, v, lo)
	}
	return n, nil
}
