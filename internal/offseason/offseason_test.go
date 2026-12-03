package offseason_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

func repoPool(t *testing.T) *offseason.CategoryPool {
	t.Helper()
	p, err := offseason.LoadCategories(os.DirFS("../../content/categories"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// entry is one valid category in YAML, numbered n.
func entry(n int, kind string) string {
	return fmt.Sprintf(`- id: cat_%d
  name: "Category %d"
  award: "Award %d"
  kind: %s
  scope: team
  stat: hr
  order: most
  tags: [power]
`, n, n, n, kind)
}

// validPool is 8 serious and 8 goofy categories: the smallest valid pool.
func validPool() string {
	var b strings.Builder
	for i := range 16 {
		kind := offseason.KindSerious
		if i >= 8 {
			kind = offseason.KindGoofy
		}
		b.WriteString(entry(i, kind))
	}
	return b.String()
}

func load(files map[string]string) (*offseason.CategoryPool, error) {
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return offseason.LoadCategories(fsys)
}

func TestLoadCategoriesValidation(t *testing.T) {
	if _, err := load(map[string]string{"a.yaml": validPool()}); err != nil {
		t.Fatalf("the valid pool: %v", err)
	}
	// Each case breaks the first category (a.yaml line 1, cat_0) one way.
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown key":          {"  order: most\n", "  order: most\n  sql: SELECT 1\n", "unknown key sql"},
		"bad id":               {"- id: cat_0", "- id: Cat-0", "want ^[a-z]"},
		"empty name":           {`name: "Category 0"`, `name: ""`, "name is empty"},
		"empty award":          {`award: "Award 0"`, `award: ""`, "award is empty"},
		"repeated award":       {`award: "Award 0"`, `award: "Award 1"`, "award \"Award 1\" already used"},
		"bad kind":             {"kind: serious", "kind: silly", "kind \"silly\""},
		"bad scope":            {"scope: team", "scope: league", "scope \"league\""},
		"bad order":            {"order: most", "order: lots", "order \"lots\""},
		"not a team metric":    {"stat: hr", "stat: longest_hr", "not a team metric"},
		"not a player metric":  {"scope: team\n  stat: hr", "scope: player\n  stat: rs", "not a player metric"},
		"no tags":              {"tags: [power]", "tags: []", "tags: 0, want 1 to 3"},
		"four tags":            {"tags: [power]", "tags: [power, eye, speed, gear]", "tags: 4, want 1 to 3"},
		"unknown tag":          {"tags: [power]", "tags: [moxie]", "tag \"moxie\": unknown"},
		"repeated tag":         {"tags: [power]", "tags: [power, power]", "tag \"power\": repeated"},
		"duplicate id (files)": {"", "", "duplicate id (also at a.yaml:1)"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"a.yaml": validPool()}
			if c.old == "" {
				files["b.yaml"] = strings.Replace(entry(0, offseason.KindGoofy), `"Award 0"`, `"Award 99"`, 1)
			} else {
				y := strings.Replace(validPool(), c.old, c.new, 1)
				if y == validPool() {
					t.Fatal("the replacement didn't apply")
				}
				files["a.yaml"] = y
			}
			_, err := load(files)
			if err == nil {
				t.Fatal("accepted")
			}
			at := "a.yaml:1 cat_0:"
			switch name {
			case "repeated award":
				at = "a.yaml:9 cat_1:" // the second use is the one reported
			case "duplicate id (files)":
				at = "b.yaml:1 cat_0:"
			case "bad id":
				at = "a.yaml:1 Cat-0:"
			}
			if msg := err.Error(); !strings.Contains(msg, at) || !strings.Contains(msg, c.want) {
				t.Errorf("%v\nwant %q and %q", err, at, c.want)
			}
		})
	}
	t.Run("too few of a kind", func(t *testing.T) {
		y := strings.Replace(validPool(), "kind: serious", "kind: goofy", 1)
		if _, err := load(map[string]string{"a.yaml": y}); err == nil || !strings.Contains(err.Error(), "pool: 7 serious, want at least 8") {
			t.Errorf("%v", err)
		}
	})
	t.Run("every problem at once", func(t *testing.T) {
		y := strings.Replace(strings.Replace(validPool(), "kind: serious", "kind: silly", 1), "tags: [power]\n- id: cat_1", "tags: [moxie]\n- id: cat_1", 1)
		_, err := load(map[string]string{"a.yaml": y})
		if err == nil || !strings.Contains(err.Error(), "silly") || !strings.Contains(err.Error(), "moxie") {
			t.Errorf("not all reported: %v", err)
		}
	})
}

func TestCheck(t *testing.T) {
	good := func() *offseason.SeasonStats {
		return &offseason.SeasonStats{
			SeasonID: "S",
			Teams:    []offseason.TeamStats{{TeamID: "A"}, {TeamID: "B"}},
			Players:  []offseason.PlayerStats{{PlayerID: "p1", TeamID: "A"}, {PlayerID: "p2", TeamID: "B"}},
		}
	}
	if err := good().Check(); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		mutate func(*offseason.SeasonStats)
		want   string
	}{
		"unsorted teams":   {func(s *offseason.SeasonStats) { s.Teams[0], s.Teams[1] = s.Teams[1], s.Teams[0] }, "teams not sorted"},
		"unsorted players": {func(s *offseason.SeasonStats) { s.Players[0], s.Players[1] = s.Players[1], s.Players[0] }, "players not sorted"},
		"duplicate team":   {func(s *offseason.SeasonStats) { s.Teams[1].TeamID = "A" }, "team A listed twice"},
		"duplicate player": {func(s *offseason.SeasonStats) { s.Players[1] = s.Players[0] }, "player p1 (A) listed twice"},
		"missing team":     {func(s *offseason.SeasonStats) { s.Players[1].TeamID = "Z" }, "team Z isn't in the season's teams"},
	} {
		s := good()
		c.mutate(s)
		if err := s.Check(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func cat(scope, stat, order string) offseason.Category {
	return offseason.Category{ID: "c_" + stat, Kind: offseason.KindSerious, Scope: scope, Stat: stat, Order: order}
}

// The story's worked example: most triples in a 6-team league.
func tripleStats() *offseason.SeasonStats {
	s := &offseason.SeasonStats{SeasonID: "S"}
	for _, x := range []struct {
		id string
		v  int
	}{{"commuters", 12}, {"drillers", 19}, {"gavels", 27}, {"hounds", 27}, {"scrubbers", 27}, {"snoozers", 31}} {
		s.Teams = append(s.Teams, offseason.TeamStats{TeamID: domain.TeamID(x.id), D3B: x.v, HR: x.v})
	}
	return s
}

func TestRankWorkedExample(t *testing.T) {
	s := tripleStats()
	c := cat(offseason.ScopeTeam, "d3b", offseason.OrderMost)
	got := offseason.Rank(c, s, 7)
	if len(got) != 6 {
		t.Fatalf("%d rows", len(got))
	}
	wantValues := []float64{31, 27, 27, 27, 19, 12}
	tied := map[domain.TeamID]bool{"gavels": true, "hounds": true, "scrubbers": true}
	for i, r := range got {
		if r.Rank != i+1 || r.Value != wantValues[i] || r.Tied != tied[r.TeamID] {
			t.Errorf("row %d: %+v", i, r)
		}
	}
	if got[0].TeamID != "snoozers" || got[4].TeamID != "drillers" || got[5].TeamID != "commuters" {
		t.Errorf("order %+v", got)
	}
	// Same seed: same order. Some other seed orders the three-way tie
	// differently.
	order := func(seed uint64) string {
		var ids []string
		for _, r := range offseason.Rank(c, s, seed)[1:4] {
			ids = append(ids, string(r.TeamID))
		}
		return strings.Join(ids, ",")
	}
	first := order(7)
	if order(7) != first {
		t.Error("not deterministic")
	}
	differs := false
	for seed := uint64(8); seed < 40 && !differs; seed++ {
		differs = order(seed) != first
	}
	if !differs {
		t.Error("the tie falls the same way for every seed")
	}

	// Fewest: the lowest total ranks 1.
	few := offseason.Rank(cat(offseason.ScopeTeam, "hr", offseason.OrderFewest), s, 7)
	if few[0].TeamID != "commuters" || few[0].Value != 12 || few[5].TeamID != "snoozers" {
		t.Errorf("fewest: %+v", few)
	}
}

func TestRankPlayerScope(t *testing.T) {
	s := &offseason.SeasonStats{SeasonID: "S",
		Teams: []offseason.TeamStats{{TeamID: "A"}, {TeamID: "B"}, {TeamID: "C"}},
		Players: []offseason.PlayerStats{
			{PlayerID: "a1", TeamID: "A", HRLongFt: 402}, {PlayerID: "a2", TeamID: "A", HRLongFt: 455},
			{PlayerID: "b1", TeamID: "B", HRLongFt: 455}, {PlayerID: "b2", TeamID: "B", HRLongFt: 455},
			{PlayerID: "c1", TeamID: "C"},
		}}
	c := cat(offseason.ScopePlayer, "longest_hr", offseason.OrderMost)
	got := offseason.Rank(c, s, 1)
	byTeam := map[domain.TeamID]offseason.Ranked{}
	for _, r := range got {
		byTeam[r.TeamID] = r
	}
	if r := byTeam["A"]; r.PlayerID != "a2" || r.Value != 455 || !r.Tied {
		t.Errorf("A: %+v", r)
	}
	if r := byTeam["B"]; r.PlayerID != "b1" && r.PlayerID != "b2" || r.Value != 455 {
		t.Errorf("B: %+v", r)
	}
	if r := byTeam["C"]; r.Rank != 3 || r.Value != 0 || r.Tied {
		t.Errorf("C: %+v", r)
	}
	// The tied players fall both ways over seeds.
	seen := map[domain.PlayerID]bool{}
	for seed := range uint64(40) {
		for _, r := range offseason.Rank(c, s, seed) {
			if r.TeamID == "B" {
				seen[r.PlayerID] = true
			}
		}
	}
	if !seen["b1"] || !seen["b2"] {
		t.Errorf("tied players picked: %v", seen)
	}
	// Fewest picks each team's lowest.
	few := offseason.Rank(cat(offseason.ScopePlayer, "longest_hr", offseason.OrderFewest), s, 1)
	for _, r := range few {
		if r.TeamID == "A" && (r.PlayerID != "a1" || r.Value != 402) {
			t.Errorf("fewest A: %+v", r)
		}
	}
}

func TestDegenerate(t *testing.T) {
	s := tripleStats()
	if offseason.Degenerate(cat(offseason.ScopeTeam, "d3b", offseason.OrderMost), s) {
		t.Error("triples are degenerate")
	}
	if !offseason.Degenerate(cat(offseason.ScopeTeam, "ability_triggers", offseason.OrderMost), s) {
		t.Error("all-zero ability triggers aren't degenerate")
	}
}

func TestMetrics(t *testing.T) {
	for _, keys := range [][]string{offseason.TeamMetricKeys(), offseason.PlayerMetricKeys()} {
		if !slices.IsSorted(keys) || len(keys) < 25 {
			t.Errorf("keys %v", keys)
		}
	}
	for _, c := range []struct {
		key  string
		v    float64
		want string
	}{{"avg", 0.2871, ".287"}, {"avg", 1, "1.000"}, {"hr", 41, "41"}} {
		m, _ := offseason.TeamMetric(c.key)
		if got := m.Display(c.v); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.key, c.v, got, c.want)
		}
	}
	m, _ := offseason.PlayerMetric("longest_hr")
	if got := m.Display(463); got != "463 ft" {
		t.Errorf("feet: %q", got)
	}
	p := offseason.PlayerStats{AB: 4, H: 2, D2B: 1, BB: 1}
	if m, _ := offseason.PlayerMetric("ops"); m.Player(&p) != p.OBP()+p.SLG() || p.SLG() != 0.75 || p.OBP() != 0.6 {
		t.Errorf("ops %v obp %v slg %v", m.Player(&p), p.OBP(), p.SLG())
	}
	if (offseason.PlayerStats{}).AVG() != 0 {
		t.Error("AVG with no at-bats")
	}
	tm, _ := offseason.TeamMetric("wild_hbp")
	if v := tm.Team(&offseason.TeamStats{WP: 3, PitchHBP: 4}); v != 7 {
		t.Errorf("wild_hbp %v", v)
	}
}

// randomStats is a 20-team season with random values, so no category is
// degenerate.
func randomStats(seed uint64) *offseason.SeasonStats {
	r := rand.New(rand.NewPCG(seed, 1))
	s := &offseason.SeasonStats{SeasonID: fmt.Sprint("S", seed)}
	n := func() int { return r.IntN(120) }
	for i := range 20 {
		tid := domain.TeamID(fmt.Sprintf("T%02d", i))
		s.Teams = append(s.Teams, offseason.TeamStats{TeamID: tid,
			W: n(), L: n(), RS: n(), RA: n(), AB: 4000 + n(), H: 1000 + n(), D2B: n(), D3B: n(), HR: n(), BB: n(), SO: n(),
			HBP: n(), SB: n(), CS: n(), SF: n(), Fouls: n(), Bunts: n(), AbilityTriggers: n(), PitchSO: n(), PitchBB: n(),
			PitchHR: n(), PitchHBP: n(), WP: n(), Errors: n(), DPTurned: n(), OneRunWins: n(), OneRunGames: n(),
			ComebackWins: n(), WalkOffLosses: n(), ExtraInningGames: n(), WorstLossMargin: n(), BestWinStreak: n(),
			WorstLossStreak: n()})
		for j := range 9 {
			s.Players = append(s.Players, offseason.PlayerStats{PlayerID: domain.PlayerID(fmt.Sprintf("P%02d%d", i, j)), TeamID: tid,
				LOB: n(), HBP: n(), PitchesSeen: n(), WTFlyouts: n(), HRLongFt: 300 + n()})
		}
	}
	return s
}

func TestDrawCategories(t *testing.T) {
	p := repoPool(t)
	n := 200
	if testing.Short() {
		n = 50
	}
	drawn := map[string]bool{}
	var last []string
	for seed := range uint64(n) {
		s := randomStats(seed)
		// Make one category degenerate: every team has 0 bunts.
		for i := range s.Teams {
			s.Teams[i].Bunts = 0
		}
		got, err := offseason.DrawCategories(p, s, last, seed)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := offseason.DrawCategories(p, s, last, seed)
		if !slices.EqualFunc(got, again, func(a, b offseason.Category) bool { return a.ID == b.ID }) {
			t.Fatalf("seed %d: not deterministic", seed)
		}
		if len(got) != offseason.DrawSize {
			t.Fatalf("seed %d: %d drawn", seed, len(got))
		}
		var ids []string
		for i, c := range got {
			want := offseason.KindSerious
			if i%2 == 1 {
				want = offseason.KindGoofy
			}
			if c.Kind != want {
				t.Fatalf("seed %d: #%d %s is %s, want %s (interleaved)", seed, i, c.ID, c.Kind, want)
			}
			if slices.Contains(last, c.ID) {
				t.Fatalf("seed %d: %s repeated from last week", seed, c.ID)
			}
			if c.ID == "most_bunts" {
				t.Fatalf("seed %d: drew the degenerate most_bunts", seed)
			}
			if slices.Contains(ids, c.ID) {
				t.Fatalf("seed %d: %s twice", seed, c.ID)
			}
			ids = append(ids, c.ID)
			drawn[c.ID] = true
		}
		last = ids
	}
	for _, id := range p.IDs() {
		if !drawn[id] && id != "most_bunts" {
			t.Errorf("%s never drawn in %d weeks", id, n)
		}
	}
}

func TestDrawCategoriesShortPools(t *testing.T) {
	p := repoPool(t)
	s := randomStats(1)
	// Everything degenerate except 3 serious categories: they're drawn alone.
	keep := map[string]bool{"most_stolen_bases": true, "most_doubles": true, "most_triples": true}
	flat := &offseason.SeasonStats{SeasonID: "flat"}
	for _, tm := range s.Teams {
		flat.Teams = append(flat.Teams, offseason.TeamStats{TeamID: tm.TeamID, SB: tm.SB, D2B: tm.D2B, D3B: tm.D3B})
	}
	got, err := offseason.DrawCategories(p, flat, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d drawn", len(got))
	}
	for _, c := range got {
		if !keep[c.ID] {
			t.Errorf("drew %s", c.ID)
		}
	}
	// Goofy short: serious fill in, and the extra serious go at the end.
	two := &offseason.SeasonStats{SeasonID: "two"}
	for _, tm := range s.Teams {
		two.Teams = append(two.Teams, offseason.TeamStats{TeamID: tm.TeamID, HR: tm.HR, D2B: tm.D2B, D3B: tm.D3B, SB: tm.SB,
			BB: tm.BB, PitchSO: tm.PitchSO, Fouls: tm.Fouls, CS: tm.CS})
	}
	got, err = offseason.DrawCategories(p, two, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	kinds := ""
	for _, c := range got {
		kinds += c.Kind[:1]
	}
	// Usable: 6 serious (home runs, doubles, triples, steals, walks,
	// strikeouts thrown) and 3 goofy (caught stealing, foul balls, fewest
	// home runs): 3 goofy and 5 serious.
	if len(got) != offseason.DrawSize || kinds != "sgsgsgss" {
		t.Errorf("draw %s (%d)", kinds, len(got))
	}
	// Nothing usable: an error naming the season.
	if _, err := offseason.DrawCategories(p, &offseason.SeasonStats{SeasonID: "empty", Teams: flat.Teams[:1]}, nil, 3); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("err %v", err)
	}
}
