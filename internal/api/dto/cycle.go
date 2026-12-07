package dto

import "baseball-sim/internal/league"

// PublicCycle is GET /cycle (E23.1): where the weekly cycle is, for the
// Offseason page and the Live page's weekend banner. Only the state, the
// season it is on and the step times: no failures, no history.
type PublicCycle struct {
	Enabled bool `json:"enabled"`
	// State is running, closed, audited or revealed; absent before season 1.
	State        string `json:"state,omitempty"`
	SeasonID     string `json:"seasonId,omitempty"`
	SeasonNumber int    `json:"seasonNumber,omitempty"`
	// The season's step times, RFC3339 UTC; absent before season 1.
	AuditAt      string `json:"auditAt,omitempty"`
	RevealAt     string `json:"revealAt,omitempty"`
	NextSeasonAt string `json:"nextSeasonAt,omitempty"`
}

// NewPublicCycle converts the league's cycle status.
func NewPublicCycle(s league.CycleStatus) PublicCycle {
	if !s.Persistent {
		return PublicCycle{}
	}
	out := PublicCycle{Enabled: true}
	if s.State != "" {
		out.State, out.SeasonID, out.SeasonNumber = string(s.State), s.SeasonID, s.Number
		out.AuditAt, out.RevealAt, out.NextSeasonAt = rfc3339(s.Times.AuditAt), rfc3339(s.Times.RevealAt), rfc3339(s.Times.NextSeasonAt)
	}
	return out
}
