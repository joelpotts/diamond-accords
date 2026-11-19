package enginetest

import (
	"fmt"
	"strings"

	"baseball-sim/internal/engine/events"
)

// Stats counts league-wide batting totals from events, for calibration
// checks in tests. (E13.1's calibration harness formalises this.)
type Stats struct {
	Games, PA, AB, H, Singles, Doubles, Triples, HR int64
	BB, HBP, SO, SF, ROE, Runs, Pitches, Errors     int64
	GIDP, GIDPOpportunities                         int64
}

// Observe adds one event.
func (s *Stats) Observe(ev events.Event) {
	switch p := ev.Payload.(type) {
	case events.GameEnd:
		s.Games++
	case events.PlateAppearanceStart:
		if ev.State.Bases[0] != "" && ev.State.Outs < 2 {
			s.GIDPOpportunities++
		}
	case events.Pitch:
		s.Pitches++
	case events.Strikeout:
		s.PA++
		s.AB++
		s.SO++
	case events.Walk:
		s.PA++
		s.BB++
	case events.HitByPitch:
		s.PA++
		s.HBP++
	case events.Hit:
		s.PA++
		s.AB++
		s.H++
		switch p.Kind {
		case events.Single:
			s.Singles++
		case events.Double:
			s.Doubles++
		case events.Triple:
			s.Triples++
		}
	case events.HomeRun:
		s.PA++
		s.AB++
		s.H++
		s.HR++
	case events.Out:
		s.PA++
		s.AB++
		if p.Kind == events.OutDP {
			s.GIDP++
		}
	case events.Sacrifice:
		s.PA++
		s.SF++
	case events.Error:
		s.PA++ // reached on error: an at-bat without a hit
		s.AB++
		s.ROE++
		s.Errors++
	case events.RunScored:
		s.Runs++
	}
}

func ratio(a, b int64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// Rates.
func (s *Stats) BA() float64              { return ratio(s.H, s.AB) }
func (s *Stats) OBP() float64             { return ratio(s.H+s.BB+s.HBP, s.AB+s.BB+s.HBP+s.SF) }
func (s *Stats) SLG() float64             { return ratio(s.Singles+2*s.Doubles+3*s.Triples+4*s.HR, s.AB) }
func (s *Stats) KPct() float64            { return ratio(s.SO, s.PA) }
func (s *Stats) BBPct() float64           { return ratio(s.BB, s.PA) }
func (s *Stats) HRPct() float64           { return ratio(s.HR, s.PA) }
func (s *Stats) BABIP() float64           { return ratio(s.H-s.HR, s.AB-s.SO-s.HR+s.SF) }
func (s *Stats) PitchesPerPA() float64    { return ratio(s.Pitches, s.PA) }
func (s *Stats) RunsPerTeamGame() float64 { return ratio(s.Runs, 2*s.Games) }
func (s *Stats) PitchesPerGame() float64  { return ratio(s.Pitches, s.Games) }
func (s *Stats) ErrorsPerGame() float64   { return ratio(s.Errors, s.Games) }
func (s *Stats) GIDPRate() float64        { return ratio(s.GIDP, s.GIDPOpportunities) }

// String is a one-screen report.
func (s *Stats) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "games %d, PA %d\n", s.Games, s.PA)
	fmt.Fprintf(&b, "BA %.3f  OBP %.3f  SLG %.3f  BABIP %.3f\n", s.BA(), s.OBP(), s.SLG(), s.BABIP())
	fmt.Fprintf(&b, "K%% %.1f  BB%% %.1f  HR/PA %.2f%%  HBP/PA %.2f%%\n", 100*s.KPct(), 100*s.BBPct(), 100*s.HRPct(), 100*ratio(s.HBP, s.PA))
	fmt.Fprintf(&b, "runs/team/game %.2f  errors/game %.2f  GIDP %.1f%%\n", s.RunsPerTeamGame(), s.ErrorsPerGame(), 100*s.GIDPRate())
	fmt.Fprintf(&b, "pitches/PA %.2f  pitches/game %.0f", s.PitchesPerPA(), s.PitchesPerGame())
	return b.String()
}
