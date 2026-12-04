package engine_test

import (
	"bytes"
	"math"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
)

// formOffset reproduces the story's worked example, and gives 0 at
// Consistency 100 whatever the draw.
func TestFormOffset(t *testing.T) {
	for _, tt := range []struct {
		cons   int
		z      float64
		sd     float64
		offset int
	}{
		{50, 0.84, 2.5, 2},
		{50, -2.60, 2.5, -5},
		{90, 0.84, 0.5, 0},
		{10, 1.30, 4.5, 6},
		{100, -1.10, 0, 0},
	} {
		sd, off := engine.FormOffset(tt.z, 5, 2, tt.cons)
		if math.Abs(sd-tt.sd) > 1e-9 || off != tt.offset {
			t.Errorf("Consistency %d, z %v: sd %v offset %d, want %v %d", tt.cons, tt.z, sd, off, tt.sd, tt.offset)
		}
	}
	for _, z := range []float64{-50, -3, 0, 2.2, 40} {
		if _, off := engine.FormOffset(z, 5, 2, 100); off != 0 {
			t.Errorf("Consistency 100, z %v: %d", z, off)
		}
	}
}

// withPlayerAttr sets one player's attribute in a setup.
func withPlayerAttr(s engine.Setup, side int, id domain.PlayerID, attr domain.AttrID, v int) engine.Setup {
	ts := &s.Away
	if side == 1 {
		ts = &s.Home
	}
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for pid, p := range ts.Players {
		if pid == id {
			p = p.Clone()
			p.Attrs.Set(attr, v)
		}
		players[pid] = p
	}
	ts.Players = players
	return s
}

func newGame(t testing.TB, s engine.Setup) *engine.Game {
	t.Helper()
	g, err := engine.New(s)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// The spread: over 20,000 games, one player's offset at Consistency 10,
// 50, 90 and 100: the SD falls from 10 to 90 and is 0 at 100, each mean is
// within ±0.05 of 0, and no offset exceeds round(2 sd).
func TestFormSpread(t *testing.T) {
	c := engine.TestConstants()
	n := 20000
	if testing.Short() {
		n = 3000
	}
	base := enginetest.RandomSetup(1, c)
	player := base.Away.Lineup()[3].PlayerID
	prev := math.Inf(1)
	for _, cons := range []int{10, 50, 90, 100} {
		s0 := withPlayerAttr(base, 0, player, domain.Consistency, cons)
		var sum, ss float64
		limit := int(math.Round(2 * 5 * (1 - float64(cons)/100)))
		for seed := 1; seed <= n; seed++ {
			s := s0
			s.Seed = uint64(seed)
			off := newGame(t, s).Form()[3]
			if off.PlayerID != player {
				t.Fatalf("form order: %s, want %s", off.PlayerID, player)
			}
			if off.Offset > limit || off.Offset < -limit {
				t.Fatalf("Consistency %d, seed %d: offset %d beyond ±%d", cons, seed, off.Offset, limit)
			}
			x := float64(off.Offset)
			sum += x
			ss += x * x
		}
		mean := sum / float64(n)
		sd := math.Sqrt(ss/float64(n) - mean*mean)
		t.Logf("Consistency %d: mean %+.3f, sd %.3f", cons, mean, sd)
		if math.Abs(mean) > 0.05 && !testing.Short() {
			t.Errorf("Consistency %d: mean %+.3f, want within ±0.05", cons, mean)
		}
		if cons == 100 && sd != 0 || cons < 100 && sd >= prev {
			t.Errorf("Consistency %d: sd %.3f after %.3f", cons, sd, prev)
		}
		prev = sd
	}
}

// Independence: changing one player's Consistency changes only that
// player's offset (18 draws, always), and with form.maxSD 0 every offset
// is 0 and Consistency changes nothing in the game.
func TestFormIndependence(t *testing.T) {
	c := engine.TestConstants()
	for seed := uint64(1); seed <= 50; seed++ {
		base := enginetest.RandomSetup(seed, c)
		p := base.Home.Lineup()[5].PlayerID
		a := newGame(t, withPlayerAttr(base, 1, p, domain.Consistency, 1)).Form()
		b := newGame(t, withPlayerAttr(base, 1, p, domain.Consistency, 100)).Form()
		if len(a) != 18 || len(b) != 18 {
			t.Fatalf("%d and %d offsets, want 18", len(a), len(b))
		}
		for i := range a {
			if a[i].PlayerID == p {
				if b[i].Offset != 0 {
					t.Errorf("seed %d: Consistency 100 offset %d", seed, b[i].Offset)
				}
				continue
			}
			if a[i] != b[i] {
				t.Fatalf("seed %d: %s's form moved with %s's Consistency: %+v vs %+v", seed, a[i].PlayerID, p, a[i], b[i])
			}
		}

		off := c
		off.Form.MaxSD = 0
		s1, s2 := base, withPlayerAttr(base, 1, p, domain.Consistency, 3)
		s1.Constants, s2.Constants = off, off
		s1.Version, s2.Version = engine.Version(off), engine.Version(off)
		for _, f := range newGame(t, s1).Form() {
			if f.Offset != 0 {
				t.Fatalf("maxSD 0: offset %+v", f)
			}
		}
		e1, e2 := enginetest.RunGame(t, s1), enginetest.RunGame(t, s2)
		if len(e1) != len(e2) {
			t.Fatalf("seed %d: maxSD 0, Consistency changed the game (%d vs %d events)", seed, len(e1), len(e2))
		}
		for i := range e1 {
			if e1[i].Type != e2[i].Type || e1[i].State != e2[i].State {
				t.Fatalf("seed %d, seq %d: maxSD 0, Consistency changed the game", seed, e1[i].Seq)
			}
		}
	}
}

// Eff adds the offset to the 22 listed attributes and no others, clamped
// to the range before modifiers.
func TestFormInEff(t *testing.T) {
	c := engine.TestConstants()
	want := map[domain.AttrID]bool{}
	for _, a := range []domain.AttrID{domain.Contact, domain.Power, domain.Eye, domain.AvoidK, domain.Gap, domain.Bunting, domain.Clutch,
		domain.Speed, domain.BaseRunning, domain.Stealing, domain.Range, domain.Reaction, domain.Hands, domain.ArmStrength,
		domain.ArmAccuracy, domain.Framing, domain.Blocking, domain.Velocity, domain.Movement, domain.Control, domain.Composure, domain.Holding} {
		want[a] = true
	}
	if len(want) != 22 {
		t.Fatalf("%d attributes", len(want))
	}
	checked := 0
	for seed := uint64(1); seed <= 40 && checked < 3; seed++ {
		s := enginetest.RandomSetup(seed, c)
		g := newGame(t, s)
		for _, f := range g.Form() {
			if f.Offset == 0 {
				continue
			}
			checked++
			ts := s.Away
			if f.Side == 1 {
				ts = s.Home
			}
			p := ts.Players[f.PlayerID]
			for _, def := range domain.AllAttrs() {
				base := p.Attrs.Get(def.ID)
				exp := float64(base)
				if want[def.ID] {
					exp = float64(def.Clamp(base + f.Offset))
				}
				if got := g.Players().Eff(f.PlayerID, def.ID); got != exp {
					t.Errorf("%s %s: Eff %v, want %v (base %d, offset %d)", f.PlayerID, def.Key, got, exp, base, f.Offset)
				}
			}
			break
		}
	}
	if checked == 0 {
		t.Fatal("no player with an offset")
	}

	// Clamped before modifiers: Contact 99 with +3 reads 100.
	s := enginetest.RandomSetup(1, c)
	g := newGame(t, s)
	for _, f := range g.Form() {
		if f.Offset > 1 {
			hi := withPlayerAttr(s, f.Side, f.PlayerID, domain.Contact, 99)
			if got := newGame(t, hi).Players().Eff(f.PlayerID, domain.Contact); got != 100 {
				t.Errorf("Contact 99 with %+d: %v, want 100", f.Offset, got)
			}
			return
		}
	}
	t.Skip("no positive offset above 1 at seed 1")
}

// Hidden: no event carries the form (no key named form or offset).
func TestFormNotInEvents(t *testing.T) {
	c := engine.TestConstants()
	for seed := uint64(1); seed <= 20; seed++ {
		for _, ev := range enginetest.RunGame(t, enginetest.RandomSetup(seed, c)) {
			b := enginetest.Encode([]events.Event{ev})
			for _, k := range []string{`"form"`, `"offset"`, `"formOffset"`} {
				if containsKey(b, k) {
					t.Fatalf("seed %d, seq %d: %s in %s", seed, ev.Seq, k, b)
				}
			}
		}
	}
}

func containsKey(b []byte, k string) bool {
	return bytes.Contains(b, []byte(k+":"))
}
