package league

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"

	"baseball-sim/internal/engine/rng"
)

// GameSeed is the seed a season game is played with (E11.3, plan §13.2 step
// 5): the first 8 bytes, big-endian, of SHA-256 over the season seed as 8
// little-endian bytes followed by the game ID:
//
//	seed = uint64BE(SHA-256(uint64LE(seasonSeed) || gameID)[:8])
//
// It depends only on the season seed and the game ID, so a game replays the
// same however the season around it was run. Frozen: changing it changes
// every season game. Stored in games.seed bit-cast to int64 (int64(seed));
// read back with uint64(v).
func GameSeed(seasonSeed uint64, gameID string) uint64 {
	h := sha256.New()
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], seasonSeed)
	h.Write(b[:])
	h.Write([]byte(gameID))
	return binary.BigEndian.Uint64(h.Sum(nil)[:8])
}

// SeasonSeed is season n's seed in the persistent league (E16.3, M5 plan
// §3.3): rng.Hash64(leagueSeed, "season", strconv.Itoa(n)). The schedule
// uses it as the season config's seed; every other part of a season draws
// from its own named stream of it (rng.New(SeasonSeed(...)).Stream(name),
// the names in docs/league.md). Frozen: changing it changes every season.
func SeasonSeed(leagueSeed uint64, n int) uint64 {
	return rng.Hash64(leagueSeed, "season", strconv.Itoa(n))
}

// NumberedSeasonID is persistent-league season n's ID, "S<n>" (E16.3).
// Game IDs build on it: "S3-G0001".
func NumberedSeasonID(n int) SeasonID { return fmt.Sprintf("S%d", n) }
