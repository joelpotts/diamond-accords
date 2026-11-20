// Package realtime is live delivery: the hub that fans each game's events
// out to SSE viewers (E5.1), and the compact summaries the Live Board
// stream carries (E5.2). The engine never imports it.
package realtime

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// SummaryVersion is the version of the Live stream summary format. Bump
// it, with web/src/types/liveSummary.ts, on any incompatible change.
const SummaryVersion = 1

// NameLookup gives a player's display name on the Live Board: the last
// name, or the nickname. The hub fills one per game from lineups_announced.
type NameLookup interface {
	DisplayName(playerID string) string
}

// SummaryState is the minimal game state a Live Board tile shows. Counts
// are never omitted: a 0 is as meaningful as a 2.
type SummaryState struct {
	Inn   int    `json:"inn"`
	Half  string `json:"half"`  // "T" or "B"
	B     int    `json:"b"`     // balls
	St    int    `json:"st"`    // strikes
	O     int    `json:"o"`     // outs
	Bases [3]int `json:"bases"` // 1 when occupied: first, second, third
	Score [2]int `json:"score"` // away, home
	Bat   string `json:"bat"`   // batter's display name
	Pit   string `json:"pit"`   // pitcher's display name
	PC    int    `json:"pc,omitempty"`
}

// Summary is one event on the Live stream (§11.4).
type Summary struct {
	G   string `json:"g"`             // game ID
	Seq int64  `json:"seq"`           // per-game sequence; clients dedupe on it
	T   string `json:"t"`             // event type
	Imp int    `json:"imp"`           // importance 0-3
	Sub string `json:"sub,omitempty"` // custom events' subtype (E8.3)
	Ab  string `json:"ab,omitempty"`  // ability_triggered: the ability ID, for the ticker's chip (E9.4)
	// RBI is a home run's runs, so the ticker can show the score after the
	// play and fold its run_scored events into one entry (E7.1e). Only on
	// home_run; S stays the state at that event, before the runs.
	RBI int          `json:"rbi,omitempty"`
	Txt string       `json:"txt,omitempty"`
	S   SummaryState `json:"s"`
}

// Summarize projects an envelope onto its Live stream summary. It is pure:
// the same envelope and names always give the same summary. names may be
// nil (no display names yet).
func Summarize(env events.Envelope, names NameLookup) Summary {
	s := Summary{
		G: env.GameID, Seq: env.Seq, T: string(env.Type), Imp: env.Importance, Txt: env.Narration,
		S: summaryState(env.State, names),
	}
	if hr, ok := env.Payload.(events.HomeRun); ok {
		s.RBI = hr.RBI
	}
	if c, ok := env.Payload.(events.Custom); ok {
		s.Sub = c.Subtype
		if c.Subtype == "ability_triggered" {
			s.Ab, _ = c.Fields["abilityId"].(string)
		}
	}
	return s
}

func summaryState(st events.StateSnapshot, names NameLookup) SummaryState {
	s := SummaryState{
		Inn: st.Inning, Half: halfLetter(st.Half), B: st.Balls, St: st.Strikes, O: st.Outs,
		Score: [2]int{st.Score.Away, st.Score.Home}, PC: st.PitchCount,
	}
	for i, r := range st.Bases {
		if r != "" {
			s.Bases[i] = 1
		}
	}
	if names != nil {
		s.Bat, s.Pit = names.DisplayName(string(st.BatterID)), names.DisplayName(string(st.PitcherID))
	}
	return s
}

func halfLetter(h events.Half) string {
	if h == events.Bottom {
		return "B"
	}
	return "T"
}

// ---------------------------------------------------------------- Live Board views

// TeamInfo is what a tile shows of a team.
type TeamInfo struct {
	ID     string    `json:"id"`
	Abbrev string    `json:"abbrev"`
	Colors [2]string `json:"colors"`
}

// GameInfo describes a game before its first event, for its Live Board
// tile: the events carry team IDs but not abbreviations or colours.
type GameInfo struct {
	Away, Home  TeamInfo
	ScheduledAt string // RFC3339, or "" for an ad-hoc game
}

// TeamInfoFrom converts a domain team.
func TeamInfoFrom(t domain.Team) TeamInfo {
	return TeamInfo{ID: string(t.ID), Abbrev: t.Abbrev, Colors: t.Colors}
}

// Game statuses on the Live Board.
const (
	StatusLive  = "live"
	StatusFinal = "final"
)

// LiveGameView is one game's tile: its teams, latest state and recent
// narration. The Live stream snapshot is a list of them.
type LiveGameView struct {
	G           string       `json:"g"`
	Status      string       `json:"status"` // live or final
	Away        TeamInfo     `json:"away"`
	Home        TeamInfo     `json:"home"`
	S           SummaryState `json:"s"`
	LastSeq     int64        `json:"lastSeq"`
	Lines       []string     `json:"lines"` // latest narration, oldest first, at most LiveLines
	ScheduledAt string       `json:"scheduledAt,omitempty"`
}

// SlotInfo announces the next game-day slot (E11.4): when it starts and
// its matchups, for the countdown between rounds.
type SlotInfo struct {
	GameDay  int           `json:"gameDay,omitempty"` // the season's game-day number; 0 when unknown
	StartsAt string        `json:"startsAt"`          // RFC3339
	Games    []SlotMatchup `json:"games"`
}

// SlotMatchup is one game of a slot.
type SlotMatchup struct {
	G           string   `json:"g"`
	Away        TeamInfo `json:"away"`
	Home        TeamInfo `json:"home"`
	ScheduledAt string   `json:"scheduledAt,omitempty"` // RFC3339; all games of a game-day share it
}

// LiveSnapshot is the first message on the Live stream.
type LiveSnapshot struct {
	Games []LiveGameView `json:"games"`
	Slot  *SlotInfo      `json:"slot"`
}

// lineupNames is a NameLookup built from a game's lineups_announced: short
// names (last name or nickname).
type lineupNames map[string]string

func (n lineupNames) DisplayName(id string) string { return n[id] }

func namesFrom(p events.LineupsAnnounced) lineupNames {
	n := lineupNames{}
	for _, tl := range []events.TeamLineup{p.Away, p.Home} {
		for _, e := range tl.Entries {
			n[string(e.PlayerID)] = e.ShortName
		}
	}
	return n
}
