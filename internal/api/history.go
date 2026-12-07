package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
)

// historyRoutes are the History page's read (E23.2) and the team and
// player history reads (E23.3), which need the offseason reader for the
// Reveals.
func (s *server) historyRoutes() {
	if s.deps.League == nil {
		return
	}
	s.handle("GET /api/v1/history", s.getHistory)
	if s.deps.Offseason == nil {
		return
	}
	s.handle("GET /api/v1/teams/{id}/history", s.getTeamHistory)
	s.handle("GET /api/v1/players/{id}/history", s.getPlayerHistory)
}

// getHistory is the History page (E23.2): the audited seasons' champions,
// every team's honours, the records and the Hopper's resets. It changes
// only at an Audit or a Reveal.
func (s *server) getHistory(w http.ResponseWriter, r *http.Request) {
	v, err := s.deps.League.History(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 300)
	httpx.WriteJSON(w, http.StatusOK, dto.NewHistory(v))
}

// revealedSeason is a season whose Reveal has run, in its public form.
type revealedSeason struct {
	id     string
	number int
	reveal *dto.RevealDTO
}

// revealedSeasons reads every season's published Reveal, newest first.
func (s *server) revealedSeasons(ctx context.Context) ([]revealedSeason, error) {
	ss, err := s.deps.League.Seasons(ctx)
	if err != nil {
		return nil, err
	}
	var out []revealedSeason
	for _, si := range ss {
		rv, err := s.deps.Offseason.OffseasonReveal(ctx, si.ID)
		if err != nil {
			return nil, err
		}
		if rv == nil {
			continue
		}
		names, err := s.deps.Offseason.PlayerNames(ctx, dto.RevealPlayerIDs(rv))
		if err != nil {
			return nil, err
		}
		n := 0
		if si.Number != nil {
			n = *si.Number
		}
		out = append(out, revealedSeason{id: si.ID, number: n, reveal: dto.NewRevealDTO(rv, names)})
	}
	// Newest first by number (Seasons orders by start time).
	slices.SortStableFunc(out, func(a, b revealedSeason) int { return b.number - a.number })
	return out, nil
}

// getTeamHistory is GET /teams/{id}/history: the team's part of every
// Reveal, newest first, with its final record that season.
func (s *server) getTeamHistory(w http.ResponseWriter, r *http.Request) {
	team := r.PathValue("id")
	honours, err := s.deps.League.TeamHonours(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if _, ok := honours[team]; !ok {
		httpx.WriteError(w, r, httpx.NotFound("team %s not found", team))
		return
	}
	seasons, err := s.revealedSeasons(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.TeamHistory{Seasons: []dto.TeamHistorySeason{}}
	for _, rs := range seasons {
		e, ok := dto.TeamHistoryEntry(rs.id, rs.number, rs.reveal, team)
		if !ok {
			continue
		}
		results, err := s.deps.League.SeasonResults(r.Context(), rs.id)
		if err != nil {
			httpx.WriteError(w, r, fmt.Errorf("api: results of %s: %w", rs.id, err))
			return
		}
		for _, res := range results {
			if res.TeamID == team {
				e.W, e.L, e.Champion = res.W, res.L, res.Champion
			}
		}
		out.Seasons = append(out.Seasons, e)
	}
	s.cached(w, 300)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// getPlayerHistory is GET /players/{id}/history: every Reveal change and
// gear move that named the player, oldest first. Hopper trips are on
// GET /players/{id} (hopper).
func (s *server) getPlayerHistory(w http.ResponseWriter, r *http.Request) {
	player := r.PathValue("id")
	names, err := s.deps.Offseason.PlayerNames(r.Context(), []string{player})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if _, ok := names[player]; !ok {
		httpx.WriteError(w, r, httpx.NotFound("player %s not found", player))
		return
	}
	seasons, err := s.revealedSeasons(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.PlayerHistory{Changes: []dto.PlayerHistoryChange{}, Gear: []dto.PlayerHistoryGear{}}
	for _, rs := range slices.Backward(seasons) {
		dto.PlayerHistoryOf(&out, rs.id, rs.number, rs.reveal, player)
	}
	s.cached(w, 300)
	httpx.WriteJSON(w, http.StatusOK, out)
}
