package simcfg_test

import (
	"os"
	"strings"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine"
)

const committed = "../../../config/sim.yaml"

func overrides(t *testing.T, sets ...string) []simcfg.Override {
	t.Helper()
	var out []simcfg.Override
	for _, s := range sets {
		o, err := simcfg.ParseOverride(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

// Overrides change the values, and the version is the one the edited file
// would give: they go through the same parsing.
func TestOverrides(t *testing.T) {
	base, err := simcfg.Load(committed)
	if err != nil {
		t.Fatal(err)
	}
	c, err := simcfg.LoadWithOverrides(committed, overrides(t,
		"pitch.zoneRate.base=0.5", "bip.outcomes[10].hr=0.1", "bip.battedBall.quality.barrelLA=[25, 31]",
		"params.bip.carry_ft.max=55"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Pitch.ZoneRate.Base != 0.5 || c.BIP.Outcomes[10].HR != 0.1 || c.BIP.BattedBall.Quality.BarrelLA[0] != 25 || c.Params["bip.carry_ft"].Max != 55 {
		t.Errorf("not applied: %+v %+v %v %+v", c.Pitch.ZoneRate, c.BIP.Outcomes[10], c.BIP.BattedBall.Quality.BarrelLA, c.Params["bip.carry_ft"])
	}
	if engine.Version(c) == engine.Version(base) {
		t.Error("the version didn't change")
	}

	// The same edit made to the file gives the same version.
	b, err := os.ReadFile(committed)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "zoneRate: { base: 0.495,", "zoneRate: { base: 0.5,", 1)
	if edited == string(b) {
		t.Fatal("the file edit didn't apply")
	}
	path := t.TempDir() + "/sim.yaml"
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	fromFile, err := simcfg.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	fromSet, err := simcfg.LoadWithOverrides(committed, overrides(t, "pitch.zoneRate.base=0.50"))
	if err != nil {
		t.Fatal(err)
	}
	if engine.Version(fromFile) != engine.Version(fromSet) {
		t.Errorf("file %s, override %s", engine.Version(fromFile), engine.Version(fromSet))
	}
}

func TestBadOverrides(t *testing.T) {
	for set, want := range map[string]string{
		"pitch.zoneRat.base=0.5":    "unknown key pitch.zoneRat",
		"pitch.zoneRate.base=2":     "zoneRate",         // validation: not a probability
		"pitch.zoneRate.base=abc":   "cannot unmarshal", // the wrong type
		"bip.outcomes[99].hr=0.1":   "out of range",
		"pitch.zoneRate[0].base=1":  "not a list index",
		"pitch.zoneRate.base.x=0.5": "unknown key",
	} {
		_, err := simcfg.LoadWithOverrides(committed, overrides(t, set))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (want %q)", set, err, want)
		}
	}
	for _, s := range []string{"novalue", "=1", "key="} {
		if _, err := simcfg.ParseOverride(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}
