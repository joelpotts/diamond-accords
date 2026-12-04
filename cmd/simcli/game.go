package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"baseball-sim/internal/config"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/narration"
)

// narrationOptions are the selector settings from the environment.
func narrationOptions(cfg config.Config) narration.Options {
	return narration.Options{
		RepeatWindow:  cfg.NarrationRepeatWindow,
		RepeatPenalty: cfg.NarrationRepeatPenalty,
		ColorChance:   cfg.NarrationColorChance,
	}
}

// engineError is a failed game, with what's needed to reproduce it.
type engineError struct {
	gameID string
	seed   uint64
	last   *events.Event
	err    error
}

func (e engineError) Error() string {
	msg := fmt.Sprintf("engine error in game %s (reproduce with --seed %d): %v", e.gameID, e.seed, e.err)
	if e.last != nil {
		b, _ := json.Marshal(e.last)
		msg += "\nlast event: " + string(b)
	}
	return msg
}

func (e engineError) Unwrap() error { return e.err }

// playGame runs a game to the end, handing each event to observe.
func playGame(setup engine.Setup, observe func(events.Event) error) error {
	g, err := engine.New(setup)
	if err != nil {
		return err
	}
	var last *events.Event
	for {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			return nil
		}
		if err != nil {
			return engineError{gameID: setup.GameID, seed: setup.Seed, last: last, err: err}
		}
		for i := range evs {
			if err := observe(evs[i]); err != nil {
				return err
			}
			last = &evs[i]
		}
	}
}

func cmdGame(_ context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("game", stderr)
	seed := fs.Uint64("seed", 42, "game seed")
	leagueSeed := fs.Uint64("league-seed", 1, "seed for generating the teams")
	teams := fs.Int("teams", 2, "teams to generate")
	away := fs.Int("away", 0, "index of the visiting team")
	home := fs.Int("home", 1, "index of the home team")
	mode := fs.String("mode", "normal", "normal, or average (all-average players, neutral parks)")
	format := fs.String("format", "text", "text, json or ndjson")
	box := fs.Bool("box", false, "print a box score after the play-by-play (text only)")
	showForm := fs.Bool("form", false, "print each player's hidden daily form after the game (text only; E24.3)")
	narrate := fs.Bool("narrate", true, "narrate events from content/narration; false prints a plain one-line format")
	withAbilities := fs.Bool("abilities", true, "give players random abilities, as a seeded league has (E9.3)")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	eventsFlag := fs.String("events", "default", "global events (wind, flavor events): off, default, or a YAML file like config/events.yaml (E10.5)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *format != "text" && *format != "json" && *format != "ndjson" {
		return usageError{fmt.Sprintf("--format %q: want text, json or ndjson", *format)}
	}
	if *away == *home || *away < 0 || *home < 0 || *away >= *teams || *home >= *teams {
		return usageError{fmt.Sprintf("--away %d --home %d: want two different teams in 0..%d", *away, *home, *teams-1)}
	}

	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	if err := e.withEvents(*eventsFlag); err != nil {
		return err
	}
	league, err := e.league(*leagueSeed, *teams, *mode, *withAbilities)
	if err != nil {
		return err
	}
	a, h := league[*away], league[*home]
	setup, err := e.setup(fmt.Sprintf("sim-%d", *seed), *seed, a, h)
	if err != nil {
		return err
	}
	dir := narration.NewDirectory(a, h)

	var narrator *narration.Narrator
	var narrationVersion string
	if *narrate {
		lib, diags, err := narration.Load(os.DirFS(filepath.Join(e.content, "narration")))
		if err != nil {
			for _, d := range diags {
				fmt.Fprintln(stderr, d)
			}
			return err
		}
		narrator = narration.New(lib, rng.New(*seed).Stream(rng.Narration), dir, narrationOptions(cfg))
		narrationVersion = lib.Version()
	}

	var out output
	switch *format {
	case "text":
		out = newTextOutput(stdout, dir, a, h, *box)
	case "json":
		out = &jsonOutput{w: stdout}
	default:
		out = &ndjsonOutput{w: stdout}
	}
	out.begin(setup, narrationVersion)
	var prev events.StateSnapshot
	err = playGame(setup, func(ev events.Event) error {
		if narrator != nil {
			res := narrator.Narrate(ev, prev)
			ev.Narration, ev.Tags = res.Text, res.Tags
		}
		prev = ev.State
		return out.event(ev)
	})
	if err != nil {
		return err
	}
	if err := out.end(); err != nil {
		return err
	}
	if *showForm && *format == "text" {
		return printForm(stdout, setup)
	}
	return nil
}

// printForm prints each lineup player's daily form (E24.3), hidden from
// events and the API: engine.New on the same setup draws the same offsets.
func printForm(w io.Writer, setup engine.Setup) error {
	g, err := engine.New(setup)
	if err != nil {
		return err
	}
	teams := [2]engine.TeamSnapshot{setup.Away, setup.Home}
	fmt.Fprintln(w, "\nform (hidden; E24.3)")
	fmt.Fprintf(w, "%-5s %4s  %-24s %11s %4s %6s\n", "side", "slot", "player", "consistency", "sd", "offset")
	for _, f := range g.Form() {
		p := teams[f.Side].Players[f.PlayerID]
		side := "away"
		if f.Side == 1 {
			side = "home"
		}
		fmt.Fprintf(w, "%-5s %4d  %-24s %11d %4.1f %+6d\n", side, f.Slot, p.FirstName+" "+p.LastName, f.Consistency, f.SD, f.Offset)
	}
	return nil
}

// output writes one game in a format.
type output interface {
	begin(setup engine.Setup, narrationVersion string)
	event(ev events.Event) error
	end() error
}

type ndjsonOutput struct{ w io.Writer }

func (o *ndjsonOutput) begin(engine.Setup, string) {}
func (o *ndjsonOutput) event(ev events.Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(o.w, "%s\n", b)
	return err
}
func (o *ndjsonOutput) end() error { return nil }

type jsonOutput struct {
	w   io.Writer
	evs []events.Event
}

func (o *jsonOutput) begin(engine.Setup, string)  {}
func (o *jsonOutput) event(ev events.Event) error { o.evs = append(o.evs, ev); return nil }
func (o *jsonOutput) end() error {
	b, err := json.MarshalIndent(o.evs, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(o.w, "%s\n", b)
	return err
}
