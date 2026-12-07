package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	_ "baseball-sim/internal/offseason/items"
	"baseball-sim/internal/offseason/weekend"
	"baseball-sim/internal/store/storetest"
)

// audit closes the league env's season (its scheduled game aborted) and
// runs the Audit on it.
func (e *leagueEnv) audit(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	root := storetest.Root(t)
	if _, err := e.st.WriteDB().Exec(`UPDATE games SET status = 'aborted' WHERE status = 'scheduled'`); err != nil {
		t.Fatal(err)
	}
	sky, err := league.LoadSkyColors(os.DirFS(filepath.Join(root, "content")))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	if err := league.CloseSeason(ctx, league.CloseDeps{Store: e.st, Sky: sky, Now: func() time.Time { return at }}, storetest.Season); err != nil {
		t.Fatal(err)
	}
	cats, err := offseason.LoadCategories(os.DirFS(filepath.Join(root, "content", "categories")))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := offseason.LoadItems(os.DirFS(filepath.Join(root, "content", "items")))
	if err != nil {
		t.Fatal(err)
	}
	items, _ := offseason.NewRegistry(cat)
	abs, _ := abilities.NewRegistry(nil)
	w, _ := ratings.ParseWeights(configfiles.RatingsYAML)
	a := &weekend.Auditor{Store: e.st, Categories: cats, Items: items, Abilities: abs, Weights: w,
		RosterSeason: storetest.Season, Now: func() time.Time { return at }}
	if err := a.Run(ctx, storetest.Season); err != nil {
		t.Fatal(err)
	}
	e.revealer = &weekend.Revealer{Store: e.st, Items: items, Abilities: abs, Weights: w, RosterSeason: storetest.Season,
		Now: func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }}
}

func TestOffseasonEndpoint(t *testing.T) {
	e := newLeagueEnv(t)
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Offseason: e.st, Config: config.Config{AdminToken: adminToken}})
	path := "/api/v1/seasons/" + storetest.Season + "/offseason"

	before := raw(t, e, path)
	if got := keys(before); got != "audit,reveal,season" || before["audit"] != nil || before["reveal"] != nil {
		t.Fatalf("before the Audit: %v", before)
	}
	if got := keys(before["season"].(map[string]any)); got != "id,number" {
		t.Errorf("season keys %s", got)
	}
	if rec := e.get("/api/v1/seasons/nope/offseason"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown season: %d", rec.Code)
	}

	e.audit(t)
	rec := e.get(path)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "max-age=60") {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	got := raw(t, e, path)
	audit := got["audit"].(map[string]any)
	if k := keys(audit); k != "categories,publishedAt,results,teams,verdicts" {
		t.Errorf("audit keys %s", k)
	}
	if audit["publishedAt"] != "2026-12-19T00:00:00Z" || len(audit["verdicts"].([]any)) != 0 {
		t.Errorf("audit %v", audit)
	}
	results := audit["results"].(map[string]any)
	if k := keys(results); k != "champion,last,runnerUp" {
		t.Errorf("results keys %s", k)
	}
	champ := results["champion"].(map[string]any)
	if k := keys(champ); k != "crowns,l,team,w" || champ["crowns"].(float64) != 1 {
		t.Errorf("champion %v", champ)
	}
	if k := keys(champ["team"].(map[string]any)); k != "abbrev,city,colors,id,name" {
		t.Errorf("team keys %s", k)
	}
	cats := audit["categories"].([]any)
	if len(cats) < offseason.KnownForSize {
		t.Fatalf("%d categories", len(cats))
	}
	sawPlayer := false
	for _, c := range cats {
		cm := c.(map[string]any)
		if k := keys(cm); k != "awardName,id,kind,label,scope,value,winner" {
			t.Errorf("category keys %s", k)
		}
		win := cm["winner"].(map[string]any)
		if cm["scope"] == "player" {
			sawPlayer = true
			if k := keys(win); k != "player,team" || keys(win["player"].(map[string]any)) != "displayName,firstName,id,lastName" {
				t.Errorf("player winner %v", win)
			}
		} else if k := keys(win); k != "team" {
			t.Errorf("team winner %v", win)
		}
	}
	_ = sawPlayer // depends on the draw
	teams := audit["teams"].([]any)
	if len(teams) != 4 {
		t.Fatalf("%d teams", len(teams))
	}
	for i, tm := range teams {
		tmm := tm.(map[string]any)
		if k := keys(tmm); k != "candidates,crowns,knownFor,rank,team" || tmm["rank"].(float64) != float64(i+1) {
			t.Errorf("team %d: %v", i, tmm)
		}
		kf := tmm["knownFor"].([]any)
		if len(kf) != 3 || keys(kf[0].(map[string]any)) != "categoryId,label,rank" {
			t.Errorf("known for %v", kf)
		}
		cands := tmm["candidates"].([]any)
		if len(cands) == 0 || keys(cands[0].(map[string]any)) != "categoryId,description,itemId,name,slot" {
			t.Errorf("candidates %v", cands)
		}
	}
	// Never served: lore, tags, targets, rank lists or attribute values.
	for _, bad := range []string{"faction", "origin", "tags", "targets", "ranks", "Horsehide", "Synthexa", `"players"`} {
		if strings.Contains(body, bad) {
			t.Errorf("the response has %q", bad)
		}
	}
	for _, d := range domain.AllAttrs() {
		if strings.Contains(body, `"`+d.Key+`":`) {
			t.Errorf("the response has the attribute key %s", d.Key)
		}
	}
}

func TestOffseasonRevealEndpoint(t *testing.T) {
	e := newLeagueEnv(t)
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Offseason: e.st, Config: config.Config{AdminToken: adminToken}})
	path := "/api/v1/seasons/" + storetest.Season + "/offseason"
	e.audit(t)
	if got := raw(t, e, path); got["audit"] == nil || got["reveal"] != nil {
		t.Fatalf("after the Audit, before the Reveal: reveal %v", got["reveal"])
	}
	if err := e.revealer.Run(context.Background(), storetest.Season); err != nil {
		t.Fatal(err)
	}
	rec := e.get(path)
	body := rec.Body.String()
	got := raw(t, e, path)
	rev := got["reveal"].(map[string]any)
	if k := keys(rev); k != "hopper,publishedAt,sky,teams" || rev["publishedAt"] != "2026-12-20T12:00:00Z" || rev["hopper"] != nil {
		t.Fatalf("reveal %v", rev)
	}
	if k := keys(rev["sky"].(map[string]any)); k != "color,name" {
		t.Errorf("sky keys %s", k)
	}
	teams := rev["teams"].([]any)
	if len(teams) != 4 {
		t.Fatalf("%d teams", len(teams))
	}
	for i, tm := range teams {
		tmm := tm.(map[string]any)
		if k := keys(tmm); k != "gear,item,rank,settlement,team,teamAbility" || tmm["rank"].(float64) != float64(4-i) ||
			tmm["settlement"] != nil || tmm["teamAbility"] != nil || len(tmm["gear"].([]any)) != 0 {
			t.Errorf("team %d: %v", i, tmm)
		}
		item := tmm["item"].(map[string]any)
		k := keys(item)
		if k != "changes,description,drawnFrom,itemId,name" && k != "changes,description,drawnFrom,fallbackFrom,itemId,name" {
			t.Errorf("item keys %s", k)
		}
		if len(item["drawnFrom"].([]any)) != 3 || len(item["changes"].([]any)) == 0 {
			t.Errorf("item %v", item)
		}
		for _, ch := range item["changes"].([]any) {
			chm := ch.(map[string]any)
			switch chm["kind"] {
			case "attribute":
				if k := keys(chm); k != "delta,kind,label,player" || chm["delta"].(float64) == 0 {
					t.Errorf("attribute change %v", chm)
				}
			case "none", "lineup", "ability", "forget", "pitch", "bats", "position":
				// Later items' kinds (E19.3, E19.4): a label, never a raw value.
				if chm["label"] == "" || (chm["kind"] != "pitch" && chm["delta"] != nil) {
					t.Errorf("%v change %v", chm["kind"], chm)
				}
			default:
				t.Errorf("unexpected change kind %v", chm["kind"])
			}
		}
	}
	// The deltas match the ledger; its values are never served.
	ledger, err := e.st.OffseasonReveal(context.Background(), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	for i, tv := range ledger.Teams {
		var want []float64
		for _, c := range tv.Changes {
			for _, d := range domain.AllAttrs() {
				if a, ok := c.After.Attrs[d.Key]; ok && a != c.Before.Attrs[d.Key] {
					want = append(want, float64(a-c.Before.Attrs[d.Key]))
				}
			}
		}
		var deltas []float64
		for _, ch := range teams[i].(map[string]any)["item"].(map[string]any)["changes"].([]any) {
			if d, ok := ch.(map[string]any)["delta"].(float64); ok && ch.(map[string]any)["kind"] == "attribute" {
				deltas = append(deltas, d)
			}
		}
		if fmt.Sprint(deltas) != fmt.Sprint(want) {
			t.Errorf("team %d: deltas %v, ledger %v", i, deltas, want)
		}
	}
	for _, bad := range []string{"faction", "origin", "targets", `"before"`, `"after"`, `"attrs"`, `"visible"`, "Horsehide"} {
		if strings.Contains(body, bad) {
			t.Errorf("the response has %q", bad)
		}
	}
	for _, d := range domain.AllAttrs() {
		if strings.Contains(body, `"`+d.Key+`":`) {
			t.Errorf("the response has the attribute key %s", d.Key)
		}
	}
}

// Verdicts in the Audit and Settlements in the Reveal (E21.2): teams 0
// and 1 sue each other, so do 2 and 3; each pair played once, so one of
// each pair is upheld and gets a Settlement.
func TestOffseasonSettlementsEndpoint(t *testing.T) {
	e := newLeagueEnv(t)
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Offseason: e.st, Config: config.Config{AdminToken: adminToken}})
	path := "/api/v1/seasons/" + storetest.Season + "/offseason"
	stakes := map[string]string{}
	for i, p := range [][2]int{{0, 1}, {1, 0}, {2, 3}, {3, 2}} {
		s := []string{"the good stapler", "the corner office", "naming rights to Tuesday", "the parking space"}[i]
		stakes[e.teams[p[0]]] = s
		if _, err := e.st.WriteDB().Exec(`INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index) VALUES (?, ?, ?, ?, ?)`,
			storetest.Season, e.teams[p[0]], e.teams[p[1]], s, i); err != nil {
			t.Fatal(err)
		}
	}
	e.audit(t)
	audit := raw(t, e, path)["audit"].(map[string]any)
	verdicts := audit["verdicts"].([]any)
	if len(verdicts) != 4 {
		t.Fatalf("%d verdicts", len(verdicts))
	}
	upheld := map[string]string{} // plaintiff -> defendant
	for _, v := range verdicts {
		vm := v.(map[string]any)
		if k := keys(vm); k != "defendant,plaintiff,series,stakes,verdict" {
			t.Errorf("verdict keys %s", k)
		}
		if k := keys(vm["series"].(map[string]any)); k != "defendantWins,plaintiffWins,remaining" {
			t.Errorf("series keys %s", k)
		}
		p := vm["plaintiff"].(map[string]any)["id"].(string)
		s := vm["series"].(map[string]any)
		won := s["plaintiffWins"].(float64) > s["defendantWins"].(float64)
		if want := map[bool]string{true: "upheld", false: "dismissed"}[won]; vm["verdict"] != want || vm["stakes"] != stakes[p] {
			t.Errorf("verdict %v, want %s", vm, want)
		}
		if won {
			upheld[p] = vm["defendant"].(map[string]any)["id"].(string)
		}
	}
	if len(upheld) != 2 {
		t.Fatalf("upheld %v, want one per pair", upheld)
	}
	gr := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/grievances")
	for _, g := range gr["grievances"].([]any) {
		if g.(map[string]any)["verdict"] == nil {
			t.Errorf("a grievance without its verdict: %v", g)
		}
	}

	if err := e.revealer.Run(context.Background(), storetest.Season); err != nil {
		t.Fatal(err)
	}
	rec := e.get(path)
	rev := raw(t, e, path)["reveal"].(map[string]any)
	for _, tm := range rev["teams"].([]any) {
		tmm := tm.(map[string]any)
		id := tmm["team"].(map[string]any)["id"].(string)
		def, won := upheld[id]
		if !won {
			if tmm["settlement"] != nil {
				t.Errorf("%s lost but got %v", id, tmm["settlement"])
			}
			continue
		}
		s, ok := tmm["settlement"].(map[string]any)
		if !ok {
			t.Errorf("%s won but has no settlement", id)
			continue
		}
		if k := keys(s); k != "changes,defendant,description,itemId,name,stakes" {
			t.Errorf("settlement keys %s", k)
		}
		if s["stakes"] != stakes[id] || s["defendant"].(map[string]any)["id"] != def || s["name"] == "" {
			t.Errorf("%s's settlement %v", id, s)
		}
		for _, ch := range s["changes"].([]any) {
			if ch.(map[string]any)["label"] == "" {
				t.Errorf("a change without a label: %v", ch)
			}
		}
	}
	for _, bad := range []string{"faction", "origin", "Litigrate", "targets", `"before"`, `"after"`} {
		if strings.Contains(rec.Body.String(), bad) {
			t.Errorf("the response has %q", bad)
		}
	}
}
