package gen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/domain"
)

// E1.7: generated names follow lore.md.

func TestAbbreviations(t *testing.T) {
	for _, c := range []struct{ prefix, mascot, want string }{
		{"OmniDyne", "Ironclads", "ODI"},
		{"Gulp City", "Snackhawks", "GCS"},
		{"Forge-Tek", "Smelters", "FTS"},
		{"Helios", "Blackout", "HBL"},
		{"Gridwatch", "Linemen", "GLI"},
		{"Gulp", "Franks", "GFR"},
		{"SSN", "Reruns", "SSN"},
		{"NovaCast", "Static Kings", "NCS"},
	} {
		g := newTeamGen(t, 1)
		if got := g.abbrev(c.prefix, c.mascot); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.prefix, c.mascot, got, c.want)
		}
	}
	// Taken: the first letter plus later letters, in order.
	g := newTeamGen(t, 1)
	a, b := g.abbrev("SSN", "Reruns"), g.abbrev("SSN", "Ratings")
	if a != "SSN" || b == a || len(b) != 3 || b[0] != 'S' {
		t.Errorf("SSN twice: %s, %s", a, b)
	}
}

func TestBannedWords(t *testing.T) {
	for _, c := range []struct {
		s      string
		person bool
		want   string
	}{
		{"Kragg", false, "Kragg"},
		{"Sam Kragg", true, "Kragg"},
		{"Ampère Arena", false, "Ampère"},
		{"Rivet City", false, ""},
		{"Rivet", true, "Rivet"},
		{"Riveters", true, ""},
		{"Brownout", false, ""},
		{"Brownout", true, "Brownout"},
		{"Firewalls", false, ""},
		{"Splicers", false, ""},
	} {
		if got := bannedWord(c.s, c.person); got != c.want {
			t.Errorf("bannedWord(%q, %v) = %q, want %q", c.s, c.person, got, c.want)
		}
	}
}

// validNames is the committed content, which the tests below mutate.
func validNames(t *testing.T) Names {
	t.Helper()
	n := testConfig(t).Names
	// Deep enough copies for the mutations.
	n.First, n.Last, n.Nicknames = slices.Clone(n.First), slices.Clone(n.Last), slices.Clone(n.Nicknames)
	n.Teams.ParkTemplates = map[string]string{}
	for k, v := range testConfig(t).Names.Teams.ParkTemplates {
		n.Teams.ParkTemplates[k] = v
	}
	ss := make([]Sponsor, len(n.Teams.Sponsors))
	for i, s := range n.Teams.Sponsors {
		s.Prefixes, s.Mascots, s.Colors = slices.Clone(s.Prefixes), slices.Clone(s.Mascots), slices.Clone(s.Colors)
		s.Parks = slices.Clone(s.Parks)
		ss[i] = s
	}
	n.Teams.Sponsors = ss
	return n
}

func TestNamesValidate(t *testing.T) {
	if err := validNames(t).Validate(); err != nil {
		t.Fatalf("committed content: %v", err)
	}
	for _, c := range []struct {
		name   string
		mutate func(*Names)
		want   string
	}{
		{"bad colour", func(n *Names) { n.Teams.Sponsors[0].Colors[0] = "red" }, "want #rrggbb"},
		{"duplicate mascot", func(n *Names) { n.Teams.Sponsors[1].Mascots[0] = n.Teams.Sponsors[0].Mascots[0] }, "also a mascot of"},
		{"duplicate park", func(n *Names) { n.Teams.Sponsors[1].Parks[0].Name = n.Teams.Sponsors[0].Parks[0].Name }, "also a park of"},
		{"shared word", func(n *Names) { n.Teams.Sponsors[0].Prefixes[0] = "Steel" }, `share the word "steel"`},
		{"too long", func(n *Names) { n.Teams.Sponsors[0].Mascots[0] = "Extraordinarily Long Mascots" }, "longer than 20"},
		{"quote", func(n *Names) { n.Teams.Sponsors[0].Mascots[0] = `The "Bolts"` }, "quote"},
		{"unknown profile", func(n *Names) { n.Teams.Sponsors[0].Parks[0].Fits = []string{"windy"} }, `unknown profile "windy"`},
		{"missing template", func(n *Names) { delete(n.Teams.ParkTemplates, "dome") }, "parkTemplates.dome"},
		{"too few corps", func(n *Names) { n.Teams.Sponsors[0].Kind = KindIndependent }, "5 corps, want at least 6"},
		{"bad kind", func(n *Names) { n.Teams.Sponsors[0].Kind = "guild" }, `kind "guild"`},
		{"too few mascots", func(n *Names) { n.Teams.Sponsors[0].Mascots = n.Teams.Sponsors[0].Mascots[:3] }, "want at least 8"},
		{"lore character in a team", func(n *Names) { n.Teams.Sponsors[0].Prefixes[0] = "Kragg" }, `"Kragg", a lore character`},
		{"lore character as a surname", func(n *Names) { n.Last[0] = "Rivet" }, `last.txt: "Rivet" uses "Rivet"`},
		{"long nickname", func(n *Names) { n.Nicknames[0] = "The Duchess's Mistake" }, "longer than 18"},
		{"repeated surname", func(n *Names) { n.Last[1] = n.Last[0] }, "listed twice"},
		{"no neutral park", func(n *Names) { n.Teams.NeutralPark = "" }, "neutralPark is missing"},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := validNames(t)
			c.mutate(&n)
			err := n.Validate()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want it to mention %q", err, c.want)
			}
		})
	}
}

func TestLoadNamesRejectsUnknownKeys(t *testing.T) {
	_, err := LoadNamesFS(fstestNames(t, "leagues: [A]\nsponsor: []\n"))
	if err == nil || !strings.Contains(err.Error(), "field sponsor not found") {
		t.Errorf("err %v", err)
	}
}

// profileOf is the wind profile a generated park was drawn with: domes,
// then the profile's mean wind (park.go's windProfiles are unique there).
func profileOf(p domain.Park) string {
	if p.Dome {
		return "dome"
	}
	for _, wp := range windProfiles {
		if wp.name != "dome" && wp.meanMph == p.Wind.MeanMph {
			return wp.name
		}
	}
	return "?"
}

var upper3 = regexp.MustCompile(`^[A-Z]{3}$`)

func TestLeaguesFollowTheLore(t *testing.T) {
	cfg := testConfig(t)
	content := cfg.Names.Teams
	byKey := map[string]Sponsor{}
	corps := 0
	for _, s := range content.Sponsors {
		byKey[s.Key] = s
		if s.Kind == KindCorp {
			corps++
		}
	}
	seeds := 200
	if testing.Short() {
		seeds = 20
	}
	for _, size := range []struct{ teams, leagues, divisions int }{{6, 2, 1}, {20, 2, 2}, {30, 2, 3}, {48, 2, 4}} {
		for seed := 1; seed <= seeds; seed++ {
			where := fmt.Sprintf("%d teams, seed %d", size.teams, seed)
			gl, err := GenerateLeague(LeagueOptions{Seed: uint64(seed), Teams: size.teams, Leagues: size.leagues, DivisionsPerLeague: size.divisions}, cfg)
			if err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			seen := map[string]bool{}
			unique := func(kind, v string) {
				if seen[kind+strings.ToLower(v)] {
					t.Fatalf("%s: %s %q twice", where, kind, v)
				}
				seen[kind+strings.ToLower(v)] = true
			}
			perSponsor := map[string]int{}
			for i, tm := range gl.Teams {
				s := byKey[gl.Sponsors[i]]
				perSponsor[s.Key]++
				unique("team ", tm.City+" "+tm.Name)
				unique("mascot ", tm.Name)
				unique("abbrev ", tm.Abbrev)
				unique("park ", tm.Park.Name)
				if !upper3.MatchString(tm.Abbrev) {
					t.Fatalf("%s: abbreviation %q", where, tm.Abbrev)
				}
				if !slices.Contains(s.Prefixes, tm.City) || !slices.Contains(s.Mascots, tm.Name) {
					t.Fatalf("%s: %s %s is not all %s", where, tm.City, tm.Name, s.Key)
				}
				if tm.Colors[0] == tm.Colors[1] || !slices.Contains(s.Colors, tm.Colors[0]) || !slices.Contains(s.Colors, tm.Colors[1]) {
					t.Fatalf("%s: colours %v are not two of %s's", where, tm.Colors, s.Key)
				}
				profile := profileOf(tm.Park)
				if i := slices.IndexFunc(s.Parks, func(p ParkEntry) bool { return p.Name == tm.Park.Name }); i >= 0 {
					if !slices.Contains(s.Parks[i].Fits, profile) {
						t.Fatalf("%s: %s is a %s park", where, tm.Park.Name, profile)
					}
				} else if want := strings.ReplaceAll(content.ParkTemplates[profile], "{prefix}", tm.City); !strings.HasPrefix(tm.Park.Name, want) {
					t.Fatalf("%s: park %q, want %q (a %s park)", where, tm.Park.Name, want, profile)
				}
				for _, v := range []string{tm.City, tm.Name, tm.Park.Name} {
					if w := bannedWord(v, false); w != "" {
						t.Fatalf("%s: %q uses %q", where, v, w)
					}
				}
			}
			ceil := (size.teams + corps - 1) / corps
			for key, n := range perSponsor {
				if limit := map[string]int{KindCorp: ceil, KindIndependent: 1}[byKey[key].Kind]; n > limit {
					t.Fatalf("%s: %s has %d teams, want at most %d", where, key, n, limit)
				}
			}
			for _, s := range content.Sponsors {
				if s.Kind == KindCorp && perSponsor[s.Key] == 0 {
					t.Fatalf("%s: %s has no team", where, s.Key)
				}
				if size.teams == corps && s.Kind == KindCorp && perSponsor[s.Key] != 1 {
					t.Fatalf("%s: %s has %d teams, want 1", where, s.Key, perSponsor[s.Key])
				}
			}
			for _, p := range gl.Players {
				for _, v := range []string{p.FirstName, p.LastName} {
					if w := bannedWord(v, true); w != "" {
						t.Fatalf("%s: player %q uses %q", where, v, w)
					}
				}
				if w := bannedWord(p.Nickname, false); w != "" {
					t.Fatalf("%s: nickname %q uses %q", where, p.Nickname, w)
				}
			}
		}
	}
}

// The Cloudtop Park only ever floats in the wind; domes are domes.
func TestParkNamesFitTheirWind(t *testing.T) {
	cfg := testConfig(t)
	for seed := uint64(1); seed <= 100; seed++ {
		gl, err := GenerateLeague(LeagueOptions{Seed: seed, Teams: 30, Leagues: 2, DivisionsPerLeague: 3}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, tm := range gl.Teams {
			switch tm.Park.Name {
			case "Cloudtop Park":
				if profileOf(tm.Park) != "exposed" {
					t.Fatalf("seed %d: Cloudtop Park is %s", seed, profileOf(tm.Park))
				}
			case "The Greenhouse", "Spectacle Stadium", "The Cathedral":
				if !tm.Park.Dome {
					t.Fatalf("seed %d: %s is not a dome", seed, tm.Park.Name)
				}
			}
		}
	}
}

func TestLeagueAndDivisionNames(t *testing.T) {
	gl, err := GenerateLeague(LeagueOptions{Seed: 1, Teams: 20, Leagues: 2, DivisionsPerLeague: 2}, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range gl.Leagues {
		got = append(got, l.Name)
	}
	for _, d := range gl.Divisions {
		got = append(got, d.Name)
	}
	if want := []string{"Skyline League", "Canyon League", "Uptown", "Downtown", "Uptown", "Downtown"}; !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
	calib, err := GenerateLeague(LeagueOptions{Seed: 1, Teams: 6, Leagues: 1, DivisionsPerLeague: 2, Mode: ModeAllAverage, NeutralParks: true}, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range calib.Teams {
		if tm.Park.Name != "Accord Field" {
			t.Errorf("neutral park %q, want Accord Field", tm.Park.Name)
		}
	}
}

// Teams generated one at a time (simcli, engine tests) draw a sponsor and
// still never repeat a name, even past the content's mascots.
func TestStandaloneTeamsStayUnique(t *testing.T) {
	g := newTeamGen(t, 9)
	seen := map[string]bool{}
	for range 80 {
		tm, _ := g.Team(TeamOptions{})
		full := tm.City + " " + tm.Name
		if seen[tm.Name] || seen[tm.Abbrev] || seen["park:"+tm.Park.Name] {
			t.Fatalf("repeat: %s (%s) at %s", full, tm.Abbrev, tm.Park.Name)
		}
		seen[tm.Name], seen[tm.Abbrev], seen["park:"+tm.Park.Name] = true, true, true
	}
}

// fstestNames is a names directory with valid player lists and the given
// teams.yaml.
func fstestNames(t *testing.T, teamsYAML string) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"first.txt":     {Data: []byte("Ana\n")},
		"last.txt":      {Data: []byte("Voltz\n")},
		"nicknames.txt": {Data: []byte("Turbo\n")},
		"teams.yaml":    {Data: []byte(teamsYAML)},
	}
}

// E16.1: a minor sponsor needs an independent's minimums (4 mascots).
func TestMinorSponsorMinimums(t *testing.T) {
	n := validNames(t)
	i := slices.IndexFunc(n.Teams.Sponsors, func(s Sponsor) bool { return s.Kind == KindMinor })
	if i < 0 {
		t.Fatal("no minor sponsor in teams.yaml")
	}
	s := &n.Teams.Sponsors[i]
	s.Mascots = s.Mascots[:3]
	want := fmt.Sprintf("sponsor %d (%s): 3 mascots, want at least 4", i+1, s.Key)
	if err := n.Validate(); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err %v, want it to mention %q", err, want)
	}
}

// E16.1: minor sponsors are never dealt to, or drawn for, a random league;
// only an explicit sponsor key names a team after one.
func TestRandomLeaguesHaveNoMinorSponsors(t *testing.T) {
	cfg := testConfig(t)
	minor := map[string]bool{}
	for _, s := range cfg.Names.Teams.Sponsors {
		if s.Kind == KindMinor {
			minor[s.Key] = true
		}
	}
	if len(minor) != 10 {
		t.Fatalf("%d minor sponsors, want 10", len(minor))
	}
	seeds := 200
	if testing.Short() {
		seeds = 20
	}
	for _, size := range []struct{ teams, leagues, divisions int }{{6, 2, 1}, {20, 2, 2}, {30, 2, 3}, {48, 2, 4}} {
		for seed := 1; seed <= seeds; seed++ {
			gl, err := GenerateLeague(LeagueOptions{Seed: uint64(seed), Teams: size.teams, Leagues: size.leagues, DivisionsPerLeague: size.divisions}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			for i, key := range gl.Sponsors {
				if minor[key] {
					t.Fatalf("%d teams, seed %d: %s %s is sponsored by %s", size.teams, seed, gl.Teams[i].City, gl.Teams[i].Name, key)
				}
			}
		}
	}
	// Single teams drawn at random never get one either.
	g := newTeamGen(t, 3)
	for range 64 {
		if _, _, key := g.team(TeamOptions{}); minor[key] {
			t.Fatalf("a randomly drawn team got %s", key)
		}
	}
	// The random-league limit counts only dealable mascots.
	if got := cfg.Names.Teams.mascotCount(); got != 64 {
		t.Errorf("mascotCount %d, want 64", got)
	}
	if _, _, key := newTeamGen(t, 1).team(TeamOptions{Sponsor: "glamwave"}); key != "glamwave" {
		t.Errorf("explicit minor sponsor: got %s", key)
	}
}
