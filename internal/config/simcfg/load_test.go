package simcfg

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine"
)

const committed = "../../../config/sim.yaml"

// The version of the committed config/sim.yaml. When you change a constant
// on purpose, update this string in the same commit: it is the version new
// games will record.
const committedVersion = "0.11.0+1a762f013a9a"

func TestLoadCommittedConfig(t *testing.T) {
	c, err := Load(committed)
	if err != nil {
		t.Fatal(err)
	}
	if got := engine.Version(c); got != committedVersion {
		t.Errorf("Version = %s, want %s (update committedVersion if the change is intended)", got, committedVersion)
	}
	if c.Pitch.ZoneRate.Base != 0.495 || c.BIP.BattedBall.EV.Base != 89.5 || len(c.BIP.Outcomes) != 24 {
		t.Errorf("values not loaded: %+v", c)
	}
}

func TestFormattingDoesNotChangeVersion(t *testing.T) {
	data, err := os.ReadFile(committed)
	if err != nil {
		t.Fatal(err)
	}
	// Rewrite the committed file: block style everywhere, every mapping's
	// keys in reverse order, no comments. Same values, different text.
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var restyle func(n *yaml.Node)
	restyle = func(n *yaml.Node) {
		n.Style = 0
		n.HeadComment, n.LineComment, n.FootComment = "", "", ""
		if n.Kind == yaml.MappingNode {
			var pairs [][2]*yaml.Node
			for i := 0; i+1 < len(n.Content); i += 2 {
				pairs = append(pairs, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
			}
			n.Content = n.Content[:0]
			for i := len(pairs) - 1; i >= 0; i-- {
				n.Content = append(n.Content, pairs[i][0], pairs[i][1])
			}
		}
		for _, c := range n.Content {
			restyle(c)
		}
	}
	restyle(&doc)
	reformatted, err := yaml.Marshal(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(reformatted) == string(data) {
		t.Fatal("reformatting changed nothing")
	}

	a, err := Load(committed)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadFS(fstest.MapFS{"sim.yaml": {Data: reformatted}}, "sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if engine.Version(a) != engine.Version(b) {
		t.Errorf("same values, different versions: %s vs %s", engine.Version(a), engine.Version(b))
	}
}

// edit returns the committed file with one substring replaced.
func edit(t *testing.T, old, repl string) []byte {
	t.Helper()
	data, err := os.ReadFile(committed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("committed sim.yaml has no %q", old)
	}
	return []byte(strings.Replace(string(data), old, repl, 1))
}

func TestErrorsNameTheKeyPath(t *testing.T) {
	tests := []struct {
		name, old, new string
		want           []string
	}{
		{"unknown key", "kControl: 0.6, perBall",
			"kControl: 0.6, kStuff: 1, perBall", []string{"pitch.zoneRate.kStuff: unknown key"}},
		{"unknown key in a table row", "quality: weak,   single",
			"quality: weak,   singel: 0, single", []string{"bip.outcomes[0].singel: unknown key"}},
		{"missing table row", "    - { hitType: pop_up,      quality: barrel",
			"    - { hitType: pop_up,      quality: solid", []string{"bip.outcomes: missing row pop_up/barrel", "pop_up/solid appears twice"}},
		{"misspelled section", "bip: #", "bipp: #", []string{"bipp: unknown key", "bip: missing"}},
		{"missing key", "kEye: 0.3 }", "}", []string{"pitch.swingInZone.kEye: missing"}},
		{"probability 1.2", "base: 0.495", "base: 1.2", []string{"pitch.zoneRate.base: 1.2, want a probability in (0, 1)"}},
		{"negative SD", "outOfZoneSD: 0.35", "outOfZoneSD: -0.35", []string{"pitch.location.outOfZoneSD: -0.35, want a standard deviation > 0"}},
		{"hit types out of order", "{ groundBall: 10, lineDrive: 25", "{ groundBall: 30, lineDrive: 25",
			[]string{"bip.battedBall.hitType: 30, 25, 50: want ascending"}},
		{"negative EV SD", "sd: 7.5, min: 35", "sd: -7.5, min: 35", []string{"bip.battedBall.ev.sd: -7.5, want a standard deviation > 0"}},
		{"unknown pitch kind", "Sinker: -5,", "Sinkr: -5,", []string{"bip.battedBall.la.pitchKind.Sinkr: unknown pitch kind"}},
		{"unknown model", "model: physics", "model: rubber", []string{`bip.model: "rubber", want table or physics`}},
		{"fence bands out of order", "outfield: [-38, -22", "outfield: [-22, -38", []string{"bip.zones.outfield[1]: -38, want ascending inside (-45, 45)"}},
		{"not a mapping", "pitch: # E2.3\n", "pitch: 7 # E2.3\nnot_pitch:\n", []string{"pitch: want a mapping"}},
		{"version 0", "version: 1", "version: 0", []string{"version: 0, want >= 1"}},
		{"missing clutchK", "clutchK: 0.30", "clutchk: 0.30", []string{"pressure.clutchK: missing", "pressure.clutchk: unknown key"}},
		{"negative clutchK", "clutchK: 0.30", "clutchK: -0.1", []string{"pressure.clutchK: -0.1, want >= 0"}},
		{"negative form.maxSD", "maxSD: 5", "maxSD: -1", []string{"form.maxSD: -1, want >= 0"}},
		{"zero form.clampSDs", "clampSDs: 2", "clampSDs: 0", []string{"form.clampSDs: 0, want a number > 0"}},
		{"missing form", "form: # E24.3", "frm: # E24.3", []string{"form: missing", "frm: unknown key"}},
		{"old composureK", "  rattle:\n", "  composureK: 0.2\n  rattle:\n", []string{"pitch.composureK: unknown key"}},
		{"missing rattle", "  rattle:\n", "  rattl:\n", []string{"pitch.rattle: missing", "pitch.rattl: unknown key"}},
		{"negative rattle hit", "    hit: 1.0\n", "    hit: -1.0\n", []string{"pitch.rattle.hit: -1, want >= 0"}},
		{"inningCarry above 1", "inningCarry: 0.5", "inningCarry: 1.5", []string{"pitch.rattle.inningCarry: 1.5, want a value in [0, 1]"}},
		{"settledAt above rattledAt", "settledAt: 2.0", "settledAt: 5.0", []string{"pitch.rattle: settledAt 5, rattledAt 4, max 6: want 0 < settledAt < rattledAt <= max"}},
		{"rattledAt above max", "rattledAt: 4.0", "rattledAt: 7.0", []string{"want 0 < settledAt < rattledAt <= max"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{"sim.yaml": {Data: edit(t, tt.old, tt.new)}}
			_, err := LoadFS(fsys, "sim.yaml")
			if err == nil {
				t.Fatal("want error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error does not contain %q:\n%v", w, err)
				}
			}
		})
	}
}

func TestMissingFile(t *testing.T) {
	if _, err := Load("testdata/nope.yaml"); err == nil {
		t.Fatal("want error")
	}
}
