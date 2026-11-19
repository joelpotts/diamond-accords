package gen

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"

	"baseball-sim/internal/domain"
)

func newTeamGen(t *testing.T, seed uint64) *TeamGenerator {
	t.Helper()
	g, err := NewTeamGenerator(seed, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func byID(ps []domain.Player) map[domain.PlayerID]domain.Player {
	m := make(map[domain.PlayerID]domain.Player, len(ps))
	for _, p := range ps {
		m[p.ID] = p
	}
	return m
}

// checkTeam asserts the structural rules a legal game needs.
func checkTeam(t *testing.T, tm domain.Team, ps []domain.Player) {
	t.Helper()
	if err := tm.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(ps) != domain.RosterSize {
		t.Fatalf("%s: %d players, want %d", tm.ID, len(ps), domain.RosterSize)
	}
	m := byID(ps)
	for _, p := range ps {
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		if len(p.Positions) != 1 {
			t.Fatalf("%s: %s has %d positions, want exactly 1", tm.ID, p.ID, len(p.Positions))
		}
	}
	for _, s := range tm.Lineup {
		if p := m[s.PlayerID]; p.Positions[0].Position != s.Position {
			t.Fatalf("%s: %s (%v) in lineup at %s", tm.ID, p.ID, p.Positions, s.Position)
		}
	}
	pitchers := 0
	for _, p := range ps {
		if p.CanPitch() {
			pitchers++
		}
	}
	if p := m[tm.Pitcher()]; pitchers != 1 || len(p.Pitches) == 0 {
		t.Fatalf("%s: %d pitchers; pitcher %q has %d pitches", tm.ID, pitchers, tm.Pitcher(), len(p.Pitches))
	}
}

func TestTeamsValidateAcrossSeeds(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		tm, ps := newTeamGen(t, seed).Team(TeamOptions{})
		checkTeam(t, tm, ps)
	}
}

// TestNothingIsOptimised guards the "fully random" rule for team building:
// the batting order isn't ranked (the pitcher bats anywhere, leadoff
// included), and the pitcher isn't picked for ability.
// Each check compares against what pure chance would give.
func TestNothingIsOptimised(t *testing.T) {
	onBase := func(p domain.Player) int { return p.Attrs.Get(domain.Contact) + p.Attrs.Get(domain.Eye) }
	leadoffBest, positions := 0, map[domain.Position]int{}
	var pitcherStuff, everyoneStuff float64
	const n = 400
	for seed := uint64(1); seed <= n; seed++ {
		tm, ps := newTeamGen(t, seed).Team(TeamOptions{})
		m := byID(ps)
		lu := tm.Lineup
		best := slices.MaxFunc(lu[:], func(a, b domain.LineupSlot) int { return onBase(m[a.PlayerID]) - onBase(m[b.PlayerID]) })
		if best.PlayerID == lu[0].PlayerID {
			leadoffBest++
		}
		positions[lu[0].Position]++
		stuff := func(p domain.Player) float64 {
			return float64(p.Attrs.Get(domain.Velocity) + p.Attrs.Get(domain.Movement) + p.Attrs.Get(domain.Control))
		}
		pitcherStuff += stuff(m[tm.Pitcher()])
		for _, p := range ps {
			everyoneStuff += stuff(p) / float64(len(ps))
		}
	}
	// Chance: the best of 9 bats leads off 1/9 of the time.
	if share := float64(leadoffBest) / n; share > 0.2 {
		t.Errorf("best on-base hitter leads off in %.0f%% of lineups; random would be ~11%%", 100*share)
	}
	if len(positions) != domain.LineupSize {
		t.Errorf("leadoff positions %v: every position should lead off sometimes", positions)
	}
	if d := (pitcherStuff - everyoneStuff) / n; math.Abs(d) > 4 {
		t.Errorf("pitcher's Velocity+Movement+Control exceeds the team average by %.1f; random should be ~0", d)
	}
}

func TestParks(t *testing.T) {
	domes, exposed, prevailing := 0, 0, 0
	for seed := uint64(1); seed <= 400; seed++ {
		tm, _ := newTeamGen(t, seed).Team(TeamOptions{})
		pk := tm.Park
		pts := pk.Dimensions.Points
		if !slices.IsSortedFunc(pts, func(a, b domain.FencePoint) int { return int(a.SprayDeg - b.SprayDeg) }) || len(pts) != 7 {
			t.Fatalf("%s: fence points %v", tm.ID, pts)
		}
		within := func(p domain.FencePoint, lo, hi float64) {
			if p.DistanceFt < lo || p.DistanceFt > hi {
				t.Fatalf("%s: %v ft at %v°, want %v-%v", tm.ID, p.DistanceFt, p.SprayDeg, lo, hi)
			}
		}
		within(pts[0], 310, 345) // LF line
		within(pts[6], 310, 345) // RF line
		within(pts[2], 360, 390) // gaps
		within(pts[4], 360, 390)
		within(pts[3], 395, 420) // CF
		for _, p := range pts {
			if p.WallHeightFt < 8 || p.WallHeightFt > 37 {
				t.Fatalf("%s: wall %v ft", tm.ID, p.WallHeightFt)
			}
		}
		if pk.HRFactor < 0.85 || pk.HRFactor > 1.15 || pk.HitFactor < 0.85 || pk.HitFactor > 1.15 {
			t.Fatalf("%s: factors %v / %v", tm.ID, pk.HRFactor, pk.HitFactor)
		}
		if pk.Dome {
			domes++
		}
		// Domes have no wind; other parks a profile, maybe with a prevailing direction.
		w := pk.Wind
		switch {
		case pk.Dome && w != (domain.WindExposure{}):
			t.Fatalf("%s: a dome with wind %+v", tm.ID, w)
		case !pk.Dome && (w.MeanMph < 4 || w.MeanMph > 15 || w.SDMph <= 0):
			t.Fatalf("%s: wind %+v", tm.ID, w)
		case w.Prevailing != "" && (!w.Prevailing.Valid() || w.Prevailing == domain.WindCalm):
			t.Fatalf("%s: prevailing %q", tm.ID, w.Prevailing)
		}
		if w.MeanMph >= 15 {
			exposed++
		}
		if w.Prevailing != "" {
			prevailing++
		}
	}
	if domes < 20 || domes > 60 {
		t.Errorf("%d domes in 400 parks, want about 40", domes)
	}
	if exposed < 8 || exposed > 35 || prevailing < 30 || prevailing > 80 {
		t.Errorf("%d exposed parks (want about 20) and %d with a prevailing wind (about 54) in 400", exposed, prevailing)
	}
	if NeutralPark("x").Wind != (domain.WindExposure{}) {
		t.Error("the neutral park has wind")
	}

	n := NeutralPark("x").Dimensions.Points
	for i := range n {
		if a, b := n[i], n[len(n)-1-i]; a.DistanceFt != b.DistanceFt || a.WallHeightFt != b.WallHeightFt {
			t.Fatalf("neutral park not symmetric: %v vs %v", a, b)
		}
	}
}

func TestGenerateLeague(t *testing.T) {
	cfg := testConfig(t)
	start := time.Now()
	gl, err := GenerateLeague(LeagueOptions{Seed: 1, Teams: 30, Leagues: 2, DivisionsPerLeague: 3}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("30-team league took %v, want < 1s", d)
	}
	if len(gl.Teams) != 30 || len(gl.Divisions) != 6 || len(gl.Leagues) != 2 || len(gl.Players) != 30*domain.RosterSize {
		t.Fatalf("got %d teams, %d divisions, %d leagues, %d players", len(gl.Teams), len(gl.Divisions), len(gl.Leagues), len(gl.Players))
	}
	perDiv := map[domain.DivisionID]int{}
	abbrevs := map[string]bool{}
	ids := map[domain.PlayerID]bool{}
	for _, tm := range gl.Teams {
		perDiv[tm.DivisionID]++
		if abbrevs[tm.Abbrev] || len(tm.Abbrev) != 3 {
			t.Errorf("abbreviation %q duplicate or not 3 letters", tm.Abbrev)
		}
		abbrevs[tm.Abbrev] = true
		div := gl.Divisions[slices.IndexFunc(gl.Divisions, func(d Division) bool { return d.ID == tm.DivisionID })]
		if div.LeagueID != tm.LeagueID {
			t.Errorf("%s: division %s is in %s, team says %s", tm.ID, div.ID, div.LeagueID, tm.LeagueID)
		}
	}
	for _, p := range gl.Players {
		if ids[p.ID] {
			t.Fatalf("duplicate player ID %s", p.ID)
		}
		ids[p.ID] = true
	}
	for id, n := range perDiv {
		if n != 5 {
			t.Errorf("division %s has %d teams, want 5", id, n)
		}
	}

	if _, err := GenerateLeague(LeagueOptions{Seed: 1, Teams: 6, Leagues: 2, DivisionsPerLeague: 1}, cfg); err != nil {
		t.Errorf("6-team dev league: %v", err)
	}
	for _, bad := range []LeagueOptions{
		{Teams: 7, Leagues: 2, DivisionsPerLeague: 1},
		{Teams: 0, Leagues: 1, DivisionsPerLeague: 1},
		{Teams: 70, Leagues: 2, DivisionsPerLeague: 5}, // more teams than mascots
	} {
		if _, err := GenerateLeague(bad, cfg); err == nil {
			t.Errorf("%+v: want error", bad)
		}
	}
}

func TestLeagueDeterministic(t *testing.T) {
	cfg := testConfig(t)
	gen := func(seed uint64) []byte {
		gl, err := GenerateLeague(LeagueOptions{Seed: seed, Teams: 12, Leagues: 2, DivisionsPerLeague: 2}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(gl)
		return b
	}
	a, b, c := gen(5), gen(5), gen(6)
	if !bytes.Equal(a, b) {
		t.Fatal("same seed produced different leagues")
	}
	if bytes.Equal(a, c) {
		t.Fatal("different seeds produced identical leagues")
	}
}

func TestCalibrationLeague(t *testing.T) {
	gl, err := GenerateLeague(LeagueOptions{Seed: 3, Teams: 6, Leagues: 1, DivisionsPerLeague: 2, Mode: ModeAllAverage, NeutralParks: true}, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range gl.Players {
		if p.Attrs != domain.DefaultAttributes() {
			t.Fatalf("%s: attributes not all average", p.ID)
		}
	}
	first := gl.Teams[0].Park
	for _, tm := range gl.Teams {
		pk := tm.Park
		pk.Name = first.Name // names carry the city; physics must be identical
		if b1, b2 := mustJSON(t, pk), mustJSON(t, first); !bytes.Equal(b1, b2) {
			t.Fatalf("%s park differs:\n%s\n%s", tm.ID, b1, b2)
		}
		if err := tm.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTeamGolden(t *testing.T) {
	tm, ps := newTeamGen(t, 7).Team(TeamOptions{})
	got, err := json.MarshalIndent(struct {
		Team    domain.Team     `json:"team"`
		Players []domain.Player `json:"players"`
	}{tm, ps}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "team_seed7.golden.json", got)
}
