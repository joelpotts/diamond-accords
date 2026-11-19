// Package dto holds the API's response types for the game pages (E6.7).
// They are built from store and stats types field by field, so nothing
// else (setup snapshots, attributes) can reach a response.
package dto

import (
	"fmt"

	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store"
)

// TeamRef is a team in a response.
type TeamRef struct {
	ID     string    `json:"id"`
	Abbrev string    `json:"abbrev"`
	City   string    `json:"city"`
	Name   string    `json:"name"`
	Colors [2]string `json:"colors"`
}

// NewTeamRef converts a store team.
func NewTeamRef(t store.TeamRef) TeamRef {
	return TeamRef{ID: t.ID, Abbrev: t.Abbrev, City: t.City, Name: t.Name, Colors: t.Colors}
}

// PlayerRef is a player in a response: name only (ratings are E12.6).
type PlayerRef struct {
	ID          string `json:"id"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	DisplayName string `json:"displayName"` // `Diego Rivera`, or `Diego "Flash" Rivera`
}

// NewPlayerRef converts a store name; an unknown player gets only its id.
func NewPlayerRef(id string, names map[string]store.PlayerName) PlayerRef {
	n, ok := names[id]
	if !ok {
		return PlayerRef{ID: id, DisplayName: id}
	}
	display := n.FirstName + " " + n.LastName
	if n.Nickname != "" {
		display = fmt.Sprintf("%s %q %s", n.FirstName, n.Nickname, n.LastName)
	}
	return PlayerRef{ID: id, FirstName: n.FirstName, LastName: n.LastName, DisplayName: display}
}

// Score is runs by team.
type Score struct {
	Away int `json:"away"`
	Home int `json:"home"`
}

// ---------------------------------------------------------------- /games/live

// LiveGame is one in-progress game.
type LiveGame struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	SeasonID    *string `json:"seasonId"`
	GameDay     *int64  `json:"gameDay"`
	Status      string  `json:"status"`
	ScheduledAt *string `json:"scheduledAt"`
	StartedAt   *string `json:"startedAt"`
	Away        TeamRef `json:"away"`
	Home        TeamRef `json:"home"`
	// The latest state: from the hub when it has the game, else the latest
	// stored event; absent before the first event.
	Score  *Score       `json:"score"`
	Inning *int         `json:"inning"`
	Half   *events.Half `json:"half"`
	Outs   *int         `json:"outs"`
}

// LiveGames is GET /games/live.
type LiveGames struct {
	Games []LiveGame `json:"games"`
}

// NewLiveGame builds a list entry; view (from the hub) wins over stored.
func NewLiveGame(g store.GameInfo, view *realtime.LiveGameView, stored *events.StateSnapshot) LiveGame {
	out := LiveGame{
		ID: g.ID, Kind: g.Kind, SeasonID: g.SeasonID, GameDay: g.GameDay, Status: g.Status,
		ScheduledAt: g.ScheduledAt, StartedAt: g.StartedAt, Away: NewTeamRef(g.Away), Home: NewTeamRef(g.Home),
	}
	switch {
	case view != nil:
		half := events.Top
		if view.S.Half == "B" {
			half = events.Bottom
		}
		out.Score = &Score{Away: view.S.Score[0], Home: view.S.Score[1]}
		out.Inning, out.Half, out.Outs = &view.S.Inn, &half, &view.S.O
	case stored != nil:
		out.Score = &Score{Away: stored.Score.Away, Home: stored.Score.Home}
		out.Inning, out.Half, out.Outs = &stored.Inning, &stored.Half, &stored.Outs
	}
	return out
}

// ---------------------------------------------------------------- /games/{id}

// LineScore is runs per inning, by team.
type LineScore struct {
	Away []int `json:"away"`
	Home []int `json:"home"`
}

// RHE is a team's runs, hits and errors.
type RHE struct {
	R int `json:"r"`
	H int `json:"h"`
	E int `json:"e"`
}

// TeamsRHE is both teams' RHE.
type TeamsRHE struct {
	Away RHE `json:"away"`
	Home RHE `json:"home"`
}

// Decisions are the winning and losing pitchers (no saves: one pitcher a
// team).
type Decisions struct {
	W *PlayerRef `json:"w,omitempty"`
	L *PlayerRef `json:"l,omitempty"`
}

// Game is GET /games/{id}.
type Game struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	SeasonID      *string `json:"seasonId"`
	GameDay       *int64  `json:"gameDay"`
	Status        string  `json:"status"`
	ScheduledAt   *string `json:"scheduledAt"`
	StartedAt     *string `json:"startedAt"`
	EndedAt       *string `json:"endedAt"`
	EngineVersion string  `json:"engineVersion"`
	SchemaVersion int64   `json:"schemaVersion"`
	// FailureReason is public by product decision (2026-11-06); only for
	// failed games.
	FailureReason *string               `json:"failureReason,omitempty"`
	Away          TeamRef               `json:"away"`
	Home          TeamRef               `json:"home"`
	Score         *Score                `json:"score"`
	Innings       int                   `json:"innings"`
	LineScore     LineScore             `json:"lineScore"`
	RHE           *TeamsRHE             `json:"rhe"`
	Decisions     *Decisions            `json:"decisions"`
	State         *events.StateSnapshot `json:"state"`
	// Hooks are the game's hooks (E8.5): abilities, the wind, flavor
	// events. Their parameters are left out.
	Hooks []HookRef `json:"hooks"`
	// Partial: not final, so the line score and RHE are as of the latest
	// stored event.
	Partial bool `json:"partial"`
	// AsOfSeq is the latest event this response reflects (0 before any):
	// a client adds live events after it without counting any twice.
	AsOfSeq int64 `json:"asOfSeq"`
	// Lineups are the batting orders, null before lineups_announced.
	Lineups *Lineups `json:"lineups"`
}

// Lineups are both teams' batting orders.
type Lineups struct {
	Away []LineupPlayer `json:"away"`
	Home []LineupPlayer `json:"home"`
}

// LineupPlayer is one batter in the order (the pitcher bats too).
type LineupPlayer struct {
	Player  PlayerRef `json:"player"`
	Order   int       `json:"order"`
	Pos     string    `json:"pos"`
	Bats    string    `json:"bats"`
	Throws  string    `json:"throws"`
	Ratings *Ratings  `json:"ratings"` // null when unknown
}

// Ratings are a player's visible ratings (1-100), derived for display. No
// stamina: there is no fatigue.
type Ratings struct {
	Batting  int `json:"batting"`
	Power    int `json:"power"`
	Running  int `json:"running"`
	Fielding int `json:"fielding,omitempty"`
	Catching int `json:"catching,omitempty"`
	Pitching int `json:"pitching,omitempty"`
	Overall  int `json:"overall"`
}

// NewLineups converts a lineups_announced payload, with names and ratings.
func NewLineups(l *events.LineupsAnnounced, names map[string]store.PlayerName, vis map[string]ratings.Visible) *Lineups {
	if l == nil {
		return nil
	}
	side := func(t events.TeamLineup) []LineupPlayer {
		out := make([]LineupPlayer, 0, len(t.Entries))
		for i, e := range t.Entries {
			p := NewPlayerRef(string(e.PlayerID), names)
			if _, ok := names[string(e.PlayerID)]; !ok {
				p.DisplayName = e.DisplayName
			}
			lp := LineupPlayer{Player: p, Order: i + 1, Pos: e.Position.String(), Bats: e.Bats.String(), Throws: e.Throws.String()}
			if v, ok := vis[string(e.PlayerID)]; ok {
				lp.Ratings = &Ratings{Batting: v.Batting, Power: v.Power, Running: v.Running, Fielding: v.Fielding,
					Catching: v.Catching, Pitching: v.Pitching, Overall: v.Overall}
			}
			out = append(out, lp)
		}
		return out
	}
	return &Lineups{Away: side(l.Away), Home: side(l.Home)}
}

// LineupIDs lists the players in the lineups.
func LineupIDs(l *events.LineupsAnnounced) []string {
	if l == nil {
		return nil
	}
	var out []string
	for _, t := range []events.TeamLineup{l.Away, l.Home} {
		for _, e := range t.Entries {
			out = append(out, string(e.PlayerID))
		}
	}
	return out
}

// HookRef is one of a game's hooks.
type HookRef struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // global, ability or debug
	Version string `json:"version"`
}

// hookRefs lists a stored hook set; one that doesn't parse lists nothing
// (recovery reports it).
func hookRefs(raw string) []HookRef {
	out := []HookRef{}
	m, err := hooks.ParseManifest(raw)
	if err != nil {
		return out
	}
	for _, s := range m.Hooks {
		out = append(out, HookRef{ID: s.ID, Kind: s.Kind, Version: s.Version})
	}
	return out
}

// NewGame builds a game's detail. A final game comes from its stored final
// state; any other with events from box (scored from them so far) and
// state; a scheduled one has neither.
func NewGame(g store.GameInfo, box *stats.BoxScore, state *events.StateSnapshot, names map[string]store.PlayerName) Game {
	out := Game{
		ID: g.ID, Kind: g.Kind, SeasonID: g.SeasonID, GameDay: g.GameDay, Status: g.Status,
		ScheduledAt: g.ScheduledAt, StartedAt: g.StartedAt, EndedAt: g.EndedAt,
		EngineVersion: g.EngineVersion, SchemaVersion: g.SchemaVersion,
		Away: NewTeamRef(g.Away), Home: NewTeamRef(g.Home),
		LineScore: LineScore{Away: []int{}, Home: []int{}},
		Hooks:     hookRefs(g.Hooks),
	}
	if g.Status == store.StatusFailed {
		out.FailureReason = g.FailureReason
	}
	if f := g.Final; f != nil && g.Status == store.StatusFinal {
		out.LineScore = lineScore(f.LineScore)
		out.RHE = &TeamsRHE{Away: RHE(f.RHE.Away), Home: RHE(f.RHE.Home)}
		out.Decisions = decisions(f.Decisions, names)
		st := f.State
		out.State = &st
		out.Score = &Score{Away: f.RHE.Away.R, Home: f.RHE.Home.R}
		if g.Innings != nil {
			out.Innings = int(*g.Innings)
		}
		return out
	}
	out.Partial = g.Status != store.StatusScheduled
	if box != nil && state != nil {
		out.LineScore = lineScore(box.LineScore)
		t := box.Totals
		out.RHE = &TeamsRHE{Away: RHE{t[0].R, t[0].H, t[0].E}, Home: RHE{t[1].R, t[1].H, t[1].E}}
		out.Score = &Score{Away: state.Score.Away, Home: state.Score.Home}
		out.State = state
		out.Innings = box.Innings
	}
	return out
}

func lineScore(ls [2][]int) LineScore {
	out := LineScore{Away: ls[0], Home: ls[1]}
	if out.Away == nil {
		out.Away = []int{}
	}
	if out.Home == nil {
		out.Home = []int{}
	}
	return out
}

func decisions(d stats.Decisions, names map[string]store.PlayerName) *Decisions {
	if d.W == "" && d.L == "" {
		return nil
	}
	out := &Decisions{}
	if d.W != "" {
		w := NewPlayerRef(string(d.W), names)
		out.W = &w
	}
	if d.L != "" {
		l := NewPlayerRef(string(d.L), names)
		out.L = &l
	}
	return out
}

// ---------------------------------------------------------------- /games/{id}/boxscore

// BattingLine is one batter's line.
type BattingLine struct {
	Player PlayerRef `json:"player"`
	Order  int       `json:"order"`
	Pos    string    `json:"pos"`
	PA     int       `json:"pa"`
	AB     int       `json:"ab"`
	R      int       `json:"r"`
	H      int       `json:"h"`
	D2B    int       `json:"d2b"`
	D3B    int       `json:"d3b"`
	HR     int       `json:"hr"`
	RBI    int       `json:"rbi"`
	BB     int       `json:"bb"`
	SO     int       `json:"so"`
	HBP    int       `json:"hbp"`
	SB     int       `json:"sb"`
	CS     int       `json:"cs"`
	SF     int       `json:"sf"`
	SH     int       `json:"sh"`
	LOB    int       `json:"lob"`
}

// PitchingLine is the team's pitcher's line.
type PitchingLine struct {
	Player   PlayerRef `json:"player"`
	IP       string    `json:"ip"` // "6.1": innings and thirds
	Outs     int       `json:"outs"`
	BF       int       `json:"bf"`
	H        int       `json:"h"`
	R        int       `json:"r"`
	ER       int       `json:"er"`
	BB       int       `json:"bb"`
	SO       int       `json:"so"`
	HBP      int       `json:"hbp"`
	HR       int       `json:"hr"`
	Pitches  int       `json:"pitches"`
	Strikes  int       `json:"strikes"`
	Decision string    `json:"decision,omitempty"`
}

// FieldingLine is one fielder's line.
type FieldingLine struct {
	Player PlayerRef `json:"player"`
	Pos    string    `json:"pos"`
	PO     int       `json:"po"`
	A      int       `json:"a"`
	E      int       `json:"e"`
	DP     int       `json:"dp"`
}

// Totals are a team's batting totals, plus its errors and its runners left
// on base (counted per half-inning, so not the sum of the batters' LOB).
type Totals struct {
	PA  int `json:"pa"`
	AB  int `json:"ab"`
	R   int `json:"r"`
	H   int `json:"h"`
	D2B int `json:"d2b"`
	D3B int `json:"d3b"`
	HR  int `json:"hr"`
	RBI int `json:"rbi"`
	BB  int `json:"bb"`
	SO  int `json:"so"`
	HBP int `json:"hbp"`
	SB  int `json:"sb"`
	CS  int `json:"cs"`
	SF  int `json:"sf"`
	SH  int `json:"sh"`
	LOB int `json:"lob"`
	E   int `json:"e"`
}

// TeamBox is one team's half of the box score.
type TeamBox struct {
	Team     TeamRef        `json:"team"`
	Batting  []BattingLine  `json:"batting"`
	Pitching []PitchingLine `json:"pitching"` // one entry, or none before the first pitch
	Fielding []FieldingLine `json:"fielding"`
	Totals   Totals         `json:"totals"`
}

// BoxScore is GET /games/{id}/boxscore.
type BoxScore struct {
	GameID string `json:"gameId"`
	Status string `json:"status"`
	// Partial: not final, scored from the stored events so far.
	Partial bool `json:"partial"`
	// AsOfSeq is the latest event the box score reflects.
	AsOfSeq int64 `json:"asOfSeq"`
	Teams   struct {
		Away TeamBox `json:"away"`
		Home TeamBox `json:"home"`
	} `json:"teams"`
	Decisions *Decisions `json:"decisions"`
}

// NewBoxScore converts a scored box score.
func NewBoxScore(g store.GameInfo, box stats.BoxScore, partial bool, names map[string]store.PlayerName) BoxScore {
	out := BoxScore{GameID: g.ID, Status: g.Status, Partial: partial, Decisions: decisions(box.Decisions, names)}
	out.Teams.Away = teamBox(g.Away, box, stats.Away, names)
	out.Teams.Home = teamBox(g.Home, box, stats.Home, names)
	return out
}

func teamBox(team store.TeamRef, box stats.BoxScore, side int, names map[string]store.PlayerName) TeamBox {
	tb := TeamBox{Team: NewTeamRef(team), Batting: []BattingLine{}, Pitching: []PitchingLine{}, Fielding: []FieldingLine{}}
	t := &tb.Totals
	for _, l := range box.Batting[side] {
		tb.Batting = append(tb.Batting, BattingLine{
			Player: NewPlayerRef(string(l.PlayerID), names), Order: l.BattingOrder, Pos: l.Position.String(),
			PA: l.PA, AB: l.AB, R: l.R, H: l.H, D2B: l.D2B, D3B: l.D3B, HR: l.HR, RBI: l.RBI, BB: l.BB, SO: l.SO,
			HBP: l.HBP, SB: l.SB, CS: l.CS, SF: l.SF, SH: l.SH, LOB: l.LOB,
		})
		t.PA += l.PA
		t.AB += l.AB
		t.R += l.R
		t.H += l.H
		t.D2B += l.D2B
		t.D3B += l.D3B
		t.HR += l.HR
		t.RBI += l.RBI
		t.BB += l.BB
		t.SO += l.SO
		t.HBP += l.HBP
		t.SB += l.SB
		t.CS += l.CS
		t.SF += l.SF
		t.SH += l.SH
	}
	t.LOB, t.E = box.Totals[side].LOB, box.Totals[side].E
	if p := box.Pitching[side]; p.PlayerID != "" {
		tb.Pitching = append(tb.Pitching, PitchingLine{
			Player: NewPlayerRef(string(p.PlayerID), names), IP: IP(p.Outs), Outs: p.Outs, BF: p.BF, H: p.H, R: p.R,
			ER: p.ER, BB: p.BB, SO: p.SO, HBP: p.HBP, HR: p.HR, Pitches: p.Pitches, Strikes: p.Strikes,
			Decision: string(p.Decision),
		})
	}
	for _, f := range box.Fielding[side] {
		tb.Fielding = append(tb.Fielding, FieldingLine{
			Player: NewPlayerRef(string(f.PlayerID), names), Pos: f.Position.String(), PO: f.PO, A: f.A, E: f.E, DP: f.DP,
		})
	}
	return tb
}

// IP formats outs as innings pitched: 19 → "6.1".
func IP(outs int) string { return fmt.Sprintf("%d.%d", outs/3, outs%3) }

// PlayerIDs lists every player a box score mentions, for one name lookup.
func PlayerIDs(box stats.BoxScore) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for side := range 2 {
		for _, l := range box.Batting[side] {
			add(string(l.PlayerID))
		}
		add(string(box.Pitching[side].PlayerID))
		for _, f := range box.Fielding[side] {
			add(string(f.PlayerID))
		}
	}
	add(string(box.Decisions.W))
	add(string(box.Decisions.L))
	return out
}
