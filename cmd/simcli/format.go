package main

import (
	"fmt"
	"io"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/narration"
)

// textOutput prints the play-by-play: a header, inning separators, one
// line per event (the narration, or a plain description) and optionally a
// box score.
type textOutput struct {
	w          io.Writer
	dir        narration.Directory
	box        *boxScore
	away, home engine.TeamSnapshot
	err        error
}

func newTextOutput(w io.Writer, dir narration.Directory, away, home engine.TeamSnapshot, withBox bool) *textOutput {
	o := &textOutput{w: w, dir: dir, away: away, home: home}
	if withBox {
		o.box = newBoxScore(away, home, dir)
	}
	return o
}

func (o *textOutput) printf(format string, args ...any) {
	if o.err == nil {
		_, o.err = fmt.Fprintf(o.w, format, args...)
	}
}

func (o *textOutput) begin(s engine.Setup, narrationVersion string) {
	o.printf("%s %s at %s %s\n", o.away.Team.City, o.away.Team.Name, o.home.Team.City, o.home.Team.Name)
	o.printf("seed %d, engine %s", s.Seed, s.Version)
	if narrationVersion != "" {
		o.printf(", narration %s", narrationVersion)
	}
	o.printf("\n")
}

func (o *textOutput) event(ev events.Event) error {
	if p, ok := ev.Payload.(events.InningStart); ok {
		o.printf("\n--- %s ---\n", strings.ToUpper(narration.InningText(string(p.Half), p.Inning)[:1])+narration.InningText(string(p.Half), p.Inning)[1:])
	}
	line := ev.Narration
	if line == "" {
		line = describe(ev, o.dir)
	}
	o.printf("%s\n", line)
	if o.box != nil {
		o.box.observe(ev)
	}
	return o.err
}

func (o *textOutput) end() error {
	if o.box != nil {
		o.printf("\n")
		if o.err == nil {
			o.err = o.box.write(o.w)
		}
	}
	return o.err
}

// describe is the plain format used without narration:
// "T6 1-2, 1 out: Rivera doubles to left_center_gap (Lindqvist)".
func describe(ev events.Event, dir narration.Directory) string {
	s := ev.State
	half := "T"
	if s.Half == events.Bottom {
		half = "B"
	}
	name := func(id domain.PlayerID) string {
		if p := dir.Person(id); p != nil {
			return p.Last
		}
		return string(id)
	}
	prefix := fmt.Sprintf("%s%d %d-%d, %d out", half, s.Inning, s.Balls, s.Strikes, s.Outs)
	var what string
	switch p := ev.Payload.(type) {
	case events.GameStart:
		return fmt.Sprintf("game start: %s at %s, %s", p.AwayTeamID, p.HomeTeamID, p.ParkName)
	case events.LineupsAnnounced:
		return "lineups announced"
	case events.WeatherReport:
		if p.Dome {
			return "wind: none (dome)"
		}
		return fmt.Sprintf("wind: %.0f mph, %s", p.WindMph, p.WindDir)
	case events.InningStart:
		return fmt.Sprintf("%s%d: inning start", half, p.Inning)
	case events.InningEnd:
		return fmt.Sprintf("%s%d: inning end, %d R %d H %d E %d LOB", half, p.Inning, p.Runs, p.Hits, p.Errors, p.LeftOnBase)
	case events.GameEnd:
		return fmt.Sprintf("game end: %d-%d in %d innings, winner %s%s", p.Away, p.Home, p.Innings, p.WinnerTeamID,
			map[bool]string{true: " (walk-off)"}[p.WalkOff])
	case events.PlateAppearanceStart:
		what = fmt.Sprintf("%s up (slot %d) vs %s", name(p.BatterID), p.LineupSlot, name(p.PitcherID))
	case events.Pitch:
		what = fmt.Sprintf("%s %.1f mph: %s", p.PitchKind, p.Velocity, p.Result)
	case events.BallInPlay:
		what = fmt.Sprintf("%s %s %s to %s (EV %.1f, LA %.1f)", name(p.BatterID), p.Quality, p.HitType, p.Zone, p.ExitVelo, p.LaunchAngle)
	case events.Fielded:
		what = fmt.Sprintf("fielded by %s (%s)", name(p.FielderID), p.Position)
	case events.Error:
		what = fmt.Sprintf("%s error by %s", p.Kind, name(p.FielderID))
	case events.Strikeout:
		what = fmt.Sprintf("%s strikes out%s", name(p.BatterID), map[bool]string{true: " swinging", false: " looking"}[p.Swinging])
	case events.Walk:
		what = fmt.Sprintf("%s walks", name(p.BatterID))
	case events.HitByPitch:
		what = fmt.Sprintf("%s hit by pitch", name(p.BatterID))
	case events.Hit:
		what = fmt.Sprintf("%s %s to %s (%s)", name(p.BatterID), p.Kind, p.Zone, name(p.FielderID))
	case events.HomeRun:
		what = fmt.Sprintf("%s HOME RUN to %s, %.0f ft, %d RBI", name(p.BatterID), p.Zone, p.Distance, p.RBI)
	case events.Out:
		var f []string
		for _, id := range p.FielderIDs {
			f = append(f, name(id))
		}
		what = fmt.Sprintf("%s %s out to %s (%s)", name(p.BatterID), p.Kind, p.Zone, strings.Join(f, "-"))
	case events.Sacrifice:
		what = fmt.Sprintf("%s sacrifice %s", name(p.BatterID), p.Kind)
	case events.RunnerAdvance:
		base := func(b int) string { return []string{"batter", "1st", "2nd", "3rd", "home"}[b] }
		what = fmt.Sprintf("%s %s -> %s", name(p.RunnerID), base(p.From), base(p.To))
		if p.Out {
			what += " OUT"
		}
	case events.RunScored:
		what = fmt.Sprintf("%s scores (%d-%d)", name(p.RunnerID), s.Score.Away, s.Score.Home)
	default:
		what = string(ev.Type)
	}
	return prefix + ": " + what
}
