// Package code holds the code abilities (E9.2): one file per ability, each
// registering itself from init with abilities.Register. Commands that play
// games import it for that side effect:
//
//	import _ "baseball-sim/internal/abilities/code"
//
// The starters (E9.3): Cannon Arm and Grudge Holder.
package code

// Shipped lists the code abilities this package registers; a test checks
// the registry has exactly these.
var Shipped = []string{"cannon_arm", "grudge_holder"}
