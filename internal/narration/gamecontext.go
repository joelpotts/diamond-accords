package narration

import (
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// GameContext remembers what the tagger needs beyond one event: hits and
// strikeouts so far (for milestones), and the current plate appearance's
// deciding count and batted ball (so a hit or out is tagged with the
// ball's quality and zone). One per game.
//
// Order matters: tag an event with the context as it stood *before* it,
// then Observe it. Otherwise "first hit" would never fire.
type GameContext struct {
	dir Directory

	gameHits   int
	teamHits   [2]int
	playerHits map[domain.PlayerID]int
	halfKs     int
	pitcherKs  map[domain.PlayerID]int
	dome       bool // from the weather report (E10.1)

	// The current plate appearance.
	decidingCount *events.Count // count before the pitch that ended it
	ball          Tags          // the batted ball's tags, once it's in play
	ballWind      string        // the wind on that ball (E10.3): blowing_out, blowing_in or "" (see ballWindTag)
	margins       []string      // the play's margin tags so far (E2b.3): diving, close_play, off_wall
	paStartScore  events.Score  // score when it began
	// The last pitch, for the strikeout, hit or home run it ended (E4b.4).
	lastPitchKind string // pitch_kind tag value
	lastPitch     PitchInfo

	story story // the milestone detectors' memory (E4b.5)

	batted map[domain.PlayerID]bool // who has had a plate appearance (E23.4's batter_returned)
}

// NewGameContext starts a game's context.
func NewGameContext(dir Directory) *GameContext {
	return &GameContext{
		dir: dir, playerHits: map[domain.PlayerID]int{}, pitcherKs: map[domain.PlayerID]int{}, story: newStory(),
		batted: map[domain.PlayerID]bool{},
	}
}

func side(s events.StateSnapshot) int {
	if s.Half == events.Bottom {
		return 1
	}
	return 0
}

// Observe folds an event in. Call it after tagging the same event.
func (gc *GameContext) Observe(ev events.Event) {
	gc.observeStory(ev)
	switch p := ev.Payload.(type) {
	case events.WeatherReport:
		gc.dome = p.Dome
	case events.InningStart:
		gc.halfKs = 0
	case events.PlateAppearanceStart:
		gc.decidingCount, gc.ball, gc.ballWind, gc.margins = nil, nil, "", nil
		gc.paStartScore = ev.State.Score
		gc.batted[p.BatterID] = true
	case events.Pitch:
		gc.lastPitchKind = snake(p.PitchKind.String())
		gc.lastPitch = PitchInfo{Kind: PitchName(p.PitchKind.String()), Mph: p.Velocity, Result: string(p.Result)}
		after := p.CountAfter
		if after.Balls == 4 || after.Strikes == 3 || p.Result == events.ResultInPlay || p.Result == events.ResultHBP {
			before := p.CountBefore
			gc.decidingCount = &before
		}
	case events.DivingPlay, events.Catch, events.Fielded, events.Throw:
		for _, m := range eventMargins(ev) {
			if !slices.Contains(gc.margins, m) {
				gc.margins = append(gc.margins, m)
			}
		}
	case events.BallInPlay:
		gc.ball = ballTags(p, gc.dir)
		gc.ballWind = ballWindTag(p, ev.State.Wind, gc.dome)
	case events.Hit:
		gc.hit(p.BatterID, side(ev.State))
	case events.HomeRun:
		gc.hit(p.BatterID, side(ev.State))
	case events.Strikeout:
		gc.halfKs++
		gc.pitcherKs[p.PitcherID]++
	}
}

func (gc *GameContext) hit(batter domain.PlayerID, team int) {
	gc.gameHits++
	gc.teamHits[team]++
	gc.playerHits[batter]++
}
