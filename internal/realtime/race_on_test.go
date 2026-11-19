//go:build race

package realtime_test

// raceEnabled: the race detector slows everything ~10x, so timing limits
// are relaxed under it.
const raceEnabled = true
