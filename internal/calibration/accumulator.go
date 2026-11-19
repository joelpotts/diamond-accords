// Package calibration measures whether the engine plays realistic baseball
// (E13.1): it counts league-wide totals from engine events, turns them into
// rates (BA, K%, runs per game, ...) and compares those with targets
// (config/calibration.yaml).
//
// It depends only on the engine's event types: simcli calibrate plays the
// games and feeds the events in.
package calibration

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/events"
)

// Counts are integer totals, so merging is exact and a run's results don't
// depend on how its games were split between workers.
type Counts struct {
	Games   int64 `json:"games"`
	PA      int64 `json:"pa"`
	AB      int64 `json:"ab"`
	H       int64 `json:"h"`
	Singles int64 `json:"1b"`
	Doubles int64 `json:"2b"`
	Triples int64 `json:"3b"`
	HR      int64 `json:"hr"`
	BB      int64 `json:"bb"`
	HBP     int64 `json:"hbp"`
	SO      int64 `json:"so"`
	SF      int64 `json:"sf"`
	SH      int64 `json:"sh"`
	ROE     int64 `json:"roe"` // reached on error: an at-bat without a hit
	Runs    int64 `json:"r"`
	Errors  int64 `json:"errors"`
	Pitches int64 `json:"pitches"`
	// The running game (E2b.5): steals, caught stealing, pickoffs (outs)
	// and wild pitches plus passed balls.
	SB       int64 `json:"sb"`
	CS       int64 `json:"cs"`
	Pickoffs int64 `json:"pickoffs"`
	WPPB     int64 `json:"wpPb"`
	// Batted balls (E2b.1): ball_in_play events.
	BIP      int64 `json:"bip"`
	EVTenths int64 `json:"evTenths"` // exit velocities summed, in tenths of a mph
	GB       int64 `json:"gb"`
	LD       int64 `json:"ld"`
	FB       int64 `json:"fb"`
	PU       int64 `json:"pu"`
	Barrels  int64 `json:"barrels"`
	Pulled   int64 `json:"pulled"` // to the batter's pull side (bip.DirectionOf)
}

// Accumulator counts events. The zero value counts everyone; set Batter to
// count only that batter's plate appearances and pitches (the extremes).
type Accumulator struct {
	Counts
	Batter domain.PlayerID

	current domain.PlayerID // at the plate, from plate_appearance_start
	hands   map[domain.PlayerID]hands
	inPlay  bool // a ball in play whose outcome hasn't come yet
}

// hands are a player's batting and throwing hands, from lineups_announced.
type hands struct{ bats, throws domain.Hand }

// Observe counts one event. Feed it every event of a game, in order.
func (a *Accumulator) Observe(ev events.Event) {
	c := &a.Counts
	switch p := ev.Payload.(type) {
	case events.PlateAppearanceStart:
		a.current = p.BatterID
	case events.LineupsAnnounced:
		a.hands = map[domain.PlayerID]hands{}
		for _, tl := range []events.TeamLineup{p.Away, p.Home} {
			for _, e := range tl.Entries {
				a.hands[e.PlayerID] = hands{e.Bats, e.Throws}
			}
		}
	}
	if a.Batter != "" && a.current != a.Batter {
		return // another batter's plate appearance
	}
	switch p := ev.Payload.(type) {
	case events.GameEnd:
		c.Games++
	case events.Pitch:
		c.Pitches++
	case events.Strikeout:
		c.PA++
		c.AB++
		c.SO++
	case events.Walk:
		c.PA++
		c.BB++
	case events.HitByPitch:
		c.PA++
		c.HBP++
	case events.Hit:
		c.PA++
		c.AB++
		c.H++
		switch p.Kind {
		case events.Single:
			c.Singles++
		case events.Double:
			c.Doubles++
		case events.Triple:
			c.Triples++
		}
	case events.HomeRun:
		c.PA++
		c.AB++
		c.H++
		c.HR++
	case events.Out:
		c.PA++
		c.AB++
	case events.Sacrifice:
		c.PA++
		if p.Kind == events.SacrificeFly {
			c.SF++
		} else {
			c.SH++
		}
	case events.Error:
		// On a ball in play, the error is the plate appearance's outcome:
		// the batter reached on it. A wild pickoff or steal throw (E2b.5)
		// isn't a plate appearance.
		c.Errors++
		if a.inPlay {
			c.PA++
			c.AB++
			c.ROE++
		}
	case events.RunScored:
		c.Runs++
	case events.BallInPlay:
		a.battedBall(p)
	}
	switch ev.Type {
	case events.TypeBallInPlay:
		a.inPlay = true
	case events.TypeHit, events.TypeHomeRun, events.TypeOut, events.TypeSacrifice, events.TypeError:
		a.inPlay = false
	}
	switch ev.Type {
	case events.TypeStolenBase:
		c.SB++
	case events.TypeCaughtStealing:
		c.CS++
	case events.TypePickoffAttempt:
		if p, ok := ev.Payload.(events.PickoffAttempt); ok && p.Result == events.PickoffOut {
			c.Pickoffs++
		}
	case events.TypeWildPitch, events.TypePassedBall:
		c.WPPB++
	}
}

// battedBall counts a ball in play: its exit velocity, hit type, barrels
// and direction. A switch hitter bats opposite the pitcher's hand.
func (a *Accumulator) battedBall(p events.BallInPlay) {
	if p.Bunt {
		return // the batted-ball metrics describe swings (E2b.6)
	}
	c := &a.Counts
	c.BIP++
	c.EVTenths += int64(math.Round(p.ExitVelo * 10))
	switch p.HitType {
	case events.GroundBall:
		c.GB++
	case events.LineDrive:
		c.LD++
	case events.FlyBall:
		c.FB++
	case events.PopUp:
		c.PU++
	}
	if p.Quality == events.QualityBarrel {
		c.Barrels++
	}
	bats := a.hands[p.BatterID].bats
	if bats == domain.HandS {
		bats = domain.HandR
		if a.hands[p.PitcherID].throws == domain.HandR {
			bats = domain.HandL
		}
	}
	if bip.DirectionOf(p.Spray, bats) == bip.Pull {
		c.Pulled++
	}
}

// Merge adds b's counts to a's.
func (a *Accumulator) Merge(b *Accumulator) { a.Add(b.Counts) }

// Add adds b to c.
func (c *Counts) Add(b Counts) {
	c.Games += b.Games
	c.PA += b.PA
	c.AB += b.AB
	c.H += b.H
	c.Singles += b.Singles
	c.Doubles += b.Doubles
	c.Triples += b.Triples
	c.HR += b.HR
	c.BB += b.BB
	c.HBP += b.HBP
	c.SO += b.SO
	c.SF += b.SF
	c.SH += b.SH
	c.ROE += b.ROE
	c.Runs += b.Runs
	c.Errors += b.Errors
	c.Pitches += b.Pitches
	c.SB += b.SB
	c.CS += b.CS
	c.Pickoffs += b.Pickoffs
	c.WPPB += b.WPPB
	c.BIP += b.BIP
	c.EVTenths += b.EVTenths
	c.GB += b.GB
	c.LD += b.LD
	c.FB += b.FB
	c.PU += b.PU
	c.Barrels += b.Barrels
	c.Pulled += b.Pulled
}
