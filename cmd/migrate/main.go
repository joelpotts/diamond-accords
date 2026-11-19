// Command migrate applies, reverts and lists the embedded goose migrations
// against DATABASE_PATH, and creates new migration files.
//
//	migrate up              apply all pending migrations
//	migrate down            revert the most recent migration
//	migrate status          list migrations and whether each is applied
//	migrate create <name>   add migrations/NNNNN_<name>.sql
//
// It uses the same Open (and so the same pragmas) and the same embedded
// files as the server, rather than the goose CLI, which bundles drivers for
// every database goose supports.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pressly/goose/v3"

	"baseball-sim/internal/config"
	"baseball-sim/internal/store"
)

const usage = "usage: migrate up | down | status | create <name>"

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] == "create" {
		if len(args) != 2 {
			return errors.New(usage)
		}
		// Sequential numbers (00002_...) instead of timestamps, so parallel
		// branches can't apply in a surprising order.
		goose.SetSequential(true)
		return goose.Create(nil, "migrations", args[1], "sql")
	}

	cfg, err := config.Load(config.Requirements{DB: true})
	if err != nil {
		return err
	}
	s, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.Migrations()
	if err != nil {
		return err
	}

	switch args[0] {
	case "up":
		results, err := p.Up(ctx)
		for _, r := range results {
			fmt.Fprintf(out, "applied  %s (%s)\n", r.Source.Path, r.Duration)
		}
		if err == nil && len(results) == 0 {
			fmt.Fprintln(out, "no pending migrations")
		}
		return err
	case "down":
		r, err := p.Down(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			fmt.Fprintln(out, "nothing to revert")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "reverted %s\n", r.Source.Path)
		return nil
	case "status":
		statuses, err := p.Status(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "database %s\n", cfg.DatabasePath)
		for _, st := range statuses {
			applied := "pending"
			if st.State == goose.StateApplied {
				applied = "applied " + st.AppliedAt.UTC().Format("2006-01-02 15:04:05Z")
			}
			fmt.Fprintf(out, "  %-30s %s\n", st.Source.Path, applied)
		}
		return nil
	default:
		return errors.New(usage)
	}
}
