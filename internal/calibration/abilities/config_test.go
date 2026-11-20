package abilities

import (
	"strings"
	"testing"
)

func TestCommittedConfigLoads(t *testing.T) {
	c, err := LoadConfig("../../../config/ability_balance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.WinPctStrong != 0.03 || c.Thresholds["ba"] != 0.030 || c.Thresholds["k_pct"] != 0.030 {
		t.Errorf("the story's thresholds (3 pts of win%%, .030 BA, 3 pts K%%): %+v", c)
	}
	if z := c.z(); z < 1.959 || z > 1.961 {
		t.Errorf("z for 95%% = %v", z)
	}
	if _, err := ParsePosition("ss"); err != nil {
		t.Errorf("placements are case-insensitive: %v", err)
	}
}

func TestConfigValidation(t *testing.T) {
	good := func() string {
		var b strings.Builder
		b.WriteString("confidence: 0.95\nwinPctStrong: 0.03\nminProcsPerGame: 0.01\nsignZ: 3\nthresholds:\n")
		for _, n := range AllMetricNames() {
			b.WriteString("  " + n + ": 0.1\n")
		}
		return b.String()
	}
	if _, err := ParseConfig([]byte(good()), "good.yaml"); err != nil {
		t.Fatalf("a complete file: %v", err)
	}
	cases := []struct {
		name, yaml, want string
	}{
		{"unknown key", good() + "typo: 1\n", "typo"},
		{"confidence", strings.Replace(good(), "confidence: 0.95", "confidence: 1.5", 1), "confidence"},
		{"win pct", strings.Replace(good(), "winPctStrong: 0.03", "winPctStrong: 0", 1), "winPctStrong"},
		{"signZ", strings.Replace(good(), "signZ: 3", "signZ: -1", 1), "signZ"},
		{"missing threshold", strings.Replace(good(), "  ba: 0.1\n", "", 1), "thresholds.ba"},
		{"unknown threshold", good() + "  nope: 1\n", "thresholds.nope"},
		{"bad placement", good() + "placements:\n  human_vacuum: XX\n", "placements.human_vacuum"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseConfig([]byte(c.yaml), "x.yaml")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want mention of %q", err, c.want)
			}
		})
	}
}
