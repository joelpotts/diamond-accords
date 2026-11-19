package narration

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// The story-of-the-game detectors (E4b.5): a no-hitter or perfect game
// taking shape, its end, an immaculate inning, a cycle, a second home run,
// a pitcher's 100th and 125th pitch, and a shutout. Each reads only events
// already observed, so a live game and its replay are tagged alike, and each
// fires on exactly one event.

// Innings a no-hitter or perfect game is worth a word about, and the pitch
// counts that are (there is no bullpen: nobody is coming to take the ball).
const (
	firstStoryInning = 6
	lastStoryInning  = 9
)

var pitchCountMilestones = []int{100, 125}

// storyMilestones are the milestone values the detectors here can produce.
func storyMilestones() []string {
	out := []string{"no_hitter_broken_up", "immaculate_inning", "struck_out_the_side", "cycle_watch", "hit_for_cycle", "multi_hr_game", "shutout"}
	for n := firstStoryInning; n <= lastStoryInning; n++ {
		out = append(out, fmt.Sprintf("no_hitter_through_%d", n), fmt.Sprintf("perfect_game_through_%d", n))
	}
	for _, n := range pitchCountMilestones {
		out = append(out, fmt.Sprintf("pitch_count_%d", n))
	}
	return out
}

// story is what the detectors remember about one game.
type story struct {
	reached     [2]int                              // baserunners by batting side: hits, walks, hit batters, errors
	noHit       [2]bool                             // the side went hitless through a half-inning of the 6th or later
	halfPitches int                                 // pitches this half-inning
	hitTypes    map[domain.PlayerID]map[string]bool // distinct hit kinds per batter
	homers      map[domain.PlayerID]int
}

func newStory() story {
	return story{hitTypes: map[domain.PlayerID]map[string]bool{}, homers: map[domain.PlayerID]int{}}
}

func batterOf(p events.Payload) (domain.PlayerID, string, bool) {
	switch e := p.(type) {
	case events.Hit:
		return e.BatterID, string(e.Kind), true
	case events.HomeRun:
		return e.BatterID, "home_run", true
	}
	return "", "", false
}

// atBat is the side at bat: 0 away, 1 home.
func atBat(h events.Half) int {
	if h == events.Bottom {
		return 1
	}
	return 0
}

// tagEvent tags every event with its type, so colour can be tied to one kind
// of event (a tense-situation line belongs on a plate appearance's start, not
// on every pitch).
func tagEvent(ev events.Event, _ events.StateSnapshot, _ *GameContext, t Tags) {
	t.Add("event", string(ev.Type))
}

// tagStory adds the story milestones, from the state before the event.
func tagStory(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	s := &gc.story
	switch p := ev.Payload.(type) {
	case events.InningEnd:
		// The half just ended: the fielding team's no-hitter, if the batting
		// side hasn't had a hit.
		bs := atBat(p.Half)
		if p.Inning >= firstStoryInning && p.Inning <= lastStoryInning && gc.teamHits[bs] == 0 {
			t.Add("milestone", fmt.Sprintf("no_hitter_through_%d", p.Inning))
			if s.reached[bs] == 0 {
				t.Add("milestone", fmt.Sprintf("perfect_game_through_%d", p.Inning))
			}
		}
		switch {
		case p.Runs == 0:
			t.Add("half_runs", "none")
		case p.Runs >= 3:
			t.Add("half_runs", "big")
		default:
			t.Add("half_runs", "some")
		}
	case events.Pitch:
		for _, n := range pitchCountMilestones {
			if ev.State.PitchCount == n {
				t.Add("milestone", fmt.Sprintf("pitch_count_%d", n))
			}
		}
	case events.Strikeout:
		if gc.halfKs == 2 {
			t.Add("milestone", "struck_out_the_side")
			if s.halfPitches == 9 {
				t.Add("milestone", "immaculate_inning")
			}
		}
	case events.PlateAppearanceStart:
		if n := len(s.hitTypes[p.BatterID]); n >= 3 && n < 4 {
			t.Add("milestone", "cycle_watch")
		}
	case events.GameEnd:
		if p.Away == 0 || p.Home == 0 {
			t.Add("milestone", "shutout")
		}
	}
	if batter, kind, ok := batterOf(ev.Payload); ok {
		if bs := atBat(ev.State.Half); s.noHit[bs] && gc.teamHits[bs] == 0 {
			t.Add("milestone", "no_hitter_broken_up")
		}
		if types := s.hitTypes[batter]; len(types) == 3 && !types[kind] {
			t.Add("milestone", "hit_for_cycle")
		}
		if kind == "home_run" && s.homers[batter] >= 1 {
			t.Add("milestone", "multi_hr_game")
		}
	}
}

// observeStory folds an event into the story.
func (gc *GameContext) observeStory(ev events.Event) {
	s := &gc.story
	bs := atBat(ev.State.Half)
	switch p := ev.Payload.(type) {
	case events.InningStart:
		s.halfPitches = 0
	case events.Pitch:
		s.halfPitches++
	case events.InningEnd:
		if p.Inning >= firstStoryInning && gc.teamHits[atBat(p.Half)] == 0 {
			s.noHit[atBat(p.Half)] = true
		}
	case events.Walk, events.HitByPitch:
		s.reached[bs]++
	case events.Error:
		if gc.ball != nil { // the batter reached on it; a throwing error on a steal has a runner already
			s.reached[bs]++
		}
	}
	if batter, kind, ok := batterOf(ev.Payload); ok {
		s.reached[bs]++
		if s.hitTypes[batter] == nil {
			s.hitTypes[batter] = map[string]bool{}
		}
		s.hitTypes[batter][kind] = true
		if kind == "home_run" {
			s.homers[batter]++
		}
	}
}
