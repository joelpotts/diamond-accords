package narration

import (
	"fmt"
	"strconv"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
)

// Person is a player as templates see him. {{.Batter}} prints the full
// name; {{.Batter.Last}} the last name.
type Person struct {
	ID, First, Last, Full, Nick, Pos, Bats, Throws string
	// Returned: back from the Hopper at the last Reveal, for their whole
	// first season back (E23.4, from the setup's Team.Legacy).
	Returned bool
}

func (p *Person) String() string { return p.Full }

// Team is a team as templates see it.
type Team struct {
	// City is the first part of the team's name: a sponsor, subsidiary or
	// district (E1.7: "Forge-Tek" of the Forge-Tek Smelters), not a place.
	// Lines that need a place use Park.
	City, Name, Abbrev string
	Park               string // the home park's name, e.g. "The Foundry"
	// Color is the plain word for the team's first colour ("grey"), from
	// colourWord; "" when it can't be read (E23.4).
	Color string
	// The team's history, frozen into the game's setup (E23.4,
	// domain.Team.Legacy): crowns (0-2), the previous season's champion,
	// and nine new faces after a Hopper reset (its first three game-days).
	Crowns    int
	Defending bool
	NewFaces  bool
}

// PitchInfo describes the pitch on pitch events.
type PitchInfo struct {
	Kind   string // spoken name, e.g. "slider"
	Mph    float64
	Result string
}

// ScoreInfo is the score after the event; for a home run, after its runs
// (the engine's home_run event carries the state before them).
type ScoreInfo struct {
	Away, Home, Batting, Fielding int
	Leader                        string // the leading team's abbreviation; "" when tied
}

// WeatherInfo describes the wind (E10.1), the only weather there is: it's
// always 72 degrees.
type WeatherInfo struct {
	WindMph float64
	WindDir string // in words: "out to center", "left to right", "calm"
	Dome    bool
	// Text is the whole report: "12 mph, blowing out to center", "calm",
	// "none, under the dome".
	Text string
}

// WindInfo is the wind now (E10.3), on every event: {{.Wind.Mph}} and
// {{.Wind.Dir}} ("out to center"). Zero before the weather report.
type WindInfo struct {
	Mph float64
	Dir string
}

// windWords are the wind directions in words.
var windWords = map[domain.WindDir]string{
	domain.WindCalm: "calm", domain.WindOutToLF: "out to left", domain.WindOutToCF: "out to center",
	domain.WindOutToRF: "out to right", domain.WindInFromLF: "in from left", domain.WindInFromCF: "in from center",
	domain.WindInFromRF: "in from right", domain.WindLToR: "left to right", domain.WindRToL: "right to left",
}

// NewWeatherInfo describes a weather report.
func NewWeatherInfo(w events.WeatherReport) WeatherInfo {
	info := WeatherInfo{WindMph: w.WindMph, WindDir: windWords[w.WindDir], Dome: w.Dome}
	switch {
	case w.Dome:
		info.Text = "none, under the dome"
	case w.WindDir == domain.WindCalm || w.WindDir == "":
		info.Text, info.WindDir = "calm", "calm"
	default:
		info.Text = fmt.Sprintf("%.0f mph, blowing %s", w.WindMph, info.WindDir)
	}
	return info
}

// AbilityInfo describes a triggered ability (E9.4).
type AbilityInfo struct{ ID, Name, Effect string }

// TemplateData is everything a template can use. People not involved in
// the event are nil, so a template that names one fails validation.
type TemplateData struct {
	Batter, Pitcher, Fielder, Runner, Catcher, Player *Person
	BattingTeam, FieldingTeam, Away, Home             Team
	Winner, Loser                                     Team // game_end (E4b.5)
	Pitch                                             PitchInfo
	Count, CountBefore                                string // "1-2"; Count is after the event
	Inning                                            int
	Half                                              string
	Outs                                              int
	Score                                             ScoreInfo
	Zone, ZoneText, HitType, Quality, Direction       string
	ExitVelo, LaunchAngle, Distance                   float64
	FromBase, ToBase                                  string // runner_advance: "first" .. "home"; the batter starts at "the plate"
	Runs, RBI                                         int    // on this event, where applicable
	Weather                                           WeatherInfo
	Wind                                              WindInfo
	Ability                                           *AbilityInfo
	// Team and Opponent are the team a custom event is about and the team
	// it plays (E21.3's team_ability_active, from the payload's side); nil
	// for other events.
	Team, Opponent *Team
	Payload        map[string]any // custom event fields (E8.3)
	Tags           Tags
}

// Directory looks up people and teams for a game.
type Directory interface {
	Person(id domain.PlayerID) *Person // nil for ""
	Team(side int) Team                // 0 away, 1 home
	Catcher(side int) *Person          // that team's catcher
}

// TeamDirectory is a Directory built from a game's team snapshots.
type TeamDirectory struct {
	people  map[domain.PlayerID]*Person
	teams   [2]Team
	catcher [2]*Person
}

var _ Directory = (*TeamDirectory)(nil)

// NewDirectory builds the directory for a game between away and home.
func NewDirectory(away, home engine.TeamSnapshot) *TeamDirectory {
	d := &TeamDirectory{people: map[domain.PlayerID]*Person{}}
	for side, ts := range []engine.TeamSnapshot{away, home} {
		t := ts.Team
		d.teams[side] = Team{City: t.City, Name: t.Name, Abbrev: t.Abbrev, Park: t.Park.Name, Color: colourWord(t.Colors[0])}
		if l := t.Legacy; l != nil {
			d.teams[side].Crowns, d.teams[side].Defending, d.teams[side].NewFaces = l.Crowns, l.Defending, l.NewFaces
		}
		for _, slot := range ts.Lineup() {
			p := ts.Players[slot.PlayerID]
			person := NewPerson(p, slot.Position)
			person.Returned = t.Legacy.Returns(p.ID)
			d.people[p.ID] = person
			if slot.Position == domain.PosC {
				d.catcher[side] = person
			}
		}
	}
	return d
}

// NewPerson converts a player.
func NewPerson(p domain.Player, pos domain.Position) *Person {
	full := p.FirstName + " " + p.LastName
	if p.Nickname != "" {
		full = fmt.Sprintf("%s %q %s", p.FirstName, p.Nickname, p.LastName)
	}
	return &Person{
		ID: string(p.ID), First: p.FirstName, Last: p.LastName, Full: full, Nick: p.Nickname,
		Pos: pos.String(), Bats: p.Bats.String(), Throws: p.Throws.String(),
	}
}

// Person returns a player, or nil for "" or an unknown ID.
func (d *TeamDirectory) Person(id domain.PlayerID) *Person { return d.people[id] }

// Team returns a side's team.
func (d *TeamDirectory) Team(side int) Team { return d.teams[side] }

// Catcher returns a side's catcher.
func (d *TeamDirectory) Catcher(side int) *Person { return d.catcher[side] }

func count(balls, strikes int) string { return fmt.Sprintf("%d-%d", balls, strikes) }

// BuildData fills TemplateData for an event. prev is the state before it
// (the previous event's state).
func BuildData(ev events.Event, prev events.StateSnapshot, dir Directory, tags Tags) TemplateData {
	st := ev.State
	batting, fielding := 0, 1
	if st.Half == events.Bottom {
		batting, fielding = 1, 0
	}
	score := [2]int{st.Score.Away, st.Score.Home}
	d := TemplateData{
		Batter: dir.Person(st.BatterID), Pitcher: dir.Person(st.PitcherID),
		BattingTeam: dir.Team(batting), FieldingTeam: dir.Team(fielding), Away: dir.Team(0), Home: dir.Team(1),
		Count: count(st.Balls, st.Strikes), CountBefore: count(prev.Balls, prev.Strikes),
		Inning: st.Inning, Half: string(st.Half), Outs: st.Outs,
		Score: ScoreInfo{Away: score[0], Home: score[1], Batting: score[batting], Fielding: score[fielding]},
		Tags:  tags,
	}
	if w := st.Wind; w != nil {
		d.Wind = WindInfo{Mph: w.Mph, Dir: windWords[w.Dir]}
	}
	d.setLeader()

	switch p := ev.Payload.(type) {
	case events.Custom:
		d.Payload = p.FlatFields()
		// Ability events (E9.1, E9.4) name the ability and its owner.
		if id, ok := p.Fields["playerId"].(string); ok {
			d.Player = dir.Person(domain.PlayerID(id))
		}
		if at, err := events.ParseAbilityTriggered(p); err == nil {
			d.Ability = &AbilityInfo{ID: at.AbilityID, Name: at.AbilityName, Effect: EffectText(at.Effects)}
		}
		// A team's event (E21.3) names the team and its opponent by side.
		if _, ok := p.Fields["teamId"].(string); ok {
			if side, ok := p.Fields["side"].(string); ok && (side == "away" || side == "home") {
				us, them := 0, 1
				if side == "home" {
					us, them = 1, 0
				}
				t, o := dir.Team(us), dir.Team(them)
				d.Team, d.Opponent = &t, &o
			}
		}
	case events.WeatherReport:
		d.Weather = NewWeatherInfo(p)
	case events.PlateAppearanceStart:
		d.Batter, d.Pitcher = dir.Person(p.BatterID), dir.Person(p.PitcherID)
	case events.PitcherRattled: // E24.2
		d.Pitcher = dir.Person(p.PitcherID)
	case events.PitcherSettled:
		d.Pitcher = dir.Person(p.PitcherID)
	case events.Pitch:
		d.Batter, d.Pitcher, d.Catcher = dir.Person(p.BatterID), dir.Person(p.PitcherID), dir.Catcher(fielding)
		d.Pitch = PitchInfo{Kind: PitchName(p.PitchKind.String()), Mph: p.Velocity, Result: string(p.Result)}
		d.Count, d.CountBefore = count(p.CountAfter.Balls, p.CountAfter.Strikes), count(p.CountBefore.Balls, p.CountBefore.Strikes)
	case events.BallInPlay:
		d.Batter, d.Pitcher, d.Fielder = dir.Person(p.BatterID), dir.Person(p.PitcherID), dir.Person(p.FielderID)
		d.setZone(p.Zone)
		d.HitType, d.Quality, d.ExitVelo, d.LaunchAngle = string(p.HitType), string(p.Quality), p.ExitVelo, p.LaunchAngle
		d.Direction = direction(p.Spray)
	case events.Fielded:
		d.Fielder = dir.Person(p.FielderID)
	case events.Catch:
		d.Fielder = dir.Person(p.FielderID)
	case events.DivingPlay:
		d.Fielder = dir.Person(p.FielderID)
	case events.Throw:
		d.Fielder, d.Runner = dir.Person(p.FielderID), dir.Person(p.RunnerID)
	// The running game (E2b.5): the runner and the battery. On a wild
	// pitch or passed ball the runner is the lead runner.
	case events.PickoffAttempt:
		d.Runner, d.Pitcher = dir.Person(p.RunnerID), dir.Person(p.PitcherID)
		d.Catcher = dir.Catcher(fielding)
	case events.StolenBase:
		d.Runner, d.Catcher = dir.Person(p.RunnerID), dir.Person(p.CatcherID)
	case events.CaughtStealing:
		d.Runner, d.Catcher, d.Fielder = dir.Person(p.RunnerID), dir.Person(p.CatcherID), dir.Person(p.TaggerID)
	case events.WildPitch:
		d.Catcher, d.Runner = dir.Person(p.CatcherID), leadRunner(st, dir)
	case events.PassedBall:
		d.Catcher, d.Runner = dir.Person(p.CatcherID), leadRunner(st, dir)
	case events.Error:
		d.Fielder = dir.Person(p.FielderID)
	case events.Strikeout:
		d.Batter, d.Pitcher = dir.Person(p.BatterID), dir.Person(p.PitcherID)
	case events.Walk:
		d.Batter, d.Pitcher = dir.Person(p.BatterID), dir.Person(p.PitcherID)
	case events.HitByPitch:
		d.Batter, d.Pitcher = dir.Person(p.BatterID), dir.Person(p.PitcherID)
	case events.Hit:
		d.Batter, d.Fielder = dir.Person(p.BatterID), dir.Person(p.FielderID)
		d.setZone(p.Zone)
	case events.HomeRun:
		d.Batter = dir.Person(p.BatterID)
		d.setZone(p.Zone)
		d.Distance, d.RBI, d.Runs = p.Distance, p.RBI, p.RBI
		// The engine emits the home run before its runs score, so its state
		// still has the old score. The line tells the score after the play
		// (E7.1e).
		d.Score.Batting += p.RBI
		if batting == 0 {
			d.Score.Away += p.RBI
		} else {
			d.Score.Home += p.RBI
		}
		d.setLeader()
	case events.Out:
		d.Batter = dir.Person(p.BatterID)
		if len(p.FielderIDs) > 0 {
			d.Fielder = dir.Person(p.FielderIDs[0])
		}
		d.setZone(p.Zone)
	case events.Sacrifice:
		d.Batter = dir.Person(p.BatterID)
	case events.RunnerAdvance:
		d.Runner = dir.Person(p.RunnerID)
		d.FromBase, d.ToBase = baseNames[p.From], baseNames[p.To]
	case events.RunScored:
		d.Runner = dir.Person(p.RunnerID)
		d.Runs = 1
		if p.BatterID != "" {
			d.RBI = 1
		}
	case events.InningEnd:
		d.Runs = p.Runs
	case events.GameEnd:
		w := 1
		if p.Away > p.Home {
			w = 0
		}
		d.Winner, d.Loser = dir.Team(w), dir.Team(1-w)
	}
	return d
}

// setLeader sets Score.Leader from Score.Away and Score.Home.
func (d *TemplateData) setLeader() {
	switch {
	case d.Score.Away > d.Score.Home:
		d.Score.Leader = d.Away.Abbrev
	case d.Score.Home > d.Score.Away:
		d.Score.Leader = d.Home.Abbrev
	default:
		d.Score.Leader = ""
	}
}

func (d *TemplateData) setZone(zone string) {
	d.Zone, d.ZoneText = zone, ZoneText(zone)
}

var baseNames = [5]string{"the plate", "first", "second", "third", "home"}

// direction names the field side from the spray angle.
func direction(spray float64) string {
	switch {
	case spray < -15:
		return "left"
	case spray > 15:
		return "right"
	}
	return "center"
}

// ---------------------------------------------------------------- fixtures

// fixtureDirectory gives every ID a realistic person, so validation
// exercises helpers with real-looking values.
type fixtureDirectory struct{}

var fixtureNames = map[domain.PlayerID][2]string{
	"p_1042": {"Diego", "Rivera"}, "p_2210": {"Sam", "Okafor"}, "p_3307": {"Ana", "Lindqvist"},
	"p_1001": {"Marcus", "Jones"}, "p_4410": {"Kenji", "Sato"}, "p_4402": {"Luis", "Ortega"}, "p_4403": {"Ben", "Price"},
}

func (fixtureDirectory) Person(id domain.PlayerID) *Person {
	if id == "" {
		return nil
	}
	n, ok := fixtureNames[id]
	if !ok {
		n = [2]string{"Pat", "Doe"}
	}
	return &Person{ID: string(id), First: n[0], Last: n[1], Full: n[0] + " " + n[1], Nick: "Moonshot",
		Pos: "SS", Bats: "R", Throws: "R"}
}

func (fixtureDirectory) Team(side int) Team {
	if side == 0 {
		return Team{City: "OmniDyne", Name: "Ironclads", Abbrev: "ODI", Park: "The Foundry", Color: "grey"}
	}
	return Team{City: "Gulp City", Name: "Snackhawks", Abbrev: "GCS", Park: "The Snack Bowl", Color: "orange"}
}

func (d fixtureDirectory) Catcher(int) *Person { return d.Person("p_4499") }

var fixtureTags = Tags{"zone": {"left_center_gap"}, "quality": {"solid"}, "situation": {"risp", "two_outs"}}

// reservedPeople lists who takes part in event types whose payload a later
// story defines, so their fixtures (and so their templates) can name them.
var reservedPeople = map[events.Type][]string{
	events.TypePickoffAttempt: {"Runner", "Catcher"},
	events.TypeStolenBase:     {"Runner", "Catcher"},
	events.TypeCaughtStealing: {"Runner", "Catcher"},
	events.TypeWildPitch:      {"Runner", "Catcher"},
	events.TypePassedBall:     {"Runner", "Catcher"},
	events.TypeThrow:          {"Fielder", "Runner"},
	events.TypeCatch:          {"Fielder"},
	events.TypeDivingPlay:     {"Fielder"},
}

// Fixture is a fully populated TemplateData for an event type: what a
// template for that type may use. Validation renders every line against
// it, so a field that isn't there for the type (a nil person, a missing
// payload key) fails at load time instead of mid-game.
func Fixture(t events.Type) (TemplateData, bool) {
	info, ok := events.Lookup(t)
	if !ok {
		return TemplateData{}, false
	}
	dir := fixtureDirectory{}
	if !info.Reserved() {
		d := BuildData(events.ExampleEvent(info, 1), events.ExampleState(), dir, fixtureTags)
		switch t { // the pitch that ended it (E4b.4)
		case events.TypeStrikeout, events.TypeHomeRun, events.TypeHit:
			d.Pitch = PitchInfo{Kind: "slider", Mph: 86.4, Result: "swinging_strike"}
		}
		if t == events.TypeCustom {
			// Ability events (E9.4) name the ability and its owner.
			d.Player = dir.Person("p_3307")
			d.Ability = &AbilityInfo{ID: "clutch_gene", Name: "Clutch Gene", Effect: "+12 Contact this PA"}
			d.Payload = customFixtureFields()
			// Team events (E21.3) name the team and its opponent.
			t, o := d.Away, d.Home
			d.Team, d.Opponent = &t, &o
		}
		return d, true
	}
	// Reserved types: the common situation plus the people they involve.
	base := events.ExampleEvent(mustLookup(events.TypePlateAppearanceStart), 1)
	d := BuildData(base, events.ExampleState(), dir, fixtureTags)
	for _, who := range reservedPeople[t] {
		p := dir.Person("p_3307")
		switch who {
		case "Runner":
			d.Runner = dir.Person("p_1001")
		case "Catcher":
			d.Catcher = dir.Catcher(1)
		case "Fielder":
			d.Fielder = p
		case "Player":
			d.Player = p
		}
	}
	return d, true
}

// leadRunner is the lead runner before a wild pitch or passed ball: the
// state after it, one base back (everyone moved up one), or whoever is on.
func leadRunner(st events.StateSnapshot, dir Directory) *Person {
	for b := 2; b >= 0; b-- {
		if st.Bases[b] != "" {
			return dir.Person(st.Bases[b])
		}
	}
	return nil
}

// customFixtureFields are the payload fields custom templates may use: the
// named keys plus every reserved subtype's own fields. The fixture is per
// event type, not per subtype, so it holds them all. Stories that define a
// subtype's fields add them here (E9.4 ability_triggered, E10.4
// flavor_event).
func customFixtureFields() map[string]any {
	return map[string]any{
		"subtype": "delay", "narrationKey": "custom.delay", "delayMs": 8000,
		"reason": "a delay", // Interrupt's Reason (E8.3)
		// flavor_event (E10.4); the catalog example's fields until then.
		"eventId": "escaped_specimen", "kind": "action", "specimen": "a two-headed squirrel",
		// team_ability_active (E21.3).
		"abilityId": "grudge", "abilityName": "The Grudge", "abilityVersion": "1", "family": "Grudge",
		"teamId": "t_1", "trigger": "pregame",
		// gear_moment (E20.3).
		"serial": "piston-bat-0042", "name": "Hot Sauce's Thunderclap Bat", "ref": "Hot Sauce's Thunderclap Bat",
		"rarity": "custom", "slot": "bat", "side": "away", "stolen": false,
	}
}

func mustLookup(t events.Type) events.TypeInfo {
	info, ok := events.Lookup(t)
	if !ok {
		panic("narration: no catalog entry for " + t)
	}
	return info
}

// keyType maps a narration key to the event type it narrates, for its
// fixture. ok is false for keys outside every namespace.
func keyType(key string) (events.Type, bool) {
	if key == "color" {
		return events.TypePlateAppearanceStart, true
	}
	head, rest, hasRest := strings.Cut(key, ".")
	switch head {
	case "fallback":
		if _, ok := events.Lookup(events.Type(rest)); ok && hasRest {
			return events.Type(rest), true
		}
		return "", false
	case "custom", "ability", "flavor", "gear", "team_ability":
		return events.TypeCustom, true
	}
	if _, ok := events.Lookup(events.Type(head)); !ok {
		return "", false
	}
	if !hasRest {
		return events.Type(head), true
	}
	if subKeys[events.Type(head)][rest] {
		return events.Type(head), true
	}
	return "", false
}

// EffectText describes an ability's modifiers for templates
// ({{.Ability.Effect}}): "+12 Contact", "+5 Clutch, -10 Power". The
// duration is left to the line ("this at-bat").
func EffectText(effects []events.AbilityEffect) string {
	parts := make([]string, 0, len(effects))
	for _, e := range effects {
		amount := strconv.FormatFloat(e.Amount, 'f', -1, 64)
		switch e.Op {
		case "multiply":
			parts = append(parts, "×"+amount+" "+e.Attr)
		case "set":
			parts = append(parts, e.Attr+" set to "+amount)
		default:
			if e.Amount >= 0 {
				amount = "+" + amount
			}
			parts = append(parts, amount+" "+e.Attr)
		}
	}
	return strings.Join(parts, ", ")
}
