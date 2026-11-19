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
// engine's purity rules). A small copy of content/names in the lore's
// style (E1.7): six sponsors, which is what the team generator needs.
var testNames = gen.Names{
	First:     []string{"Ana", "Ben", "Carmen", "Diego", "Eli", "Fatima", "Gus", "Hana", "Ivan", "Jo", "Kenji", "Lena"},
	Last:      []string{"Stryker", "Okafor", "Voltz", "Mustard", "Sato", "Gearhart", "Fang", "Moreau", "Vandersky", "Duarte", "Sparks", "Novak"},
	Nicknames: []string{"Moonshot", "Hot Sauce", "Turbo", "Two-Step"},
	Teams: gen.TeamNames{
		Leagues:       []string{"Skyline League"},
		Divisions:     map[int][]string{1: {""}},
		NeutralPark:   "Accord Field",
		ParkTemplates: map[string]string{"dome": "{prefix} Dome", "sheltered": "{prefix} Yard", "open": "{prefix} Field", "gusty": "{prefix} Park", "exposed": "{prefix} Skypark"},
		Sponsors: []gen.Sponsor{
			testSponsor("omnidyne", []string{"OmniDyne", "Rustline"}, []string{"Ironclads", "Juggernauts", "Piston Pounders", "Riveters", "Smelters", "Steel Fists", "Hammerheads", "Gearbreakers"}, "#4A4F55", "#D7262E", "The Foundry"),
			testSponsor("synthexa", []string{"Synthexa", "Greenbelt"}, []string{"Splicers", "Mutagens", "Helix", "Greenhouse Gators", "Petri Dishes", "Hybrids", "Chimeras", "Lab Rats"}, "#8BD52A", "#6B2FA0", "The Greenhouse"),
			testSponsor("novacast", []string{"NovaCast", "SSN"}, []string{"Spectacles", "Primetimers", "Ratings", "Broadcasters", "Highlights", "Static Kings", "Channel Surfers", "Reruns"}, "#E0218A", "#00B7EB", "Spectacle Stadium"),
			testSponsor("aurelian", []string{"Aurelian", "Heights"}, []string{"Skyward", "Zephyrs", "Cloudkings", "Gold Wings", "Ascendants", "High Society", "Jet Set", "Hover-Yachts"}, "#9CC9F0", "#D4AF37", "Cloudtop Park"),
			testSponsor("gulp", []string{"Gulp", "Gulp City"}, []string{"Snackhawks", "Nacho Kings", "Colas", "Franks", "Big Gulps", "Meatballs", "Crew", "Combo Meals"}, "#C8102E", "#FFC72C", "The Snack Bowl"),
			testSponsor("helios", []string{"Helios", "Gridwatch"}, []string{"Blackout", "Surge", "Voltage", "Neon Knights", "Linemen", "Live Wires", "Generators", "Static Shock"}, "#14213D", "#F28C28", "The Reactor"),
		},
	},
}

// testSponsor is a corp whose one park suits any wind.
func testSponsor(key string, prefixes, mascots []string, c1, c2, park string) gen.Sponsor {
	return gen.Sponsor{
		Key: key, Kind: gen.KindCorp, Prefixes: prefixes, Mascots: mascots, Colors: []string{c1, c2},
		Parks: []gen.ParkEntry{{Name: park, Fits: []string{"dome", "sheltered", "open", "gusty", "exposed"}}},
	}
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
