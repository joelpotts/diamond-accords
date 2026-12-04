package games_test

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"

	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code" // cannon_arm (E9.2)
	"baseball-sim/internal/domain"
	"baseball-sim/internal/games"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/league"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// With a gear source and nobody holding gear, a game is still the same
// bytes as the baseline recorded before gear existed (TestGearlessGamesUnchanged).
func TestGearlessWithAGearSource(t *testing.T) {
	st := storetest.New(t)
	teams := storetest.League(t, st, 2)
	b := gearlessBuilder(t, st)
	plain := gearlessRecord(t, b, teams[0], teams[1])
	b.Gear, b.Abilities = st, repoAbilities(t)
	if err := st.UpsertGearTypes(context.Background(), repoGear(t).Types()); err != nil {
		t.Fatal(err)
	}
	if got := gearlessRecord(t, b, teams[0], teams[1]); got != plain {
		t.Errorf("with Builder.Gear set and no gear held:\n got %s\nwant %s", got, plain)
	}
}

func repoAbilities(t *testing.T) *abilities.Registry {
	t.Helper()
	b := gearlessBuilder(t, nil)
	return b.Planner.(games.Planners)[1].(games.RosterAbilities).Registry
}

func repoGear(t *testing.T) *gear.Catalog {
	t.Helper()
	cat, err := gear.LoadDir(filepath.Join(storetest.Root(t), "content", "gear"), gear.Options{Abilities: repoAbilities(t)})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// A game with gear (E20.1): effective attributes in the snapshot, the
// pieces listed, an attached Prototype ability plans its hook, a dormant
// one doesn't, a duplicate isn't added twice; and a replay from the stored
// snapshot gives the same events without applying the bonuses again.
func TestGameWithGear(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	reg := repoAbilities(t)
	cat := repoGear(t)
	e.svc.Builder.Planner = games.Planners{games.RosterAbilities{Registry: reg}, games.GearMoments{}}
	e.svc.Builder.Gear, e.svc.Builder.Abilities = e.st, reg

	// The abilities the pieces name must exist (gear.ability_id).
	root := storetest.Root(t)
	acat, err := abilities.LoadDir(filepath.Join(root, "content", "abilities"), abilities.Options{Params: abilities.ParamKeys(e.svc.Builder.Constants.Params)})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := league.AbilityRows(acat, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpsertAbilities(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpsertGearTypes(ctx, cat.Types()); err != nil {
		t.Fatal(err)
	}

	team, base, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[0]), games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[domain.PlayerID]domain.Player{}
	for _, p := range base {
		byID[p.ID] = p
	}
	var fielders []domain.PlayerID
	for _, s := range team.Lineup {
		if s.Position != domain.PosP {
			fielders = append(fielders, s.PlayerID)
		}
	}
	dash, native, other := fielders[0], fielders[1], fielders[2]
	// native already has Showboat.
	if _, err := e.st.WriteDB().Exec(`INSERT INTO player_abilities (player_id, ability_id, slot, params) VALUES (?, 'showboat', 0, '{}')`, string(native)); err != nil {
		t.Fatal(err)
	}

	make1 := func(typeID string, rarity gear.Rarity, n int, holder domain.PlayerID) gear.Piece {
		p, err := gear.Make(cat, typeID, rarity, byID[holder], n, rand.New(rand.NewPCG(1, uint64(n))))
		if err != nil {
			t.Fatal(err)
		}
		p.Source = gear.SourceStarting
		return p
	}
	pieces := []gear.Piece{
		make1("chain_wrapped_bat", gear.Prototype, 1, dash),   // Power +5, Showboat: attached
		make1("instant_replay_visor", gear.Standard, 3, dash), // Eye +4
		make1("chain_wrapped_bat", gear.Prototype, 2, native), // Showboat again: not added twice
		make1("overclock_sleeve", gear.Prototype, 1, other),   // a pitcher's ability on a fielder: dormant
	}
	err = e.st.WriteTx(ctx, func(q *db.Queries) error {
		for _, p := range pieces {
			if err := store.InsertGear(ctx, q, p, gear.Event{Kind: gear.EventIssued, ToPlayer: p.Holder, Source: p.Source}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	prep, err := e.svc.Builder.Build(ctx, "GEAR-1", e.teams[0], e.teams[1], 7, games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	snap := prep.Snapshot
	d := snap.Away.Players[dash]
	clamp := func(id domain.AttrID, v int) int { return id.Def().Clamp(v) }
	if got, want := d.Attrs.Get(domain.Power), clamp(domain.Power, byID[dash].Attrs.Get(domain.Power)+5); got != want {
		t.Errorf("Power %d, want %d", got, want)
	}
	if got, want := d.Attrs.Get(domain.Eye), clamp(domain.Eye, byID[dash].Attrs.Get(domain.Eye)+4); got != want {
		t.Errorf("Eye %d, want %d", got, want)
	}
	if d.Attrs.Get(domain.Contact) != byID[dash].Attrs.Get(domain.Contact) {
		t.Error("Contact changed")
	}
	if ids := refIDs(d.Abilities); !slices.Equal(ids, []string{"showboat"}) {
		t.Errorf("dash's abilities %v", ids)
	}
	if ids := refIDs(snap.Away.Players[native].Abilities); !slices.Equal(ids, []string{"showboat"}) {
		t.Errorf("native's abilities %v (showboat twice?)", ids)
	}
	if ids := refIDs(snap.Away.Players[other].Abilities); len(ids) != 0 {
		t.Errorf("dormant ability attached: %v", ids)
	}
	g := snap.Gear
	if len(g) != 3 || len(g[dash]) != 2 || g[dash][0].Slot != gear.SlotBat || g[dash][0].Ability != "showboat" || g[dash][1].Serial != "instant-replay-visor-0003" ||
		g[native][0].DormantAbility != "showboat" || g[other][0].DormantAbility != "overclocked" || g[other][0].Ability != "" {
		t.Errorf("snapshot gear %+v", g)
	}
	hookIDs := map[string]int{}
	for _, h := range prep.Manifest.Hooks {
		hookIDs[h.ID]++
	}
	for _, want := range []string{abilities.HookID("showboat", dash), abilities.HookID("showboat", native)} {
		if hookIDs[want] != 1 {
			t.Errorf("hook %s planned %d times; hooks %v", want, hookIDs[want], hookIDs)
		}
	}
	if n := hookIDs[abilities.HookID("overclocked", other)]; n != 0 {
		t.Errorf("the dormant ability planned a hook")
	}
	if hookIDs["gear"] != 1 {
		t.Errorf("no gear moments hook for Prototype gear (E20.3): %v", hookIDs)
	}

	// Stored and replayed: the same log, and the stored snapshot's
	// attributes are played as they are.
	e.svc.Builder.Planner = games.Planners{games.RosterAbilities{Registry: reg}, games.GearMoments{}}
	ref := e.crashed(t, "EX-G", 7, 150)
	stSnap, ok, err := games.ParseSnapshot(status(t, e.st, "EX-G").SetupSnapshot)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	m, err := hooks.ParseManifest(status(t, e.st, "EX-G").Hooks)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Builder.Prepare("EX-G", 7, stSnap, &m)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Setup.Away.Players[dash].Attrs.Get(domain.Power); got != d.Attrs.Get(domain.Power) {
		t.Errorf("replay Power %d, want %d (bonuses applied twice?)", got, d.Attrs.Get(domain.Power))
	}
	if len(stSnap.Gear[dash]) != 2 {
		t.Errorf("stored snapshot gear %+v", stSnap.Gear)
	}
	rep, err := e.recoverer().Recover(ctx, "EX-G", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed {
		t.Fatalf("%+v %v", rep, err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	sameLog(t, stored(t, e.st, "EX-G"), ref)
}

func refIDs(refs []domain.AbilityRef) []string {
	var ids []string
	for _, r := range refs {
		ids = append(ids, r.ID)
	}
	return ids
}
