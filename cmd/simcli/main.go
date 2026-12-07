// Command simcli plays games headlessly: no server or browser, and no
// database except the temporary one `seasons` makes for itself.
//
//	simcli game --seed 42 --box          one game, narrated, with a box score
//	simcli game --seed 42 --format ndjson  the event stream (golden files, fixtures)
//	simcli games --n 1000 --workers 8    many games and a summary
//	simcli calibrate --games 20000       league rates against targets (E13.1)
//	simcli schedule --seed 7             a season's schedule and how it measures (E11.2)
//	simcli seasons --n 20                N seasons of the persistent league, judged (E22.2)
//	simcli version                       engine version and sim config hash
//
// Same flags, same output, byte for byte (the games summary's timing lines
// excepted).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"baseball-sim/internal/config"

	_ "baseball-sim/internal/abilities/code" // registers the code abilities (E9.2)
)

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // engine (or other runtime) error
	exitUsage  = 2
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `usage: simcli <command> [flags]

commands:
  game              play one game and print it
  games             play many games and print a summary
  abilities         play many games with every ability and report how often each fires
  abilities-report  how much each ability matters: an A/B experiment or a stored season
  team-abilities    how much a team ability matters: an A/B experiment on the average league
  flavor            play many games with and without the flavor events and compare
  calibrate         simulate an average league and compare its rates with targets
  schedule          generate a season schedule and report on it
  items             apply offseason items to a fixture league's last-place team
  offseason         run an Audit and a Reveal on a fixture league
  seasons           play N seasons of the persistent league with the offseason and judge its balance
  version           print the engine version and sim config hash

run "simcli <command> -h" for a command's flags`

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	// simcli never touches DATABASE_PATH, so it requires no DB settings
	// (seasons opens only its own temporary database).
	cfg, err := config.Load(config.Requirements{})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailed
	}
	var cmd func(context.Context, config.Config, []string, io.Writer, io.Writer) error
	switch args[0] {
	case "game":
		cmd = cmdGame
	case "games":
		cmd = cmdGames
	case "abilities":
		cmd = cmdAbilities
	case "abilities-report":
		cmd = cmdAbilitiesReport
	case "team-abilities":
		cmd = cmdTeamAbilities
	case "flavor":
		cmd = cmdFlavor
	case "calibrate":
		cmd = cmdCalibrate
	case "schedule":
		cmd = cmdSchedule
	case "items":
		cmd = cmdItems
	case "offseason":
		cmd = cmdOffseason
	case "seasons":
		cmd = cmdSeasons
	case "version":
		cmd = cmdVersion
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "simcli: unknown command %q\n%s\n", args[0], usage)
		return exitUsage
	}
	err = cmd(ctx, cfg, args[1:], stdout, stderr)
	var ue usageError
	var ce exitCodeError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &ce):
		if msg := ce.Error(); msg != "" {
			fmt.Fprintln(stderr, "simcli:", msg)
		}
		return ce.code
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.As(err, &ue):
		fmt.Fprintln(stderr, "simcli:", err)
		return exitUsage
	default:
		fmt.Fprintln(stderr, "simcli:", err)
		return exitFailed
	}
}

// newFlags makes a subcommand's flag set; parse errors are usage errors.
func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("simcli "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usageError{err.Error()}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Sprintf("unexpected arguments: %v", fs.Args())}
	}
	return nil
}

func cmdVersion(_ context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("version", stderr)
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	if err := parse(fs, args); err != nil {
		return err
	}
	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	_, hash, _ := strings.Cut(e.version, "+")
	fmt.Fprintf(stdout, "engine version: %s\nsim config hash: %s\n", e.version, hash)
	return nil
}
