package gen

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Names are what player, team, park and league names are drawn from
// (content/names, E1.7: in line with lore.md).
type Names struct {
	First, Last, Nicknames []string // players
	Teams                  TeamNames
}

// TeamNames are the sponsors of teams and the league's naming (teams.yaml).
type TeamNames struct {
	Leagues   []string         `yaml:"leagues"`
	Divisions map[int][]string `yaml:"divisions"`
	// NeutralPark names every neutral (calibration) park.
	NeutralPark string `yaml:"neutralPark"`
	// ParkTemplates name a park by its wind profile when its sponsor has no
	// unused park that fits; "{prefix}" is the team's prefix.
	ParkTemplates map[string]string `yaml:"parkTemplates"`
	Sponsors      []Sponsor         `yaml:"sponsors"`
}

// Sponsor is a megacorp, a licensed independent faction or a minor
// signatory that sponsors teams. Behind-the-scenes data: the generator uses it to name a team, its
// colours and its park, and it is never stored or sent anywhere.
type Sponsor struct {
	Key  string `yaml:"key"`
	Kind string `yaml:"kind"` // corp | independent | minor
	// Prefixes are the first part of a team's name (Team.City): the brand,
	// its subsidiaries and its districts.
	Prefixes []string    `yaml:"prefixes"`
	Mascots  []string    `yaml:"mascots"`
	Colors   []string    `yaml:"colors"` // #rrggbb
	Parks    []ParkEntry `yaml:"parks"`
}

// ParkEntry is a ballpark name and the wind profiles it suits.
type ParkEntry struct {
	Name string   `yaml:"name"`
	Fits []string `yaml:"fits"`
}

// Sponsor kinds. A minor signatory (E16.1, lore §4.8) sponsors one team
// of the persistent league (config/league.yaml) and is never dealt to a
// random league, so random leagues keep the teams they had before minors
// existed.
const (
	KindCorp        = "corp"
	KindIndependent = "independent"
	KindMinor       = "minor"
)

// Name limits (E1.7): a full team name fits a header, and a nickname is a
// player's short name on Live Board tiles.
const (
	maxNamePart = 20 // a prefix or mascot: a full team name is at most 41
	maxParkName = 30 // the lore's own "Gulp Field at MegaMart Plaza" is 28
	maxNickname = 18
	minCorps    = 6
)

// profiles are the parks' wind profiles, calm to wild (park.go).
var profiles = []string{"dome", "sheltered", "open", "gusty", "exposed"}

// Lore characters' names never appear in generated names (E1.7: narration
// names no lore characters). bannedAnywhere is checked in every name;
// bannedForPeople only in first and last names (Rivet City, the Firewalls
// and the nickname "Brownout" are fine; a player called Pixel is not).
var (
	bannedAnywhere = []string{
		"Kragg", "Hydraulix", "Splice", "Gnash", "Vexa", "Spectrum", "Aurel", "Cirrus", "Vane",
		"Stratos", "Gulpman", "Gulpy", "Overseer", "Ampère", "Kernel", "Fungo", "Segfault",
		"Whiskers", "Tusk", "Throttle", "Malarkey", "Rivetti",
	}
	bannedForPeople = []string{
		"Rivet", "Volume", "Marge", "Pixel", "Brisket", "Sevens", "Firewall", "Brownout", "Knuckle", "Bunt",
	}
)

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// LoadNames reads first.txt, last.txt, nicknames.txt and teams.yaml from
// dir (normally content/names) and validates them.
func LoadNames(dir string) (Names, error) { return LoadNamesFS(os.DirFS(dir)) }

// LoadNamesFS is LoadNames for any fs.FS.
func LoadNamesFS(fsys fs.FS) (Names, error) {
	var n Names
	for _, f := range []struct {
		file string
		dst  *[]string
	}{
		{"first.txt", &n.First},
		{"last.txt", &n.Last},
		{"nicknames.txt", &n.Nicknames},
	} {
		lines, err := readList(fsys, f.file)
		if err != nil {
			return Names{}, err
		}
		*f.dst = lines
	}
	data, err := fs.ReadFile(fsys, "teams.yaml")
	if err != nil {
		return Names{}, fmt.Errorf("gen: names: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&n.Teams); err != nil {
		return Names{}, fmt.Errorf("gen: names: teams.yaml: %w", err)
	}
	if err := n.Validate(); err != nil {
		return Names{}, err
	}
	return n, nil
}

// Validate reports every problem with the names, each naming the file and
// the entry.
func (n Names) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	for _, l := range []struct {
		file   string
		list   []string
		person bool
	}{{"first.txt", n.First, true}, {"last.txt", n.Last, true}, {"nicknames.txt", n.Nicknames, false}} {
		seen := map[string]bool{}
		for _, v := range l.list {
			if seen[v] {
				add("%s: %q listed twice", l.file, v)
			}
			seen[v] = true
			if w := bannedWord(v, l.person); w != "" {
				add("%s: %q uses %q, a lore character's name", l.file, v, w)
			}
			if strings.Contains(v, `"`) {
				add("%s: %q contains a double quote", l.file, v)
			}
		}
	}
	for _, v := range n.Nicknames {
		if len([]rune(v)) > maxNickname {
			add("nicknames.txt: %q is longer than %d characters", v, maxNickname)
		}
	}
	if err := n.Teams.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("gen: names: %w", errors.Join(errs...))
}

// Validate reports every problem with teams.yaml.
func (t TeamNames) Validate() error {
	var errs []error
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("teams.yaml: "+format, args...))
	}
	partMax := func(where, v string, limit int) {
		switch {
		case strings.TrimSpace(v) == "" || v != strings.TrimSpace(v):
			add("%s: %q is empty or padded", where, v)
		case len([]rune(v)) > limit:
			add("%s: %q is longer than %d characters", where, v, limit)
		case strings.ContainsAny(v, "\"\n\t"):
			add("%s: %q contains a quote or control character", where, v)
		}
		if w := bannedWord(v, false); w != "" {
			add("%s: %q uses %q, a lore character's name", where, v, w)
		}
	}
	part := func(where, v string) { partMax(where, v, maxNamePart) }

	for _, l := range t.Leagues {
		part("leagues", l)
	}
	for _, k := range sortedKeys(t.Divisions) {
		if len(t.Divisions[k]) != k {
			add("divisions %d: %d names, want %d", k, len(t.Divisions[k]), k)
		}
		for _, d := range t.Divisions[k] {
			if d != "" || k != 1 {
				part(fmt.Sprintf("divisions %d", k), d)
			}
		}
	}
	if t.NeutralPark == "" {
		add("neutralPark is missing")
	} else {
		partMax("neutralPark", t.NeutralPark, maxParkName)
	}
	for _, p := range profiles {
		if tpl := t.ParkTemplates[p]; !strings.Contains(tpl, "{prefix}") {
			add("parkTemplates.%s %q: want a template containing {prefix}", p, tpl)
		}
	}
	for _, k := range sortedKeys(t.ParkTemplates) {
		if !slices.Contains(profiles, k) {
			add("parkTemplates.%s: unknown profile (want one of %s)", k, strings.Join(profiles, ", "))
		}
	}

	keys, mascots, parks := map[string]bool{}, map[string]string{}, map[string]string{}
	corps := 0
	for i, s := range t.Sponsors {
		at := fmt.Sprintf("sponsor %d (%s)", i+1, s.Key)
		if s.Key == "" || keys[s.Key] {
			add("%s: key is empty or repeated", at)
		}
		keys[s.Key] = true
		minMascots := 4
		switch s.Kind {
		case KindCorp:
			corps++
			minMascots = 8
		case KindIndependent, KindMinor:
		default:
			add("%s: kind %q, want corp, independent or minor", at, s.Kind)
		}
		if len(s.Prefixes) < 2 {
			add("%s: %d prefixes, want at least 2", at, len(s.Prefixes))
		}
		if len(s.Mascots) < minMascots {
			add("%s: %d mascots, want at least %d", at, len(s.Mascots), minMascots)
		}
		if len(s.Colors) < 2 {
			add("%s: %d colours, want at least 2", at, len(s.Colors))
		}
		if len(s.Parks) == 0 {
			add("%s: no parks", at)
		}
		for _, p := range s.Prefixes {
			part(at+" prefix", p)
			if len(letters(p)) == 0 {
				add("%s prefix %q: no ASCII letter for the abbreviation", at, p)
			}
		}
		for _, m := range s.Mascots {
			part(at+" mascot", m)
			if prev, dup := mascots[strings.ToLower(m)]; dup {
				add("%s mascot %q: also a mascot of %s", at, m, prev)
			}
			mascots[strings.ToLower(m)] = s.Key
		}
		for _, p := range s.Prefixes {
			for _, m := range s.Mascots {
				if w := sharedWord(p, m); w != "" {
					add("%s: prefix %q and mascot %q share the word %q", at, p, m, w)
				}
			}
		}
		for _, c := range s.Colors {
			if !hexColor.MatchString(c) {
				add("%s colour %q: want #rrggbb", at, c)
			}
		}
		if len(s.Colors) != len(slices.Compact(slices.Sorted(slices.Values(lowerAll(s.Colors))))) {
			add("%s: a colour is listed twice", at)
		}
		for _, p := range s.Parks {
			partMax(at+" park", p.Name, maxParkName)
			if prev, dup := parks[strings.ToLower(p.Name)]; dup {
				add("%s park %q: also a park of %s", at, p.Name, prev)
			}
			parks[strings.ToLower(p.Name)] = s.Key
			if len(p.Fits) == 0 {
				add("%s park %q: fits no wind profile", at, p.Name)
			}
			for _, f := range p.Fits {
				if !slices.Contains(profiles, f) {
					add("%s park %q: unknown profile %q (want one of %s)", at, p.Name, f, strings.Join(profiles, ", "))
				}
			}
		}
	}
	if corps < minCorps {
		add("%d corps, want at least %d (every corp gets a team in a league of %d or more)", corps, minCorps, minCorps)
	}
	return errors.Join(errs...)
}

// mascotCount is how many teams the content can name in a random league:
// mascots are unique in a league, and minor sponsors are never dealt.
func (t TeamNames) mascotCount() int {
	n := 0
	for _, s := range t.Sponsors {
		if s.Kind != KindMinor {
			n += len(s.Mascots)
		}
	}
	return n
}

// words splits a name into words: letters and digits, case-folded.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// bannedWord is the first lore character's name used as a whole word in s,
// or "". person adds the names only people may not have.
func bannedWord(s string, person bool) string {
	ws := words(s)
	lists := [][]string{bannedAnywhere}
	if person {
		lists = append(lists, bannedForPeople)
	}
	for _, list := range lists {
		for _, b := range list {
			if slices.Contains(ws, strings.ToLower(b)) {
				return b
			}
		}
	}
	return ""
}

// sharedWord is a whole word a and b share, case-insensitive, or "".
// "Rivet City Riveters" passes: "rivet" isn't "riveters".
func sharedWord(a, b string) string {
	wb := words(b)
	for _, w := range words(a) {
		if slices.Contains(wb, w) {
			return w
		}
	}
	return ""
}

func lowerAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strings.ToLower(s)
	}
	return out
}

func sortedKeys[K int | string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// readList returns the non-empty, non-comment (#) lines of a file, trimmed,
// in file order.
func readList(fsys fs.FS, name string) ([]string, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("gen: names: %w", err)
	}
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("gen: names: %s: %w", name, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("gen: names: %s is empty", name)
	}
	return out, nil
}
