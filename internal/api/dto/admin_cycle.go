package dto

import (
	"time"

	"baseball-sim/internal/league"
)

// The admin cycle endpoints' types (E16.5). Admin-only: a failed step's
// error text may hold internal details. No seeds, no lore.

// CycleStatus is GET /admin/cycle.
type CycleStatus struct {
	Enabled    bool             `json:"enabled"`
	Season     *CycleSeason     `json:"season,omitempty"`
	State      *string          `json:"state,omitempty"` // running, closed, audited, revealed; absent before season 1
	Times      *CycleTimes      `json:"times,omitempty"`
	Next       *CycleNext       `json:"next,omitempty"`
	Failed     *CycleFailed     `json:"failed"`
	History    []CycleStepEntry `json:"history,omitempty"`
	CanAdvance bool             `json:"canAdvance"`
}

// CycleSeason is the cycle's season.
type CycleSeason struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Status string `json:"status"`
}

// CycleTimes are the season's step times, RFC3339 UTC.
type CycleTimes struct {
	StartsAt     string `json:"startsAt"`
	CloseAt      string `json:"closeAt"`
	AuditAt      string `json:"auditAt"`
	RevealAt     string `json:"revealAt"`
	NextSeasonAt string `json:"nextSeasonAt"`
}

// CycleNext is the next step: when it is due (null for the close, which
// waits for the games) and what it waits for: games, paused, time or
// nothing.
type CycleNext struct {
	Step       string  `json:"step"`
	DueAt      *string `json:"dueAt"`
	WaitingFor string  `json:"waitingFor"`
}

// CycleFailed is the step whose last attempt failed.
type CycleFailed struct {
	Step          string `json:"step"`
	Attempts      int    `json:"attempts"`
	Error         string `json:"error"`
	LastAttemptAt string `json:"lastAttemptAt"`
	RetryAt       string `json:"retryAt"`
}

// CycleStepEntry is one cycle_steps row.
type CycleStepEntry struct {
	SeasonID string  `json:"seasonId"`
	Step     string  `json:"step"`
	Status   string  `json:"status"`
	Attempts int     `json:"attempts"`
	DueAt    string  `json:"dueAt"`
	DoneAt   *string `json:"doneAt"`
	Error    *string `json:"error"`
}

// CycleAdvance is POST /admin/cycle/advance's response.
type CycleAdvance struct {
	Action string `json:"action"`          // fast_forward or step
	Games  *int   `json:"games,omitempty"` // fast_forward
	Step   string `json:"step,omitempty"`  // step
	State  string `json:"state,omitempty"` // step
}

// CycleRetried is POST /admin/cycle/retry's response.
type CycleRetried struct {
	Step  string `json:"step"`
	State string `json:"state"`
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// NewCycleStatus converts the league's cycle status.
func NewCycleStatus(s league.CycleStatus) CycleStatus {
	if !s.Persistent {
		return CycleStatus{}
	}
	out := CycleStatus{Enabled: true, CanAdvance: s.CanAdvance, History: []CycleStepEntry{}}
	if s.State != "" {
		state := string(s.State)
		out.State = &state
		out.Season = &CycleSeason{ID: s.SeasonID, Number: s.Number, Status: s.SeasonStatus}
		out.Times = &CycleTimes{
			StartsAt: rfc3339(s.Times.StartsAt), CloseAt: rfc3339(s.Times.CloseAt), AuditAt: rfc3339(s.Times.AuditAt),
			RevealAt: rfc3339(s.Times.RevealAt), NextSeasonAt: rfc3339(s.Times.NextSeasonAt),
		}
	}
	next := &CycleNext{Step: string(s.Next), WaitingFor: s.WaitingFor}
	if s.Next != league.StepClose {
		due := rfc3339(s.NextDueAt)
		next.DueAt = &due
	}
	out.Next = next
	if f := s.Failing; f != nil {
		out.Failed = &CycleFailed{Step: string(f.Step), Attempts: f.Attempts, Error: f.LastError, LastAttemptAt: f.LastAttemptAt, RetryAt: rfc3339(s.RetryAt)}
	}
	for _, r := range s.Recent {
		out.History = append(out.History, CycleStepEntry{
			SeasonID: r.SeasonID, Step: string(r.Step), Status: r.Status, Attempts: r.Attempts,
			DueAt: r.DueAt, DoneAt: nonEmpty(r.DoneAt), Error: nonEmpty(r.LastError),
		})
	}
	return out
}
