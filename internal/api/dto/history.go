package dto

// The history reads (E23.3): a team's and a player's offseason changes,
// taken from each season's public Reveal (RevealDTO), so they say exactly
// what the Offseason page says. Never a hidden value, a faction or an
// origin.

// TeamHistory is GET /teams/{id}/history: one entry per Reveal the team
// was in, newest first.
type TeamHistory struct {
	Seasons []TeamHistorySeason `json:"seasons"`
}

// TeamHistorySeason is the team's part of one season's Reveal, with its
// final place in that season.
type TeamHistorySeason struct {
	SeasonID string `json:"seasonId"`
	Number   int    `json:"number"`
	Rank     int    `json:"rank"`
	W        int    `json:"w"`
	L        int    `json:"l"`
	Champion bool   `json:"champion"`
	// Item, Settlement, Gear and TeamAbility are the team's RevealTeamDTO.
	Item        *RevealChangeDTO `json:"item"`
	Settlement  *SettlementDTO   `json:"settlement"`
	Gear        []GearChangeDTO  `json:"gear"`
	TeamAbility *TeamAbilityDTO  `json:"teamAbility"`
	// Hopper is the Reveal's Hopper reset when it was this team's.
	Hopper *TeamHopperSummary `json:"hopper,omitempty"`
}

// TeamHopperSummary counts a Hopper reset: who left, who arrived, and how
// many of them came back from the pool.
type TeamHopperSummary struct {
	Departed int `json:"departed"`
	Arrived  int `json:"arrived"`
	Returns  int `json:"returns"`
}

// PlayerHistory is GET /players/{id}/history: the changes that named the
// player, oldest first.
type PlayerHistory struct {
	Changes []PlayerHistoryChange `json:"changes"`
	Gear    []PlayerHistoryGear   `json:"gear"`
}

// PlayerHistoryChange is one change: the season, the team whose Reveal
// made it, and the item (or Settlement) that did.
type PlayerHistoryChange struct {
	SeasonID     string    `json:"seasonId"`
	SeasonNumber int       `json:"seasonNumber"`
	Team         TeamRef   `json:"team"`
	ItemID       string    `json:"itemId"`
	ItemName     string    `json:"itemName"`
	Change       ChangeDTO `json:"change"`
}

// PlayerHistoryGear is a gear change the player gave or got.
type PlayerHistoryGear struct {
	SeasonID     string        `json:"seasonId"`
	SeasonNumber int           `json:"seasonNumber"`
	Change       GearChangeDTO `json:"change"`
}

// TeamHistoryEntry picks team's part of a season's Reveal; ok is false
// when the team isn't in it.
func TeamHistoryEntry(seasonID string, number int, rev *RevealDTO, team string) (TeamHistorySeason, bool) {
	for _, t := range rev.Teams {
		if t.Team.ID != team {
			continue
		}
		e := TeamHistorySeason{SeasonID: seasonID, Number: number, Rank: t.Rank, Champion: t.Rank == 1,
			Item: t.Item, Settlement: t.Settlement, Gear: t.Gear, TeamAbility: t.TeamAbility}
		if h := rev.Hopper; h != nil && h.Team.ID == team {
			sum := &TeamHopperSummary{Departed: len(h.Departed), Arrived: len(h.Arrived)}
			for _, a := range h.Arrived {
				if a.FromHopper {
					sum.Returns++
				}
			}
			e.Hopper = sum
		}
		return e, true
	}
	return TeamHistorySeason{}, false
}

// PlayerHistoryOf adds the changes of a season's Reveal that name player.
func PlayerHistoryOf(h *PlayerHistory, seasonID string, number int, rev *RevealDTO, player string) {
	for _, t := range rev.Teams {
		add := func(itemID, itemName string, changes []ChangeDTO) {
			for _, c := range changes {
				if c.Player != nil && c.Player.ID == player {
					h.Changes = append(h.Changes, PlayerHistoryChange{SeasonID: seasonID, SeasonNumber: number,
						Team: t.Team, ItemID: itemID, ItemName: itemName, Change: c})
				}
			}
		}
		if t.Item != nil {
			add(t.Item.ItemID, t.Item.Name, t.Item.Changes)
		}
		if t.Settlement != nil {
			add(t.Settlement.ItemID, t.Settlement.Name, t.Settlement.Changes)
		}
		for _, g := range t.Gear {
			if (g.To != nil && g.To.Player != nil && g.To.Player.ID == player) ||
				(g.From != nil && g.From.Player != nil && g.From.Player.ID == player) {
				h.Gear = append(h.Gear, PlayerHistoryGear{SeasonID: seasonID, SeasonNumber: number, Change: g})
			}
		}
	}
}
