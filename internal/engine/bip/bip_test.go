package bip

import (
	"fmt"
	"math"
	"os"
	"slices"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
)

var constants = sync.OnceValue(func() engine.Constants {
	data, err := os.ReadFile("../../../config/sim.yaml")
	if err != nil {
		panic(err)
	}
	var c engine.Constants
	if err := yaml.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	if err := c.Validate(); err != nil {
		panic(err)
	}
	return c
})

// apply runs moves through the real rules core, so the scenarios also
// prove the moves are valid.
func apply(t *testing.T, outs int, on [3]bool, moves []state.RunnerMove) (state.GameState, state.Plan) {
	t.Helper()
	s := state.GameState{Innings: 9, Inning: 3, Half: state.Top, Outs: outs}
	for i := range 9 {
		s.Lineups[state.Away][i] = domain.PlayerID(fmt.Sprintf("a%d", i+1))
	}
	s.Pitcher[state.Home].ID = "h9"
	for i, occupied := range on {
		if occupied {
			s.Bases[i] = state.RunnerRef{PlayerID: domain.PlayerID(fmt.Sprintf("r%d", i+1)), ResponsiblePitcher: "h9"}
		}
	}
	plan, err := s.ApplyPlay(state.Play{Moves: moves}, "a1")
	if err != nil {
		t.Fatalf("invalid moves %v: %v", moves, err)
	}
	return s, plan
}

var (
	always = [4]float64{0, 0, 0, 0}             // every chance succeeds
	never  = [4]float64{0.99, 0.99, 0.99, 0.99} // every chance fails
)

func TestScenarios(t *testing.T) {
	c := constants().BIP
	t.Run("DP with a runner on first and nobody out", func(t *testing.T) {
		moves, kind := groundOutMoves(c, situation{on: [3]bool{true}, outs: 0}, 1, always)
		s, plan := apply(t, 0, [3]bool{true}, moves)
		if kind != groundDP || plan.Outs != 2 || s.Outs != 2 || !s.Bases[0].Empty() {
			t.Errorf("kind %v outs %d bases %v", kind, s.Outs, s.Runners())
		}
	})
	t.Run("sac fly with a runner on third and one out", func(t *testing.T) {
		moves, sac := flyOutMoves(c, situation{on: [3]bool{false, false, true}, outs: 1}, 0.9, true, always)
		s, plan := apply(t, 1, [3]bool{false, false, true}, moves)
		if !sac || plan.Runs != 1 || s.Outs != 2 {
			t.Errorf("sac %v runs %d outs %d", sac, plan.Runs, s.Outs)
		}
	})
	t.Run("no sac fly with two outs", func(t *testing.T) {
		moves, sac := flyOutMoves(c, situation{on: [3]bool{false, false, true}, outs: 2}, 0.9, true, always)
		_, plan := apply(t, 2, [3]bool{false, false, true}, moves)
		if sac || plan.Runs != 0 {
			t.Errorf("sac %v runs %d", sac, plan.Runs)
		}
	})
	t.Run("two-out ground out doesn't score the runner from third", func(t *testing.T) {
		for _, on := range [][3]bool{{false, false, true}, {true, false, true}, {true, true, true}} {
			moves, _ := groundOutMoves(c, situation{on: on, outs: 2}, 0, always)
			if _, plan := apply(t, 2, on, moves); plan.Runs != 0 {
				t.Errorf("bases %v: %d runs scored", on, plan.Runs)
			}
		}
	})
	t.Run("bases-loaded single scores at least the runner from third", func(t *testing.T) {
		for _, rolls := range [][4]float64{always, never} {
			moves := singleMoves(c, situation{on: [3]bool{true, true, true}}, false, rolls)
			s, plan := apply(t, 0, [3]bool{true, true, true}, moves)
			if plan.Runs < 1 || s.Bases[0].Empty() {
				t.Errorf("rolls %v: runs %d bases %v", rolls, plan.Runs, s.Runners())
			}
		}
	})
	t.Run("force at second puts the batter on first", func(t *testing.T) {
		moves, kind := groundOutMoves(c, situation{on: [3]bool{true}, outs: 1}, 0, [4]float64{0.99, 0.99, 0, 0.99})
		s, _ := apply(t, 1, [3]bool{true}, moves)
		if kind != groundForce || s.Outs != 2 || s.Bases[0].PlayerID != "a1" {
			t.Errorf("kind %v outs %d bases %v", kind, s.Outs, s.Runners())
		}
	})
}

// Every advancement function produces valid moves in every situation,
// whatever the rolls.
func TestMovesAreAlwaysValid(t *testing.T) {
	c := constants().BIP
	for mask := range 8 {
		on := [3]bool{mask&1 != 0, mask&2 != 0, mask&4 != 0}
		for outs := range 3 {
			for _, rolls := range [][4]float64{always, never, {0.3, 0.6, 0.2, 0.9}, {0.7, 0.1, 0.8, 0.05}} {
				s := situation{on: on, outs: outs}
				for name, moves := range map[string][]state.RunnerMove{
					"single": singleMoves(c, s, true, rolls), "double": doubleMoves(c, s, false, rolls),
					"triple": clearBases(s, 3), "hr": clearBases(s, 4), "error": errorMoves(s),
					"ground": first(groundOutMoves(c, s, 0.5, rolls)), "fly": first(flyOutMoves(c, s, 0.5, true, rolls)),
					"line": lineOutMoves(c, s, rolls),
				} {
					t.Run(fmt.Sprintf("%s/%v/%d", name, on, outs), func(t *testing.T) { apply(t, outs, on, moves) })
				}
			}
		}
	}
}

func first[A, B any](a A, _ B) A { return a }

// Zone tables are total and consistent with the spray sign.
func TestZones(t *testing.T) {
	for spray := -45.0; spray <= 45; spray += 0.5 {
		for _, z := range []zone{groundZone(spray, false), groundZone(spray, true), outfieldZone(spray, constants().BIP.Zones.Outfield), popupZone(spray)} {
			if z.name == "" || z.fielder == domain.PosUnknown || z.retriever == domain.PosUnknown {
				t.Fatalf("spray %v: incomplete zone %+v", spray, z)
			}
		}
		of := outfieldZone(spray, constants().BIP.Zones.Outfield).name
		if spray < -22 && !slices.Contains([]string{"left_line", "left_field"}, of) ||
			spray > 22 && !slices.Contains([]string{"right_line", "right_field"}, of) {
			t.Errorf("spray %v landed in %s", spray, of)
		}
	}
}

func TestOutcomeProbs(t *testing.T) {
	row := engine.OutcomeRow{Single: 0.2, Double: 0.05, Triple: 0.01, HR: 0.04}
	p := OutcomeProbs(row, 1, domain.Park{}, 0)
	if math.Abs(p.Out-0.7) > 1e-12 {
		t.Errorf("out = %v", p.Out)
	}
	good := OutcomeProbs(row, 1, domain.Park{}, 0.5) // a rangy fielder
	if !(good.Out > p.Out) || math.Abs(good.HR-p.HR) > 1e-12 {
		t.Errorf("fielder shift: %+v vs %+v", good, p)
	}
	hitters := OutcomeProbs(row, 1, domain.Park{HitFactor: 1.2, HRFactor: 1.5}, 0)
	if !(hitters.Single > p.Single && math.Abs(hitters.HR-0.06) < 1e-12) {
		t.Errorf("park factors: %+v", hitters)
	}
	huge := OutcomeProbs(engine.OutcomeRow{Single: 0.8, HR: 0.5}, 2, domain.Park{}, 0)
	if sum := huge.Single + huge.Double + huge.Triple + huge.HR + huge.Out; math.Abs(sum-1) > 1e-9 || huge.Out < 0 {
		t.Errorf("renormalized probs %+v sum to %v", huge, sum)
	}
}

// fakeSource returns average players.
type fakeSource struct{}

func (fakeSource) Player(id domain.PlayerID) domain.Player {
	return domain.Player{ID: id, Attrs: domain.DefaultAttributes(), Traits: domain.Traits{PullPct: 0.4, GroundBallPct: 0.44, Aggressiveness: 0.5}}
}
func (fakeSource) Eff(domain.PlayerID, domain.AttrID) float64 { return 50 }
func (fakeSource) Param(string) float64                       { return 0 }

// covers lists who can field each zone.
var covers = map[string][]domain.Position{}

func init() {
	for _, b := range infieldBins {
		covers[b.routine.name] = []domain.Position{b.routine.fielder, b.routine.retriever}
		covers[b.hole.name] = []domain.Position{b.hole.fielder, b.hole.retriever}
	}
	for _, z := range outfieldZones {
		covers[z.name] = []domain.Position{z.fielder}
	}
	covers["infield_in"] = append(popupFielders[:], domain.PosLF, domain.PosCF, domain.PosRF)
	covers["warning_track"] = []domain.Position{domain.PosLF, domain.PosCF, domain.PosRF}
}

// Every ball in play is self-consistent: hit type and quality as
// Classify puts them, zone on the spray's side, the fielder covering that zone, and
// moves the rules core accepts.
func TestBallInPlayConsistency(t *testing.T) {
	r := NewTableResolver(constants().BIP)
	var defense state.Alignment
	posOf := map[domain.PlayerID]domain.Position{}
	for pos := domain.PosP; pos <= domain.PosRF; pos++ {
		id := domain.PlayerID("f" + pos.String())
		defense[pos], posOf[id] = id, pos
	}
	streams := rng.New(5)
	seen := map[events.HitType]int{}
	for i := range 20000 {
		on := [3]bool{i&1 != 0, i&2 != 0, i&4 != 0}
		v := engine.PlayView{Outs: i % 3, BatterID: "b", PitcherID: "p", BattingSide: []domain.Hand{domain.HandR, domain.HandL}[i%2],
			Defense: defense, Players: fakeSource{}}
		for b, o := range on {
			if o {
				v.Bases[b] = domain.PlayerID(fmt.Sprintf("r%d", b+1))
			}
		}
		out := r.ResolveBIP(v, engine.ContactInfo{Quality: float64(i%100) / 100}, streams)
		bb := out.BattedBall
		seen[bb.HitType]++
		if ht, q := Classify(bb.ExitVelo, bb.LaunchAngle, constants().BIP.BattedBall); ht != bb.HitType || q != bb.Quality {
			t.Fatalf("%s/%s at %.1f mph, %.1f°: classifies as %s/%s", bb.HitType, bb.Quality, bb.ExitVelo, bb.LaunchAngle, ht, q)
		}
		if bb.Spray < -45 || bb.Spray > 45 || bb.ExitVelo < 35 || bb.ExitVelo > 120 {
			t.Fatalf("spray %.1f EV %.1f", bb.Spray, bb.ExitVelo)
		}
		if out.Result != engine.ResultHomeRun {
			if !slices.Contains(ZoneNames(), bb.Zone) {
				t.Fatalf("unknown zone %q", bb.Zone)
			}
			if len(out.FielderIDs) == 0 {
				t.Fatalf("zone %s fielded by nobody", bb.Zone)
			}
			// The fielder race (physics): infield zones are played by
			// infielders and outfield zones by outfielders, unless the ball
			// got through (a hit run down in the outfield); infield_in by
			// anyone who gets there.
			pos := posOf[out.FielderIDs[0]]
			outfieldZone := slices.Contains([]string{"left_line", "left_field", "left_center_gap", "center", "right_center_gap",
				"right_field", "right_line", "warning_track"}, bb.Zone)
			outfield := pos == domain.PosLF || pos == domain.PosCF || pos == domain.PosRF
			switch {
			case bb.Zone == "infield_in":
			case outfieldZone && !outfield && out.Result == engine.ResultOut:
				t.Fatalf("outfield zone %s fielded by %v (%s)", bb.Zone, out.FielderIDs, pos)
			case !outfieldZone && outfield && out.Result == engine.ResultOut:
				t.Fatalf("infield zone %s caught by %v (%s)", bb.Zone, out.FielderIDs, pos)
			}
		}
		apply(t, v.Outs, on, out.Moves)
	}
	if len(seen) != 4 {
		t.Errorf("hit types seen: %v", seen)
	}
}
