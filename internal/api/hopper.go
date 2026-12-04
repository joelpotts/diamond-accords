package api

import (
	"context"
	"net/http"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/store"
)

// HopperReader serves the Hopper's reads (E22.1): the pool and the resets,
// and a player's trips into and out of the pool.
type HopperReader interface {
	HopperPage(ctx context.Context) (store.HopperPage, error)
	PlayerHopper(ctx context.Context, player string) (*store.PlayerHopper, error)
	PlayerNames(ctx context.Context, ids []string) (map[string]store.PlayerName, error)
}

var _ HopperReader = (*store.Store)(nil)

func (s *server) hopperRoutes() {
	if s.deps.Hopper == nil {
		return
	}
	s.handle("GET /api/v1/hopper", s.getHopper)
}

// getHopper is the pool (visible ratings only) and every reset, newest
// first. Never hopper.returnChance.
func (s *server) getHopper(w http.ResponseWriter, r *http.Request) {
	page, err := s.deps.Hopper.HopperPage(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	names, err := s.deps.Hopper.PlayerNames(r.Context(), dto.HopperPlayerIDs(page.Resets...))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 60) // changes only at a Reveal
	httpx.WriteJSON(w, http.StatusOK, dto.NewHopperDTO(page, names))
}

// playerHopper is a player's Hopper history for PlayerDetail, nil without a
// reader or for a player never in the pool.
func (s *server) playerHopper(ctx context.Context, id string) (*dto.PlayerHopperDTO, error) {
	if s.deps.Hopper == nil {
		return nil, nil
	}
	h, err := s.deps.Hopper.PlayerHopper(ctx, id)
	if err != nil {
		return nil, err
	}
	return dto.NewPlayerHopperDTO(h), nil
}
