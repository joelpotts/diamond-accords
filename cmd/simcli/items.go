package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	_ "baseball-sim/internal/offseason/items" // the code items
	"baseball-sim/internal/offseason/offseasontest"
)

// cmdItems applies offseason items (E19.1) to the last-place team of a
// fixture league and prints what each would change.
func cmdItems(_ context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("items", stderr)
	only := fs.String("item", "", "only this item ID (default every item)")
	seed := fs.Uint64("seed", 7, "the fixture league's seed (also the season seed)")
	teams := fs.Int("teams", 6, "teams in the fixture league")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *teams < 2 {
		return usageError{"--teams: want at least 2"}
	}
	cat, err := offseason.LoadItems(os.DirFS(filepath.Join(cfg.ContentDir, "items")))
	if err != nil {
		return err
	}
	reg, err := offseason.NewRegistry(cat)
	if err != nil {
		return err
	}
	ids := reg.IDs()
	if *only != "" {
		if _, ok := reg.Get(*only); !ok {
			return usageError{fmt.Sprintf("--item: unknown item %q", *only)}
		}
		ids = []string{*only}
	}
	noun := "items"
	if len(ids) == 1 {
		noun = "item"
	}
	fmt.Fprintf(stdout, "items: %d %s on the last-place team of a %d-team fixture league (seed %d)\n", len(ids), noun, *teams, *seed)
	e, err := loadEnv(cfg.ContentDir, cfg.SimConfigPath)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, err := offseasontest.NewContext(*seed, *teams)
		if err != nil {
			return err
		}
		c.Abilities = e.abilities // the repo's: ability items (E19.3) give data abilities
		if err := fixtureGear(cfg.ContentDir, e.abilities, c); err != nil {
			return err
		}
		team := c.League.Teams[len(c.League.Teams)-1].ID
		it, _ := reg.Get(id)
		m := it.Meta()
		fmt.Fprintf(stdout, "\n%s (%s, %s, %s): %s\n", m.Name, id, reg.Impl(id), m.Kind, m.Description)
		t, err := it.ChooseTargets(c, team, offseasontest.Stream(c, team, id))
		if errors.Is(err, offseason.ErrNoTarget) {
			fmt.Fprintln(stdout, "  no target")
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		changes, err := it.Apply(c, team, t)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		for _, ch := range changes {
			fmt.Fprintf(stdout, "  %s %s %s\n", ch.Kind, name(c, ch.PlayerID), deltas(ch))
		}
	}
	return nil
}

func name(c *offseason.Context, id domain.PlayerID) string {
	if p := c.League.Player(id); p != nil {
		return fmt.Sprintf("%s (%s)", p.LastName, id)
	}
	return string(id)
}

// deltas prints a change's attribute deltas, e.g. "Contact +3, Eye +3".
func deltas(ch offseason.Change) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(ch.After.Attrs)) {
		parts = append(parts, fmt.Sprintf("%s %+d", k, ch.After.Attrs[k]-ch.Before.Attrs[k]))
	}
	if ch.Kind == offseason.ChangeGear {
		parts = append(parts, gearLine(ch))
	}
	if ch.Kind == offseason.ChangeAbility {
		parts = append(parts, "learns "+ch.Targets.Ability)
		if forgot, ok := ch.Targets.Params["forgot"].(string); ok {
			parts = append(parts, "forgets "+forgot)
		}
	}
	return strings.Join(parts, ", ")
}
