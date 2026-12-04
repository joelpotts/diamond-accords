package games_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/games"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/store/storetest"
)

// withMoments plans games.GearMoments for a setup whose players carry
// pieces (gear by player) and adds the built hook to the setup's hooks.
func withMoments(t testing.TB, setup engine.Setup, pieces map[domain.PlayerID][]gear.InPlay) engine.Setup {
	t.Helper()
	snap := games.SnapshotOf(setup)
	snap.Gear = pieces
	specs, _, err := games.GearMoments{}.PlanHooks(snap)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) == 0 {
		return setup
	}
	m, err := hooks.NewManifest(specs)
	if err != nil {
		t.Fatal(err)
	}
	built, err := hooks.BuildAll(m, hooks.BuildEnv{})
	if err != nil {
		t.Fatal(err)
	}
	setup.Hooks = append(setup.Hooks, built...)
	return setup
}

func constants(t testing.TB) engine.Constants {
	t.Helper()
	c, err := simcfg.Load(filepath.Join(storetest.Root(t), "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func library(t testing.TB) *narration.Library {
	t.Helper()
	lib, _, err := narration.Load(os.DirFS(filepath.Join(storetest.Root(t), "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func moments(evs []events.Event) []int {
	var out []int
	for i, ev := range evs {
		if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == gear.MomentSubtype {
			out = append(out, i)
		}
	}
	return out
}

// lastPlay is the nearest event before i that isn't a custom event.
func lastPlay(evs []events.Event, i int) events.Event {
	for j := i - 1; j >= 0; j-- {
		if _, ok := evs[j].Payload.(events.Custom); !ok {
			return evs[j]
		}
	}
	return events.Event{}
}

func batterOf(p events.Payload) domain.PlayerID {
	switch v := p.(type) {
	case events.Hit:
		return v.BatterID
	case events.HomeRun:
		return v.BatterID
	}
	return ""
}

// The acceptance case (E20.3): a Custom bat's holder's first hit is
// followed by one gear_moment narrated from gear.bat; later hits aren't. A
// stolen one uses gear.bat.stolen.
func TestCustomBatMoment(t *testing.T) {
	c, lib := constants(t), library(t)
	for _, stolen := range []bool{false, true} {
		t.Run(fmt.Sprintf("stolen=%v", stolen), func(t *testing.T) {
			for seed := uint64(1); seed <= 60; seed++ {
				setup := enginetest.RandomSetup(seed, c)
				holder := setup.Away.Team.Lineup[0].PlayerID
				src := "starting"
				if stolen {
					src = "the_heist"
				}
				bat := gear.InPlay{Serial: "piston-bat-0042", Name: "Hot Sauce's Thunderclap Bat", TypeID: "piston_bat", Slot: gear.SlotBat,
					Rarity: gear.Custom, Bonuses: map[string]int{"Power": 4, "Gap": 2}, Source: src}
				evs := enginetest.RunGame(t, withMoments(t, setup, map[domain.PlayerID][]gear.InPlay{holder: {bat}}))
				var hits []int
				for i, ev := range evs {
					if batterOf(ev.Payload) == holder {
						hits = append(hits, i)
					}
				}
				if len(hits) < 2 {
					continue // need a second hit to check it stays quiet
				}
				ms := moments(evs)
				if len(ms) != 1 || ms[0] <= hits[0] || ms[0] > hits[1] || batterOf(lastPlay(evs, ms[0]).Payload) != holder {
					t.Fatalf("seed %d: moments at %v, holder's hits at %v", seed, ms, hits)
				}
				gm := evs[ms[0]].Payload.(events.Custom)
				want := "gear.bat"
				if stolen {
					want += ".stolen"
				}
				if gm.NarrationKey != want || gm.Fields["ref"] != "Hot Sauce's Thunderclap Bat" || gm.Fields["stolen"] != stolen || evs[ms[0]].Importance != 1 {
					t.Fatalf("seed %d: %+v (importance %d)", seed, gm, evs[ms[0]].Importance)
				}
				res := narration.NarrateAll(lib, seed, narration.NewDirectory(setup.Away, setup.Home), narration.DefaultOptions(), evs)
				if r := res[ms[0]]; r.Key != want || r.LineID == "" {
					t.Fatalf("seed %d: narrated from %q: %q", seed, r.Key, r.Text)
				}
				return
			}
			t.Fatal("no seed in 60 gave the holder two hits")
		})
	}
}

// Standard gear plans no hook: a game with only Standard pieces is
// byte-identical to one without gear.
func TestStandardGearPlansNoMoments(t *testing.T) {
	c := constants(t)
	setup := enginetest.RandomSetup(5, c)
	holder := setup.Home.Team.Lineup[2].PlayerID
	std := gear.InPlay{Serial: "gavel-bat-0001", Name: "Gavel Bat #0001", Slot: gear.SlotBat, Rarity: gear.Standard, Bonuses: map[string]int{"Contact": 3}}
	with := withMoments(t, setup, map[domain.PlayerID][]gear.InPlay{holder: {std}})
	if len(with.Hooks) != len(setup.Hooks) {
		t.Fatal("Standard gear planned a hook")
	}
	if enginetest.Hash(enginetest.RunGame(t, with)) != enginetest.Hash(enginetest.RunGame(t, setup)) {
		t.Error("the game changed")
	}
}

var momentAttrs = map[string][]string{
	gear.MomentBatHit: {"Power", "Contact"}, gear.MomentEye: {"Eye"}, gear.MomentRunning: {"Speed", "Stealing"},
	gear.MomentFielding: {"Hands", "Range"}, gear.MomentCatching: {"Framing"}, gear.MomentPitching: {"Velocity", "Control"},
}

// matchesMoment is the test's own reading of the moment rules (E20.3).
func matchesMoment(moment string, holder domain.PlayerID, side string, ev events.Event) bool {
	fielding := "home"
	if ev.State.Half == "bottom" {
		fielding = "away"
	}
	switch p := ev.Payload.(type) {
	case events.Hit:
		return (moment == gear.MomentBatHit || moment == gear.MomentEye) && p.BatterID == holder
	case events.HomeRun:
		return (moment == gear.MomentBatHit || moment == gear.MomentEye) && p.BatterID == holder
	case events.Walk:
		return moment == gear.MomentEye && p.BatterID == holder
	case events.StolenBase:
		return moment == gear.MomentRunning && p.RunnerID == holder
	case events.RunScored:
		return moment == gear.MomentRunning && p.RunnerID == holder
	case events.Out:
		return moment == gear.MomentFielding && slices.Contains(p.FielderIDs, holder)
	case events.Strikeout:
		return moment == gear.MomentPitching && p.PitcherID == holder || moment == gear.MomentCatching && fielding == side
	}
	return false
}

// 200 games with random Custom and Prototype gear: at most one moment per
// piece per game, each right after an event that matches its moment,
// every one narrated from its own lines (never a fallback), the stolen
// ones from .stolen lines, and no line repeated inside the window.
func TestGearMomentsInGames(t *testing.T) {
	n := 200
	if testing.Short() {
		n = 30
	}
	c, lib := constants(t), library(t)
	seen := map[string]int{}
	for seed := uint64(1); seed <= uint64(n); seed++ {
		setup := enginetest.RandomSetup(seed, c)
		r := rng.New(seed).Stream("test.gear")
		pieces := map[domain.PlayerID][]gear.InPlay{}
		type info struct {
			holder       domain.PlayerID
			side, moment string
			stolen       bool
		}
		bySerial := map[string]info{}
		for side, team := range map[string]domain.Team{"away": setup.Away.Team, "home": setup.Home.Team} {
			for _, s := range team.Lineup {
				if r.IntN(3) != 0 {
					continue
				}
				moment := []string{gear.MomentBatHit, gear.MomentEye, gear.MomentRunning, gear.MomentFielding}[r.IntN(4)]
				if s.Position == domain.PosP {
					moment = gear.MomentPitching
				} else if s.Position == domain.PosC && r.IntN(2) == 0 {
					moment = gear.MomentCatching
				}
				attrs := momentAttrs[moment]
				rarity := []gear.Rarity{gear.Custom, gear.Prototype}[r.IntN(2)]
				slot := gear.Slots[r.IntN(3)]
				serial := fmt.Sprintf("%s-%s-%04d", side, slot, seed%9999+1) + string(s.PlayerID)
				stolen := r.IntN(4) == 0
				src := "starting"
				if stolen {
					src = "the_heist"
				}
				name := "Ash's Comet Bat"
				if rarity == gear.Prototype {
					name = "Glow-Cleats MK-II"
				}
				pieces[s.PlayerID] = []gear.InPlay{{Serial: serial, Name: name, Slot: slot, Rarity: rarity,
					Bonuses: map[string]int{attrs[r.IntN(len(attrs))]: 5}, Source: src}}
				bySerial[serial] = info{holder: s.PlayerID, side: side, moment: moment, stolen: stolen}
			}
		}
		evs := enginetest.RunGame(t, withMoments(t, setup, pieces))
		res := narration.NarrateAll(lib, seed, narration.NewDirectory(setup.Away, setup.Home), narration.DefaultOptions(), evs)
		count := map[string]int{}
		lastLine := map[string]int{}
		for _, i := range moments(evs) {
			gm := evs[i].Payload.(events.Custom)
			serial := gm.Fields["serial"].(string)
			in, ok := bySerial[serial]
			count[serial]++
			if !ok || count[serial] > 1 {
				t.Fatalf("seed %d: moment %d for %s", seed, count[serial], serial)
			}
			if !matchesMoment(in.moment, in.holder, in.side, lastPlay(evs, i)) {
				t.Fatalf("seed %d: %s (%s) after %s", seed, serial, in.moment, lastPlay(evs, i).Type)
			}
			rr := res[i]
			if !strings.HasPrefix(rr.Key, "gear.") || rr.LineID == "" || strings.HasSuffix(rr.Key, ".stolen") != in.stolen || rr.Reused {
				t.Fatalf("seed %d: %s narrated from %q (stolen %v, reused %v): %q", seed, serial, rr.Key, in.stolen, rr.Reused, rr.Text)
			}
			if j, ok := lastLine[rr.LineID]; ok && i-j <= narration.DefaultOptions().RepeatWindow {
				t.Fatalf("seed %d: %s repeated after %d events", seed, rr.LineID, i-j)
			}
			lastLine[rr.LineID] = i
			seen[in.moment]++
		}
	}
	for m := range momentAttrs {
		if seen[m] == 0 {
			t.Errorf("no %s moment in %d games", m, n)
		}
	}
	t.Logf("moments by kind: %v", seen)
}
