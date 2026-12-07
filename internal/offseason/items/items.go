// Package items holds the code items (E19.1): one file per code item, each
// registering itself from init with offseason.Register. Commands that run
// the offseason import it for that side effect:
//
//	import _ "baseball-sim/internal/offseason/items"
package items

// Shipped lists the code items this package registers; a test checks the
// registry has exactly these.
var Shipped = []string{
	"batting_order_rewrite", "capsule_gift", "clutch_inheritance", "custom_fitting", "damages_awarded", "equipment_grant", "gene_polish", "glove_relic", "hand_me_down", "heirloom", "hostile_takeover", "injunction", "intellectual_property", "lost_and_found_claim", "mound_audition", "new_pitch_patent", "out_of_court_settlement", "patch_notes_v2", "pitch_polish", "pitchers_secret", "position_swap", "punitive_damages", "repossession", "seized_property", "signature_move", "sponsor_prototype", "switch_hitting_course", "talent_subpoena", "the_heist", "the_workshop",
}
