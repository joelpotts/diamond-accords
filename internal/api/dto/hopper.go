package dto

import "baseball-sim/internal/store"

// The Hopper's public forms (E22.1). They never say why a team was
// Hoppered, and never carry an attribute value, a faction, an origin or
// hopper.returnChance.

// HopperResetDTO is reveal.hopper: the reset team, its crowns before, who
// left and who arrived, in batting order.
type HopperResetDTO struct {
	Team         TeamRef              `json:"team"`
	CrownsBefore int                  `json:"crownsBefore"`
	Departed     []HopperDepartureDTO `json:"departed"`
	Arrived      []HopperArrivalDTO   `json:"arrived"`
}

// HopperDepartureDTO is a player who went into the pool.
type HopperDepartureDTO struct {
	Player   PlayerRef `json:"player"`
	Order    int       `json:"order"`
	Position string    `json:"position"`
}

// HopperArrivalDTO is who took a slot; a returning player names the team
// they left and the season their old team's Reveal sent them.
type HopperArrivalDTO struct {
	Player           PlayerRef `json:"player"`
	Order            int       `json:"order"`
	Position         string    `json:"position"`
	FromHopper       bool      `json:"fromHopper"`
	LastTeam         *TeamRef  `json:"lastTeam,omitempty"`
	LastSeasonNumber *int      `json:"lastSeasonNumber,omitempty"`
}

func arrivals(as []store.HopperArrival, names map[string]store.PlayerName) []HopperArrivalDTO {
	out := []HopperArrivalDTO{}
	for _, a := range as {
		d := HopperArrivalDTO{Player: NewPlayerRef(a.PlayerID, names), Order: a.Order, Position: a.Position, FromHopper: a.FromHopper}
		if a.FromHopper {
			t, n := NewTeamRef(a.LastTeam), a.LastSeasonNumber
			d.LastTeam, d.LastSeasonNumber = &t, &n
		}
		out = append(out, d)
	}
	return out
}

// NewHopperResetDTO converts a reset; nil for none.
func NewHopperResetDTO(v *store.HopperResetView, names map[string]store.PlayerName) *HopperResetDTO {
	if v == nil {
		return nil
	}
	d := &HopperResetDTO{Team: NewTeamRef(v.Team), CrownsBefore: v.CrownsBefore, Departed: []HopperDepartureDTO{}, Arrived: arrivals(v.Arrived, names)}
	for _, p := range v.Departed {
		d.Departed = append(d.Departed, HopperDepartureDTO{Player: NewPlayerRef(p.PlayerID, names), Order: p.Order, Position: p.Position})
	}
	return d
}

// HopperPlayerIDs are the players a reset names, for PlayerNames.
func HopperPlayerIDs(vs ...store.HopperResetView) []string {
	var ids []string
	for _, v := range vs {
		for _, p := range v.Departed {
			ids = append(ids, p.PlayerID)
		}
		for _, a := range v.Arrived {
			ids = append(ids, a.PlayerID)
		}
	}
	return ids
}

// HopperDTO is GET /hopper.
type HopperDTO struct {
	Pool   HopperPoolDTO         `json:"pool"`
	Resets []HopperResetEntryDTO `json:"resets"`
}

// HopperPoolDTO is the pool: how many, and who (by entered season, then ID).
type HopperPoolDTO struct {
	Count   int                   `json:"count"`
	Players []HopperPoolPlayerDTO `json:"players"`
}

// HopperPoolPlayerDTO is a player waiting in the pool: visible ratings only.
type HopperPoolPlayerDTO struct {
	Player              PlayerSummary `json:"player"`
	LastTeam            TeamRef       `json:"lastTeam"`
	EnteredSeasonNumber int           `json:"enteredSeasonNumber"`
}

// HopperResetEntryDTO is one past reset, for the Hopper page.
type HopperResetEntryDTO struct {
	SeasonID     string             `json:"seasonId"`
	SeasonNumber int                `json:"seasonNumber"`
	Team         TeamRef            `json:"team"`
	Returns      int                `json:"returns"`
	Arrived      []HopperArrivalDTO `json:"arrived"`
}

// NewHopperDTO converts the Hopper page.
func NewHopperDTO(p store.HopperPage, names map[string]store.PlayerName) HopperDTO {
	d := HopperDTO{Pool: HopperPoolDTO{Count: len(p.Pool), Players: []HopperPoolPlayerDTO{}}, Resets: []HopperResetEntryDTO{}}
	for _, pp := range p.Pool {
		d.Pool.Players = append(d.Pool.Players, HopperPoolPlayerDTO{Player: NewPlayerSummary(pp.Player), LastTeam: NewTeamRef(pp.LastTeam), EnteredSeasonNumber: pp.EnteredSeason})
	}
	for _, r := range p.Resets {
		e := HopperResetEntryDTO{SeasonID: r.SeasonID, SeasonNumber: r.SeasonNumber, Team: NewTeamRef(r.Team), Arrived: arrivals(r.Arrived, names)}
		for _, a := range r.Arrived {
			if a.FromHopper {
				e.Returns++
			}
		}
		d.Resets = append(d.Resets, e)
	}
	return d
}

// PlayerHopperDTO is GET /players/{id}'s hopper: present only for a
// player who has been in the pool.
type PlayerHopperDTO struct {
	InPool bool             `json:"inPool"`
	Events []HopperEventDTO `json:"events"`
}

// HopperEventDTO is one trip: entered (the team they left) or returned
// (the team they joined).
type HopperEventDTO struct {
	SeasonNumber int     `json:"seasonNumber"`
	Kind         string  `json:"kind"`
	Team         TeamRef `json:"team"`
}

// NewPlayerHopperDTO converts a player's history; nil for none.
func NewPlayerHopperDTO(h *store.PlayerHopper) *PlayerHopperDTO {
	if h == nil {
		return nil
	}
	d := &PlayerHopperDTO{InPool: h.InPool, Events: []HopperEventDTO{}}
	for _, e := range h.Events {
		d.Events = append(d.Events, HopperEventDTO{SeasonNumber: e.SeasonNumber, Kind: e.Kind, Team: NewTeamRef(e.Team)})
	}
	return d
}
