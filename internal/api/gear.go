package api

import (
	"context"
	"net/http"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/store"
)

// GearReader serves the gear reads (E20.3): a player's pieces, one piece
// and its history, and the Lost & Found.
type GearReader interface {
	PlayerGearViews(ctx context.Context, player string) ([]store.GearView, error)
	GearView(ctx context.Context, serial string) (store.GearView, error)
	LostAndFoundViews(ctx context.Context, limit, offset int) ([]store.GearView, int, error)
}

var _ GearReader = (*store.Store)(nil)

func (s *server) gearRoutes() {
	if s.deps.Gear == nil {
		return
	}
	// Registered before {serial}: the more specific pattern wins anyway,
	// but it reads better.
	s.handle("GET /api/v1/gear/lost-and-found", s.getLostAndFound)
	s.handle("GET /api/v1/gear/{serial}", s.getGear)
}

// getGear is a piece and its history; a melted piece shows its last state.
func (s *server) getGear(w http.ResponseWriter, r *http.Request) {
	v, err := s.deps.Gear.GearView(r.Context(), r.PathValue("serial"))
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	s.cached(w, 60) // gear only changes during the Reveal
	httpx.WriteJSON(w, http.StatusOK, dto.NewGearPage(v))
}

// getLostAndFound is a page of the Lost & Found, by serial.
func (s *server) getLostAndFound(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := httpx.ParseLimitOffset(r, 50, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	vs, total, err := s.deps.Gear.LostAndFoundViews(r.Context(), limit, offset)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	page := dto.Page[dto.GearDTO]{Items: []dto.GearDTO{}, Limit: limit, Offset: offset, Total: total}
	for _, v := range vs {
		page.Items = append(page.Items, dto.NewGearDTO(v))
	}
	s.cached(w, 60)
	httpx.WriteJSON(w, http.StatusOK, page)
}

// playerGear is a player's pieces for PlayerDetail.gear (always an
// array); without a gear reader, none.
func (s *server) playerGear(ctx context.Context, id string) ([]dto.GearDTO, error) {
	out := []dto.GearDTO{}
	if s.deps.Gear == nil {
		return out, nil
	}
	vs, err := s.deps.Gear.PlayerGearViews(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		out = append(out, dto.NewGearDTO(v))
	}
	return out, nil
}
