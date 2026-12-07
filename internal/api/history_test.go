package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baseball-sim/internal/config"
	"baseball-sim/internal/store/storetest"
)

// E23.3: crowns, titles and the all-time record; the season's sky; the
// team and player history reads.
func TestHistoryEndpoints(t *testing.T) {
	e := newLeagueEnv(t)
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Offseason: e.st, Config: config.Config{AdminToken: adminToken}})

	// Before anything has closed: no crowns, no titles, no all-time record,
	// and an empty history.
	tm := raw(t, e, "/api/v1/teams/"+e.teams[0])
	if tm["crowns"].(float64) != 0 || tm["titles"].(float64) != 0 {
		t.Errorf("crowns %v titles %v", tm["crowns"], tm["titles"])
	}
	if at := tm["allTime"].(map[string]any); keys(at) != "l,pct,seasons,w" || at["seasons"].(float64) != 0 || at["pct"] != ".000" {
		t.Errorf("all-time %v", at)
	}
	if h := raw(t, e, "/api/v1/teams/"+e.teams[0]+"/history"); len(h["seasons"].([]any)) != 0 {
		t.Errorf("history before any Reveal: %v", h)
	}

	e.audit(t)
	if err := e.revealer.Run(context.Background(), storetest.Season); err != nil {
		t.Fatal(err)
	}
	off := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/offseason")
	champ := off["audit"].(map[string]any)["results"].(map[string]any)["champion"].(map[string]any)
	champID := champ["team"].(map[string]any)["id"].(string)

	// The champion's crowns and title, on the team page and the standings.
	tm = raw(t, e, "/api/v1/teams/"+champID)
	at := tm["allTime"].(map[string]any)
	if tm["crowns"].(float64) != 1 || tm["titles"].(float64) != 1 || at["seasons"].(float64) != 1 ||
		at["w"] != champ["w"] || at["l"] != champ["l"] {
		t.Errorf("champion: crowns %v titles %v all-time %v (close %v)", tm["crowns"], tm["titles"], at, champ)
	}
	st := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	found := false
	for _, l := range st["leagues"].([]any) {
		for _, d := range l.(map[string]any)["divisions"].([]any) {
			for _, row := range d.(map[string]any)["teams"].([]any) {
				r := row.(map[string]any)
				want := 0.0
				if r["team"].(map[string]any)["id"] == champID {
					want, found = 1, true
				}
				if r["crowns"].(float64) != want {
					t.Errorf("standings crowns %v", r)
				}
			}
		}
	}
	if !found {
		t.Error("the champion isn't in the standings")
	}

	// The team's history: one season, as the Reveal says it.
	path := "/api/v1/teams/" + champID + "/history"
	rec := e.get(path)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	h := raw(t, e, path)
	if keys(h) != "seasons" || len(h["seasons"].([]any)) != 1 {
		t.Fatalf("history %v", h)
	}
	s := h["seasons"].([]any)[0].(map[string]any)
	delete(s, "hopper") // only a Hopper reset
	if k := keys(s); k != "champion,gear,item,l,number,rank,seasonId,settlement,teamAbility,w" {
		t.Errorf("history season keys %s", k)
	}
	if s["seasonId"] != storetest.Season || s["rank"].(float64) != 1 || s["champion"] != true || s["w"] != champ["w"] {
		t.Errorf("history season %v", s)
	}
	var revealed map[string]any
	for _, rt := range off["reveal"].(map[string]any)["teams"].([]any) {
		if rt.(map[string]any)["team"].(map[string]any)["id"] == champID {
			revealed = rt.(map[string]any)
		}
	}
	if keys(s["item"].(map[string]any)) != keys(revealed["item"].(map[string]any)) {
		t.Errorf("history item %v, reveal %v", s["item"], revealed["item"])
	}
	if rec := e.get("/api/v1/teams/nope/history"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown team: %d", rec.Code)
	}

	// A player a change names: their history has it, oldest first.
	var player, label string
	for _, rt := range off["reveal"].(map[string]any)["teams"].([]any) {
		item, _ := rt.(map[string]any)["item"].(map[string]any)
		if item == nil {
			continue
		}
		for _, c := range item["changes"].([]any) {
			if p, ok := c.(map[string]any)["player"].(map[string]any); ok && player == "" {
				player, label = p["id"].(string), c.(map[string]any)["label"].(string)
			}
		}
	}
	if player == "" {
		t.Fatal("no change names a player")
	}
	ph := raw(t, e, "/api/v1/players/"+player+"/history")
	if keys(ph) != "changes,gear" {
		t.Errorf("player history keys %s", keys(ph))
	}
	changes := ph["changes"].([]any)
	if len(changes) == 0 {
		t.Fatalf("player history %v", ph)
	}
	c0 := changes[0].(map[string]any)
	if k := keys(c0); k != "change,itemId,itemName,seasonId,seasonNumber,team" || c0["change"].(map[string]any)["label"] != label {
		t.Errorf("player change %v", c0)
	}
	if rec := e.get("/api/v1/players/nope/history"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown player: %d", rec.Code)
	}

	// Never a hidden value, a faction or an origin.
	for _, p := range []string{path, "/api/v1/players/" + player + "/history"} {
		body := e.get(p).Body.String()
		for _, k := range []string{`"attrs"`, `"before"`, `"after"`, `"targets"`, "faction", "origin"} {
			if strings.Contains(body, k) {
				t.Errorf("%s holds %s", p, k)
			}
		}
	}

	// The next season's sky is the one the close chose.
	if _, err := e.st.WriteDB().Exec(`INSERT INTO seasons (id, name, status, starts_at, previous_season_id) VALUES ('S-next', 'Next', 'scheduled', '2099-01-04T00:00:00Z', ?)`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	sky := off["reveal"].(map[string]any)["sky"].(map[string]any)
	next := raw(t, e, "/api/v1/seasons/S-next")
	if got, ok := next["sky"].(map[string]any); !ok || got["name"] != sky["name"] || got["color"] != sky["color"] || keys(got) != "color,name" {
		t.Errorf("next season's sky %v, the close chose %v", next["sky"], sky)
	}
	for _, se := range raw(t, e, "/api/v1/seasons")["seasons"].([]any) {
		m := se.(map[string]any)
		if _, has := m["sky"]; has != (m["id"] == "S-next") {
			t.Errorf("season %v: sky %v", m["id"], m["sky"])
		}
	}
}

// E23.2: GET /history, its exact keys and cache; nothing before the
// Audit, one season after it.
func TestHistoryPageEndpoint(t *testing.T) {
	e := newLeagueEnv(t)
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Offseason: e.st, Config: config.Config{AdminToken: adminToken}})

	rec := e.get("/api/v1/history")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	h := raw(t, e, "/api/v1/history")
	if keys(h) != "hopper,records,seasons,teams" || len(h["seasons"].([]any)) != 0 || len(h["records"].([]any)) != 0 {
		t.Fatalf("empty history %v", h)
	}
	if hk := keys(h["hopper"].(map[string]any)); hk != "poolCount,resets" {
		t.Errorf("hopper keys %s", hk)
	}
	if n := len(h["teams"].([]any)); n != len(e.teams) {
		t.Errorf("%d teams, want every team (%d)", n, len(e.teams))
	}

	e.audit(t)
	if err := e.revealer.Run(context.Background(), storetest.Season); err != nil {
		t.Fatal(err)
	}
	h = raw(t, e, "/api/v1/history")
	seasons := h["seasons"].([]any)
	if len(seasons) != 1 {
		t.Fatalf("seasons %v", seasons)
	}
	s := seasons[0].(map[string]any)
	delete(s, "sky")    // once the champion chose one
	delete(s, "hopper") // only when the Reveal Hoppered a team
	if k := keys(s); k != "champion,championCrowns,id,last,name,number,runnerUp" {
		t.Errorf("season keys %s", k)
	}
	if k := keys(s["champion"].(map[string]any)); k != "l,team,w" {
		t.Errorf("place keys %s", k)
	}
	tm := h["teams"].([]any)[0].(map[string]any)
	if k := keys(tm); k != "crowns,hoppered,l,lastPlaces,pct,seasons,team,titles,w" {
		t.Errorf("team keys %s", k)
	}
	records := h["records"].([]any)
	var ids []string
	for _, r := range records {
		m := r.(map[string]any)
		delete(m, "seasonNumber") // single-season records only (and 0 for a numberless season)
		if k := keys(m); k != "id,label,team,value" {
			t.Errorf("record keys %s", k)
		}
		ids = append(ids, m["id"].(string))
	}
	if got := strings.Join(ids, ","); got != "best_season,worst_season,most_titles,most_last_places,most_runs,fewest_runs_allowed,biggest_margin" {
		t.Errorf("records %s", got)
	}
	if body := e.get("/api/v1/history").Body.String(); strings.Contains(body, "faction") || strings.Contains(body, "origin") || strings.Contains(body, "attrs") {
		t.Errorf("hidden data in %s", body)
	}
}
