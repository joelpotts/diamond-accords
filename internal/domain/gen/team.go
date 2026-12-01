package gen

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
)

// TeamOptions steers one generated team.
type TeamOptions struct {
	Mode        Mode // ModeAllAverage: every player all-average (calibration)
	NeutralPark bool // symmetric 330/375/400 park, factors 1.0, no dome
	// Sponsor is the key of the sponsor the team is named after.
	// GenerateLeague deals them (Deal); empty draws one at random.
	Sponsor string
}

// lineupPositions are the nine lineup spots: one player generated for each,
// the pitcher included (no DH). The batting order is shuffled, so who bats
// where (even the pitcher) is random.
var lineupPositions = append([]domain.Position{domain.PosP}, fieldPositions...)

// independentWeight is how likely an independent faction is to sponsor a
// team drawn on its own, against 1 for a megacorp ("rarely", lore §3.1).
const independentWeight = 0.25

// TeamGenerator builds random, valid teams: nine players, one generated for
// each of P, C, 1B, 2B, 3B, SS, LF, CF and RF, in a shuffled batting order.
// The pitcher pitches every game and bats like everyone else.
//
// Names follow the lore (E1.7): a team is "<prefix> <mascot>" of one
// sponsor (Team.City holds the prefix), in the sponsor's colours, at a park
// named for the sponsor and the park's wind. Mascots, abbreviations and
// park names are unique among the teams one generator produces. The sponsor
// itself never leaves the generator. Players don't depend on it: the Great
// Hopper assigns them at random.
type TeamGenerator struct {
	players *PlayerGenerator
	cfg     Config
	next    uint64
	used    map[string]bool // mascots, abbreviations and park names already taken
}

// NewTeamGenerator returns a team generator.
func NewTeamGenerator(seed uint64, cfg Config) (*TeamGenerator, error) {
	if len(cfg.Names.Teams.Sponsors) == 0 {
		return nil, errors.New("gen: names: no team sponsors (content/names/teams.yaml)")
	}
	if err := cfg.Names.Teams.Validate(); err != nil {
		return nil, fmt.Errorf("gen: names: %w", err)
	}
	pg, err := NewPlayerGenerator(seed, cfg)
	if err != nil {
		return nil, err
	}
	return &TeamGenerator{players: pg, cfg: cfg, used: map[string]bool{}}, nil
}

// Team generates the next team and its 9 players (pitcher first, then
// C through RF; the lineup holds the shuffled batting order).
func (g *TeamGenerator) Team(opts TeamOptions) (domain.Team, []domain.Player) {
	t, ps, _ := g.team(opts)
	return t, ps
}

// team is Team, also returning the key of the sponsor the team got.
func (g *TeamGenerator) team(opts TeamOptions) (domain.Team, []domain.Player, string) {
	g.next++
	n := g.next
	stream := func(section string) *rand.Rand { return g.players.stream(n, "team:"+section) }

	t := domain.Team{ID: domain.TeamID(fmt.Sprintf("t_%d", n))}
	var all []domain.Player
	r := stream("identity")
	s := g.sponsor(r, opts.Sponsor)
	g.identity(r, s, &t)
	if opts.NeutralPark {
		t.Park = NeutralPark(g.cfg.Names.Teams.NeutralPark)
	} else {
		var profile string
		t.Park, profile = park(stream("park"))
		// Named after the physics, from its own stream: names never move
		// a park's fences or wind.
		t.Park.Name = g.parkName(stream("parkname"), s, t.City, profile)
	}
	for i, pos := range lineupPositions {
		p := g.players.Player(Options{Position: pos, Mode: opts.Mode})
		t.Lineup[i] = domain.LineupSlot{PlayerID: p.ID, Position: pos}
		all = append(all, p)
	}
	lr := stream("lineup")
	lr.Shuffle(len(t.Lineup), func(i, j int) { t.Lineup[i], t.Lineup[j] = t.Lineup[j], t.Lineup[i] })
	for _, p := range all {
		t.Roster = append(t.Roster, p.ID)
	}
	return t, all, s.Key
}

// Deal is the sponsors of a league of n teams, in team order (lore §3.1:
// every megacorp sponsors teams; independents rarely). With n at least the
// number of corps, every corp comes first once, in a shuffled order; the
// rest come from a shuffled deck holding ceil(n/corps) cards per corp (one
// already dealt) and one per independent. With fewer teams, n distinct
// corps. So no corp sponsors more than ceil(n/corps) teams and no
// independent more than one. Minor sponsors are never dealt.
func (g *TeamGenerator) Deal(n int) []string {
	r := g.players.stream(0, "sponsors") // player streams start at 1
	var corps, indeps []string
	for _, s := range g.cfg.Names.Teams.Sponsors {
		switch s.Kind {
		case KindCorp:
			corps = append(corps, s.Key)
		case KindIndependent:
			indeps = append(indeps, s.Key)
		}
	}
	shuffle := func(xs []string) { r.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] }) }
	first := slices.Clone(corps)
	shuffle(first)
	if n <= len(first) {
		return first[:max(n, 0)]
	}
	per := (n + len(corps) - 1) / len(corps)
	var deck []string
	for _, c := range corps {
		for range per - 1 {
			deck = append(deck, c)
		}
	}
	deck = append(deck, indeps...)
	shuffle(deck)
	return append(first, deck...)[:n]
}

// sponsor is the sponsor with key, or one drawn by weight when key is
// empty; if its mascots are all taken, the next sponsor (in file order)
// with one left. A draw or a fallback never lands on a minor sponsor
// (weight 0, skipped), so a random league never gets one; only an explicit
// key does.
func (g *TeamGenerator) sponsor(r *rand.Rand, key string) Sponsor {
	ss := g.cfg.Names.Teams.Sponsors
	i := slices.IndexFunc(ss, func(s Sponsor) bool { return s.Key == key })
	if i < 0 {
		var total float64
		last := 0 // the last sponsor a draw can land on
		for j, s := range ss {
			total += kindWeight(s.Kind)
			if kindWeight(s.Kind) > 0 {
				last = j
			}
		}
		x := r.Float64() * total
		for i = 0; i < last; i++ {
			if x -= kindWeight(ss[i].Kind); x < 0 {
				break
			}
		}
	}
	for k := range ss {
		s := ss[(i+k)%len(ss)]
		if k > 0 && s.Kind == KindMinor {
			continue
		}
		if slices.ContainsFunc(s.Mascots, func(m string) bool { return !g.used["mascot:"+strings.ToLower(m)] }) {
			return s
		}
	}
	return ss[i] // every mascot taken: identity numbers the name
}

func kindWeight(kind string) float64 {
	switch kind {
	case KindCorp:
		return 1
	case KindMinor:
		return 0
	}
	return independentWeight
}

// identity picks the prefix, an unused mascot, the abbreviation and two
// of the sponsor's colours.
func (g *TeamGenerator) identity(r *rand.Rand, s Sponsor, t *domain.Team) {
	t.City = s.Prefixes[r.IntN(len(s.Prefixes))]
	var free []string
	for _, m := range s.Mascots {
		if !g.used["mascot:"+strings.ToLower(m)] {
			free = append(free, m)
		}
	}
	if len(free) > 0 {
		t.Name = free[r.IntN(len(free))]
	} else {
		t.Name = g.numbered("mascot:", s.Mascots[r.IntN(len(s.Mascots))])
	}
	g.used["mascot:"+strings.ToLower(t.Name)] = true
	t.Abbrev = g.abbrev(t.City, t.Name)
	c1 := r.IntN(len(s.Colors))
	c2 := (c1 + 1 + r.IntN(len(s.Colors)-1)) % len(s.Colors) // always differs from c1
	t.Colors = [2]string{s.Colors[c1], s.Colors[c2]}
}

// parkName is an unused park of the sponsor that fits the wind profile,
// else the profile's template with the team's prefix.
func (g *TeamGenerator) parkName(r *rand.Rand, s Sponsor, prefix, profile string) string {
	var fits []string
	for _, p := range s.Parks {
		if slices.Contains(p.Fits, profile) && !g.used["park:"+strings.ToLower(p.Name)] {
			fits = append(fits, p.Name)
		}
	}
	name := ""
	if len(fits) > 0 {
		name = fits[r.IntN(len(fits))]
	} else {
		name = g.numbered("park:", strings.ReplaceAll(g.cfg.Names.Teams.ParkTemplates[profile], "{prefix}", prefix))
	}
	g.used["park:"+strings.ToLower(name)] = true
	return name
}

var numerals = []string{"II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}

// numbered is name, or name with the first numeral that makes it unused
// among kind ("Rustline Field II").
func (g *TeamGenerator) numbered(kind, name string) string {
	if !g.used[kind+strings.ToLower(name)] {
		return name
	}
	for k := 0; ; k++ {
		suffix := fmt.Sprint(k + 2)
		if k < len(numerals) {
			suffix = numerals[k]
		}
		if v := name + " " + suffix; !g.used[kind+strings.ToLower(v)] {
			return v
		}
	}
}

// abbrev derives a unique 3-letter code from the name: the initials of
// the prefix's words (camel-case humps count: OmniDyne → OD; all-caps words
// give every letter: SSN), then the mascot's, cut to 3 (OmniDyne Ironclads
// → ODI) or padded with the mascot's next letters (Helios Blackout → HBL).
// If that is taken: the first letter plus any two later letters, in order.
func (g *TeamGenerator) abbrev(prefix, mascot string) string {
	try := func(a string) bool {
		if len(a) != 3 || g.used["abbrev:"+a] {
			return false
		}
		g.used["abbrev:"+a] = true
		return true
	}
	cand := initials(prefix) + initials(mascot)
	if ml := letters(mascot); len(cand) < 3 && len(ml) > 1 {
		cand += string(ml[1:])
	}
	cand += string(letters(prefix)) + "XXX"
	if try(cand[:3]) {
		return cand[:3]
	}
	all := append(letters(prefix), letters(mascot)...)
	for len(all) < 3 {
		all = append(all, 'X')
	}
	for i := 1; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if a := string([]byte{all[0], all[i], all[j]}); try(a) {
				return a
			}
		}
	}
	for c := byte('A'); ; c++ { // practically unreachable
		for d := byte('A'); d <= 'Z'; d++ {
			if a := string([]byte{all[0], c, d}); try(a) {
				return a
			}
		}
	}
}

// initials are the upper-case initials of s's words (split on anything
// but letters). Within a word, a capital after a lower-case letter starts
// a new hump (NovaCast → NC); an all-capital word gives every letter (SSN).
// Only A-Z: other letters are dropped.
func initials(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !isLetter(r) }) {
		rs := []rune(w)
		allCaps := len(rs) > 1 && strings.ToUpper(w) == w
		for i, c := range rs {
			hump := i == 0 || allCaps || (isUpper(c) && isLower(rs[i-1]))
			if hump {
				if u := toASCIIUpper(c); u != 0 {
					b.WriteByte(u)
				}
			}
		}
	}
	return b.String()
}

// letters are s's letters A-Z, upper-cased; other characters are dropped.
func letters(s string) []byte {
	var out []byte
	for _, c := range s {
		if u := toASCIIUpper(c); u != 0 {
			out = append(out, u)
		}
	}
	return out
}

func isLetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127 }
func isUpper(r rune) bool  { return r >= 'A' && r <= 'Z' }
func isLower(r rune) bool  { return r >= 'a' && r <= 'z' }

func toASCIIUpper(r rune) byte {
	switch {
	case r >= 'A' && r <= 'Z':
		return byte(r)
	case r >= 'a' && r <= 'z':
		return byte(r - 'a' + 'A')
	}
	return 0
}
