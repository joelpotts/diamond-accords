package dto

import (
	"time"

	"baseball-sim/internal/league"
)

// The admin season endpoints' types (E11.7). Admin-only, but they still
// carry no hidden attributes, seeds of players or lore.

// SeasonCreated is POST /admin/seasons' response.
type SeasonCreated struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	GameDays       int    `json:"gameDays"`
	TotalGames     int    `json:"totalGames"`
	StartsAt       string `json:"startsAt"`
	EndsAt         string `json:"endsAt"`
	ScheduleReport string `json:"scheduleReport"`
}

// NewSeasonCreated converts the league's report.
func NewSeasonCreated(c league.SeasonCreated) SeasonCreated {
	return SeasonCreated{
		ID: c.ID, Status: c.Status, GameDays: c.GameDays, TotalGames: c.TotalGames,
		StartsAt: c.StartsAt.UTC().Format(time.RFC3339), EndsAt: c.EndsAt.UTC().Format(time.RFC3339), ScheduleReport: c.Report,
	}
}

// SeasonControl is the response of start, pause, resume and speed.
type SeasonControl struct {
	ID             string   `json:"id"`
	Status         string   `json:"status,omitempty"`
	GamesBehind    *int     `json:"gamesBehind,omitempty"`    // start
	PaceMultiplier *float64 `json:"paceMultiplier,omitempty"` // speed
}

// FastForwardAccepted is POST /admin/seasons/{id}/fast-forward's response.
type FastForwardAccepted struct {
	ID             string `json:"id"`
	ThroughGameDay int    `json:"throughGameDay"` // 0: every remaining game-day
	Games          int    `json:"games"`          // games to run (not over yet)
}

// SeasonStatus is GET /admin/seasons/{id}/status.
type SeasonStatus struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Status         string  `json:"status"`
	StartsAt       string  `json:"startsAt"`
	EndsAt         string  `json:"endsAt"`
	GameDays       int     `json:"gameDays"`
	TotalGames     int     `json:"totalGames"`
	CurrentGameDay int     `json:"currentGameDay"`
	NextSlotAt     *string `json:"nextSlotAt"` // null when no game is left
	Live           int     `json:"live"`
	Fast           int     `json:"fast"`
	Queued         int     `json:"queued"`
	Behind         int     `json:"behind"`
	Scheduled      int     `json:"scheduled"`
	Final          int     `json:"final"`
	Failed         int     `json:"failed"`
	PaceMultiplier float64 `json:"paceMultiplier"`
}

// NewSeasonStatus converts a season's status.
func NewSeasonStatus(s league.SeasonStatus) SeasonStatus {
	out := SeasonStatus{
		ID: s.ID, Name: s.Name, Status: s.Status, StartsAt: s.StartsAt.UTC().Format(time.RFC3339),
		EndsAt: s.EndsAt.UTC().Format(time.RFC3339), GameDays: s.GameDays, TotalGames: s.TotalGames,
		CurrentGameDay: s.CurrentGameDay, Live: s.Live, Fast: s.Fast, Queued: s.Queued, Behind: s.Behind,
		Scheduled: s.Scheduled, Final: s.Final, Failed: s.Failed, PaceMultiplier: s.PaceMultiplier,
	}
	if s.NextSlotAt != "" {
		out.NextSlotAt = &s.NextSlotAt
	}
	return out
}

// TeamID names a team by its ID and abbreviation.
type TeamID struct {
	ID     string `json:"id"`
	Abbrev string `json:"abbrev"`
}

// FailedGame is one game in GET /admin/games?status=failed.
type FailedGame struct {
	ID            string  `json:"id"`
	SeasonID      *string `json:"seasonId"` // null for an exhibition
	GameDay       *int    `json:"gameDay"`
	Away          TeamID  `json:"away"`
	Home          TeamID  `json:"home"`
	FailureReason string  `json:"failureReason"`
	EndedAt       string  `json:"endedAt"`
}

// NewFailedGame converts a failed game.
func NewFailedGame(g league.FailedGame) FailedGame {
	out := FailedGame{ID: g.ID, Away: TeamID{ID: g.AwayID, Abbrev: g.Away}, Home: TeamID{ID: g.HomeID, Abbrev: g.Home},
		FailureReason: g.Reason, EndedAt: g.EndedAt}
	if g.SeasonID != "" {
		out.SeasonID = &g.SeasonID
		out.GameDay = &g.GameDay
	}
	return out
}
