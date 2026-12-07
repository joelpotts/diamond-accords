package api

import (
	"context"
	"net/http"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/store"
)

// OffseasonReader serves the offseason page's reads (E18.4, E19.6).
type OffseasonReader interface {
	OffseasonAudit(ctx context.Context, season string) (*store.AuditView, error)
	OffseasonReveal(ctx context.Context, season string) (*store.RevealView, error)
	PlayerNames(ctx context.Context, ids []string) (map[string]store.PlayerName, error)
}

var _ OffseasonReader = (*store.Store)(nil)

// getOffseason is GET /seasons/{id}/offseason: the Audit (null until the
// season is audited) with its Grievance verdicts (E21.2), and the Reveal
// (null until it has run).
func (s *server) getOffseason(w http.ResponseWriter, r *http.Request) {
	si, err := s.deps.League.Season(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	v, err := s.deps.Offseason.OffseasonAudit(r.Context(), si.ID)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	rv, err := s.deps.Offseason.OffseasonReveal(r.Context(), si.ID)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	var grievances []store.GrievanceRow
	if v != nil {
		if grievances, err = s.deps.League.SeasonGrievances(r.Context(), si.ID); err != nil {
			httpx.WriteError(w, r, leagueErr(err))
			return
		}
	}
	ids := dto.RevealPlayerIDs(rv)
	if v != nil {
		for _, c := range v.Categories {
			if c.WinnerPlayer != "" {
				ids = append(ids, c.WinnerPlayer)
			}
		}
	}
	names, err := s.deps.Offseason.PlayerNames(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 60)
	httpx.WriteJSON(w, http.StatusOK, dto.NewOffseasonDTO(si, v, rv, grievances, names))
}
