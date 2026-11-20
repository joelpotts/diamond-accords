// Package abilities measures how much each ability matters (E13.4): how
// often it fires, how far it moves its holder's rates and its team's
// results, and how much win probability it adds. It is analysis only; it
// never changes an ability.
//
// There are two modes. The A/B experiment (RunAB) is the rigorous one: the
// same games are played with and without the ability, on the same seeds,
// so the difference is the ability. The log mode (FromLogs) reads the
// events of a stored season and compares the holder's plate appearances
// while the ability was active with their others; it is observational and
// confounded (an ability that only fires in tight, late spots is compared
// with everything else).
//
// The package doesn't play games: simcli supplies a Player that does, so
// the engine setup stays in one place (cmd/simcli).
package abilities
