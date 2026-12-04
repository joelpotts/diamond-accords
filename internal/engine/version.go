package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"baseball-sim/internal/engine/trajectory"
)

// CodeVersion is the engine code's version. Bump it on any change that
// alters game outcomes for the same seed and constants.
const CodeVersion = "0.11.0" // 0.11.0: daily form (E24.3); 0.10.0: Rattled replaces the Composure rule (E24.2); 0.9.0: Clutch in pressure PAs (E24.1); 0.8.0: steals, pickoffs, WP/PB, bunts, the infield fly (E2b.5-E2b.7); 0.7.0: the runner race (E2b.4); 0.6.0: the fielder race (E2b.3); 0.5.0: trajectories and fences (E2b.2); 0.4.0: generated batted balls (E2b.1); 0.3.0: the wind in the state and parks (E10.1); 0.2.0: real pitch (E2.3) and ball-in-play (E2.4) models

// Version identifies the exact engine a game was played with: the code
// version plus a hash of the constants, e.g. "0.1.0+3f2a9c1b7d4e". It is
// stored with every game (D10); a replay must use the same version.
//
// The hash covers the parsed constants, not the YAML file, so comments,
// whitespace and key order don't change it, but any value does. The
// canonical form is encoding/json of the struct: fields in declaration
// order, floats in Go's shortest round-trip form. Both are deterministic
// across runs and machines. The Go version is not included; go.mod pins the
// toolchain instead, and the E2.9 golden games catch any stdlib drift.
func Version(c Constants) string {
	b, err := json.Marshal(c)
	if err != nil {
		// Constants holds only numbers; this can only fail for NaN or Inf,
		// which Validate rejects before a game can start.
		panic("engine: constants not encodable: " + err.Error())
	}
	// The trajectory table (E2b.2) is data as much as the constants are.
	sum := sha256.Sum256(append(b, trajectory.TableHash...))
	return CodeVersion + "+" + hex.EncodeToString(sum[:])[:12]
}
