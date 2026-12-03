package offseason_test

import (
	"reflect"
	"testing"

	"baseball-sim/internal/offseason"
)

// wantPool is the pool E18.3 specifies, copied from the story's table.
var wantPool = []offseason.Category{
	{"most_home_runs", "Most home runs", "The Moonshot Medal", "serious", "team", "hr", "most", []string{"power"}},
	{"best_batting_average", "Highest team batting average", "The Contact Lens", "serious", "team", "avg", "most", []string{"contact"}},
	{"most_doubles", "Most doubles", "The Gap Finder", "serious", "team", "d2b", "most", []string{"power", "contact"}},
	{"most_triples", "Most triples", "The Three-Bagger Bauble", "serious", "team", "d3b", "most", []string{"speed"}},
	{"most_stolen_bases", "Most stolen bases", "The Getaway Car", "serious", "team", "sb", "most", []string{"speed", "gear"}},
	{"most_walks", "Most walks drawn", "The Patience Plaque", "serious", "team", "bb", "most", []string{"eye"}},
	{"fewest_strikeouts", "Fewest batter strikeouts", "The Bat-on-Ball Bell", "serious", "team", "so", "fewest", []string{"contact"}},
	{"most_runs", "Most runs scored", "The Scoreboard Operator's Grudge", "serious", "team", "rs", "most", []string{"contact", "power"}},
	{"most_strikeouts_thrown", "Most strikeouts thrown", "The Whiff Wreath", "serious", "team", "pitch_so", "most", []string{"pitching"}},
	{"fewest_walks_allowed", "Fewest walks allowed", "The Strike Zone Deed", "serious", "team", "pitch_bb", "fewest", []string{"control"}},
	{"fewest_runs_allowed", "Fewest runs allowed", "The Padlock", "serious", "team", "ra", "fewest", []string{"pitching", "defense"}},
	{"fewest_errors", "Fewest errors", "The Clean Glove", "serious", "team", "errors", "fewest", []string{"defense"}},
	{"most_double_plays", "Most double plays turned", "The Two-for-One Coupon", "serious", "team", "dp_turned", "most", []string{"defense"}},
	{"most_one_run_wins", "Most one-run wins", "The Nail-Biter Trophy", "serious", "team", "one_run_wins", "most", []string{"clutch"}},
	{"longest_win_streak", "Longest win streak", "The Hot Streak Lamp", "serious", "team", "win_streak", "most", []string{"team"}},
	{"longest_home_run", "Longest single home run", "The Orbital Delivery Award", "serious", "player", "longest_hr", "most", []string{"power", "gear"}},
	{"most_errors", "Most errors", "The Butterfingers Bucket", "goofy", "team", "errors", "most", []string{"defense", "gear"}},
	{"most_strikeouts", "Most batter strikeouts", "The Air Conditioner", "goofy", "team", "so", "most", []string{"contact", "eye"}},
	{"most_left_on_base", "Most runners left on base", "The Stranded Motorist", "goofy", "player", "lob", "most", []string{"clutch"}},
	{"most_hit_by_pitch", "Most hit-by-pitches taken", "The Human Target", "goofy", "player", "hbp", "most", []string{"toughness"}},
	{"most_wild_pitches", "Most wild pitches and hit batters", "The Loose Cannon", "goofy", "team", "wild_hbp", "most", []string{"control"}},
	{"most_home_runs_allowed", "Most home runs allowed", "The Souvenir Stand", "goofy", "team", "pitch_hr", "most", []string{"pitching"}},
	{"most_caught_stealing", "Most times caught stealing", "The Brave Attempt", "goofy", "team", "cs", "most", []string{"speed", "gear"}},
	{"longest_losing_streak", "Longest losing streak", "The Rain Cloud", "goofy", "team", "loss_streak", "most", []string{"underdog"}},
	{"most_extra_inning_games", "Most extra-inning games", "The Infinite Inning Commendation", "goofy", "team", "extra_inning_games", "most", []string{"stamina", "clutch"}},
	{"most_walk_off_losses", "Most walk-off losses", "The Heartbreak Hotel Keycard", "goofy", "team", "walk_off_losses", "most", []string{"clutch", "composure"}},
	{"biggest_blowout_loss", "Biggest blowout loss", "The Participation Trophy", "goofy", "team", "blowout_margin", "most", []string{"team"}},
	{"most_comeback_wins", "Most comeback wins", "The Lazarus Cup", "goofy", "team", "comeback_wins", "most", []string{"clutch"}},
	{"most_foul_balls", "Most foul balls", "The Almost", "goofy", "team", "foul_balls", "most", []string{"contact", "eye", "gear"}},
	{"most_pitches_seen", "Most pitches seen", "The Long Day at the Office", "goofy", "player", "pitches_seen", "most", []string{"eye"}},
	{"most_warning_track_flyouts", "Most flyouts to the warning track", "The So-Close Plaque", "goofy", "player", "warning_track_flyouts", "most", []string{"power"}},
	{"most_bunts", "Most bunts", "The Small Ball Society", "goofy", "team", "bunts", "most", []string{"contact"}},
	{"most_sacrifice_flies", "Most sacrifice flies", "The Selfless Sky Award", "goofy", "team", "sf", "most", []string{"team"}},
	{"most_one_run_games", "Most games decided by exactly 1 run", "The Photo Finish", "goofy", "team", "one_run_games", "most", []string{"clutch"}},
	{"fewest_home_runs", "Fewest home runs", "The Ground Floor Award", "goofy", "team", "hr", "fewest", []string{"power"}},
	{"most_ability_triggers", "Most ability triggers", "The Special Effects Budget", "goofy", "team", "ability_triggers", "most", []string{"oddity", "gear"}},
}

func TestRepoCategories(t *testing.T) {
	p := repoPool(t)
	if got := len(p.IDs()); got != len(wantPool) {
		t.Fatalf("%d categories, want %d", got, len(wantPool))
	}
	kinds := map[string]int{}
	for _, w := range wantPool {
		got, ok := p.Get(w.ID)
		if !ok {
			t.Errorf("%s: missing", w.ID)
			continue
		}
		if !reflect.DeepEqual(got, w) {
			t.Errorf("%s:\n got %+v\nwant %+v", w.ID, got, w)
		}
		kinds[got.Kind]++
	}
	if kinds[offseason.KindSerious] != 16 || kinds[offseason.KindGoofy] != 20 {
		t.Errorf("kinds %v, want 16 serious and 20 goofy", kinds)
	}
	gear := 0
	for _, id := range p.IDs() {
		c, _ := p.Get(id)
		for _, tag := range c.Tags {
			if tag == "gear" {
				gear++
			}
		}
	}
	if gear != 6 {
		t.Errorf("%d categories tagged gear, want 6", gear)
	}
	if v := p.Version(); len(v) != 64 {
		t.Errorf("version %q", v)
	}
}
