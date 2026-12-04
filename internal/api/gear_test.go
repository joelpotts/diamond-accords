package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// gearEnv is the league fixture with gear (E20.3): the first team's
// leadoff hitter holds a Custom bat made for them (issued) and a stolen
// Prototype glove (from the second team, season 3); a cap lies in the Lost
// & Found since season 2; an old mitt was melted into the bat.
type gearEnv struct {
	*leagueEnv
	holder, victim string
}

func newGearEnv(t *testing.T) *gearEnv {
	t.Helper()
	e := newLeagueEnv(t)
	ctx := context.Background()
	e.h = New(Deps{Logger: discardLogger(), Teams: e.st, League: e.st, Gear: e.st, Config: config.Config{AdminToken: adminToken}})
	t1, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[0]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	t2, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[1]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	holder, victim := t1.Lineup[0].PlayerID, t2.Lineup[0].PlayerID
	if _, err := e.st.WriteDB().Exec(`INSERT OR IGNORE INTO abilities (id, name, description, kind, definition, version) VALUES ('cannon_arm', 'Cannon Arm', 'Throws hard.', 'code', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	types := []gear.Type{
		{ID: "piston_bat", Name: "Piston Bat", Noun: "Bat", Description: "There's a piston in the handle.", Slot: gear.SlotBat, Rarity: gear.Custom,
			Bonuses: map[string]int{"Power": 4, "Gap": 2}, For: gear.ForAny, Faction: "OmniDyne", Origin: "SECRET ORIGIN"},
		{ID: "recoil_glove", Name: "Recoil Glove", Noun: "Glove", Description: "Gives the sting back.", Slot: gear.SlotGlove, Rarity: gear.Prototype,
			Bonuses: map[string]int{"ArmStrength": 4, "ArmAccuracy": 2}, Ability: "cannon_arm", For: gear.ForAny, Faction: "OmniDyne", Origin: "SECRET ORIGIN"},
		{ID: "monastery_cap", Name: "Monastery Cap", Noun: "Cap", Description: "Very calm.", Slot: gear.SlotKit, Rarity: gear.Standard,
			Bonuses: map[string]int{"Control": 3}, For: gear.ForAny, Faction: "Gulp", Origin: "SECRET ORIGIN"},
		{ID: "magnet_mitt", Name: "Magnet Mitt", Noun: "Mitt", Description: "Loose change wanders toward it.", Slot: gear.SlotGlove, Rarity: gear.Standard,
			Bonuses: map[string]int{"Hands": 4}, For: gear.ForAny, Faction: "Deepcore", Origin: "SECRET ORIGIN"},
	}
	if err := e.st.UpsertGearTypes(ctx, types); err != nil {
		t.Fatal(err)
	}
	t1ID, t2ID := domain.TeamID(e.teams[0]), domain.TeamID(e.teams[1])
	err = e.st.WriteTx(ctx, func(q *db.Queries) error {
		pieces := []struct {
			p   gear.Piece
			evs []gear.Event
		}{
			{gear.Piece{Serial: "piston-bat-0042", TypeID: "piston_bat", Number: 42, Name: "Hot Sauce's Thunderclap Bat", Slot: gear.SlotBat,
				Rarity: gear.Custom, Bonuses: map[string]int{"Power": 4, "Gap": 2}, Holder: holder, MadeFor: holder, Source: "starting"},
				[]gear.Event{{Kind: gear.EventIssued, ToPlayer: holder, ToTeam: t1ID, Source: "starting"}}},
			{gear.Piece{Serial: "recoil-glove-0001", TypeID: "recoil_glove", Number: 1, Name: "Recoil Glove MK-II", Slot: gear.SlotGlove,
				Rarity: gear.Prototype, Bonuses: map[string]int{"ArmStrength": 4, "ArmAccuracy": 2}, Ability: "cannon_arm", Holder: victim, Source: "starting"},
				[]gear.Event{{Kind: gear.EventIssued, ToPlayer: victim, ToTeam: t2ID, Source: "starting"},
					{SeasonNumber: 3, Kind: gear.EventStolen, FromPlayer: victim, FromTeam: t2ID, ToPlayer: holder, ToTeam: t1ID, Source: "the_heist"}}},
			{gear.Piece{Serial: "monastery-cap-0007", TypeID: "monastery_cap", Number: 7, Name: "Monastery Cap #0007", Slot: gear.SlotKit,
				Rarity: gear.Standard, Bonuses: map[string]int{"Control": 3}, Source: "starting"},
				[]gear.Event{{Kind: gear.EventIssued, ToPlayer: victim, ToTeam: t2ID, Source: "starting"},
					{SeasonNumber: 2, Kind: gear.EventLost, FromPlayer: victim, FromTeam: t2ID, Source: "equipment_grant"}}},
			{gear.Piece{Serial: "magnet-mitt-0003", TypeID: "magnet_mitt", Number: 3, Name: "Magnet Mitt #0003", Slot: gear.SlotGlove,
				Rarity: gear.Standard, Bonuses: map[string]int{"Hands": 4}, Source: "the_workshop", RetiredInto: "piston-bat-0042"},
				[]gear.Event{{Kind: gear.EventIssued, ToPlayer: holder, ToTeam: t1ID, Source: "starting"},
					{SeasonNumber: 4, Kind: gear.EventMelted, FromPlayer: holder, FromTeam: t1ID, Source: "the_workshop"}}},
		}
		for _, pc := range pieces {
			p := pc.p
			if p.Serial == "recoil-glove-0001" {
				p.Holder = holder // its final holder; the history says how
			}
			if err := store.InsertGear(ctx, q, p, pc.evs[0]); err != nil {
				return err
			}
			for _, ev := range pc.evs[1:] {
				if err := q.InsertGearEvent(ctx, db.InsertGearEventParams{Serial: p.Serial, SeasonNumber: int64(ev.SeasonNumber), Kind: ev.Kind,
					FromPlayerID: ptrTo(string(ev.FromPlayer)), ToPlayerID: ptrTo(string(ev.ToPlayer)), FromTeamID: ptrTo(string(ev.FromTeam)),
					ToTeamID: ptrTo(string(ev.ToTeam)), Source: ev.Source}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &gearEnv{leagueEnv: e, holder: string(holder), victim: string(victim)}
}

func ptrTo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func TestPlayerGear(t *testing.T) {
	e := newGearEnv(t)
	pl := raw(t, e.leagueEnv, "/api/v1/players/"+e.holder)
	g := pl["gear"].([]any)
	if len(g) != 2 {
		t.Fatalf("gear %v", g)
	}
	bat, glove := g[0].(map[string]any), g[1].(map[string]any)
	if bat["slot"] != "bat" || glove["slot"] != "glove" {
		t.Errorf("slot order: %v, %v", bat["slot"], glove["slot"])
	}
	if got := keys(bat); got != "bonuses,description,holder,holderTeam,madeFor,name,provenance,rarity,serial,serialName,slot,typeName" {
		t.Errorf("bat keys %s", got)
	}
	if got := keys(glove); got != "ability,bonuses,description,holder,holderTeam,name,provenance,rarity,serial,serialName,slot,typeName" {
		t.Errorf("glove keys %s", got)
	}
	if bat["serialName"] != "Piston Bat #0042" || bat["provenance"] != "Issued before Season 1" || bat["rarity"] != "custom" {
		t.Errorf("bat %v", bat)
	}
	if b := bat["bonuses"].([]any); len(b) != 2 || b[0].(map[string]any)["attr"] != "Power" || b[0].(map[string]any)["amount"].(float64) != 4 {
		t.Errorf("bonuses %v", b)
	}
	stolen := "Stolen from the " + e.teamName(t, 1) + ", Season 3"
	if glove["provenance"] != stolen || glove["ability"].(map[string]any)["name"] != "Cannon Arm" ||
		glove["holderTeam"].(map[string]any)["id"] != e.teams[0] {
		t.Errorf("glove %v, want provenance %q", glove, stolen)
	}
	if other := raw(t, e.leagueEnv, "/api/v1/players/"+e.victim); len(other["gear"].([]any)) != 0 {
		t.Errorf("the victim still shows gear: %v", other["gear"])
	}
}

// teamName is "City Name" of the fixture's i-th team.
func (e *gearEnv) teamName(t *testing.T, i int) string {
	t.Helper()
	tm := raw(t, e.leagueEnv, "/api/v1/teams/"+e.teams[i])
	return tm["city"].(string) + " " + tm["name"].(string)
}

func TestGearPage(t *testing.T) {
	e := newGearEnv(t)
	resp := e.get("/api/v1/gear/recoil-glove-0001")
	if resp.Code != http.StatusOK || resp.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("%d %q", resp.Code, resp.Header().Get("Cache-Control"))
	}
	page := raw(t, e.leagueEnv, "/api/v1/gear/recoil-glove-0001")
	if got := keys(page); got != "history,piece" {
		t.Errorf("keys %s", got)
	}
	h := page["history"].([]any)
	first, last := h[0].(map[string]any), h[1].(map[string]any)
	if got := keys(last); got != "fromPlayer,fromTeam,kind,season,seq,text,toPlayer,toTeam" {
		t.Errorf("history keys %s", got)
	}
	if first["text"] != "Issued before Season 1" || last["kind"] != "stolen" || last["season"].(float64) != 3 || last["seq"].(float64) != 2 {
		t.Errorf("history %v", h)
	}

	melted := raw(t, e.leagueEnv, "/api/v1/gear/magnet-mitt-0003")
	piece := melted["piece"].(map[string]any)
	if piece["provenance"] != "Melted into Hot Sauce's Thunderclap Bat" || piece["holder"] != nil {
		t.Errorf("melted %v", piece)
	}
	if h := melted["history"].([]any); h[len(h)-1].(map[string]any)["text"] != "Melted into Hot Sauce's Thunderclap Bat, Season 4" {
		t.Errorf("melted history %v", h)
	}

	missing := e.get("/api/v1/gear/nope-0001")
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), `"code":"not_found"`) {
		t.Errorf("unknown serial: %d %s", missing.Code, missing.Body)
	}
}

func TestLostAndFound(t *testing.T) {
	e := newGearEnv(t)
	page := raw(t, e.leagueEnv, "/api/v1/gear/lost-and-found?limit=1")
	if got := keys(page); got != "items,limit,offset,total" || page["total"].(float64) != 1 || page["limit"].(float64) != 1 {
		t.Fatalf("page %v", page)
	}
	lost := page["items"].([]any)[0].(map[string]any)
	if lost["serial"] != "monastery-cap-0007" || lost["provenance"] != "In the Lost & Found since Season 2" || lost["holder"] != nil {
		t.Errorf("lost %v", lost)
	}
	if empty := raw(t, e.leagueEnv, "/api/v1/gear/lost-and-found?offset=5"); len(empty["items"].([]any)) != 0 {
		t.Errorf("past the end: %v", empty)
	}
	if big := raw(t, e.leagueEnv, "/api/v1/gear/lost-and-found?limit=500"); big["limit"].(float64) != 200 {
		t.Errorf("limit 500 is clamped to 200: %v", big["limit"])
	}
	if bad := e.get("/api/v1/gear/lost-and-found?limit=0"); bad.Code != http.StatusBadRequest {
		t.Errorf("limit 0: %d", bad.Code)
	}
}

// No gear response names a faction, an origin or carries base attributes.
func TestGearHidesDesignData(t *testing.T) {
	e := newGearEnv(t)
	for _, path := range []string{"/api/v1/gear/piston-bat-0042", "/api/v1/gear/lost-and-found", "/api/v1/players/" + e.holder} {
		body := strings.ToLower(e.get(path).Body.String())
		for _, bad := range []string{"faction", "origin", "omnidyne", "secret", `"attrs"`} {
			if strings.Contains(body, bad) {
				t.Errorf("%s contains %q", path, bad)
			}
		}
	}
}
