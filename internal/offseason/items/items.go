// Package items holds the code items (E19.1): one file per code item, each
// registering itself from init with offseason.Register. Commands that run
// the offseason import it for that side effect:
//
//	import _ "baseball-sim/internal/offseason/items"
package items

// Shipped lists the code items this package registers; a test checks the
// registry has exactly these.
var Shipped = []string{
	"batting_order_rewrite", "capsule_gift", "clutch_inheritance", "gene_polish", "glove_relic", "heirloom", "hostile_takeover", "mound_audition", "new_pitch_patent", "patch_notes_v2", "pitch_polish", "pitchers_secret", "position_swap", "signature_move", "switch_hitting_course", "talent_subpoena",
}
