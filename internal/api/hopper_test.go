package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// hopperAPIEnv is the league fixture after a Hopper reset in season 4: the
// second team's leadoff hitter went into the pool, and the first team's
// leadoff hitter came back from it (they had left the first team in season
// 2) into the second team's slot 1.
type hopperAPIEnv struct {
	*leagueEnv
	left, returned string
}

func newHopperAPIEnv(t *testing.T) *hopperAPIEnv {
	t.Helper()
	e := newLeagueEnv(t)
	ctx := context.Background()
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Hopper: e.st, Config: config.Config{AdminToken: adminToken}})
	t1, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[0]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	t2, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[1]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	left, returned := t2.Lineup[0].PlayerID, t1.Lineup[0].PlayerID
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.st.WriteDB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO seasons (id, name, config, status, number) VALUES ('S2', 'Season 2', '{}', 'completed', 2), ('S4', 'Season 4', '{}', 'completed', 4)`)
	exec(`INSERT INTO hopper_pool (player_id, left_team_id, position, entered_season, entered_at) VALUES (?, ?, ?, 4, '2026-02-01T12:00:00Z')`,
		string(left), e.teams[1], t2.Lineup[0].Position.String())
	ex := func(m map[string]any) offseason.Snapshot { return offseason.Snapshot{Extra: m} }
	at := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	err = e.st.WriteTx(ctx, func(q *db.Queries) error {
		// Season 2: the returning player left the first team.
		if err := store.InsertOffseasonChanges(ctx, q, "S2", []offseason.Change{
			{Seq: 1, RevealOrder: 5, Source: offseason.SourceHopper, TeamID: domain.TeamID(e.teams[0]), Kind: offseason.ChangeHopperOut, PlayerID: returned,
				Before: ex(map[string]any{"teamId": e.teams[0], "order": 1, "position": "LF"}), After: ex(map[string]any{"pool": true})},
		}, at); err != nil {
			return err
		}
		return store.InsertOffseasonChanges(ctx, q, "S4", []offseason.Change{
			{Seq: 1, RevealOrder: 5, Source: offseason.SourceHopper, TeamID: domain.TeamID(e.teams[1]), Kind: offseason.ChangeHopperReset,
				Before: ex(map[string]any{"crowns": 3}), After: ex(map[string]any{"crowns": 0})},
			{Seq: 2, RevealOrder: 5, Source: offseason.SourceHopper, TeamID: domain.TeamID(e.teams[1]), Kind: offseason.ChangeHopperOut, PlayerID: left,
				Before: ex(map[string]any{"teamId": e.teams[1], "order": 1, "position": t2.Lineup[0].Position.String()}), After: ex(map[string]any{"pool": true})},
			{Seq: 3, RevealOrder: 5, Source: offseason.SourceHopper, TeamID: domain.TeamID(e.teams[1]), Kind: offseason.ChangeHopperIn, PlayerID: returned,
				After: ex(map[string]any{"teamId": e.teams[1], "order": 1, "position": t2.Lineup[0].Position.String(), "source": "pool",
					"lastTeamId": e.teams[0], "lastSeasonNumber": 2})},
		}, at)
	})
	if err != nil {
		t.Fatal(err)
	}
	return &hopperAPIEnv{leagueEnv: e, left: string(left), returned: string(returned)}
}

func TestHopperEndpoint(t *testing.T) {
	e := newHopperAPIEnv(t)
	resp := e.get("/api/v1/hopper")
	if resp.Code != http.StatusOK || resp.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("%d %q", resp.Code, resp.Header().Get("Cache-Control"))
	}
	body := raw(t, e.leagueEnv, "/api/v1/hopper")
	if got := keys(body); got != "pool,resets" {
		t.Errorf("keys %s", got)
	}
	pool := body["pool"].(map[string]any)
	if pool["count"].(float64) != 1 {
		t.Fatalf("pool %v", pool)
	}
	pp := pool["players"].([]any)[0].(map[string]any)
	if got := keys(pp); got != "enteredSeasonNumber,lastTeam,player" || pp["enteredSeasonNumber"].(float64) != 4 ||
		pp["lastTeam"].(map[string]any)["id"] != e.teams[1] || pp["player"].(map[string]any)["id"] != e.left {
		t.Errorf("pool player %v", pp)
	}
	resets := body["resets"].([]any)
	if len(resets) != 2 {
		t.Fatalf("resets %v", resets)
	}
	newest := resets[0].(map[string]any)
	if got := keys(newest); got != "arrived,returns,seasonId,seasonNumber,team" || newest["seasonNumber"].(float64) != 4 || newest["returns"].(float64) != 1 {
		t.Errorf("newest reset %v", newest)
	}
	arr := newest["arrived"].([]any)[0].(map[string]any)
	if got := keys(arr); got != "fromHopper,lastSeasonNumber,lastTeam,order,player,position" || arr["fromHopper"] != true || arr["lastSeasonNumber"].(float64) != 2 {
		t.Errorf("arrival %v", arr)
	}
	for _, bad := range []string{"returnChance", "faction", "origin", `"attrs"`} {
		if strings.Contains(resp.Body.String(), bad) {
			t.Errorf("GET /hopper contains %s", bad)
		}
	}
}

func TestPlayerHopper(t *testing.T) {
	e := newHopperAPIEnv(t)
	back := raw(t, e.leagueEnv, "/api/v1/players/"+e.returned)
	h, ok := back["hopper"].(map[string]any)
	if !ok {
		t.Fatalf("no hopper on a returned player: %v", back)
	}
	if got := keys(h); got != "events,inPool" || h["inPool"] != false {
		t.Errorf("hopper %v", h)
	}
	evs := h["events"].([]any)
	first, second := evs[0].(map[string]any), evs[1].(map[string]any)
	if got := keys(first); got != "kind,seasonNumber,team" || first["kind"] != "entered" || first["seasonNumber"].(float64) != 2 ||
		first["team"].(map[string]any)["id"] != e.teams[0] || second["kind"] != "returned" || second["team"].(map[string]any)["id"] != e.teams[1] {
		t.Errorf("events %v", evs)
	}
	inPool := raw(t, e.leagueEnv, "/api/v1/players/"+e.left)["hopper"].(map[string]any)
	if inPool["inPool"] != true {
		t.Errorf("pool player %v", inPool)
	}
	other, _, err := e.st.LoadTeam(context.Background(), domain.TeamID(e.teams[2]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := raw(t, e.leagueEnv, "/api/v1/players/"+string(other.Lineup[0].PlayerID))["hopper"]; ok {
		t.Error("a player never in the pool has hopper")
	}
}
