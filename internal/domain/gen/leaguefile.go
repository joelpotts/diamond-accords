package gen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// LeagueFile is config/league.yaml: the persistent league's starting state
// and identity (E16.1, M5 plan §3.1). The same file gives the same league
// after any restart or rebuild. Players aren't in it: E16.2 generates them
// from the seed and each team's ID.
type LeagueFile struct {
	Seed    uint64        `yaml:"seed"`
	Leagues []LeagueEntry `yaml:"leagues"`

	name string // the file's base name, for errors
}

// LeagueEntry is a league and its divisions, in file order.
type LeagueEntry struct {
	Name      string          `yaml:"name"`
	Divisions []DivisionEntry `yaml:"divisions"`
}

// DivisionEntry is a division and its teams, in file order.
type DivisionEntry struct {
	Name  string      `yaml:"name"`
	Teams []TeamEntry `yaml:"teams"`
}

// TeamEntry is one team. ID is stable forever (URLs, history and the
// database key on it). Sponsor is behind-the-scenes data: it picks the
// name lists, colours and park pool, and is never stored or sent.
type TeamEntry struct {
	ID      string   `yaml:"id"`
	Prefix  string   `yaml:"prefix"`
	Mascot  string   `yaml:"mascot"`
	Abbrev  string   `yaml:"abbrev"`
	Sponsor string   `yaml:"sponsor"`
	Park    string   `yaml:"park"`
	Colors  []string `yaml:"colors"`
}

// League file limits.
const (
	maxLeagueName = 20
	maxTeamID     = 40
)

var (
	teamIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	abbrevPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// LoadLeagueFile reads and decodes a league file (unknown keys are errors).
// It doesn't validate: call Validate with the loaded names.
func LoadLeagueFile(path string) (LeagueFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return LeagueFile{}, fmt.Errorf("gen: league file: %w", err)
	}
	return ParseLeagueFile(filepath.Base(path), data)
}

// ParseLeagueFile is LoadLeagueFile for bytes; name is used in errors.
func ParseLeagueFile(name string, data []byte) (LeagueFile, error) {
	var f LeagueFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return LeagueFile{}, fmt.Errorf("gen: league file: %s: %w", name, err)
	}
	f.name = name
	return f, nil
}

// Teams lists every team in file order (league, division, team).
func (f LeagueFile) Teams() []TeamEntry {
	var out []TeamEntry
	for _, l := range f.Leagues {
		for _, d := range l.Divisions {
			out = append(out, d.Teams...)
		}
	}
	return out
}

// Shape is the league's size, for the season config: teams, leagues and
// divisions per league (the first league's; Validate makes them equal).
func (f LeagueFile) Shape() (teams, leagues, divisionsPerLeague int) {
	if len(f.Leagues) > 0 {
		divisionsPerLeague = len(f.Leagues[0].Divisions)
	}
	return len(f.Teams()), len(f.Leagues), divisionsPerLeague
}

// Validate reports every problem with the file against the names in
// content/names (teams.yaml), each naming the file and the team, league or
// division.
func (f LeagueFile) Validate(names TeamNames) error {
	file := f.name
	if file == "" {
		file = "league.yaml"
	}
	var errs []error
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf(file+": "+format, args...))
	}
	name := func(where, v string) {
		switch {
		case strings.TrimSpace(v) == "" || v != strings.TrimSpace(v):
			add("%s: name %q is empty or padded", where, v)
		case len([]rune(v)) > maxLeagueName:
			add("%s: name %q is longer than %d characters", where, v, maxLeagueName)
		}
	}

	if f.Seed == 0 {
		add("seed is missing or 0")
	}
	if len(f.Leagues) == 0 {
		add("no leagues")
	}
	leagueNames := map[string]bool{}
	divCount, teamCount := -1, -1
	for li, l := range f.Leagues {
		at := fmt.Sprintf("league %d (%s)", li+1, l.Name)
		name(at, l.Name)
		if leagueNames[l.Name] {
			add("%s: name repeated", at)
		}
		leagueNames[l.Name] = true
		switch {
		case len(l.Divisions) == 0:
			add("%s: no divisions", at)
		case divCount < 0:
			divCount = len(l.Divisions)
		case len(l.Divisions) != divCount:
			add("%s: %d divisions, want %d like the first league", at, len(l.Divisions), divCount)
		}
		divNames := map[string]bool{}
		for di, d := range l.Divisions {
			dat := fmt.Sprintf("%s division %d (%s)", at, di+1, d.Name)
			name(dat, d.Name)
			if divNames[d.Name] {
				add("%s: name repeated in its league", dat)
			}
			divNames[d.Name] = true
			switch {
			case len(d.Teams) < 2:
				add("%s: %d teams, want at least 2", dat, len(d.Teams))
			case teamCount < 0:
				teamCount = len(d.Teams)
			case len(d.Teams) != teamCount:
				add("%s: %d teams, want %d like the first division", dat, len(d.Teams), teamCount)
			}
		}
	}

	sponsors := map[string]Sponsor{}
	for _, s := range names.Sponsors {
		sponsors[s.Key] = s
	}
	ids, abbrevs, used := map[string]int{}, map[string]int{}, map[string]int{}
	for i, t := range f.Teams() {
		n := i + 1
		at := fmt.Sprintf("team %d (%s)", n, t.ID)
		switch {
		case !teamIDPattern.MatchString(t.ID):
			add("%s: id %q, want lower-case words joined by single hyphens (a-z, 0-9)", at, t.ID)
		case len(t.ID) > maxTeamID:
			add("%s: id is longer than %d characters", at, maxTeamID)
		}
		if prev, dup := ids[t.ID]; dup {
			add("%s: id also used by team %d", at, prev)
		} else {
			ids[t.ID] = n
		}
		if !abbrevPattern.MatchString(t.Abbrev) {
			add("%s: abbrev %q, want three letters A-Z", at, t.Abbrev)
		} else if prev, dup := abbrevs[t.Abbrev]; dup {
			add("%s: abbrev %q also used by team %d", at, t.Abbrev, prev)
		} else {
			abbrevs[t.Abbrev] = n
		}

		s, ok := sponsors[t.Sponsor]
		if !ok {
			add("%s: sponsor %q is not in teams.yaml", at, t.Sponsor)
			continue // the name checks below need the sponsor's lists
		}
		if prev, dup := used[t.Sponsor]; dup {
			add("%s: sponsor %s also sponsors team %d", at, t.Sponsor, prev)
		} else {
			used[t.Sponsor] = n
		}
		if !slices.Contains(s.Prefixes, t.Prefix) {
			add("%s: prefix %q is not one of %s's prefixes", at, t.Prefix, s.Key)
		}
		if !slices.Contains(s.Mascots, t.Mascot) {
			add("%s: mascot %q is not one of %s's mascots", at, t.Mascot, s.Key)
		}
		if !slices.ContainsFunc(s.Parks, func(p ParkEntry) bool { return p.Name == t.Park }) {
			add("%s: park %q is not one of %s's parks", at, t.Park, s.Key)
		}
		if len(t.Colors) != 2 {
			add("%s: %d colours, want 2", at, len(t.Colors))
			continue
		}
		sc := lowerAll(s.Colors)
		for _, c := range t.Colors {
			if !slices.Contains(sc, strings.ToLower(c)) {
				add("%s: colour %q is not one of %s's colours", at, c, s.Key)
			}
		}
		if strings.EqualFold(t.Colors[0], t.Colors[1]) {
			add("%s: both colours are %s", at, t.Colors[0])
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("gen: league file: %w", errors.Join(errs...))
}
