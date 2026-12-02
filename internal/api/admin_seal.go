package api

import (
	"context"
	"net/http"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/config"
	"baseball-sim/internal/store"
)

// SealAdmin seals and unseals a season's stats (*store.Store; fakes in
// tests): the admin's dev-only toggle for checking the sealed pages.
type SealAdmin interface {
	SetStatsSealed(ctx context.Context, season string, sealed bool) error
}

var _ SealAdmin = (*store.Store)(nil)

// sealState is GET and PUT /admin/seasons/{id}/seal: whether the season's
// stats are sealed (E17.1), the planned Audit, and whether this server
// lets the admin toggle it (APP_ENV=dev only).
type sealState struct {
	Season      string  `json:"season"`
	StatsSealed bool    `json:"statsSealed"`
	UnsealsAt   *string `json:"unsealsAt,omitempty"`
	CanToggle   bool    `json:"canToggle"`
}

// sealRoutes are the dev seal toggle. The state is readable in every
// environment; changing it is dev only, because unsealing early shows the
// weekend's numbers before the Audit.
func (s *server) sealRoutes() {
	if s.deps.Seals == nil || s.deps.League == nil {
		return
	}
	s.admin("GET /api/v1/admin/seasons/{id}/seal", s.getSeal)
	s.admin("PUT /api/v1/admin/seasons/{id}/seal", s.putSeal)
}

func (s *server) sealOf(r *http.Request) (sealState, error) {
	si, err := s.deps.League.Season(r.Context(), r.PathValue("id"))
	if err != nil {
		return sealState{}, leagueErr(err)
	}
	return sealState{Season: si.ID, StatsSealed: si.StatsSealed, UnsealsAt: si.UnsealsAt,
		CanToggle: s.deps.Config.Env == config.EnvDev}, nil
}

func (s *server) getSeal(w http.ResponseWriter, r *http.Request) {
	st, err := s.sealOf(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (s *server) putSeal(w http.ResponseWriter, r *http.Request) {
	if s.deps.Config.Env != config.EnvDev {
		httpx.WriteError(w, r, httpx.Errorf(http.StatusForbidden, "dev_only", "sealing and unsealing stats is for APP_ENV=dev only"))
		return
	}
	var body struct {
		Sealed *bool `json:"sealed"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if body.Sealed == nil {
		httpx.WriteError(w, r, httpx.BadRequest("request body: sealed (true or false) is required"))
		return
	}
	if err := s.deps.Seals.SetStatsSealed(r.Context(), r.PathValue("id"), *body.Sealed); err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	st, err := s.sealOf(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.log.Info("admin: season stats seal set", "season", st.Season, "sealed", st.StatsSealed)
	httpx.WriteJSON(w, http.StatusOK, st)
}
