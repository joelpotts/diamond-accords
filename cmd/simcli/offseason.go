package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// cmdOffseason runs one in-memory weekend (E19.6) on a fixture league: the
// Audit (awards, known-for categories, candidates) and the Reveal (each
// team's draw and changes, last place first). No database.
func cmdOffseason(_ context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("offseason", stderr)
	seed := fs.Uint64("seed", 7, "the fixture league's seed (also the season seed)")
	teams := fs.Int("teams", 6, "teams in the fixture league")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *teams < 2 {
		return usageError{"--teams: want at least 2"}
	}
	pool, err := offseason.LoadCategories(os.DirFS(filepath.Join(cfg.ContentDir, "categories")))
	if err != nil {
		return err
	}
	cat, err := offseason.LoadItems(os.DirFS(filepath.Join(cfg.ContentDir, "items")))
	if err != nil {
		return err
	}
	reg, err := offseason.NewRegistry(cat)
	if err != nil {
		return err
	}
	e, err := loadEnv(cfg.ContentDir, cfg.SimConfigPath)
	if err != nil {
		return err
	}
	c, err := offseasontest.NewContext(*seed, *teams)
	if err != nil {
		return err
	}
	c.Abilities = e.abilities // the repo's: ability items (E19.3) give data abilities
	if err := fixtureGear(cfg.ContentDir, e.abilities, c); err != nil {
		return err
	}
	audit, err := offseason.RunAudit(c, pool, reg, nil, nil)
	if err != nil {
		return err
	}
	itemName := func(id string) string {
		if it, ok := reg.Get(id); ok {
			return it.Meta().Name
		}
		return id
	}

	fmt.Fprintf(stdout, "offseason: a %d-team fixture league (seed %d)\n\nThe Audit\n", *teams, *seed)
	for _, ac := range audit.Categories {
		win := ac.Ranks[0]
		who := string(win.TeamID)
		if win.PlayerID != "" {
			who = name(c, win.PlayerID) + ", " + who
		}
		fmt.Fprintf(stdout, "  %d. %s: %s (%s), %s\n", ac.DrawOrder, ac.Award, who, ac.Metric().Display(win.Value), ac.Name)
	}
	for _, at := range audit.Teams {
		fmt.Fprintf(stdout, "\n  %s (rank %d)\n    known for:", at.TeamID, c.League.Team(at.TeamID).FinalRank)
		for i, k := range at.KnownFor {
			sep := ","
			if i == 0 {
				sep = ""
			}
			fmt.Fprintf(stdout, "%s %s (#%d)", sep, k.CategoryID, k.Rank)
		}
		fmt.Fprintln(stdout)
		for _, cand := range at.Candidates {
			fmt.Fprintf(stdout, "    %d. %s (%s)\n", cand.Slot, itemName(cand.ItemID), cand.ItemID)
		}
	}

	var cands []offseason.TeamCandidates
	for _, at := range audit.Teams {
		cands = append(cands, offseason.TeamCandidates{TeamID: at.TeamID, Candidates: at.Candidates})
	}
	res, err := offseason.Reveal(c, reg, cands, offseason.Steps{})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nThe Reveal (last place first)\n")
	byTeam := map[domain.TeamID][]offseason.Change{}
	for _, ch := range res.Changes {
		byTeam[ch.TeamID] = append(byTeam[ch.TeamID], ch)
	}
	for _, d := range res.Draws {
		fmt.Fprintf(stdout, "\n  %d. %s (rank %d) drew slot %d: %s", d.RevealOrder, d.TeamID, d.FinalRank, d.Slot, itemName(d.ItemID))
		switch {
		case d.Fallback():
			fmt.Fprintf(stdout, " (couldn't apply: %s instead)", itemName(d.AppliedID))
		case d.AppliedID == "":
			fmt.Fprint(stdout, " (nothing happened)")
		}
		fmt.Fprintln(stdout)
		for _, ch := range byTeam[d.TeamID] {
			if ch.Kind == offseason.ChangeNone {
				continue
			}
			fmt.Fprintf(stdout, "     seq %d %s %s %s\n", ch.Seq, ch.Kind, name(c, ch.PlayerID), deltas(ch))
		}
	}
	return nil
}
