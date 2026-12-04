package games_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/teamabilities"
)

// test_rally is a test team ability: +8 Contact for the whole team, every
// game, announced before first pitch.
var rallyMeta = teamabilities.Meta{
	Name: "Rally", Description: "Something extra all season.", Family: "Underdog",
	Faction: "Accord League", Origin: "Test data.", Version: "1", Announce: teamabilities.AnnouncePregame,
}

type rally struct{ teamabilities.Base }

func (*rally) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }
func (r *rally) Handle(hc *hooks.Context) error {
	r.Start(hc)
	return nil
}

func init() {
	teamabilities.Register("test_rally", func(team domain.TeamID, side int, _ map[string]any) (teamabilities.TeamHook, error) {
		return &rally{Base: teamabilities.Base{ID: "test_rally", Team: team, Side: side, Modifiers: []mods.Modifier{
			teamabilities.TeamModifier("test_rally.contact", teamabilities.Source("test_rally"), side, "Contact", 8, ""),
		}}}, nil
	}, rallyMeta)
}

// A granted team ability (E21.3) is planned into its team's games only,
// stored with kind team, announced between the weather report and the
// first inning_start, tags the events its modifier changed, and is rebuilt
// the same on recovery and on a replay that plans again.
func TestTeamAbilityInAGame(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	b := gearlessBuilder(t, e.st)
	b.Planner = append(b.Planner.(games.Planners), games.TeamAbilities{})
	e.svc.Builder = b
	grants := []teamabilities.Grant{
		{AbilityID: "test_rally", TeamID: domain.TeamID(e.teams[1]), Source: "last_place"},
		{AbilityID: "test_rally", TeamID: "someone-else", Source: "last_place"},
	}
	opt := games.WithTeamAbilities(grants)

	// Exhibitions and other teams' grants: no team hook.
	plain, err := b.Build(ctx, "TA-0", e.teams[0], e.teams[1], 3, games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range plain.Manifest.Hooks {
		if s.Kind == hooks.KindTeam {
			t.Fatal("a game without grants planned a team hook")
		}
	}

	ref := e.crashed(t, "TA-1", 3, 200, opt)
	g := status(t, e.st, "TA-1")
	m, err := hooks.ParseManifest(g.Hooks)
	if err != nil {
		t.Fatal(err)
	}
	var team []hooks.Spec
	for _, s := range m.Hooks {
		if s.Kind == hooks.KindTeam {
			team = append(team, s)
		}
	}
	if len(team) != 1 || team[0].ID != "team:test_rally:"+e.teams[1] || team[0].Params["side"] != float64(1) {
		t.Fatalf("team specs %+v", team)
	}

	// The order before first pitch.
	var types []string
	for _, ev := range ref {
		typ := string(ev.Type)
		if c, ok := ev.Payload.(events.Custom); ok {
			typ += ":" + c.Subtype
		}
		types = append(types, typ)
		if ev.Type == events.TypeInningStart {
			break
		}
	}
	want := []string{"game_start", "lineups_announced", "weather_report", "custom:team_ability_active", "inning_start"}
	if !slices.Equal(types, want) {
		t.Errorf("start of the game %v, want %v", types, want)
	}
	tagged := 0
	for _, ev := range ref {
		if slices.Contains(ev.Tags, "team_active:test_rally") {
			tagged++
		}
		if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == "team_ability_active" {
			if ev.Source != "team:test_rally" || c.Fields["teamId"] != e.teams[1] || c.Fields["side"] != "home" {
				t.Errorf("announcement %+v %v", ev, c.Fields)
			}
		}
	}
	if tagged == 0 {
		t.Error("no event carries team_active:test_rally")
	}
	homeName := ""
	if snap, ok, _ := games.ParseSnapshot(status(t, e.st, "TA-1").SetupSnapshot); ok {
		homeName = snap.Home.Team.Name
	}
	for _, ev := range ref {
		if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == "team_ability_active" && (homeName == "" || !strings.Contains(ev.Narration, homeName)) {
			t.Errorf("announcement narrated %q, want the %s named", ev.Narration, homeName)
		}
	}

	// A replay of a failed game plans again from the stored snapshot: the
	// same hooks.
	snap, ok, err := games.ParseSnapshot(g.SetupSnapshot)
	if err != nil || !ok || len(snap.TeamAbilities) != 2 {
		t.Fatalf("stored snapshot grants %+v %v", snap.TeamAbilities, err)
	}
	again, err := b.Prepare("TA-1", 3, snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := again.Manifest.JSON(); got != g.Hooks {
		t.Errorf("replanned hooks differ:\n%s\n%s", got, g.Hooks)
	}

	// Recovery rebuilds the stored set and continues to the same log.
	rep, err := e.recoverer().Recover(ctx, "TA-1", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed {
		t.Fatalf("%+v %v", rep, err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	sameLog(t, stored(t, e.st, "TA-1"), ref)
}
