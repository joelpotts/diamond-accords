package gear_test

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code" // cannon_arm (E9.2)
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/gear"
)

const root = "../.."

// registry is the repo's abilities, data and code.
func registry(t testing.TB) *abilities.Registry {
	t.Helper()
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := abilities.LoadDir(filepath.Join(root, "content", "abilities"), abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// repoCatalog is content/gear.
func repoCatalog(t testing.TB) *gear.Catalog {
	t.Helper()
	cat, err := gear.LoadDir(filepath.Join(root, "content", "gear"), gear.Options{Abilities: registry(t)})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// TestRepoContent is make gear-check: the shipped catalog loads, has the
// story's 33 types and lists, and keeps M5 plan §8.7's pieces.
func TestRepoContent(t *testing.T) {
	cat := repoCatalog(t)
	count := map[gear.Rarity]int{}
	for _, ty := range cat.Types() {
		count[ty.Rarity]++
	}
	if n := len(cat.IDs()); n != 33 || count[gear.Standard] != 16 || count[gear.Custom] != 10 || count[gear.Prototype] != 7 {
		t.Errorf("%d types (%v), want 33: 16 standard, 10 custom, 7 prototype", n, count)
	}
	if len(cat.Words()) != 64 || len(cat.Suffixes()) != 24 {
		t.Errorf("%d words and %d suffixes, want 64 and 24", len(cat.Words()), len(cat.Suffixes()))
	}
	// M5 plan §8.7 (Robo-Pup's Leadership replaced: only a Prototype
	// whose ability scales with it may carry Leadership).
	plan := []struct {
		id      string
		slot    gear.Slot
		rarity  gear.Rarity
		bonuses map[string]int
		ability string
	}{
		{"piston_bat", gear.SlotBat, gear.Custom, map[string]int{"Power": 4, "Gap": 2}, ""},
		{"living_glove", gear.SlotGlove, gear.Custom, map[string]int{"Hands": 4, "Reaction": 2}, ""},
		{"instant_replay_visor", gear.SlotKit, gear.Standard, map[string]int{"Eye": 4}, ""},
		{"hover_cleats", gear.SlotKit, gear.Custom, map[string]int{"Speed": 4, "BaseRunning": 2}, ""},
		{"bottomless_cola_rally_cap", gear.SlotKit, gear.Prototype, map[string]int{"Clutch": 4, "Contact": 2}, "sugar_rush"},
		{"glow_cleats", gear.SlotKit, gear.Standard, map[string]int{"Stealing": 3}, ""},
		{"firewall_chest_protector", gear.SlotKit, gear.Standard, map[string]int{"Blocking": 4}, ""},
		{"grandfathers_wooden_bat", gear.SlotBat, gear.Custom, map[string]int{"Contact": 4, "Consistency": 2}, ""},
		{"eternal_rosin_bag", gear.SlotKit, gear.Standard, map[string]int{"Control": 4}, ""},
		{"chain_wrapped_bat", gear.SlotBat, gear.Prototype, map[string]int{"Power": 5}, "showboat"},
		{"gavel_bat", gear.SlotBat, gear.Standard, map[string]int{"Contact": 3}, ""},
		{"memory_foam_mitt", gear.SlotGlove, gear.Standard, map[string]int{"Hands": 3}, ""},
		{"high_score_wristbands", gear.SlotKit, gear.Standard, map[string]int{"Gap": 3}, ""},
		{"robo_pup_bat_boy", gear.SlotKit, gear.Custom, map[string]int{"BaseRunning": 4, "Speed": 2}, ""},
	}
	for _, p := range plan {
		ty, ok := cat.Type(p.id)
		if !ok {
			t.Errorf("%s missing", p.id)
			continue
		}
		if ty.Slot != p.slot || ty.Rarity != p.rarity || !maps.Equal(ty.Bonuses, p.bonuses) || ty.Ability != p.ability {
			t.Errorf("%s: %s %s %v %q, want %s %s %v %q", p.id, ty.Slot, ty.Rarity, ty.Bonuses, ty.Ability, p.slot, p.rarity, p.bonuses, p.ability)
		}
	}
	if ty, _ := cat.Type("firewall_chest_protector"); ty.For != gear.ForPosition || !slices.Equal(ty.Positions, []string{"C"}) {
		t.Errorf("the chest protector is for catchers: %s %v", ty.For, ty.Positions)
	}
}

// The canonical definition stored in gear_types never carries the
// behind-the-scenes data.
func TestDefinitionHasNoFactionOrOrigin(t *testing.T) {
	for _, ty := range repoCatalog(t).Types() {
		def, err := ty.Definition()
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ToLower(string(def))
		if strings.Contains(s, "faction") || strings.Contains(s, "origin") || strings.Contains(s, strings.ToLower(ty.Faction)) {
			t.Errorf("%s: %s", ty.ID, def)
		}
	}
}

// The worked example: Gavel Bat #0117 held by Rex "Hot Sauce" Calloway
// becomes Hot Sauce's Jackpot Bat, then Gavel Bat Turbo. Seed 1451 is the
// first whose stream draws word 37 (Jackpot) then suffix 8 (Turbo).
func TestMakeAndUpgradeWorkedExample(t *testing.T) {
	cat := repoCatalog(t)
	rex := domain.Player{ID: "p_7", FirstName: "Rex", LastName: "Calloway", Nickname: "Hot Sauce"}
	r := rng.New(1451).Stream("test")
	p, err := gear.Make(cat, "gavel_bat", gear.Standard, rex, 117, r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Serial != "gavel-bat-0117" || p.Name != "Gavel Bat #0117" || p.MadeFor != "" || !maps.Equal(p.Bonuses, map[string]int{"Contact": 3}) {
		t.Fatalf("standard: %+v", p)
	}
	if p, err = cat.Upgrade(p, rex, r); err != nil {
		t.Fatal(err)
	}
	if p.Serial != "gavel-bat-0117" || p.Rarity != gear.Custom || p.Name != "Hot Sauce's Jackpot Bat" || p.MadeFor != "p_7" ||
		!maps.Equal(p.Bonuses, map[string]int{"Contact": 4, "Eye": 2}) || p.Ability != "" {
		t.Fatalf("custom: %+v", p)
	}
	if p, err = cat.Upgrade(p, domain.Player{ID: "p_8", LastName: "Jones"}, r); err != nil {
		t.Fatal(err)
	}
	if p.Serial != "gavel-bat-0117" || p.Rarity != gear.Prototype || p.Name != "Gavel Bat Turbo" || p.MadeFor != "p_7" ||
		!maps.Equal(p.Bonuses, map[string]int{"Contact": 4, "Eye": 2}) || p.Ability != "clutch_gene" {
		t.Fatalf("prototype: %+v", p)
	}
	if _, err := cat.Upgrade(p, rex, r); err == nil {
		t.Error("a prototype was upgraded")
	}

	// Make at a higher rarity applies the same rule.
	q, err := gear.Make(cat, "gavel_bat", gear.Prototype, rex, 117, rng.New(1451).Stream("test"))
	if err != nil || q.Name != "Gavel Bat Turbo" || q.Ability != "clutch_gene" {
		t.Fatalf("make prototype: %+v %v", q, err)
	}
	if _, err := gear.Make(cat, "piston_bat", gear.Standard, rex, 1, r); err == nil {
		t.Error("made a custom type as standard")
	}
	if _, err := gear.Make(cat, "gavel_bat", gear.Standard, rex, 10000, r); err == nil {
		t.Error("number 10000 accepted")
	}
}

func TestNames(t *testing.T) {
	cat := repoCatalog(t)
	jones := domain.Player{ID: "p_1", LastName: "Jones"}
	r := rand.New(rand.NewPCG(1, 2))
	p, err := gear.Make(cat, "living_glove", gear.Custom, jones, 3, r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Name, "Jones' ") || !strings.HasSuffix(p.Name, " Glove") || p.MadeFor != "p_1" {
		t.Errorf("custom name %q, made for %q", p.Name, p.MadeFor)
	}
	p, err = gear.Make(cat, "hover_cleats", gear.Prototype, jones, 2, r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Name, "Hover-Cleats ") || p.Ability != "speed_demon" || p.Serial != "hover-cleats-0002" {
		t.Errorf("prototype %+v", p)
	}
	if s, err := gear.Serial("piston_bat", 42); s != "piston-bat-0042" || err != nil {
		t.Errorf("serial %q %v", s, err)
	}
}

func TestStandardUpgradeKeepsAFour(t *testing.T) {
	cat := repoCatalog(t)
	r := rand.New(rand.NewPCG(3, 4))
	p, err := gear.Make(cat, "magnet_mitt", gear.Custom, domain.Player{ID: "p_1", LastName: "Ng"}, 1, r)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(p.Bonuses, map[string]int{"Hands": 4, "ArmStrength": 2}) || p.Total() != 6 {
		t.Errorf("bonuses %v", p.Bonuses)
	}
}

func TestStronger(t *testing.T) {
	std := gear.Piece{Serial: "a-0001", Rarity: gear.Standard, Bonuses: map[string]int{"Power": 4}}
	cases := []struct {
		name string
		a, b gear.Piece
	}{
		{"rarity", gear.Piece{Serial: "z-0001", Rarity: gear.Custom, Bonuses: map[string]int{"Power": 1}}, std},
		{"total", gear.Piece{Serial: "z-0001", Rarity: gear.Standard, Bonuses: map[string]int{"Power": 5}}, std},
		{"ability", gear.Piece{Serial: "z-0001", Rarity: gear.Standard, Bonuses: map[string]int{"Power": 4}, Ability: "x"}, std},
		{"serial", std, gear.Piece{Serial: "b-0001", Rarity: gear.Standard, Bonuses: map[string]int{"Power": 4}}},
	}
	for _, c := range cases {
		if !gear.Stronger(c.a, c.b) || gear.Stronger(c.b, c.a) {
			t.Errorf("%s: want a stronger than b", c.name)
		}
	}
}

func TestRollRarity(t *testing.T) {
	cfg := gear.DefaultConfig()
	r := rand.New(rand.NewPCG(9, 9))
	n := map[gear.Rarity]int{}
	for range 20000 {
		n[gear.RollRarity(r, cfg.RarityWeights)]++
	}
	// 75 / 20 / 5, within a few points.
	if n[gear.Standard] < 14500 || n[gear.Standard] > 15500 || n[gear.Custom] < 3600 || n[gear.Custom] > 4400 || n[gear.Prototype] < 800 || n[gear.Prototype] > 1200 {
		t.Errorf("rarities %v", n)
	}
	only := gear.Weights{Prototype: 1}
	if got := gear.RollRarity(r, only); got != gear.Prototype {
		t.Errorf("weights %+v gave %s", only, got)
	}
}

func TestConfig(t *testing.T) {
	cfg := gear.DefaultConfig()
	if cfg.RarityWeights != (gear.Weights{Standard: 75, Custom: 20, Prototype: 5}) || cfg.StartingGear.Rate != 0.10 {
		t.Errorf("defaults %+v", cfg)
	}
	for _, bad := range []string{
		"rarityWeights: {standard: 1}\nstartingGear: {rate: 0.1}\nextra: 1\n",
		"rarityWeights: {standard: -1, custom: 2}\nstartingGear: {rate: 0.1}\n",
		"rarityWeights: {standard: 0}\nstartingGear: {rate: 0.1}\n",
		"rarityWeights: {standard: 1}\nstartingGear: {rate: 1.5}\n",
	} {
		if _, err := gear.ParseConfig([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// The InPlay JSON keeps the snapshot's field names.
func TestInPlayJSON(t *testing.T) {
	b, _ := json.Marshal(gear.InPlay{Serial: "s", Name: "n", TypeID: "t", Slot: gear.SlotBat, Rarity: gear.Standard, Bonuses: map[string]int{"Power": 3}, Source: "starting"})
	if want := `{"serial":"s","name":"n","typeId":"t","slot":"bat","rarity":"standard","bonuses":{"Power":3},"source":"starting"}`; string(b) != want {
		t.Errorf("%s", b)
	}
}
