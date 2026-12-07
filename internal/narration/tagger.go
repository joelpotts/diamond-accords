package narration

import (
	"fmt"
	"slices"
	"strconv"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/events"
)

// TagFunc adds tags for one aspect of an event. It reads the event, the
// state before it (prev) and the game context, and writes into t. Tag
// functions must be pure: no randomness, no map-order dependence.
type TagFunc func(ev events.Event, prev events.StateSnapshot, gc *GameContext, t Tags)

// Tagger computes an event's context tags from a list of tag functions.
// Later stories add their own (milestones, weather, abilities) through
// NewTagger's extra functions, without touching these.
type Tagger struct{ funcs []TagFunc }

// NewTagger returns the standard tagger plus any extra tag functions.
func NewTagger(extra ...TagFunc) *Tagger {
	funcs := []TagFunc{tagBall, tagCount, tagPitch, tagOuts, tagInning, tagSituation, tagResult, tagMilestones, tagEnd, tagCustom, tagWind, tagMargin, tagStory, tagEvent, tagLegacy}
	return &Tagger{funcs: append(funcs, extra...)}
}

// Tag returns the event's tags. prev is the state before the event (the
// previous event's state); gc must not yet have observed ev.
func (tg *Tagger) Tag(ev events.Event, prev events.StateSnapshot, gc *GameContext) Tags {
	t := Tags{}
	for _, f := range tg.funcs {
		f(ev, prev, gc, t)
	}
	return t
}

// ---------------------------------------------------------------- the batted ball

// ballTags describes a batted ball: type, quality, zone and direction.
func ballTags(p events.BallInPlay, dir Directory) Tags {
	t := Tags{}
	t.Add("hit_type", hitTypeTags[p.HitType])
	t.Add("quality", string(p.Quality))
	t.Add("zone", p.Zone)
	t.Add("direction", pullDirection(p.Spray, battingSide(p.BatterID, p.PitcherID, dir)))
	return t
}

// battingSide is the side the batter hits from: a switch hitter bats
// opposite the pitcher's throwing hand.
func battingSide(batter, pitcher domain.PlayerID, dir Directory) string {
	b, p := dir.Person(batter), dir.Person(pitcher)
	if b == nil {
		return "R"
	}
	if b.Bats != "S" {
		return b.Bats
	}
	if p != nil && p.Throws == "L" {
		return "R"
	}
	return "L"
}

// pullDirection: within 15° of straightaway is center; a right-handed
// batter pulls to left field (negative spray), a left-handed one to right
// (bip.DirectionOf, E2b.1).
func pullDirection(spray float64, side string) string {
	bats := domain.HandR
	if side == "L" {
		bats = domain.HandL
	}
	return string(bip.DirectionOf(spray, bats))
}

// distanceBand buckets a distance in feet.
func distanceBand(ft float64) string {
	switch {
	case ft < 200:
		return "short"
	case ft < 330:
		return "medium"
	case ft < 400:
		return "deep"
	case ft < 440:
		return "very_deep"
	}
	return "moonshot"
}

// tagBall: the ball_in_play's own tags, and the same tags on the events
// that follow it in the play (fielded, hit, out, home run, error, runner
// moves), so "hit.double when quality: solid" works.
func tagBall(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	ball := gc.ball
	if p, ok := ev.Payload.(events.BallInPlay); ok {
		ball = ballTags(p, gc.dir)
	}
	switch ev.Type {
	case events.TypeBallInPlay, events.TypeFielded, events.TypeCatch, events.TypeDivingPlay, events.TypeThrow, events.TypeError, events.TypeHit,
		events.TypeHomeRun, events.TypeOut, events.TypeSacrifice, events.TypeRunnerAdvance, events.TypeRunScored:
		for k, vs := range ball { // copying into another map: order doesn't matter
			t.Add(k, vs...)
		}
	}
	if p, ok := ev.Payload.(events.HomeRun); ok && p.Distance > 0 {
		t.Add("distance_band", distanceBand(p.Distance))
	}
}

// ---------------------------------------------------------------- count, pitch, outs, inning

func countString(c events.Count) string { return fmt.Sprintf("%d-%d", c.Balls, c.Strikes) }

func validCount(c events.Count) bool { return c.Balls <= 3 && c.Strikes <= 2 }

// tagCount: the count before (count) and after (count_after) the event.
// Once a pitch has ended the plate appearance, the rest of it keeps that
// pitch's count before (a strike three on 1-2 is "1-2" on the pitch and on
// the strikeout). count_after is never a walk or strikeout count: such a
// pitch gets pa_end (walk or strikeout) instead, so its line can say "ball
// four" rather than quote an impossible count.
func tagCount(ev events.Event, prev events.StateSnapshot, gc *GameContext, t Tags) {
	if p, ok := ev.Payload.(events.Pitch); ok {
		t.Add("count", countString(p.CountBefore))
		switch {
		case validCount(p.CountAfter):
			t.Add("count_after", countString(p.CountAfter))
		case p.CountAfter.Balls > 3:
			t.Add("pa_end", "walk")
		case p.CountAfter.Strikes > 2:
			t.Add("pa_end", "strikeout")
		}
		return
	}
	if gc.decidingCount != nil && ev.Type != events.TypePlateAppearanceStart {
		t.Add("count", countString(*gc.decidingCount))
		return
	}
	before := events.Count{Balls: prev.Balls, Strikes: prev.Strikes}
	after := events.Count{Balls: ev.State.Balls, Strikes: ev.State.Strikes}
	if validCount(before) {
		t.Add("count", countString(before))
	}
	if validCount(after) {
		t.Add("count_after", countString(after))
	}
}

// tagPitch: the pitch's kind, on the pitch and, from the pitch before it, on
// the strikeout, hit or home run it ended (E4b.4).
func tagPitch(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	if p, ok := ev.Payload.(events.Pitch); ok {
		t.Add("pitch_kind", snake(p.PitchKind.String()))
		return
	}
	switch ev.Type {
	case events.TypeStrikeout, events.TypeHomeRun, events.TypeHit:
		if gc.lastPitchKind != "" {
			t.Add("pitch_kind", gc.lastPitchKind)
		}
	}
}

func runnersOn(s events.StateSnapshot) int {
	n := 0
	for _, r := range s.Bases {
		if r != "" {
			n++
		}
	}
	return n
}

// outsAfter is the outs once the event's play is done. An out, a sacrifice
// or a caught stealing is emitted before its runner moves are applied, so
// its state still shows the outs before the play; the payload says how many
// it made (E4b.2). Every other event's state is already after.
func outsAfter(ev events.Event, prev events.StateSnapshot) int {
	switch p := ev.Payload.(type) {
	case events.Out:
		return min(prev.Outs+p.OutsOnPlay, 3)
	case events.Sacrifice, events.CaughtStealing:
		return min(prev.Outs+1, 3)
	}
	return ev.State.Outs
}

func tagOuts(ev events.Event, prev events.StateSnapshot, _ *GameContext, t Tags) {
	t.Add("outs", strconv.Itoa(prev.Outs))
	t.Add("outs_after", strconv.Itoa(outsAfter(ev, prev)))
	t.Add("runners_on", strconv.Itoa(runnersOn(prev)))
}

func inningPhase(inning int) string {
	switch {
	case inning <= 3:
		return "early"
	case inning <= 6:
		return "middle"
	case inning <= 9:
		return "late"
	}
	return "extras"
}

func tagInning(ev events.Event, _ events.StateSnapshot, _ *GameContext, t Tags) {
	t.Add("half", string(ev.State.Half))
	t.Add("inning_phase", inningPhase(ev.State.Inning))
}

// ---------------------------------------------------------------- situation

// regulationInnings is when walk-offs become possible.
const regulationInnings = 9

func abs(x int) int { return max(x, -x) }

// tagSituation describes the situation when the event happened (the state
// before it, and the count tag).
func tagSituation(ev events.Event, prev events.StateSnapshot, _ *GameContext, t Tags) {
	if ev.Type == events.TypeGameStart || ev.Type == events.TypeLineupsAnnounced {
		return
	}
	on := prev.Bases
	runners := runnersOn(prev)
	risp := on[1] != "" || on[2] != ""
	switch runners {
	case 0:
		t.Add("situation", "bases_empty")
	case 3:
		t.Add("situation", "runners_on", "bases_loaded")
	default:
		t.Add("situation", "runners_on")
	}
	if risp {
		t.Add("situation", "risp", "rbi_opportunity")
	}
	if prev.Outs == 2 {
		t.Add("situation", "two_outs")
	}
	if c := t.Value("count"); c != "" {
		if c[2] == '2' {
			t.Add("situation", "two_strikes")
		}
		if c == "3-2" {
			t.Add("situation", "full_count")
		}
	}
	margin := prev.Score.Home - prev.Score.Away
	if prev.Inning >= 7 && abs(margin) <= 1 {
		t.Add("situation", "late_close")
	}
	if abs(margin) >= 7 {
		t.Add("situation", "blowout")
	}
	// Walk-off chance: bottom of the 9th or later, home not ahead, and the
	// winning run on base or at the plate (runners + batter > deficit).
	if prev.Half == events.Bottom && prev.Inning >= regulationInnings && margin <= 0 && runners+1 > -margin {
		t.Add("situation", "walkoff_chance")
	}
}

func leader(s events.Score) int {
	switch {
	case s.Away > s.Home:
		return 0
	case s.Home > s.Away:
		return 1
	}
	return -1
}

// tagResult describes what the event did: ended the inning, tied the game,
// put a team ahead, swapped the lead, or won it in a walk-off.
//
// Runs score one event at a time, so one event never goes straight from
// behind to ahead. The run that changes who leads is tagged by comparing
// with the score when the plate appearance began: a two-run double from one
// run down tags the first run game_tying and the second go_ahead and
// lead_change.
func tagResult(ev events.Event, prev events.StateSnapshot, gc *GameContext, t Tags) {
	if outsAfter(ev, prev) == 3 && prev.Outs < 3 {
		t.Add("situation", "inning_over")
	}
	// A home run is emitted before its runs are scored: count them now, so
	// the home run itself can be the go-ahead, tying or walk-off blow (E4b.4).
	score := ev.State.Score
	if hr, ok := ev.Payload.(events.HomeRun); ok {
		if ev.State.Half == events.Bottom {
			score.Home += hr.RBI
		} else {
			score.Away += hr.RBI
		}
	}
	before, after := leader(prev.Score), leader(score)
	if before == after || ev.Type == events.TypeGameStart {
		return
	}
	atStart := leader(gc.paStartScore)
	switch {
	case after == -1:
		t.Add("situation", "game_tying")
	case atStart != -1 && atStart != after:
		t.Add("situation", "lead_change", "go_ahead")
	default:
		t.Add("situation", "go_ahead")
	}
	if after == 1 && ev.State.Half == events.Bottom && ev.State.Inning >= regulationInnings {
		t.Add("situation", "walk_off")
	}
}

// ---------------------------------------------------------------- milestones, game end, custom

func tagMilestones(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	var batter domain.PlayerID
	switch p := ev.Payload.(type) {
	case events.Hit:
		batter = p.BatterID
	case events.HomeRun:
		batter = p.BatterID
	case events.Strikeout:
		if gc.halfKs == 2 {
			t.Add("milestone", "third_k_of_inning")
		}
		for _, n := range milestoneKs {
			if gc.pitcherKs[p.PitcherID]+1 == n {
				t.Add("milestone", fmt.Sprintf("k_count_%d", n))
			}
		}
		return
	default:
		return
	}
	if gc.gameHits == 0 {
		t.Add("milestone", "first_hit_of_game")
	}
	if gc.teamHits[side(ev.State)] == 0 {
		t.Add("milestone", "team_first_hit")
	}
	if gc.playerHits[batter] == 0 {
		t.Add("milestone", "player_first_hit")
	}
}

func tagEnd(ev events.Event, _ events.StateSnapshot, _ *GameContext, t Tags) {
	p, ok := ev.Payload.(events.GameEnd)
	if !ok {
		return
	}
	switch {
	case p.WalkOff:
		t.Add("end_reason", "walk_off")
	case p.Innings > regulationInnings:
		t.Add("end_reason", "extra_innings")
	default:
		t.Add("end_reason", "regulation")
	}
}

// tagCustom tags custom events with their subtype, when it's a reserved
// one (other subtypes are allowed but have no tag value).
// strongWindMph is when the wind tag adds "strong".
const strongWindMph = 15

// tagWind describes the wind (E10.1): dome, calm, blowing_out, blowing_in
// or crosswind, plus strong at 15 mph or more. On a ball in play and the
// play it ends, the direction is the wind on that ball (E10.3). From the weather report
// itself, else the state's wind (absent in games without the weather
// hook); a dome is known from the report.
func tagWind(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	var mph float64
	var dir domain.WindDir
	dome := gc.dome
	switch {
	case ev.Type == events.TypeWeatherReport:
		w := ev.Payload.(events.WeatherReport)
		mph, dir, dome = w.WindMph, w.WindDir, w.Dome
	case ev.State.Wind != nil:
		mph, dir = ev.State.Wind.Mph, ev.State.Wind.Dir
	default:
		return
	}
	if dome {
		t.Add("wind", "dome")
		return
	}
	// A ball in the air, and the play it ends (E10.3): the wind on that
	// ball, blowing out or in only when it pushes it 8 mph or more either
	// way; grounders and balls it barely touches get no direction.
	perBall := false
	if b, ok := ev.Payload.(events.BallInPlay); ok && dir != domain.WindCalm {
		perBall = true
		if w := ballWindTag(b, ev.State.Wind, false); w != "" {
			t.Add("wind", w)
		}
	} else if gc.ballWind != "" && isPlayOutcome(ev.Type) {
		perBall = true
		t.Add("wind", gc.ballWind)
	}
	switch {
	case perBall:
	case dir.Out():
		t.Add("wind", "blowing_out")
	case dir.In():
		t.Add("wind", "blowing_in")
	case dir.Cross():
		t.Add("wind", "crosswind")
	default:
		t.Add("wind", "calm")
		return
	}
	if mph >= strongWindMph {
		t.Add("wind", "strong")
	}
}

// tagMargin tags close plays from the fielder race (E2b.3): diving on a
// dive and the catch or stop that follows it, close_play when the throw
// and the runner arrive together, off_wall on a ball played off the wall.
// The play's outcome (the hit, out or error) carries them too.
func tagMargin(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	if e, ok := ev.Payload.(events.Error); ok {
		t.Add("error_kind", string(e.Kind)) // fielding or throwing (E4b.3)
	}
	for _, m := range eventMargins(ev) {
		t.Add("margin", m)
	}
	if isPlayOutcome(ev.Type) {
		t.Add("margin", gc.margins...)
	}
}

// eventMargins are the margin tags an event's own payload gives.
func eventMargins(ev events.Event) []string {
	var out []string
	switch p := ev.Payload.(type) {
	case events.DivingPlay:
		out = append(out, "diving")
	case events.Catch:
		if p.Diving {
			out = append(out, "diving")
		}
	case events.Fielded:
		if p.Diving {
			out = append(out, "diving")
		}
		if p.Margin != "" {
			out = append(out, string(p.Margin))
		}
	case events.Throw:
		if p.Margin != "" {
			out = append(out, string(p.Margin))
		}
	case events.Out:
		if p.InfieldFly {
			out = append(out, "infield_fly")
		}
	}
	return out
}

// Per-ball wind (E10.3): balls hit at minWindLA or higher (the wind
// hook's default) with at least ballWindMph of tailwind or headwind.
const (
	minWindLA   = 10
	ballWindMph = 8
)

// ballWindTag is the wind on one batted ball: blowing_out with a tailwind
// of ballWindMph or more along its spray, blowing_in with a headwind, else
// "" (a grounder, calm, a dome, or mostly across).
func ballWindTag(b events.BallInPlay, w *events.Wind, dome bool) string {
	if w == nil || dome || b.LaunchAngle < minWindLA {
		return ""
	}
	switch c := w.Mph * w.Dir.Toward(b.Spray); {
	case c >= ballWindMph:
		return "blowing_out"
	case c <= -ballWindMph:
		return "blowing_in"
	}
	return ""
}

// isPlayOutcome: the events that end a ball in play.
func isPlayOutcome(t events.Type) bool {
	switch t {
	case events.TypeHit, events.TypeHomeRun, events.TypeOut, events.TypeSacrifice, events.TypeError:
		return true
	}
	return false
}

func tagCustom(ev events.Event, _ events.StateSnapshot, _ *GameContext, t Tags) {
	c, ok := ev.Payload.(events.Custom)
	if !ok || !slices.Contains(events.CustomSubtypes, c.Subtype) {
		return
	}
	t.Add("subtype", c.Subtype)
	if fe, err := events.ParseFlavorEvent(c); err == nil {
		if slices.Contains(flavorKinds, fe.Kind) {
			t.Add("flavor_kind", fe.Kind)
		}
		if fe.Phase == "start" || fe.Phase == "end" {
			t.Add("flavor_phase", fe.Phase)
		}
	}
}

// ---------------------------------------------------------------- legacy (E23.4)

// legacyTags are the legacy tag's values: what a team's history lets a
// line say. Never copied into the event's tags.
var legacyTags = []string{"home_defending", "away_defending", "home_crowned", "away_crowned",
	"home_new_faces", "away_new_faces", "batter_returned"}

// tagLegacy: the teams' history, frozen into the setup (domain.Team.Legacy).
// On game_start, the defending champion and a two-time champion; on
// lineups_announced, nine new faces (when the team's colour has a word);
// on plate_appearance_start, a batter back from the Hopper, on their first
// plate appearance of the game only (when the batting team's colour has a
// word).
func tagLegacy(ev events.Event, _ events.StateSnapshot, gc *GameContext, t Tags) {
	sides := [2]string{"away", "home"}
	switch ev.Type {
	case events.TypeGameStart:
		for i, sd := range sides {
			team := gc.dir.Team(i)
			if team.Defending {
				t.Add("legacy", sd+"_defending")
			}
			if team.Crowns == 2 {
				t.Add("legacy", sd+"_crowned")
			}
		}
	case events.TypeLineupsAnnounced:
		for i, sd := range sides {
			if team := gc.dir.Team(i); team.NewFaces && team.Color != "" {
				t.Add("legacy", sd+"_new_faces")
			}
		}
	case events.TypePlateAppearanceStart:
		p, ok := ev.Payload.(events.PlateAppearanceStart)
		if !ok || gc.batted[p.BatterID] {
			return
		}
		if b := gc.dir.Person(p.BatterID); b != nil && b.Returned && gc.dir.Team(side(ev.State)).Color != "" {
			t.Add("legacy", "batter_returned")
		}
	}
}
