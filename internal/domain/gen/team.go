package gen

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"baseball-sim/internal/domain"
)

// TeamOptions steers one generated team.
type TeamOptions struct {
	Mode        Mode // ModeAllAverage: every player all-average (calibration)
	NeutralPark bool // symmetric 330/375/400 park, factors 1.0, no dome
}

// lineupPositions are the nine lineup spots: one player generated for each,
// the pitcher included (no DH). The batting order is shuffled, so who bats
// where (even the pitcher) is random.
var lineupPositions = append([]domain.Position{domain.PosP}, fieldPositions...)

// teamColors is the palette team colours are drawn from.
var teamColors = []string{
	"#002D72", "#0C2340", "#003087", "#005A9C", "#1D428A", "#006BB6", "#00A3E0", "#00843D",
	"#115740", "#2E6930", "#BA0C2F", "#C8102E", "#9E1B32", "#862633", "#E35205", "#FF8200",
	"#FDB827", "#FFC72C", "#4F2683", "#5C2D91", "#000000", "#53565A", "#A2AAAD", "#FFFFFF",
}

// TeamGenerator builds random, valid teams: nine players, one generated for
// each of P, C, 1B, 2B, 3B, SS, LF, CF and RF, in a shuffled batting order.
// The pitcher pitches every game and bats like everyone else. Cities, nicknames and
// abbreviations are unique among the teams one generator produces.
type TeamGenerator struct {
	players *PlayerGenerator
	cfg     Config
	next    uint64
	used    map[string]bool // cities, nicknames and abbreviations already taken
}

// NewTeamGenerator returns a team generator.
func NewTeamGenerator(seed uint64, cfg Config) (*TeamGenerator, error) {
	if len(cfg.Names.Cities) == 0 || len(cfg.Names.Teams) == 0 {
		return nil, errors.New("gen: names: cities and team nicknames must not be empty")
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
	g.next++
	n := g.next
	stream := func(section string) *rand.Rand { return g.players.stream(n, "team:"+section) }

	t := domain.Team{ID: domain.TeamID(fmt.Sprintf("t_%d", n))}
	var all []domain.Player
	g.identity(stream("identity"), &t)
	if opts.NeutralPark {
		t.Park = NeutralPark(t.City + " Park")
	} else {
		t.Park = park(stream("park"), t.City)
	}
	for i, pos := range lineupPositions {
		p := g.players.Player(Options{Position: pos, Mode: opts.Mode})
		t.Lineup[i] = domain.LineupSlot{PlayerID: p.ID, Position: pos}
		all = append(all, p)
	}
	r := stream("lineup")
	r.Shuffle(len(t.Lineup), func(i, j int) { t.Lineup[i], t.Lineup[j] = t.Lineup[j], t.Lineup[i] })
	for _, p := range all {
		t.Roster = append(t.Roster, p.ID)
	}
	return t, all
}

// identity picks a unique city, nickname, abbreviation and colours.
func (g *TeamGenerator) identity(r *rand.Rand, t *domain.Team) {
	t.City = g.pickUnique(r, g.cfg.Names.Cities, "city:")
	t.Name = g.pickUnique(r, g.cfg.Names.Teams, "team:")
	t.Abbrev = g.abbrev(t.City)
	c1 := r.IntN(len(teamColors))
	c2 := (c1 + 1 + r.IntN(len(teamColors)-1)) % len(teamColors) // always differs from c1
	t.Colors = [2]string{teamColors[c1], teamColors[c2]}
}

// pickUnique draws from list, probing forward past entries already used.
// If every entry is used it falls back to suffixing a number.
func (g *TeamGenerator) pickUnique(r *rand.Rand, list []string, kind string) string {
	start := r.IntN(len(list))
	for i := range list {
		v := list[(start+i)%len(list)]
		if !g.used[kind+v] {
			g.used[kind+v] = true
			return v
		}
	}
	for k := 2; ; k++ {
		v := fmt.Sprintf("%s %d", list[start], k)
		if !g.used[kind+v] {
			g.used[kind+v] = true
			return v
		}
	}
}

// abbrev derives a unique 3-letter code from the city: the first three
// letters, else first letter plus any two later letters in order.
func (g *TeamGenerator) abbrev(city string) string {
	var letters []rune
	for _, c := range strings.ToUpper(city) {
		if c >= 'A' && c <= 'Z' {
			letters = append(letters, c)
		}
	}
	for len(letters) < 3 {
		letters = append(letters, 'X')
	}
	try := func(a string) bool {
		if g.used["abbrev:"+a] {
			return false
		}
		g.used["abbrev:"+a] = true
		return true
	}
	if a := string(letters[:3]); try(a) {
		return a
	}
	for i := 1; i < len(letters); i++ {
		for j := i + 1; j < len(letters); j++ {
			if a := string([]rune{letters[0], letters[i], letters[j]}); try(a) {
				return a
			}
		}
	}
	for c := 'A'; ; c++ { // practically unreachable
		if a := string([]rune{letters[0], letters[1], c}); try(a) {
			return a
		}
	}
}
