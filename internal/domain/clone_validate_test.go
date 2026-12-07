package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlayerCloneIsDeep(t *testing.T) {
	orig := samplePlayer()
	c := orig.Clone()
	if !reflect.DeepEqual(c, orig) {
		t.Fatal("clone differs from original")
	}

	c.Positions[0].Proficiency = 1
	c.Pitches[0].Grade = 1
	c.Abilities[0].Params["factor"] = 99.0
	c.Attrs.Set(Contact, 1)

	if !reflect.DeepEqual(orig, samplePlayer()) {
		t.Fatal("mutating the clone changed the original")
	}
}

func TestTeamCloneIsDeep(t *testing.T) {
	legacy := func() *TeamLegacy { return &TeamLegacy{Crowns: 2, Defending: true, Returned: []PlayerID{"r1"}} }
	sample := func() Team { tm := sampleTeam(); tm.Legacy = legacy(); return tm }
	orig := sample()
	c := orig.Clone()
	c.Roster[0] = "x"
	c.Park.Dimensions.Points[0].DistanceFt = 1
	c.Lineup[0].PlayerID = "x"
	c.Legacy.Crowns = 0
	c.Legacy.Returned[0] = "x"

	if !reflect.DeepEqual(orig, sample()) {
		t.Fatal("mutating the clone changed the original")
	}
}

func TestPlayerValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(p *Player)
		wantErr string // "" means valid
	}{
		{"valid", func(p *Player) {}, ""},
		{"missing id", func(p *Player) { p.ID = "" }, "missing id"},
		{"switch thrower", func(p *Player) { p.Throws = HandS }, "throws"},
		{"no positions", func(p *Player) { p.Positions = nil }, "no positions"},
		{"bad proficiency", func(p *Player) { p.Positions[0].Proficiency = 0 }, "proficiency"},
		{"attr out of range", func(p *Player) { p.Attrs[Contact] = 101 }, "Contact"},
		{"pitcher without pitches", func(p *Player) { p.Pitches = nil }, "no pitches"},
		{"bad grade", func(p *Player) { p.Pitches[0].Grade = 0 }, "grade"},
		{"zero usage", func(p *Player) { p.Pitches[1].Usage = 0 }, "usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := samplePlayer()
			tt.mutate(&p)
			checkErr(t, p.Validate(), tt.wantErr)
		})
	}
}

func TestTeamPitcher(t *testing.T) {
	tm := sampleTeam()
	if got := tm.Pitcher(); got != "p01" {
		t.Errorf("Pitcher() = %q, want p01 (the lineup player at P)", got)
	}
	tm.Lineup[0].Position = PosUnknown
	if got := tm.Pitcher(); got != "" {
		t.Errorf("Pitcher() with no P in the lineup = %q, want empty", got)
	}
}

func TestTeamValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *Team)
		wantErr string
	}{
		{"valid", func(t *Team) {}, ""},
		{"short roster", func(t *Team) { t.Roster = t.Roster[:8] }, "8 players"},
		{"duplicate on roster", func(t *Team) { t.Roster[1] = t.Roster[0] }, "duplicate"},
		{"lineup player twice", func(t *Team) { t.Lineup[1].PlayerID = t.Lineup[0].PlayerID }, "listed twice"},
		{"lineup missing pitcher", func(t *Team) { t.Lineup[0].Position = PosUnknown }, "no player at P"},
		{"lineup player off roster", func(t *Team) { t.Lineup[0].PlayerID = "ghost" }, "not on roster"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tm := sampleTeam()
			tt.mutate(&tm)
			checkErr(t, tm.Validate(), tt.wantErr)
		})
	}
}

func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Fatalf("unexpected error: %v", err)
	case want != "" && err == nil:
		t.Fatalf("want error containing %q, got nil", want)
	case want != "" && !strings.Contains(err.Error(), want):
		t.Fatalf("error %q does not contain %q", err, want)
	}
}
