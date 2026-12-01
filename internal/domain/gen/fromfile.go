package gen

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// GenerateFromFile builds the persistent league from a league file (E16.2,
// M5 plan §3.1). It validates the file against cfg.Names.Teams first.
//
// Leagues and divisions get positional IDs (L1, L1-D1, ...) and the file's
// names. Each team keeps its ID, names, abbreviation, colours and park name
// from the file; everything random comes from a stream of (seed, team ID,
// label[, slot]) only, so reordering teams or editing another team never
// moves a team's park physics, players or batting order:
//
//   - park physics: ParkFor(stream(seed, "park", id), the park's fits);
//   - player k (0 = P, 1 = C, ... 8 = RF): a player generator seeded with
//     rng.Hash64(seed, "player", id, k), with the ID PlayerIDFor(seed, id, k);
//   - batting order: slot order shuffled by stream(seed, "lineup", id).
func GenerateFromFile(f LeagueFile, cfg Config) (GeneratedLeague, error) {
	if err := f.Validate(cfg.Names.Teams); err != nil {
		return GeneratedLeague{}, err
	}
	if err := cfg.Validate(); err != nil {
		return GeneratedLeague{}, fmt.Errorf("gen: invalid config: %w", err)
	}
	sponsors := map[string]Sponsor{}
	for _, s := range cfg.Names.Teams.Sponsors {
		sponsors[s.Key] = s
	}

	var gl GeneratedLeague
	seen := map[domain.PlayerID]string{}
	for li, l := range f.Leagues {
		lg := League{ID: domain.LeagueID(fmt.Sprintf("L%d", li+1)), Name: l.Name}
		gl.Leagues = append(gl.Leagues, lg)
		for di, d := range l.Divisions {
			div := Division{ID: domain.DivisionID(fmt.Sprintf("%s-D%d", lg.ID, di+1)), LeagueID: lg.ID, Name: d.Name}
			gl.Divisions = append(gl.Divisions, div)
			for _, e := range d.Teams {
				t, ps, err := fileTeam(f.Seed, e, sponsors[e.Sponsor], cfg)
				if err != nil {
					return GeneratedLeague{}, err
				}
				for _, p := range ps {
					if other, dup := seen[p.ID]; dup {
						return GeneratedLeague{}, fmt.Errorf("gen: league file: team %s: player ID %s also used by team %s", e.ID, p.ID, other)
					}
					seen[p.ID] = e.ID
				}
				t.LeagueID, t.DivisionID = lg.ID, div.ID
				gl.Teams = append(gl.Teams, t)
				gl.Players = append(gl.Players, ps...)
				gl.Sponsors = append(gl.Sponsors, e.Sponsor)
			}
		}
	}
	return gl, nil
}

// fileTeam builds one team of a league file and its nine players.
func fileTeam(seed uint64, e TeamEntry, s Sponsor, cfg Config) (domain.Team, []domain.Player, error) {
	t := domain.Team{
		ID: domain.TeamID(e.ID), City: e.Prefix, Name: e.Mascot, Abbrev: e.Abbrev,
		Colors: [2]string{e.Colors[0], e.Colors[1]},
	}
	var fits []string
	if i := slices.IndexFunc(s.Parks, func(p ParkEntry) bool { return p.Name == e.Park }); i >= 0 {
		fits = s.Parks[i].Fits
	}
	t.Park, _ = ParkFor(stream(seed, "park", e.ID), fits)
	t.Park.Name = e.Park

	var ps []domain.Player
	for k, pos := range lineupPositions {
		pg, err := NewPlayerGenerator(PlayerSeedFor(seed, e.ID, k), cfg)
		if err != nil {
			return t, nil, err
		}
		p := pg.Player(Options{Position: pos})
		p.ID = PlayerIDFor(seed, e.ID, k)
		t.Lineup[k] = domain.LineupSlot{PlayerID: p.ID, Position: pos}
		t.Roster = append(t.Roster, p.ID)
		ps = append(ps, p)
	}
	lr := stream(seed, "lineup", e.ID)
	lr.Shuffle(len(t.Lineup), func(i, j int) { t.Lineup[i], t.Lineup[j] = t.Lineup[j], t.Lineup[i] })
	return t, ps, nil
}

// PlayerSeedFor is the generator seed of a league file's player in lineup
// slot k (0 = P ... 8 = RF) of team teamID.
func PlayerSeedFor(seed uint64, teamID string, k int) uint64 {
	return rng.Hash64(seed, "player", teamID, strconv.Itoa(k))
}

// PlayerIDFor is the opaque, deterministic ID of a league file's player:
// "p_" and the top 48 bits of rng.Hash64(seed, "player-id", teamID, k) as 12
// hex digits. It names no team (a player can leave through the Hopper) and
// never collides with a random league's p_<n>. Later generators (E22.1) use
// the same scheme with their own labels.
func PlayerIDFor(seed uint64, teamID string, k int) domain.PlayerID {
	return domain.PlayerID(fmt.Sprintf("p_%012x", rng.Hash64(seed, "player-id", teamID, strconv.Itoa(k))>>16))
}

// stream is an RNG that depends only on seed and labels.
func stream(seed uint64, labels ...string) *rand.Rand {
	h := rng.Hash64(seed, labels...)
	return rand.New(rand.NewPCG(h, rng.SplitMix64(h)))
}
