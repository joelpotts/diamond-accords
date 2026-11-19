package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListTeams(t *testing.T) {
	e := newGamesEnv(t)
	h := New(Deps{Logger: discardLogger(), Teams: e.st})
	rec := httpGet(h, "/api/v1/teams")
	got := decode[teamsResponse](t, rec)
	if len(got.Teams) != len(e.teams) {
		t.Fatalf("%d teams, want %d", len(got.Teams), len(e.teams))
	}
	for _, tm := range got.Teams {
		if tm.ID == "" || tm.Abbrev == "" || tm.City == "" || tm.Colors[0] == "" || tm.League == "" || tm.Division == "" {
			t.Fatalf("team %+v", tm)
		}
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Fatalf("Cache-Control %q", cc)
	}
	// No route without a lister.
	if rec := httpGet(New(Deps{Logger: discardLogger()}), "/api/v1/teams"); rec.Code != http.StatusNotFound {
		t.Fatalf("without Teams: %d", rec.Code)
	}
}

func httpGet(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}
