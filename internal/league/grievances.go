package league

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/store/db"
)

// StakesFile is the file LoadStakes reads from the content directory.
const StakesFile = "grievances/stakes.txt"

// Limits on the stakes list (E21.1).
const (
	MinStakes      = 40
	MaxStakes      = 200
	MaxStakeLength = 80
)

// Grievance is a team's season-long grudge match against a division rival
// (E21.1): the plaintiff "wins" if it wins the head-to-head series (E21.2).
// Stakes is the text copied from the stakes list, StakesIndex its line.
type Grievance struct {
	Plaintiff, Defendant string
	Stakes               string
	StakesIndex          int
}

// LoadStakesDir is LoadStakes on a content directory.
func LoadStakesDir(dir string) ([]string, error) { return LoadStakes(os.DirFS(dir)) }

// LoadStakes reads and validates grievances/stakes.txt from fsys (the
// content directory): one stake per line, # comments and blank lines
// skipped, order kept (picks are by index). Every problem is reported with
// its line. Sponsor names are checked by a test against the name files,
// which this package doesn't load.
func LoadStakes(fsys fs.FS) ([]string, error) {
	data, err := fs.ReadFile(fsys, StakesFile)
	if err != nil {
		return nil, fmt.Errorf("league: stakes: %w", err)
	}
	var out []string
	var errs []error
	seen := map[string]int{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		at := fmt.Sprintf("%s: line %d (%s)", StakesFile, n, line)
		if err := checkStake(line); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", at, err))
		}
		if prev, dup := seen[line]; dup {
			errs = append(errs, fmt.Errorf("%s: repeats line %d", at, prev))
		}
		seen[line] = n
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("league: %s: %w", StakesFile, err)
	}
	if len(out) < MinStakes || len(out) > MaxStakes {
		errs = append(errs, fmt.Errorf("%s: %d stakes, want %d-%d", StakesFile, len(out), MinStakes, MaxStakes))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("league: invalid stakes:\n%w", err)
	}
	return out, nil
}

// checkStake is one line's rules: it starts in lower case, no final full
// stop, no double quotes, at most MaxStakeLength characters, and no lore
// character name.
func checkStake(s string) error {
	var errs []error
	if n := len([]rune(s)); n > MaxStakeLength {
		errs = append(errs, fmt.Errorf("%d characters, want at most %d", n, MaxStakeLength))
	}
	if r := []rune(s)[0]; unicode.IsUpper(r) {
		errs = append(errs, errors.New("starts with a capital letter"))
	}
	if strings.HasSuffix(s, ".") {
		errs = append(errs, errors.New("ends with a full stop"))
	}
	if strings.ContainsAny(s, "\"“”") {
		errs = append(errs, errors.New("has a double quote"))
	}
	if w := gen.BannedWord(s, false); w != "" {
		errs = append(errs, fmt.Errorf("names %q, a lore character", w))
	}
	return errors.Join(errs...)
}

// FileGrievances pairs every division's teams into Grievances (E21.1), a
// seeded random cycle per division, and gives each its stakes. Pure.
//
// For each division in layout order, its teams sorted by ID are shuffled
// (Fisher-Yates) with the season seed's "grievances" stream; team k of the
// shuffled order sues team (k+1) mod n. So every team is a plaintiff once
// and a defendant once, within its division, never against itself. Two
// teams sue each other; a division of one files none. Stakes come from the
// "grievances:stakes" stream, a partial Fisher-Yates over the line indexes
// in the same order, so no stake repeats in a season. More Grievances than
// stakes is an error. Neither stream is the schedule's: filing moves no
// game.
func FileGrievances(layout Structure, seed uint64, stakes []string) ([]Grievance, error) {
	r := rng.New(seed)
	pairs := r.Stream("grievances")
	var out []Grievance
	for _, l := range layout.Leagues {
		for _, d := range l.Divisions {
			n := len(d.Teams)
			if n < 2 {
				continue
			}
			teams := slices.Sorted(slices.Values(d.Teams))
			for i := n - 1; i > 0; i-- {
				j := pairs.IntN(i + 1)
				teams[i], teams[j] = teams[j], teams[i]
			}
			for k, t := range teams {
				out = append(out, Grievance{Plaintiff: t, Defendant: teams[(k+1)%n]})
			}
		}
	}
	if len(out) > len(stakes) {
		return nil, fmt.Errorf("league: %d grievances but only %d stakes", len(out), len(stakes))
	}
	picks := r.Stream("grievances:stakes")
	idx := make([]int, len(stakes))
	for i := range idx {
		idx[i] = i
	}
	for k := range out {
		j := k + picks.IntN(len(idx)-k)
		idx[k], idx[j] = idx[j], idx[k]
		out[k].StakesIndex, out[k].Stakes = idx[k], stakes[idx[k]]
	}
	return out, nil
}

// fileGrievancesTx files and stores a new season's Grievances in its
// creation transaction.
func fileGrievancesTx(ctx context.Context, q *db.Queries, season SeasonID, layout Structure, seed uint64, stakes []string) error {
	gs, err := FileGrievances(layout, seed, stakes)
	if err != nil {
		return err
	}
	for _, g := range gs {
		if err := q.InsertGrievance(ctx, db.InsertGrievanceParams{
			SeasonID: season, PlaintiffID: g.Plaintiff, DefendantID: g.Defendant,
			Stakes: g.Stakes, StakesIndex: int64(g.StakesIndex),
		}); err != nil {
			return fmt.Errorf("league: grievance of %s: %w", g.Plaintiff, err)
		}
	}
	return nil
}

// Grievance verdicts (E21.2).
const (
	VerdictUpheld    = "upheld"
	VerdictDismissed = "dismissed"
)

// DecideGrievances is the Audit's verdicts (E21.2), in the caller's
// transaction: every undecided Grievance of season is upheld when the
// plaintiff won more of the pair's final season games than the defendant,
// else dismissed (a tied series too; failed games count for neither), and
// decided_at is now. Idempotent: decided rows are left alone. It returns
// how many it decided.
func DecideGrievances(ctx context.Context, q *db.Queries, season SeasonID, now time.Time) (int, error) {
	at := now.UTC().Format(time.RFC3339)
	n, err := q.DecideGrievances(ctx, db.DecideGrievancesParams{DecidedAt: &at, SeasonID: season})
	if err != nil {
		return 0, fmt.Errorf("league: grievance verdicts of %s: %w", season, err)
	}
	return int(n), nil
}
