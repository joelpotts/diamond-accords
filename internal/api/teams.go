package api

import (
	"context"
	"net/http"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/store"
)

// TeamLister lists teams (*store.Store). GET /teams was pulled forward from
// E12.6 for the admin exhibition launcher (E7.7); with a league reader
// (Deps.League) it adds each team's record in the default season.
type TeamLister interface {
	Teams(ctx context.Context) ([]store.TeamSummary, error)
}

var _ TeamLister = (*store.Store)(nil)

type teamsResponse struct {
	Teams []dto.TeamSummary `json:"teams"`
}

func (s *server) teamRoutes() {
	if s.deps.Teams == nil {
		return
	}
	s.handle("GET /api/v1/teams", s.listTeams)
}

func (s *server) listTeams(w http.ResponseWriter, r *http.Request) {
	ts, err := s.deps.Teams.Teams(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	records := s.teamRecords(r.Context()) // the default season's, when there is a league reader (E12.6)
	out := teamsResponse{Teams: make([]dto.TeamSummary, 0, len(ts))}
	for _, t := range ts {
		sum := dto.TeamSummary{TeamRef: dto.NewTeamRef(t.TeamRef), League: t.LeagueID, Division: t.DivisionID}
		if rec, ok := records[t.ID]; ok {
			sum.Record = &rec
		}
		out.Teams = append(out.Teams, sum)
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.WriteJSON(w, http.StatusOK, out)
}
