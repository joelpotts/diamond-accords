// Command export writes a season's (or one game's, or the exhibitions')
// stored data as Parquet files for DuckDB or pandas (E6.6). See
// docs/export.md.
//
//	export --season S1 --out ./out
//	export --exhibitions --out ./out --tables events
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"

	"baseball-sim/internal/config"
	"baseball-sim/internal/export"
	"baseball-sim/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "export:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	var scope export.Scope
	var opts export.Options
	var tables string
	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = config.DefaultDatabasePath
	}
	fs.StringVar(&scope.Season, "season", "", "export this season's games")
	fs.StringVar(&scope.Game, "game", "", "export this one game")
	fs.BoolVar(&scope.Exhibitions, "exhibitions", false, "export every exhibition game")
	fs.StringVar(&opts.Out, "out", "", "output directory (required)")
	fs.StringVar(&tables, "tables", "events,games,lines", "tables to export: events, games, lines")
	fs.Int64Var(&opts.RowGroupSize, "row-group-size", 100_000, "rows per Parquet row group")
	fs.StringVar(&opts.Compression, "compression", "zstd", "zstd or snappy")
	fs.BoolVar(&opts.IncludeSetup, "include-setup", false, "include games.setup_snapshot (hidden attributes: admin analysis only)")
	fs.StringVar(&dbPath, "db", dbPath, "the SQLite database (default $DATABASE_PATH or "+config.DefaultDatabasePath+")")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if opts.Out == "" {
		return errors.New("--out is required")
	}
	for _, t := range strings.Split(tables, ",") {
		if t = strings.TrimSpace(t); t != "" {
			opts.Tables = append(opts.Tables, t)
		}
	}
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("database %s: %w", dbPath, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	sum, err := export.Export(ctx, st.ReadDB(), scope, opts)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "exported %d games in %v\n\nfile\trows\tbytes\n", sum.Games, sum.Duration.Round(1e6))
	var events int64
	for _, f := range sum.Files {
		fmt.Fprintf(tw, "%s\t%d\t%d\n", f.Path, f.Rows, f.Bytes)
		if f.Table == "game_events" {
			events = f.Rows
		}
	}
	if events > 0 && sum.Duration > 0 {
		fmt.Fprintf(tw, "\n%.0f events/s\n", float64(events)/sum.Duration.Seconds())
	}
	return tw.Flush()
}
