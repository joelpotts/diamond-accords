package gear_test

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/gear"
)

// The 20-team league seed's starting gear: deterministic, Standard only,
// handed to eligible players, one piece a player, 8-30 pieces.
func TestStartingGear(t *testing.T) {
	cat := repoCatalog(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	lf, err := gen.LoadLeagueFile(filepath.Join(root, "config", "league.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	gl, err := gen.GenerateFromFile(lf, gen.DefaultConfig(names))
	if err != nil {
		t.Fatal(err)
	}
	cfg := gear.DefaultConfig()
	got, err := gear.Starting(cat, cfg, lf.Seed, gl.Teams)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := gear.Starting(cat, cfg, lf.Seed, gl.Teams)
	if !reflect.DeepEqual(got, again) {
		t.Error("not deterministic")
	}
	if len(got) < 8 || len(got) > 30 {
		t.Errorf("%d pieces, want 8-30", len(got))
	}
	pos := map[domain.PlayerID]domain.Position{}
	team := map[domain.PlayerID]domain.TeamID{}
	for _, tm := range gl.Teams {
		for _, s := range tm.Lineup {
			pos[s.PlayerID], team[s.PlayerID] = s.Position, tm.ID
		}
	}
	held := map[domain.PlayerID]bool{}
	serials := map[string]bool{}
	for _, p := range got {
		ty, _ := cat.Type(p.TypeID)
		if p.Rarity != gear.Standard || ty.Rarity != gear.Standard || p.Name != gear.SerialName(ty, p.Number) {
			t.Errorf("%+v: want a Standard piece with its serial name", p.Piece)
		}
		if !ty.HandedTo(pos[p.Holder] == domain.PosP, pos[p.Holder]) {
			t.Errorf("%s handed to %s at %s", p.TypeID, p.Holder, pos[p.Holder])
		}
		if held[p.Holder] || serials[p.Serial] || team[p.Holder] != p.TeamID {
			t.Errorf("%+v: a second piece, a repeated serial or the wrong team", p)
		}
		if p.Source != gear.SourceStarting || p.AcquiredSeason != 0 || p.CreatedSeason != 0 || p.MadeFor != "" {
			t.Errorf("%+v", p.Piece)
		}
		held[p.Holder], serials[p.Serial] = true, true
	}
	// Numbers per type run 1, 2, ... in league order.
	next := map[string]int{}
	for _, p := range got {
		next[p.TypeID]++
		if p.Number != next[p.TypeID] {
			t.Errorf("%s: number %d, want %d", p.Serial, p.Number, next[p.TypeID])
		}
	}
	t.Logf("%d starting pieces", len(got))

	if none, _ := gear.Starting(cat, gear.Config{RarityWeights: cfg.RarityWeights}, lf.Seed, gl.Teams); len(none) != 0 {
		t.Errorf("rate 0 gave %d pieces", len(none))
	}
	everyone, _ := gear.Starting(cat, gear.Config{StartingGear: gear.StartingGear{Rate: 1}}, lf.Seed, gl.Teams)
	if len(everyone) != len(gl.Teams)*domain.LineupSize || !slices.ContainsFunc(everyone, func(p gear.NewPiece) bool { return p.TypeID == "eternal_rosin_bag" }) {
		t.Errorf("rate 1 gave %d pieces", len(everyone))
	}
}
