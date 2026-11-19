package league

import (
	"crypto/sha256"
	"encoding/binary"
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
