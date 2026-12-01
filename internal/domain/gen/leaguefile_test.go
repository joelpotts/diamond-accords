package gen

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// E16.1: the persistent league file (config/league.yaml).

func loadCommittedLeague(t *testing.T, file string) LeagueFile {
	t.Helper()
	f, err := LoadLeagueFile(filepath.Join("..", "..", "..", "config", file))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Validate(testConfig(t).Names.Teams); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return f
}

// The committed files validate and match the season configs' shapes
// (config/season.default.yaml: 20, 2, 2; config/season.dev.yaml: 6, 2, 1).
func TestCommittedLeagueFiles(t *testing.T) {
	full := loadCommittedLeague(t, "league.yaml")
	dev := loadCommittedLeague(t, "league.dev.yaml")
	for _, c := range []struct {
		file    string
		f       LeagueFile
		t, l, d int
	}{{"league.yaml", full, 20, 2, 2}, {"league.dev.yaml", dev, 6, 2, 1}} {
		if teams, leagues, divs := c.f.Shape(); teams != c.t || leagues != c.l || divs != c.d {
			t.Errorf("%s: shape (%d, %d, %d), want (%d, %d, %d)", c.file, teams, leagues, divs, c.t, c.l, c.d)
		}
	}
	all := full.Teams()
	for _, d := range dev.Teams() {
		i := slices.IndexFunc(all, func(t TeamEntry) bool { return t.ID == d.ID })
		if i < 0 {
			t.Errorf("league.dev.yaml: %s is not in league.yaml", d.ID)
			continue
		}
		if fmt.Sprint(all[i]) != fmt.Sprint(d) {
			t.Errorf("league.dev.yaml: %s is %+v, league.yaml has %+v", d.ID, d, all[i])
		}
	}
}

// Every abbrev in config/league.yaml is what the documented algorithm
// (TeamGenerator.abbrev, docs/generation.md "Abbreviations") gives in file
// order. Renaming a team means updating its abbrev, and this test says so.
func TestLeagueAbbreviationsFollowTheRule(t *testing.T) {
	g := newTeamGen(t, 1)
	for _, tm := range loadCommittedLeague(t, "league.yaml").Teams() {
		if got := g.abbrev(tm.Prefix, tm.Mascot); got != tm.Abbrev {
			t.Errorf("%s: abbrev %s, the rule gives %s", tm.ID, tm.Abbrev, got)
		}
	}
}

// IDs are the slug of "<prefix> <mascot>" (a convention, not a rule: IDs
// never change, even if a team is renamed later).
func TestLeagueIDsAreSlugs(t *testing.T) {
	slug := func(s string) string {
		var b strings.Builder
		dash := false
		for _, r := range strings.ToLower(s) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				if dash && b.Len() > 0 {
					b.WriteByte('-')
				}
				b.WriteRune(r)
				dash = false
			} else {
				dash = true
			}
		}
		return b.String()
	}
	for _, tm := range loadCommittedLeague(t, "league.yaml").Teams() {
		if want := slug(tm.Prefix + " " + tm.Mascot); tm.ID != want {
			t.Errorf("id %s, want %s", tm.ID, want)
		}
	}
}

// smallLeague is a valid 4-team file the rule cases below change.
const smallLeague = `seed: 7
leagues:
  - name: Skyline League
    divisions:
      - name: Uptown
        teams:
          - {id: omnidyne-ironclads, prefix: OmniDyne, mascot: Ironclads, abbrev: ODI, sponsor: omnidyne, park: The Foundry, colors: ["#4A4F55", "#D7262E"]}
          - {id: glamwave-sequins, prefix: Glamwave, mascot: Sequins, abbrev: GSE, sponsor: glamwave, park: The Runway, colors: ["#FF4FA3", "#C9C9D6"]}
  - name: Canyon League
    divisions:
      - name: Uptown
        teams:
          - {id: gulp-city-snackhawks, prefix: Gulp City, mascot: Snackhawks, abbrev: GCS, sponsor: gulp, park: The Snack Bowl, colors: ["#C8102E", "#FFC72C"]}
          - {id: cathedral-friars, prefix: Cathedral, mascot: Friars, abbrev: CFR, sponsor: horsehide, park: The Cathedral, colors: ["#8A8D8F", "#1F2A44"]}
`

func parseSmall(t *testing.T, src string) LeagueFile {
	t.Helper()
	f, err := ParseLeagueFile("league.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// team is a pointer to the n-th team (1-based, file order) for mutation.
func (f *LeagueFile) team(n int) *TeamEntry {
	for li := range f.Leagues {
		for di := range f.Leagues[li].Divisions {
			d := &f.Leagues[li].Divisions[di]
			if n <= len(d.Teams) {
				return &d.Teams[n-1]
			}
			n -= len(d.Teams)
		}
	}
	panic("no such team")
}

func TestLeagueFileValidate(t *testing.T) {
	names := testConfig(t).Names.Teams
	if err := parseSmall(t, smallLeague).Validate(names); err != nil {
		t.Fatalf("valid file: %v", err)
	}
	extra := TeamEntry{ID: "helios-blackout", Prefix: "Helios", Mascot: "Blackout", Abbrev: "HBL", Sponsor: "helios", Park: "The Reactor", Colors: []string{"#14213D", "#F28C28"}}
	for _, c := range []struct {
		name   string
		mutate func(*LeagueFile)
		want   string
	}{
		// 1. seed
		{"no seed", func(f *LeagueFile) { f.Seed = 0 }, "league.yaml: seed is missing or 0"},
		// 2. leagues
		{"no leagues", func(f *LeagueFile) { f.Leagues = nil }, "no leagues"},
		{"empty league name", func(f *LeagueFile) { f.Leagues[0].Name = "" }, `league 1 (): name "" is empty`},
		{"long league name", func(f *LeagueFile) { f.Leagues[0].Name = "The Extraordinary League" }, "longer than 20"},
		{"repeated league name", func(f *LeagueFile) { f.Leagues[1].Name = f.Leagues[0].Name }, "league 2 (Skyline League): name repeated"},
		{"league without divisions", func(f *LeagueFile) { f.Leagues[1].Divisions = nil }, "league 2 (Canyon League): no divisions"},
		{"uneven divisions", func(f *LeagueFile) {
			d := f.Leagues[1].Divisions[0]
			f.Leagues[1].Divisions = append(f.Leagues[1].Divisions, DivisionEntry{Name: "Downtown", Teams: d.Teams})
		}, "2 divisions, want 1 like the first league"},
		// 3. divisions
		{"empty division name", func(f *LeagueFile) { f.Leagues[0].Divisions[0].Name = " " }, `division 1 ( ): name " " is empty or padded`},
		{"repeated division name", func(f *LeagueFile) {
			l := &f.Leagues[0]
			l.Divisions = append(l.Divisions, DivisionEntry{Name: "Uptown", Teams: l.Divisions[0].Teams})
		}, "division 2 (Uptown): name repeated in its league"},
		{"one-team division", func(f *LeagueFile) { f.Leagues[1].Divisions[0].Teams = f.Leagues[1].Divisions[0].Teams[:1] }, "1 teams, want at least 2"},
		{"uneven teams", func(f *LeagueFile) {
			f.Leagues[1].Divisions[0].Teams = append(f.Leagues[1].Divisions[0].Teams, extra)
		}, "3 teams, want 2 like the first division"},
		// 4. ids
		{"bad id", func(f *LeagueFile) { f.team(1).ID = "OmniDyne_Ironclads" }, `team 1 (OmniDyne_Ironclads): id "OmniDyne_Ironclads", want lower-case`},
		{"double hyphen", func(f *LeagueFile) { f.team(1).ID = "omnidyne--ironclads" }, "want lower-case"},
		{"long id", func(f *LeagueFile) { f.team(1).ID = strings.Repeat("a", 41) }, "longer than 40"},
		{"repeated id", func(f *LeagueFile) { f.team(3).ID = "omnidyne-ironclads" }, "team 3 (omnidyne-ironclads): id also used by team 1"},
		// 5. sponsors
		{"unknown sponsor", func(f *LeagueFile) { f.team(2).Sponsor = "acme" }, `team 2 (glamwave-sequins): sponsor "acme" is not in teams.yaml`},
		{"shared sponsor", func(f *LeagueFile) {
			*f.team(3) = TeamEntry{ID: "rustline-smelters", Prefix: "Rustline", Mascot: "Smelters", Abbrev: "RSM", Sponsor: "omnidyne", Park: "Rivet Park", Colors: []string{"#4A4F55", "#1C1F22"}}
		}, "sponsor omnidyne also sponsors team 1"},
		// 6. prefix and mascot
		{"foreign prefix", func(f *LeagueFile) { f.team(1).Prefix = "Gulp" }, `prefix "Gulp" is not one of omnidyne's prefixes`},
		{"unknown mascot", func(f *LeagueFile) { f.team(2).Mascot = "Sequin" }, `team 2 (glamwave-sequins): mascot "Sequin" is not one of glamwave's mascots`},
		// 7. abbrev
		{"bad abbrev", func(f *LeagueFile) { f.team(1).Abbrev = "od1" }, `abbrev "od1", want three letters A-Z`},
		{"repeated abbrev", func(f *LeagueFile) { f.team(4).Abbrev = "ODI" }, `team 4 (cathedral-friars): abbrev "ODI" also used by team 1`},
		// 8. park
		{"foreign park", func(f *LeagueFile) { f.team(1).Park = "The Snack Bowl" }, `park "The Snack Bowl" is not one of omnidyne's parks`},
		// 9. colours
		{"one colour", func(f *LeagueFile) { f.team(1).Colors = f.team(1).Colors[:1] }, "1 colours, want 2"},
		{"foreign colour", func(f *LeagueFile) { f.team(1).Colors[1] = "#FFC72C" }, `colour "#FFC72C" is not one of omnidyne's colours`},
		{"same colour twice", func(f *LeagueFile) { f.team(1).Colors[1] = "#4a4f55" }, "both colours are #4A4F55"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := parseSmall(t, smallLeague)
			c.mutate(&f)
			err := f.Validate(names)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want it to mention %q", err, c.want)
			}
		})
	}
}

// Colours compare case-insensitively against teams.yaml.
func TestLeagueFileColoursIgnoreCase(t *testing.T) {
	f := parseSmall(t, smallLeague)
	f.team(1).Colors = []string{"#4a4f55", "#d7262e"}
	if err := f.Validate(testConfig(t).Names.Teams); err != nil {
		t.Error(err)
	}
}

// An invalid file reports every problem at once.
func TestLeagueFileReportsEveryProblem(t *testing.T) {
	f := parseSmall(t, smallLeague)
	f.Seed = 0
	f.team(1).Abbrev = "x"
	f.team(2).Mascot = "Nobody"
	err := f.Validate(testConfig(t).Names.Teams)
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != 3 {
		t.Fatalf("err %v, want 3 problems", err)
	}
}

func TestParseLeagueFileRejectsUnknownKeys(t *testing.T) {
	for _, c := range []struct{ name, old, new, want string }{
		{"top level", "seed: 7", "seed: 7\nseason: 1", "field season not found"},
		{"league", "  - name: Skyline League", "  - name: Skyline League\n    zone: north", "field zone not found"},
		{"division", "      - name: Uptown\n        teams:\n          - {id: omnidyne", "      - name: Uptown\n        size: 2\n        teams:\n          - {id: omnidyne", "field size not found"},
		{"team", "abbrev: ODI,", "abbrev: ODI, city: Rivet,", "field city not found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(smallLeague, c.old) {
				t.Fatalf("fixture lacks %q", c.old)
			}
			_, err := ParseLeagueFile("league.yaml", []byte(strings.Replace(smallLeague, c.old, c.new, 1)))
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "league.yaml") {
				t.Errorf("err %v, want it to mention %q", err, c.want)
			}
		})
	}
}

// Errors name the file they came from.
func TestLeagueFileErrorsNameTheFile(t *testing.T) {
	f, err := ParseLeagueFile("league.dev.yaml", []byte(smallLeague))
	if err != nil {
		t.Fatal(err)
	}
	f.Seed = 0
	if err := f.Validate(testConfig(t).Names.Teams); err == nil || !strings.Contains(err.Error(), "league.dev.yaml: seed") {
		t.Errorf("err %v", err)
	}
}
