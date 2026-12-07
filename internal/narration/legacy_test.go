package narration

import (
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

func TestColourWord(t *testing.T) {
	for _, tc := range []struct{ hex, want string }{
		{"#808080", "grey"}, {"#F08020", "orange"}, {"#b8a6e0", "lavender"}, {"87CEEB", "sky blue"}, {"#9CC9F0", "sky blue"},
		{"#7F7F7F", "grey"}, {"#000000", "black"}, {"#FFFFFF", "white"}, {"#0000FF", "blue"}, {"#C9A227", "gold"},
		{"", ""}, {"#12345", ""}, {"#XYZ123", ""}, {"#1234567", ""}, {"#+12345", ""},
	} {
		if got := colourWord(tc.hex); got != tc.want {
			t.Errorf("colourWord(%q) = %q, want %q", tc.hex, got, tc.want)
		}
	}
	// Every word is the nearest to its own colour (no two are the same).
	for _, c := range colourWords {
		hex := strings.ToUpper(string([]byte{hexDigit(c.r >> 4), hexDigit(c.r & 15), hexDigit(c.g >> 4), hexDigit(c.g & 15), hexDigit(c.b >> 4), hexDigit(c.b & 15)}))
		if got := colourWord("#" + hex); got != c.word {
			t.Errorf("colourWord(#%s) = %q, want its own word %q", hex, got, c.word)
		}
	}
}

func hexDigit(v int) byte { return "0123456789abcdef"[v] }

// legacyDir is a Directory with chosen teams and returned players.
type legacyDir struct {
	teams    [2]Team
	returned []domain.PlayerID
}

func (d legacyDir) Person(id domain.PlayerID) *Person {
	if id == "" {
		return nil
	}
	return &Person{ID: string(id), Last: string(id), Bats: "R", Throws: "R", Returned: slices.Contains(d.returned, id)}
}
func (d legacyDir) Team(side int) Team { return d.teams[side] }
func (legacyDir) Catcher(int) *Person  { return nil }

func TestTagLegacy(t *testing.T) {
	d := legacyDir{
		teams:    [2]Team{{Name: "Away", Color: "grey", Defending: true, Crowns: 1}, {Name: "Home", Color: "orange", Crowns: 2, NewFaces: true}},
		returned: []domain.PlayerID{"rhb"},
	}
	gc := NewGameContext(d)
	top := st(1, events.Top, 0, 0, 0, empty, 0, 0)
	want(t, tag(ev(events.GameStart{}, top), top, gc), map[string][]string{"legacy": {"away_defending", "home_crowned"}},
		map[string][]string{"legacy": {"home_defending", "away_crowned", "home_new_faces"}})
	want(t, tag(ev(events.LineupsAnnounced{}, top), top, gc), map[string][]string{"legacy": {"home_new_faces"}},
		map[string][]string{"legacy": {"away_new_faces", "away_defending"}})

	// A returned batter's first plate appearance only.
	pa := ev(events.PlateAppearanceStart{BatterID: "rhb", PitcherID: "rhp", LineupSlot: 1}, top)
	want(t, tag(pa, top, gc), map[string][]string{"legacy": {"batter_returned"}}, nil)
	gc.Observe(pa)
	want(t, tag(pa, top, gc), nil, map[string][]string{"legacy": {"batter_returned"}})
	other := ev(events.PlateAppearanceStart{BatterID: "lhb", PitcherID: "rhp", LineupSlot: 2}, top)
	want(t, tag(other, top, gc), nil, map[string][]string{"legacy": {"batter_returned"}})

	// No colour word: no new faces and no return line.
	d.teams[1].Color, d.teams[0].Color = "", ""
	gc = NewGameContext(d)
	want(t, tag(ev(events.LineupsAnnounced{}, top), top, gc), nil, map[string][]string{"legacy": {"home_new_faces"}})
	want(t, tag(pa, top, gc), nil, map[string][]string{"legacy": {"batter_returned"}})

	// Nothing is copied into the event's tags.
	if got := tag(ev(events.GameStart{}, top), top, NewGameContext(legacyDir{teams: [2]Team{{Defending: true}, {}}})).Flatten(); slices.Contains(got, "away_defending") {
		t.Errorf("flattened tags %v carry the legacy", got)
	}
}

// A simulated game with a legacy: the directory carries it, the new-faces
// line always opens the lineups, a champion's opener is a legacy line about
// half the time (35-65% over 400 seeds), a returned batter's line comes
// only on their first plate appearance, and the same game without a legacy
// never gets a league.yaml line.
func TestLegacyNarration(t *testing.T) {
	lib := mustLoad(t, repoFiles(t))
	legacyOpeners, returnLines := 0, 0
	games, lo, hi := 400, 35, 65
	if testing.Short() {
		games, lo, hi = 40, 20, 80
	}
	for seed := uint64(1); seed <= uint64(games); seed++ {
		setup, evs := simulatedGame(t, seed)
		for i, r := range NarrateAll(lib, setup.Seed, NewDirectory(setup.Away, setup.Home), DefaultOptions(), evs) {
			if strings.HasSuffix(r.LineID, "@league.yaml") || strings.HasSuffix(r.ColorID, "@league.yaml") {
				t.Fatalf("seed %d: event %d of a game with no legacy got %q", seed, i, r.Text+" "+r.Color)
			}
		}
		setup.Home.Team.Legacy = &domain.TeamLegacy{Crowns: 2, Defending: true, NewFaces: true}
		returned := setup.Away.Team.Lineup[0].PlayerID
		setup.Away.Team.Legacy = &domain.TeamLegacy{Returned: []domain.PlayerID{returned}}
		setup.Home.Team.Colors[0] = "#808080"
		setup.Away.Team.Colors[0] = "#F08020"
		d := NewDirectory(setup.Away, setup.Home)
		if h := d.Team(1); h.Crowns != 2 || !h.Defending || !h.NewFaces || h.Color != "grey" || !d.Person(returned).Returned {
			t.Fatalf("directory %+v, returned %+v", h, d.Person(returned))
		}
		pas := 0
		for i, r := range NarrateAll(lib, setup.Seed, d, DefaultOptions(), evs) {
			e := evs[i]
			switch e.Type {
			case events.TypeGameStart:
				if strings.HasSuffix(r.LineID, "@league.yaml") {
					legacyOpeners++
				}
			case events.TypeLineupsAnnounced:
				if !strings.HasSuffix(r.LineID, "@league.yaml") || !strings.Contains(r.Text, "grey") {
					t.Errorf("seed %d: lineups %q (%s), want the new-faces line", seed, r.Text, r.LineID)
				}
			case events.TypePlateAppearanceStart:
				p := e.Payload.(events.PlateAppearanceStart)
				if p.BatterID == returned {
					pas++
				}
				if strings.HasSuffix(r.ColorID, "@league.yaml") {
					returnLines++
					if p.BatterID != returned || pas != 1 || (!strings.Contains(r.Color, "orange") && !strings.Contains(r.Color, "Hopper")) {
						t.Errorf("seed %d: return line %q on %s's plate appearance %d", seed, r.Color, p.BatterID, pas)
					}
				}
			}
		}
	}
	if pct := legacyOpeners * 100 / games; pct < lo || pct > hi {
		t.Errorf("%d of %d openers were legacy lines (%d%%), want %d-%d%%", legacyOpeners, games, pct, lo, hi)
	}
	if returnLines == 0 {
		t.Error("no returned batter was ever called back from the Hopper")
	}
}
