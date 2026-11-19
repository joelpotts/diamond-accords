// Package admin holds the response types only admin routes may send. Nothing
// in the public dto package refers to them.
package admin

// PlayerAttributes is a player's current hidden attributes.
type PlayerAttributes struct {
	PlayerID  string         `json:"playerId"`
	Version   int64          `json:"version"`
	ValidFrom string         `json:"validFrom"`
	Attrs     map[string]int `json:"attrs"`
}
