package gear

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
)

// The catalog's files (content/gear).
const (
	WordsFile    = "custom-words.txt"
	SuffixesFile = "model-suffixes.txt"
)

// Limits on the catalog's text.
const (
	maxName        = 30
	maxNoun        = 14
	maxDescription = 140
)

// Options are what validation needs besides the files.
type Options struct {
	// Abilities checks a type's ability and upgrade ability: they must
	// exist, be boons and be drawable by someone the type is handed to.
	Abilities *abilities.Registry
}

var (
	idRE     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	typeKeys = map[string]bool{
		"id": true, "name": true, "noun": true, "description": true, "slot": true, "rarity": true,
		"bonuses": true, "for": true, "positions": true, "ability": true, "upgrade": true,
		"faction": true, "origin": true,
	}
	upgradeKeys = map[string]bool{"attr": true, "ability": true}
	// fielding are the positions a type may be limited to (not P: a
	// pitcher's piece says for: pitcher).
	fielding = []string{"C", "1B", "2B", "3B", "SS", "LF", "CF", "RF"}
)

// LoadDir loads the catalog from a directory (normally content/gear).
func LoadDir(dir string, opts Options) (*Catalog, error) { return Load(os.DirFS(dir), opts) }

// Load reads every *.yaml file in fsys's root and the two name lists, and
// validates them. Every problem is reported together, each naming its
// file, line, type and rule.
func Load(fsys fs.FS, opts Options) (*Catalog, error) {
	if opts.Abilities == nil {
		return nil, errors.New("gear: Options.Abilities is required")
	}
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	c := &Catalog{types: map[string]Type{}}
	where := map[string]string{} // id -> file:line
	byName := map[string]string{}
	var errs []error
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if len(doc.Content) == 0 {
			continue
		}
		list := doc.Content[0]
		if list.Kind != yaml.SequenceNode {
			errs = append(errs, fmt.Errorf("%s:%d: want a list of gear types", name, list.Line))
			continue
		}
		for _, node := range list.Content {
			at := fmt.Sprintf("%s:%d", name, node.Line)
			var t Type
			problems := unknownKeys(node)
			if err := node.Decode(&t); err != nil {
				problems = append(problems, err)
			} else {
				if t.For == "" {
					t.For = ForAny
				}
				problems = append(problems, t.validate(opts.Abilities)...)
			}
			if prev, dup := where[t.ID]; dup && t.ID != "" {
				problems = append(problems, fmt.Errorf("rule 1: duplicate id (also at %s)", prev))
			}
			if prev, dup := byName[t.Name]; dup && t.Name != "" {
				problems = append(problems, fmt.Errorf("rule 1: name %q also used by %s", t.Name, prev))
			}
			if len(problems) > 0 {
				for _, p := range problems { // each on its own line, naming the file and type
					errs = append(errs, fmt.Errorf("%s %s: %w", at, t.ID, p))
				}
				continue
			}
			where[t.ID], byName[t.Name] = at, t.ID
			c.types[t.ID] = t
		}
	}
	if len(errs) == 0 {
		errs = append(errs, c.coverage()...)
	}
	if c.words, err = readList(fsys, WordsFile); err != nil {
		errs = append(errs, err)
	} else {
		errs = append(errs, checkWords(c.words)...)
	}
	if c.suffixes, err = readList(fsys, SuffixesFile); err != nil {
		errs = append(errs, err)
	} else {
		errs = append(errs, checkSuffixes(c.suffixes)...)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("gear: invalid catalog:\n%w", err)
	}
	return c, nil
}

// unknownKeys reports keys a type or its upgrade has that the format
// doesn't, with line numbers.
func unknownKeys(n *yaml.Node) []error {
	check := func(n *yaml.Node, allowed map[string]bool, path string) []error {
		if n.Kind != yaml.MappingNode {
			return nil
		}
		var errs []error
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; !allowed[k.Value] {
				errs = append(errs, fmt.Errorf("line %d: unknown key %s%s", k.Line, path, k.Value))
			}
		}
		return errs
	}
	errs := check(n, typeKeys, "")
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "upgrade" {
				errs = append(errs, check(n.Content[i+1], upgradeKeys, "upgrade.")...)
			}
		}
	}
	return errs
}

func isInert(key string) bool { return slices.Contains(InertAttrs, key) }

// standardAttr reports whether key is a 1-100 attribute (not a platoon one).
func standardAttr(key string) bool {
	d, ok := domain.AttrByKey(key)
	return ok && d.Min == 1 && d.Max == 100
}

// groups are the ability draw groups a type's holders belong to.
func (t Type) groups() []string {
	switch t.For {
	case ForPitcher:
		return []string{abilities.DrawPitcher}
	case ForPosition:
		return []string{abilities.DrawPosition}
	default:
		return []string{abilities.DrawPosition, abilities.DrawPitcher}
	}
}

// validate checks one type against rules 1-10 (README.md); every problem
// names its rule.
func (t Type) validate(reg *abilities.Registry) []error {
	var errs []error
	bad := func(rule int, format string, args ...any) {
		errs = append(errs, fmt.Errorf("rule %d: %s", rule, fmt.Sprintf(format, args...)))
	}
	// 1. Identity and text.
	if !idRE.MatchString(t.ID) {
		bad(1, "id %q: want ^[a-z][a-z0-9_]*$", t.ID)
	}
	if n := utf8.RuneCountInString(t.Name); n < 1 || n > maxName || strings.Contains(t.Name, `"`) {
		bad(1, "name %q: want 1-%d characters, no double quotes", t.Name, maxName)
	}
	if n := utf8.RuneCountInString(t.Noun); n < 1 || n > maxNoun {
		bad(1, "noun %q: want 1-%d characters", t.Noun, maxNoun)
	}
	if n := utf8.RuneCountInString(t.Description); n < 1 || n > maxDescription {
		bad(1, "description: %d characters, want 1-%d", n, maxDescription)
	}
	// 2. Slot and rarity.
	if t.Slot.order() < 0 {
		bad(2, "slot %q: want bat, glove or kit", t.Slot)
	}
	if t.Rarity.Rank() < 0 {
		bad(2, "rarity %q: want standard, custom or prototype", t.Rarity)
	}
	// 3. Bonus keys and values.
	keys := slices.Sorted(maps.Keys(t.Bonuses))
	for _, k := range keys {
		if !standardAttr(k) {
			bad(3, "bonus %s: not a 1-100 attribute", k)
		}
		if t.Bonuses[k] < 1 {
			bad(3, "bonus %s: %d, want at least 1", k, t.Bonuses[k])
		}
	}
	// 4. Budgets.
	total := Total(t.Bonuses)
	switch t.Rarity {
	case Standard:
		if len(keys) != 1 || total < 3 || total > 4 {
			bad(4, "a standard type has exactly 1 attribute worth 3-4 (has %d worth %d)", len(keys), total)
		}
	case Custom:
		if len(keys) != 2 || total < 5 || total > 7 {
			bad(4, "a custom type has exactly 2 attributes, 5-7 in total (has %d, %d)", len(keys), total)
		}
	case Prototype:
		if len(keys) < 1 || len(keys) > 2 || total < 5 || total > 7 {
			bad(4, "a prototype type has 1-2 attributes, 5-7 in total (has %d, %d)", len(keys), total)
		}
		if t.Ability == "" {
			bad(4, "a prototype type needs an ability")
		}
	}
	if t.Rarity != Prototype && t.Ability != "" {
		bad(4, "only a prototype type has an ability")
	}
	if total > MaxTotal {
		bad(4, "bonuses total %d, at most %d", total, MaxTotal)
	}
	// 5. What the engine reads.
	primary := Primary(t.Bonuses)
	if isInert(primary) {
		bad(5, "primary bonus %s: the engine never reads it", primary)
	}
	if primary == domain.Composure.String() && t.For != ForPitcher {
		bad(5, "primary bonus Composure: only for: pitcher (only the pitcher's counts)")
	}
	for _, k := range keys {
		if k == primary || !isInert(k) {
			continue
		}
		if t.Rarity != Prototype || t.Ability == "" || !slices.Contains(reg.ScalesWith(t.Ability), k) {
			bad(5, "bonus %s: the engine never reads it; only a prototype whose ability scales with it may carry it", k)
		}
	}
	if isInert(t.Upgrade.Attr) {
		bad(5, "upgrade.attr %s: the engine never reads it", t.Upgrade.Attr)
	}
	// 6. Abilities.
	for _, a := range []struct{ field, id string }{{"ability", t.Ability}, {"upgrade.ability", t.Upgrade.Ability}} {
		if a.id == "" {
			continue
		}
		info, ok := reg.Info(a.id)
		switch {
		case !ok:
			bad(6, "%s %q: no such ability", a.field, a.id)
		case info.Polarity == "negative":
			bad(6, "%s %q: not a boon", a.field, a.id)
		default:
			drawable := false
			for _, g := range t.groups() {
				drawable = drawable || slices.Contains(reg.Drawable(g), a.id)
			}
			if !drawable {
				bad(6, "%s %q: no holder this type is handed to (%s) may draw it", a.field, a.id, t.For)
			}
		}
	}
	// 7. Upgrades.
	switch {
	case t.Rarity == Standard && t.Upgrade.Attr == "":
		bad(7, "a standard type needs upgrade.attr")
	case t.Rarity != Standard && t.Upgrade.Attr != "":
		bad(7, "only a standard type has upgrade.attr")
	case t.Upgrade.Attr != "" && !standardAttr(t.Upgrade.Attr):
		bad(7, "upgrade.attr %s: not a 1-100 attribute", t.Upgrade.Attr)
	case t.Upgrade.Attr != "" && t.Bonuses[t.Upgrade.Attr] > 0:
		bad(7, "upgrade.attr %s: already the type's bonus", t.Upgrade.Attr)
	}
	if t.Rarity != Prototype && t.Upgrade.Ability == "" {
		bad(7, "a %s type needs upgrade.ability", t.Rarity)
	}
	if t.Rarity == Prototype && t.Upgrade.Ability != "" {
		bad(7, "a prototype type can't be upgraded: no upgrade.ability")
	}
	// 8. Who it's for.
	if t.For != ForAny && t.For != ForPosition && t.For != ForPitcher {
		bad(8, "for %q: want any, position or pitcher", t.For)
	}
	for _, p := range t.Positions {
		if !slices.Contains(fielding, p) {
			bad(8, "positions: %q is not a fielding position", p)
		}
	}
	if len(t.Positions) > 0 && t.For != ForPosition {
		bad(8, "positions need for: position")
	}
	// 9. Behind-the-scenes data.
	if !slices.Contains(Factions, t.Faction) {
		bad(9, "faction %q: not a known faction", t.Faction)
	}
	if strings.TrimSpace(t.Origin) == "" {
		bad(9, "origin is empty")
	}
	// 10. No lore characters.
	for _, s := range []string{t.Name, t.Noun, t.Description} {
		if w := gen.BannedWord(s, false); w != "" {
			bad(10, "%q names a lore character (%s)", s, w)
		}
	}
	return errs
}

// coverage is rule 11: whatever slot or rarity is rolled, every holder has
// a type to receive.
func (c *Catalog) coverage() []error {
	var errs []error
	holders := []struct {
		name    string
		pitcher bool
	}{{"a position player", false}, {"a pitcher", true}}
	can := func(t Type, pitcher bool) bool {
		if pitcher {
			return t.HandedTo(true, domain.PosP)
		}
		for _, p := range fielding {
			var pos domain.Position
			if err := pos.UnmarshalText([]byte(p)); err == nil && t.HandedTo(false, pos) {
				return true
			}
		}
		return false
	}
	for _, h := range holders {
		for _, s := range Slots {
			if !slices.ContainsFunc(c.Types(), func(t Type) bool { return t.Slot == s && t.Rarity == Standard && can(t, h.pitcher) }) {
				errs = append(errs, fmt.Errorf("rule 11: no standard %s type for %s", s, h.name))
			}
		}
		for _, r := range Rarities {
			if !slices.ContainsFunc(c.Types(), func(t Type) bool { return t.Rarity == r && can(t, h.pitcher) }) {
				errs = append(errs, fmt.Errorf("rule 11: no %s type for %s", r, h.name))
			}
		}
	}
	return errs
}

// readList returns a text file's non-empty, non-comment (#) lines,
// trimmed, in file order.
func readList(fsys fs.FS, name string) ([]string, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("rule 12: %w", err)
	}
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out, sc.Err()
}

// checkWords is rule 12 for custom-words.txt.
func checkWords(words []string) []error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: rule 12: %s", WordsFile, fmt.Sprintf(format, args...)))
	}
	if len(words) < 40 || len(words) > 120 {
		bad("%d entries, want 40-120", len(words))
	}
	seen := map[string]bool{}
	for i, w := range words {
		if seen[w] {
			bad("entry %d %q: duplicate", i+1, w)
		}
		seen[w] = true
		if n := utf8.RuneCountInString(w); n < 3 || n > 14 {
			bad("entry %d %q: want 3-14 characters", i+1, w)
		}
		if strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && r != ' ' && r != '-' }) >= 0 {
			bad("entry %d %q: letters, spaces and hyphens only", i+1, w)
		}
		for _, part := range strings.FieldsFunc(w, func(r rune) bool { return r == ' ' || r == '-' }) {
			if r, _ := utf8.DecodeRuneInString(part); !unicode.IsUpper(r) {
				bad("entry %d %q: capitalise each word", i+1, w)
				break
			}
		}
		if b := gen.BannedWord(w, false); b != "" {
			bad("entry %d %q: names a lore character (%s)", i+1, w, b)
		}
	}
	return errs
}

// checkSuffixes is rule 12 for model-suffixes.txt.
func checkSuffixes(suffixes []string) []error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: rule 12: %s", SuffixesFile, fmt.Sprintf(format, args...)))
	}
	if len(suffixes) < 10 || len(suffixes) > 40 {
		bad("%d entries, want 10-40", len(suffixes))
	}
	seen := map[string]bool{}
	for i, s := range suffixes {
		if seen[s] {
			bad("entry %d %q: duplicate", i+1, s)
		}
		seen[s] = true
		if n := utf8.RuneCountInString(s); n < 1 || n > 10 {
			bad("entry %d %q: want 1-10 characters", i+1, s)
		}
	}
	return errs
}
