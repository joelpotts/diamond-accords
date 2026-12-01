package league

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// BootMode says what the database held at boot (E16.2).
type BootMode string

// Boot modes.
const (
	BootSeeded BootMode = "seeded" // it was empty: seeded from the file
	BootFile   BootMode = "file"   // it holds the file's league: checked, cosmetic edits applied
	BootRandom BootMode = "random" // it holds a random league (cmd/seed --teams): the persistent league is off
)

// Persistent reports whether the persistent league is on (E16.4 runs the
// weekly cycle only then).
func (m BootMode) Persistent() bool { return m == BootSeeded || m == BootFile }

// ErrLeagueMismatch is a league file whose structure differs from the stored league.
var ErrLeagueMismatch = errors.New("league: config/league.yaml doesn't match the stored league")

// BootDeps are what Boot needs.
type BootDeps struct {
	Store     *store.Store
	File      gen.LeagueFile // loaded; Boot validates it
	FileHash  string         // hex SHA-256 of the file's bytes
	Gen       gen.Config     // names, and the ability pool (registry.Drawable)
	Weights   ratings.Weights
	Abilities []store.Ability // AbilityRows: upserted before players are saved
	// StartingGear gives some generated players a Standard piece (E20.1),
	// inside the seed transaction. nil: none.
	StartingGear func(ctx context.Context, q *db.Queries, gl gen.GeneratedLeague) error
	Logger       *slog.Logger // nil: slog.Default()
}

// BootResult is what Boot did.
type BootResult struct {
	Mode       BootMode
	LeagueSeed uint64
	Teams      int
	Changes    []string // cosmetic changes applied, one line each
}

// Boot seeds an empty database from the league file, checks a file league
// against it (applying cosmetic edits, refusing structural ones with
// ErrLeagueMismatch listing every difference), or leaves a random league
// alone.
func Boot(ctx context.Context, d BootDeps) (BootResult, error) {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if err := d.File.Validate(d.Gen.Names.Teams); err != nil {
		return BootResult{}, err
	}
	meta, err := d.Store.LeagueMeta(ctx)
	if err != nil {
		return BootResult{}, err
	}
	switch meta.Source {
	case store.SourceRandom:
		return BootResult{Mode: BootRandom, LeagueSeed: meta.Seed, Teams: meta.Teams}, nil

	case "":
		gl, err := gen.GenerateFromFile(d.File, d.Gen)
		if err != nil {
			return BootResult{}, err
		}
		if err := d.Store.UpsertAbilities(ctx, d.Abilities); err != nil {
			return BootResult{}, err
		}
		req := store.FileSeedRequest{League: gl, Seed: d.File.Seed, ConfigHash: d.FileHash, Weights: d.Weights}
		if d.StartingGear != nil {
			req.After = func(ctx context.Context, q *db.Queries) error { return d.StartingGear(ctx, q, gl) }
		}
		res, err := d.Store.SeedFileLeague(ctx, req)
		if err != nil {
			return BootResult{}, err
		}
		return BootResult{Mode: BootSeeded, LeagueSeed: d.File.Seed, Teams: res.Teams}, nil
	}

	stored, err := d.Store.ReadStoredLeague(ctx)
	if err != nil {
		return BootResult{}, err
	}
	changes, structural := DiffLeague(d.File, d.Gen.Names.Teams, stored)
	if len(structural) > 0 {
		return BootResult{}, fmt.Errorf("%w:\n  %s", ErrLeagueMismatch, strings.Join(structural, "\n  "))
	}
	res := BootResult{Mode: BootFile, LeagueSeed: d.File.Seed, Teams: len(stored.Teams)}
	if d.FileHash == meta.ConfigHash {
		return res, nil // checked; nothing to write
	}
	if err := d.Store.ApplyLeagueChanges(ctx, changes.LeagueChanges, d.FileHash); err != nil {
		return BootResult{}, err
	}
	for _, line := range changes.Lines {
		logger.Info("league file change applied", "change", line)
	}
	res.Changes = changes.Lines
	return res, nil
}

// LeagueChanges are the cosmetic edits DiffLeague found, and one line per
// edit for the log.
type LeagueChanges struct {
	store.LeagueChanges
	Lines []string
}

// DiffLeague compares a league file with the stored league: the cosmetic
// changes to apply and the structural differences that are refused (every
// one, one line each). Cosmetic: league and division names, a team's
// prefix, mascot, abbreviation, colours and park name. Structural: the
// seed, the set of team IDs, a team's division (by position), the number
// of leagues or divisions, and a park name whose fits don't include the
// stored park's wind profile (physics never change after seeding).
func DiffLeague(f gen.LeagueFile, names gen.TeamNames, stored store.StoredLeague) (LeagueChanges, []string) {
	var c LeagueChanges
	var bad []string
	refuse := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	change := func(format string, args ...any) { c.Lines = append(c.Lines, fmt.Sprintf(format, args...)) }

	if f.Seed != stored.Seed {
		refuse("seed %d in the file, %d stored", f.Seed, stored.Seed)
	}
	if len(stored.Leagues) != len(f.Leagues) {
		refuse("%d leagues stored, %d in the file", len(stored.Leagues), len(f.Leagues))
	}

	divByID := map[string]store.StoredDivision{}
	divsPerLeague := map[string]int{}
	for _, d := range stored.Divisions {
		divByID[d.ID] = d
		divsPerLeague[d.LeagueID]++
	}
	leagueName := map[string]string{}
	for _, l := range stored.Leagues {
		leagueName[l.ID] = l.Name
	}
	where := func(divID string) string {
		d := divByID[divID]
		return fmt.Sprintf("%s (%s / %s)", divID, leagueName[d.LeagueID], d.Name)
	}

	// The file's positions, and its names for them.
	fileDiv := map[string]string{}   // team ID -> division ID
	fileWhere := map[string]string{} // division ID -> "League / Division"
	for li, l := range f.Leagues {
		lid := fmt.Sprintf("L%d", li+1)
		if name, ok := leagueName[lid]; ok && name != l.Name {
			c.Leagues = append(c.Leagues, store.StoredName{ID: lid, Name: l.Name})
			change("league %s: name %q → %q", lid, name, l.Name)
		}
		if n, ok := divsPerLeague[lid]; ok && n != len(l.Divisions) {
			refuse("%s has %d divisions stored, %d in the file", lid, n, len(l.Divisions))
		}
		for di, d := range l.Divisions {
			did := fmt.Sprintf("%s-D%d", lid, di+1)
			fileWhere[did] = fmt.Sprintf("%s (%s / %s)", did, l.Name, d.Name)
			if sd, ok := divByID[did]; ok && sd.Name != d.Name {
				c.Divisions = append(c.Divisions, store.StoredName{ID: did, Name: d.Name})
				change("division %s: name %q → %q", did, sd.Name, d.Name)
			}
			for _, t := range d.Teams {
				fileDiv[t.ID] = did
			}
		}
	}

	storedTeam := map[string]store.StoredTeam{}
	for _, t := range stored.Teams {
		storedTeam[t.ID] = t
	}
	sponsors := map[string]gen.Sponsor{}
	for _, s := range names.Sponsors {
		sponsors[s.Key] = s
	}
	for _, e := range f.Teams() {
		st, ok := storedTeam[e.ID]
		if !ok {
			refuse("team %s is in the file but not in the database (adding teams isn't allowed)", e.ID)
			continue
		}
		if fileDiv[e.ID] != st.DivisionID {
			refuse("team %s moved from %s to %s", e.ID, where(st.DivisionID), fileWhere[fileDiv[e.ID]])
		}
		s := sponsors[e.Sponsor]
		if i := slices.IndexFunc(s.Parks, func(p gen.ParkEntry) bool { return p.Name == e.Park }); i >= 0 {
			if prof := gen.ProfileOf(st.Park); !slices.Contains(s.Parks[i].Fits, prof) {
				refuse("team %s: park %s fits %v, but the stored park is %s (park physics never change)", e.ID, e.Park, s.Parks[i].Fits, prof)
			}
		}

		tc := store.TeamCosmetics{ID: e.ID, City: e.Prefix, Name: e.Mascot, Abbrev: e.Abbrev, Colors: [2]string{e.Colors[0], e.Colors[1]}, ParkName: e.Park}
		n := len(c.Lines)
		if st.City != tc.City {
			change("team %s: prefix %q → %q", e.ID, st.City, tc.City)
		}
		if st.Name != tc.Name {
			change("team %s: name %q → %q", e.ID, st.Name, tc.Name)
		}
		if st.Abbrev != tc.Abbrev {
			change("team %s: abbrev %s → %s", e.ID, st.Abbrev, tc.Abbrev)
		}
		if !strings.EqualFold(st.Colors[0], tc.Colors[0]) || !strings.EqualFold(st.Colors[1], tc.Colors[1]) {
			change("team %s: colours %s, %s → %s, %s", e.ID, st.Colors[0], st.Colors[1], tc.Colors[0], tc.Colors[1])
		}
		if st.Park.Name != tc.ParkName {
			change("team %s: park %q → %q", e.ID, st.Park.Name, tc.ParkName)
		}
		if len(c.Lines) > n {
			c.Teams = append(c.Teams, tc)
		}
	}
	var gone []string
	for id := range storedTeam {
		if _, ok := fileDiv[id]; !ok {
			gone = append(gone, id)
		}
	}
	slices.Sort(gone)
	for _, id := range gone {
		refuse("team %s is in the database but not in the file (removing teams isn't allowed)", id)
	}
	return c, bad
}
