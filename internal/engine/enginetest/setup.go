package enginetest

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/models"
	"baseball-sim/internal/engine/rng"
)

// Built-in names, so RandomSetup needs no files (this package is under the
// engine's purity rules).
var testNames = gen.Names{
	First:     []string{"Ana", "Ben", "Carmen", "Diego", "Eli", "Fatima", "Gus", "Hana", "Ivan", "Jo", "Kenji", "Lena"},
	Last:      []string{"Rivera", "Okafor", "Lindqvist", "Jones", "Sato", "Ortega", "Price", "Moreau", "Park", "Duarte", "Ikeda", "Novak"},
	Nicknames: []string{"Moonshot", "Rocket", "Tank", "Whiz"},
	Cities:    []string{"Panama City", "Prague", "Montreal", "Osaka", "Lagos", "Lima", "Oslo", "Perth"},
	Teams:     []string{"Badgers", "Mariachis", "Sultans", "Comets", "Owls", "Herons", "Yetis", "Gulls"},
}

// SetupOpt adjusts RandomSetup.
type SetupOpt func(*setupOpts)

type setupOpts struct {
	mode  *gen.Mode
	rules *engine.RuleSet
	pitch engine.PitchResolver
	bip   engine.BIPResolver
}

// WithMode fixes the generator mode (normally drawn from the seed).
func WithMode(m gen.Mode) SetupOpt { return func(o *setupOpts) { o.mode = &m } }

// WithRules replaces the default rules.
func WithRules(r engine.RuleSet) SetupOpt { return func(o *setupOpts) { o.rules = &r } }

// WithResolvers replaces the real pitch and ball-in-play models (e.g. with
// Stub{}).
func WithResolvers(p engine.PitchResolver, b engine.BIPResolver) SetupOpt {
	return func(o *setupOpts) { o.pitch, o.bip = p, b }
}

// RandomSetup is a game between two freshly generated teams, everything
// derived from seed: the teams, the generator mode (normal, spread or
// all-average with neutral parks), the parks and the game itself. It uses
// the real models with constants c unless WithResolvers says otherwise.
func RandomSetup(seed uint64, c engine.Constants, opts ...SetupOpt) engine.Setup {
	var o setupOpts
	for _, opt := range opts {
		opt(&o)
	}
	mode := []gen.Mode{gen.ModeNormal, gen.ModeNormal, gen.ModeNormal, gen.ModeSpread, gen.ModeAllAverage}[rng.Hash64(seed, "mode")%5]
	if o.mode != nil {
		mode = *o.mode
	}
	gl, err := gen.GenerateLeague(gen.LeagueOptions{
		Seed: rng.Hash64(seed, "league"), Teams: 2, Leagues: 1, DivisionsPerLeague: 1,
		Mode: mode, NeutralParks: mode == gen.ModeAllAverage,
	}, gen.DefaultConfig(testNames))
	if err != nil {
		panic(err) // fixed, valid inputs
	}
	byID := map[domain.PlayerID]domain.Player{}
	for _, p := range gl.Players {
		byID[p.ID] = p
	}
	var snaps [2]engine.TeamSnapshot
	for i, t := range gl.Teams {
		var ps []domain.Player
		for _, id := range t.Roster {
			ps = append(ps, byID[id])
		}
		if snaps[i], err = engine.NewTeamSnapshot(t, ps); err != nil {
			panic(err)
		}
	}

	rules := engine.DefaultRules()
	rules.MaxInnings = 50
	if o.rules != nil {
		rules = *o.rules
	}
	// The real models, including the running game (E2b.5), unless a test
	// swaps one out: then no chaos, so stubs see only what they script.
	p, b, chaos := models.New(c)
	if o.pitch != nil || o.bip != nil {
		chaos = nil
	}
	if o.pitch != nil {
		p = o.pitch
	}
	if o.bip != nil {
		b = o.bip
	}
	return engine.Setup{
		GameID: fmt.Sprintf("rand-%d", seed), Seed: seed, Away: snaps[0], Home: snaps[1], Rules: rules,
		Version: engine.Version(c), Constants: c, Pitch: p, BIP: b, Chaos: chaos,
	}
}
