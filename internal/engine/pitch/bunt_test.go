package pitch

import (
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// fairBunts squares a batter with Bunting b around n times and counts the
// fair bunts (in play, not popped up) and the pitches marked as bunts.
func fairBunts(b int, n int) (fair, marked int) {
	c := constants()
	r := NewResolver(c.Pitch).WithBunts(c.Chaos.Bunt)
	ps := players()
	batter := ps.players["b"]
	batter.Attrs.Set(domain.Bunting, b)
	ps.players["b"] = batter
	streams := rng.New(3)
	for range n {
		v := view(ps, 0, 0)
		v.Bunt = true
		out := r.ResolvePitch(v, streams)
		if out.Bunt {
			marked++
		}
		if out.Result == events.ResultInPlay && out.Contact != nil && out.Contact.Bunt && !out.Contact.BuntPop {
			fair++
		}
	}
	return fair, marked
}

// A good bunter lays down more fair bunts than a bad one; squaring around
// marks the pitch (unless he pulls back on a ball).
func TestBuntExecution(t *testing.T) {
	good, marked := fairBunts(90, 5000)
	bad, _ := fairBunts(20, 5000)
	if good <= bad {
		t.Errorf("fair bunts: Bunting 90 %d, Bunting 20 %d", good, bad)
	}
	if marked < 2500 {
		t.Errorf("only %d of 5000 pitches marked as bunts", marked)
	}
}

// A runner stealing: the batter takes the pitch.
func TestTakeOnASteal(t *testing.T) {
	c := constants()
	r := NewResolver(c.Pitch)
	streams := rng.New(4)
	for range 2000 {
		v := view(players(), 1, 1)
		v.Take = true
		switch r.ResolvePitch(v, streams).Result {
		case events.ResultSwingingStrike, events.ResultFoul, events.ResultInPlay:
			t.Fatal("he swung on a steal")
		}
	}
}
