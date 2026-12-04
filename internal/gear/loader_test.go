package gear_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/gear"
)

// baseTypes is a small valid catalog: a Standard type for every slot and
// holder, a Custom and a Prototype type.
func baseTypes() []map[string]any {
	std := func(id, slot, attr, up string) map[string]any {
		return map[string]any{
			"id": id, "name": strings.ToUpper(id[:1]) + id[1:], "noun": "Thing", "description": "A thing.",
			"slot": slot, "rarity": "standard", "bonuses": map[string]int{attr: 3},
			"upgrade": map[string]any{"attr": up, "ability": "clutch_gene"}, "faction": "Gulp", "origin": "Gulp made it.",
		}
	}
	custom := map[string]any{
		"id": "fancy", "name": "Fancy", "noun": "Bat", "description": "Fancy.", "slot": "bat", "rarity": "custom",
		"bonuses": map[string]int{"Power": 4, "Gap": 2}, "upgrade": map[string]any{"ability": "clutch_gene"},
		"faction": "OmniDyne", "origin": "OmniDyne made it.",
	}
	proto := map[string]any{
		"id": "proto", "name": "Proto", "noun": "Bat", "description": "Proto.", "slot": "bat", "rarity": "prototype",
		"bonuses": map[string]int{"Power": 5}, "ability": "clutch_gene", "faction": "Helios", "origin": "Helios made it.",
	}
	return []map[string]any{
		std("bat", "bat", "Contact", "Eye"), std("glove", "glove", "Hands", "Range"), std("kit", "kit", "Speed", "Stealing"),
		custom, proto,
	}
}

func listFile(prefix string, n int, f func(i int) string) string {
	var b strings.Builder
	b.WriteString("# " + prefix + "\n")
	for i := range n {
		b.WriteString(f(i) + "\n")
	}
	return b.String()
}

// word is a capitalised, letters-only word for entry i.
func word(i int) string { return "Word" + string(rune('a'+i/26)) + string(rune('a'+i%26)) }

func catalogFS(t *testing.T, types []map[string]any, words, suffixes string) fstest.MapFS {
	t.Helper()
	raw, err := yaml.Marshal(types)
	if err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"gear.yaml":        {Data: raw},
		gear.WordsFile:     {Data: []byte(words)},
		gear.SuffixesFile:  {Data: []byte(suffixes)},
		"README.md":        {Data: []byte("ignored")},
		"notes/other.yaml": {Data: []byte("ignored: not in the root")},
	}
}

var (
	goodWords    = listFile("words", 40, word)
	goodSuffixes = listFile("suffixes", 10, func(i int) string { return fmt.Sprintf("S%d", i) })
)

func TestBaseCatalogIsValid(t *testing.T) {
	if _, err := gear.Load(catalogFS(t, baseTypes(), goodWords, goodSuffixes), gear.Options{Abilities: registry(t)}); err != nil {
		t.Fatal(err)
	}
}

// One failing case per rule (content/gear/README.md): each names the
// file, the type and the rule.
func TestValidationRules(t *testing.T) {
	reg := registry(t)
	set := func(i int, kv ...any) func([]map[string]any) {
		return func(ts []map[string]any) {
			for j := 0; j+1 < len(kv); j += 2 {
				if kv[j+1] == nil {
					delete(ts[i], kv[j].(string))
				} else {
					ts[i][kv[j].(string)] = kv[j+1]
				}
			}
		}
	}
	cases := []struct {
		name     string
		edit     func([]map[string]any)
		words    string
		suffixes string
		want     []string // all in one error line
	}{
		{name: "rule 1 id", edit: set(0, "id", "Bad-Id"), want: []string{"gear.yaml:", "rule 1", "id"}},
		{name: "rule 1 duplicate id", edit: set(1, "id", "bat"), want: []string{"gear.yaml:", " bat:", "rule 1", "duplicate id"}},
		{name: "rule 1 duplicate name", edit: set(1, "name", "Bat"), want: []string{" glove:", "rule 1", "name"}},
		{name: "rule 1 long name", edit: set(0, "name", strings.Repeat("x", 31)), want: []string{" bat:", "rule 1", "name"}},
		{name: "rule 1 quote in name", edit: set(0, "name", `Big "Bat"`), want: []string{" bat:", "rule 1"}},
		{name: "rule 1 noun", edit: set(0, "noun", ""), want: []string{" bat:", "rule 1", "noun"}},
		{name: "rule 1 description", edit: set(0, "description", strings.Repeat("x", 141)), want: []string{" bat:", "rule 1", "description"}},
		{name: "rule 2 slot", edit: set(0, "slot", "hat"), want: []string{" bat:", "rule 2", "slot"}},
		{name: "rule 2 rarity", edit: set(0, "rarity", "legendary"), want: []string{" bat:", "rule 2", "rarity"}},
		{name: "rule 3 unknown attribute", edit: set(0, "bonuses", map[string]int{"Luck": 3}), want: []string{" bat:", "rule 3", "Luck"}},
		{name: "rule 3 platoon attribute", edit: set(0, "bonuses", map[string]int{"VsLHP": 3}), want: []string{" bat:", "rule 3", "VsLHP"}},
		{name: "rule 3 zero", edit: set(3, "bonuses", map[string]int{"Power": 6, "Gap": 0}), want: []string{" fancy:", "rule 3", "Gap"}},
		{name: "rule 4 standard budget", edit: set(0, "bonuses", map[string]int{"Contact": 5}), want: []string{" bat:", "rule 4", "standard"}},
		{name: "rule 4 custom budget", edit: set(3, "bonuses", map[string]int{"Power": 4}), want: []string{" fancy:", "rule 4", "custom"}},
		{name: "rule 4 prototype budget", edit: set(4, "bonuses", map[string]int{"Power": 2, "Gap": 2}), want: []string{" proto:", "rule 4", "prototype"}},
		{name: "rule 4 prototype without ability", edit: set(4, "ability", nil), want: []string{" proto:", "rule 4", "needs an ability"}},
		{name: "rule 4 ability on a custom", edit: set(3, "ability", "clutch_gene"), want: []string{" fancy:", "rule 4", "only a prototype"}},
		{name: "rule 4 over 8", edit: set(4, "bonuses", map[string]int{"Power": 5, "Gap": 4}), want: []string{" proto:", "rule 4", "at most 8"}},
		{name: "rule 5 inert primary", edit: set(0, "bonuses", map[string]int{"Leadership": 3}), want: []string{" bat:", "rule 5", "Leadership"}},
		{name: "rule 5 composure not for a pitcher", edit: set(0, "bonuses", map[string]int{"Composure": 3}), want: []string{" bat:", "rule 5", "Composure"}},
		{name: "rule 5 inert secondary on a custom", edit: set(3, "bonuses", map[string]int{"Power": 4, "Stamina": 2}), want: []string{" fancy:", "rule 5", "Stamina"}},
		{name: "rule 5 inert secondary, ability doesn't scale", edit: set(4, "bonuses", map[string]int{"Power": 4, "Durability": 2}), want: []string{" proto:", "rule 5", "Durability"}},
		{name: "rule 5 inert upgrade attr", edit: set(0, "upgrade", map[string]any{"attr": "Leadership", "ability": "clutch_gene"}), want: []string{" bat:", "rule 5", "upgrade.attr"}},
		{name: "rule 6 unknown ability", edit: set(4, "ability", "nope"), want: []string{" proto:", "rule 6", "no such ability"}},
		{name: "rule 6 not drawable", edit: set(4, "ability", "strikeout_artist", "for", "position"), want: []string{" proto:", "rule 6", "strikeout_artist"}},
		{name: "rule 7 standard without upgrade attr", edit: set(0, "upgrade", map[string]any{"ability": "clutch_gene"}), want: []string{" bat:", "rule 7", "upgrade.attr"}},
		{name: "rule 7 upgrade attr on a custom", edit: set(3, "upgrade", map[string]any{"attr": "Eye", "ability": "clutch_gene"}), want: []string{" fancy:", "rule 7", "upgrade.attr"}},
		{name: "rule 7 upgrade attr is its own", edit: set(0, "upgrade", map[string]any{"attr": "Contact", "ability": "clutch_gene"}), want: []string{" bat:", "rule 7", "already"}},
		{name: "rule 7 no upgrade ability", edit: set(3, "upgrade", map[string]any{}), want: []string{" fancy:", "rule 7", "upgrade.ability"}},
		{name: "rule 7 prototype upgrade", edit: set(4, "upgrade", map[string]any{"ability": "clutch_gene"}), want: []string{" proto:", "rule 7", "can't be upgraded"}},
		{name: "rule 8 for", edit: set(0, "for", "everyone"), want: []string{" bat:", "rule 8", "for"}},
		{name: "rule 8 position", edit: set(0, "for", "position", "positions", []string{"P"}), want: []string{" bat:", "rule 8", `"P"`}},
		{name: "rule 8 positions without for", edit: set(0, "positions", []string{"C"}), want: []string{" bat:", "rule 8", "for: position"}},
		{name: "rule 9 faction", edit: set(0, "faction", "Acme"), want: []string{" bat:", "rule 9", "Acme"}},
		{name: "rule 9 origin", edit: set(0, "origin", " "), want: []string{" bat:", "rule 9", "origin"}},
		{name: "rule 10 lore name", edit: set(0, "description", "Signed by Kragg."), want: []string{" bat:", "rule 10", "Kragg"}},
		{name: "rule 11 no standard glove for a pitcher", edit: set(1, "for", "position"), want: []string{"rule 11", "glove", "a pitcher"}},
		{name: "rule 12 too few words", words: listFile("w", 39, word), want: []string{gear.WordsFile, "rule 12", "39 entries"}},
		{name: "rule 12 word not capitalised", words: goodWords + "lowercase\n", want: []string{gear.WordsFile, "rule 12", "capitalise"}},
		{name: "rule 12 word with a digit", words: goodWords + "Seven7\n", want: []string{gear.WordsFile, "rule 12", "letters"}},
		{name: "rule 12 duplicate word", words: goodWords + word(0) + "\n", want: []string{gear.WordsFile, "rule 12", "duplicate"}},
		{name: "rule 12 banned word", words: goodWords + "Gulpman\n", want: []string{gear.WordsFile, "rule 12", "Gulpman"}},
		{name: "rule 12 too few suffixes", suffixes: listFile("s", 9, func(i int) string { return fmt.Sprint(i) }), want: []string{gear.SuffixesFile, "rule 12", "9 entries"}},
		{name: "rule 12 long suffix", suffixes: goodSuffixes + "Hyperdrive2\n", want: []string{gear.SuffixesFile, "rule 12", "1-10"}},
		{name: "unknown key", edit: set(0, "colour", "red"), want: []string{" bat:", "unknown key colour"}},
		{name: "unknown upgrade key", edit: set(0, "upgrade", map[string]any{"attr": "Eye", "ability": "clutch_gene", "when": 1}), want: []string{" bat:", "unknown key upgrade.when"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts := baseTypes()
			for i := range ts {
				ts[i] = maps.Clone(ts[i])
			}
			if c.edit != nil {
				c.edit(ts)
			}
			words, suffixes := goodWords, goodSuffixes
			if c.words != "" {
				words = c.words
			}
			if c.suffixes != "" {
				suffixes = c.suffixes
			}
			_, err := gear.Load(catalogFS(t, ts, words, suffixes), gear.Options{Abilities: reg})
			if err == nil {
				t.Fatal("accepted")
			}
			for _, line := range strings.Split(err.Error(), "\n") {
				ok := true
				for _, w := range c.want {
					ok = ok && strings.Contains(line, w)
				}
				if ok {
					return
				}
			}
			t.Errorf("no line has all of %q:\n%v", c.want, err)
		})
	}
}

// Rule 5's allowed cases: Leadership as a secondary bonus on a Prototype
// whose ability scales with it (Captain, E24.4), and Composure as the
// primary bonus of a pitcher's piece.
func TestInertSecondaryOnAScaledPrototype(t *testing.T) {
	ts := baseTypes()
	ts[4]["bonuses"] = map[string]int{"Contact": 4, "Leadership": 2}
	ts[4]["ability"] = "captain"
	ts[2]["bonuses"] = map[string]int{"Composure": 3}
	ts[2]["for"] = "pitcher"
	ts = append(ts, map[string]any{
		"id": "kit2", "name": "Kit2", "noun": "Thing", "description": "A thing.", "slot": "kit", "rarity": "standard",
		"bonuses": map[string]int{"Speed": 3}, "for": "position", "upgrade": map[string]any{"attr": "Stealing", "ability": "clutch_gene"},
		"faction": "Gulp", "origin": "Gulp made it.",
	})
	if _, err := gear.Load(catalogFS(t, ts, goodWords, goodSuffixes), gear.Options{Abilities: registry(t)}); err != nil {
		t.Fatal(err)
	}
}

// testdata/minimal (cmd/seed's tests) stays valid.
func TestMinimalTestdata(t *testing.T) {
	if _, err := gear.LoadDir("testdata/minimal", gear.Options{Abilities: registry(t)}); err != nil {
		t.Fatal(err)
	}
}
