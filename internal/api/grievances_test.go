package api

import (
	"context"
	"testing"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/store/storetest"
)

// fileGrievances files a Grievance for every env team: 0 v 3, 3 v 2, 1 v 0,
// 2 v 1. The env played 0-1, 2-3, 0-2 and 1-3, and 0-3 is still scheduled.
func (e *leagueEnv) fileGrievances(t *testing.T) {
	t.Helper()
	for i, p := range [][2]int{{0, 3}, {3, 2}, {1, 0}, {2, 1}} {
		if _, err := e.st.WriteDB().Exec(`INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index) VALUES (?, ?, ?, ?, ?)`,
			storetest.Season, e.teams[p[0]], e.teams[p[1]], "the good extension cord", i); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGrievancesEndpoint(t *testing.T) {
	e := newLeagueEnv(t)
	path := "/api/v1/seasons/" + storetest.Season + "/grievances"
	// None filed: an empty list.
	if got := getJSON[dto.Grievances](t, e, path); got.Season != storetest.Season || got.Grievances == nil || len(got.Grievances) != 0 {
		t.Errorf("no grievances: %+v", got)
	}
	e.fileGrievances(t)
	recs, err := e.st.HeadToHead(context.Background(), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	wins := map[[2]string]int{}
	for _, r := range recs {
		wins[[2]string{r.TeamID, r.OpponentID}] = r.W
	}
	got := getJSON[dto.Grievances](t, e, path)
	if len(got.Grievances) != 4 {
		t.Fatalf("%d grievances", len(got.Grievances))
	}
	series := map[string]dto.GrievanceSeries{}
	for _, g := range got.Grievances {
		p, d := g.Plaintiff.ID, g.Defendant.ID
		if g.Series.PlaintiffWins != wins[[2]string{p, d}] || g.Series.DefendantWins != wins[[2]string{d, p}] || g.Verdict != nil || g.Stakes == "" {
			t.Errorf("%s v %s: %+v, head-to-head %d-%d", p, d, g, wins[[2]string{p, d}], wins[[2]string{d, p}])
		}
		// Only 0 v 3 has a game left.
		if want := map[bool]int{true: 1}[p == e.teams[0] && d == e.teams[3]]; g.Series.Remaining != want {
			t.Errorf("%s v %s: %d remaining, want %d", p, d, g.Series.Remaining, want)
		}
		series[p] = g.Series
	}
	if s := series[e.teams[1]]; s.PlaintiffWins+s.DefendantWins != 1 {
		t.Errorf("1 v 0 played once: %+v", s)
	}
	// Exact keys.
	r := raw(t, e, path)
	g := r["grievances"].([]any)[0].(map[string]any)
	if k := keys(g); k != "defendant,plaintiff,series,stakes,verdict" {
		t.Errorf("grievance keys %s", k)
	}
	if k := keys(g["series"].(map[string]any)); k != "defendantWins,plaintiffWins,remaining" {
		t.Errorf("series keys %s", k)
	}
	if rec := e.get(path); rec.Header().Get("Cache-Control") != "public, max-age=15" {
		t.Errorf("cache %q", rec.Header().Get("Cache-Control"))
	}
	errCode(t, e.get("/api/v1/seasons/nope/grievances"), 404, "not_found")

	// The standings rows and the team page carry the same numbers.
	st := getJSON[dto.Standings](t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	n := 0
	for _, l := range st.Leagues {
		for _, d := range l.Divisions {
			for _, row := range d.Teams {
				if row.Grievance == nil || row.Grievance.GrievanceSeries != series[row.Team.ID] {
					t.Errorf("%s: standings grievance %+v, want %+v", row.Team.ID, row.Grievance, series[row.Team.ID])
				}
				n++
			}
		}
	}
	if n != 4 {
		t.Errorf("%d standings rows", n)
	}
	row := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/standings")["leagues"].([]any)[0].(map[string]any)["divisions"].([]any)[0].(map[string]any)["teams"].([]any)[0].(map[string]any)
	if k := keys(row["grievance"].(map[string]any)); k != "defendant,defendantWins,plaintiffWins,remaining" {
		t.Errorf("standings grievance keys %s", k)
	}
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	if gs := team.Grievances; gs == nil || gs.Filed == nil || gs.Named == nil || gs.Filed.Defendant.ID != e.teams[3] || gs.Named.Plaintiff.ID != e.teams[1] ||
		gs.Filed.Series != series[e.teams[0]] {
		t.Errorf("team grievances %+v", gs)
	}
	tm := raw(t, e, "/api/v1/teams/"+e.teams[0])
	if k := keys(tm["grievances"].(map[string]any)); k != "filed,named" {
		t.Errorf("team grievances keys %s", k)
	}
}
