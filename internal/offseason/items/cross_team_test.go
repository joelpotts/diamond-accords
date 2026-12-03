package items_test

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// e195 are the story's two cross-team items (E19.5).
var e195 = []string{"talent_subpoena", "hostile_takeover"}

func TestE195ItemsShip(t *testing.T) {
	want := map[string]struct{ name, faction string }{
		"talent_subpoena":  {"Talent Subpoena", "Litigrate"},
		"hostile_takeover": {"Hostile Takeover (of Stats)", "OmniDyne"},
	}
	r := repoRegistry(t)
	for _, id := range e195 {
		it, ok := r.Get(id)
		if !ok {
			t.Errorf("%s missing", id)
			continue
		}
		m := it.Meta()
		if m.Name != want[id].name || m.Faction != want[id].faction || m.Kind != offseason.KindCrossTeam ||
			strings.Join(m.Tags, ",") != "underdog" || m.Origin == "" || m.Description == "" || r.Impl(id) != offseason.ImplCode {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// capAll puts every attribute of the player at its ceiling: no room.
func capAll(c *offseason.Context, id domain.PlayerID) {
	p := c.League.Player(id)
	for _, d := range domain.AllAttrs() {
		p.Attrs.Set(d.ID, c.Ceiling(id, d.ID))
	}
}

// floorAll puts every attribute of the player at its minimum.
func floorAll(c *offseason.Context, id domain.PlayerID) {
	p := c.League.Player(id)
	for _, d := range domain.AllAttrs() {
		p.Attrs.Set(d.ID, d.Min)
	}
}

// crossExample is the story's worked example on a 20-team fixture: the
// receiving team T14 (14th) can only gain through its catcher, and only
// T05's best hitter (its left fielder) has anything to give, in Running.
func crossExample(t *testing.T) (c *offseason.Context, catcher, lf domain.PlayerID) {
	t.Helper()
	c = offseasontest.Context(t, 41, 20)
	recv, src := domain.TeamID("T14"), domain.TeamID("T05")
	for _, tm := range c.League.Teams {
		for _, id := range tm.Roster {
			switch {
			case tm.ID == recv:
				capAll(c, id)
			case tm.FinalRank < 14:
				floorAll(c, id)
			}
		}
	}
	find := func(team domain.TeamID, pos domain.Position) domain.PlayerID {
		for _, s := range c.League.Team(team).Lineup {
			if s.Position == pos {
				return s.PlayerID
			}
		}
		t.Fatalf("no %s on %s", pos, team)
		return ""
	}
	catcher, lf = find(recv, domain.PosC), find(src, domain.PosLF)
	cp := c.League.Player(catcher)
	for a, v := range map[domain.AttrID][2]int{domain.Speed: {45, 40}, domain.BaseRunning: {60, 58}, domain.Stealing: {38, 35}} {
		cp.Attrs.Set(a, v[0])
		cp.Generated.Set(a, v[1])
	}
	lp := c.League.Player(lf)
	lp.Attrs.Set(domain.Speed, 70)
	lp.Attrs.Set(domain.BaseRunning, 55)
	lp.Attrs.Set(domain.Stealing, 50)
	// The left fielder is T05's best hitter.
	for i := range c.Stats.Players {
		if s := &c.Stats.Players[i]; s.TeamID == src {
			*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: src, AB: 1000, H: 200}
			if s.PlayerID == lf {
				s.H = 400
			}
		}
	}
	return c, catcher, lf
}

func TestTalentSubpoenaWorkedExample(t *testing.T) {
	c, catcher, lf := crossExample(t)
	before := c.League.Clone()
	changes := offseasontest.Apply(t, c, item(t, "talent_subpoena"), "T14")
	if len(changes) != 1 {
		t.Fatalf("changes %+v", changes)
	}
	ch := changes[0]
	cp := c.League.Player(catcher)
	if ch.PlayerID != catcher || ch.OtherTeamID != "T05" || ch.Targets.Group != "Running" ||
		cp.Attrs.Get(domain.Speed) != 55 || cp.Attrs.Get(domain.BaseRunning) != 60 || cp.Attrs.Get(domain.Stealing) != 50 {
		t.Errorf("change %+v; catcher Speed %d BaseRunning %d Stealing %d", ch, cp.Attrs.Get(domain.Speed),
			cp.Attrs.Get(domain.BaseRunning), cp.Attrs.Get(domain.Stealing))
	}
	if !reflect.DeepEqual(ch.After.Attrs, map[string]int{"Speed": 55, "Stealing": 50}) ||
		ch.After.Extra["otherPlayerId"] != string(lf) || ch.After.Extra["otherTeamId"] != "T05" || ch.After.Extra["group"] != "Running" {
		t.Errorf("ledger %+v %+v", ch.After.Attrs, ch.After.Extra)
	}
	if !reflect.DeepEqual(before.Player(lf), c.League.Player(lf)) {
		t.Error("the source changed")
	}
}

func TestHostileTakeoverWorkedExample(t *testing.T) {
	c, catcher, lf := crossExample(t)
	changes := offseasontest.Apply(t, c, item(t, "hostile_takeover"), "T14")
	if len(changes) != 2 {
		t.Fatalf("changes %+v", changes)
	}
	cp, lp := c.League.Player(catcher), c.League.Player(lf)
	if cp.Attrs.Get(domain.Speed) != 55 || cp.Attrs.Get(domain.Stealing) != 50 ||
		lp.Attrs.Get(domain.Speed) != 60 || lp.Attrs.Get(domain.BaseRunning) != 55 || lp.Attrs.Get(domain.Stealing) != 38 {
		t.Errorf("catcher %d/%d, left fielder %d/%d/%d", cp.Attrs.Get(domain.Speed), cp.Attrs.Get(domain.Stealing),
			lp.Attrs.Get(domain.Speed), lp.Attrs.Get(domain.BaseRunning), lp.Attrs.Get(domain.Stealing))
	}
	lost := changes[1]
	if lost.PlayerID != lf || lost.TeamID != "T05" || lost.OtherTeamID != "T14" ||
		!reflect.DeepEqual(lost.After.Attrs, map[string]int{"Speed": 60, "Stealing": 38}) {
		t.Errorf("the source's row %+v", lost)
	}

	// In the Reveal: both rows in the receiver's block, the source's on T05.
	c, _, _ = crossExample(t)
	var cands []offseason.TeamCandidates
	for _, tm := range c.League.Teams {
		cands = append(cands, offseason.TeamCandidates{TeamID: tm.ID, Candidates: []offseason.Candidate{{Slot: 1, ItemID: "hostile_takeover"}}})
	}
	res, err := offseason.Reveal(c, repoRegistry(t), cands, offseason.Steps{})
	if err != nil {
		t.Fatal(err)
	}
	var block []offseason.Change
	for _, ch := range res.Changes {
		if ch.RevealOrder == 7 { // T14 is 14th of 20: the 7th block
			block = append(block, ch)
		}
	}
	if len(block) != 2 || block[0].TeamID != "T14" || block[1].TeamID != "T05" || block[1].ItemID != "hostile_takeover" {
		t.Errorf("T14's block %+v", block)
	}
}

func TestCrossTeamEligibility(t *testing.T) {
	for _, id := range e195 {
		c := offseasontest.Context(t, 43, 6)
		if item(t, id).Eligible(c, "T01") || len(offseasontest.Apply(t, c, item(t, id), "T01")) != 0 {
			t.Errorf("%s: the champion is eligible", id)
		}
		// Better than every source in every group (or capped): not eligible.
		for _, p := range c.League.Team("T06").Roster {
			capAll(c, p)
		}
		for _, tm := range c.League.Teams[:5] {
			for _, p := range tm.Roster {
				floorAll(c, p)
			}
		}
		if item(t, id).Eligible(c, "T06") || len(offseasontest.Apply(t, c, item(t, id), "T06")) != 0 {
			t.Errorf("%s: eligible with nothing to gain", id)
		}
	}
}

// The search skips receivers and teams with nothing to give (the worked
// example only works through the catcher and T05), and the same seed
// gives the same result.
func TestCrossTeamSearchIsStable(t *testing.T) {
	var got []string
	for range 2 {
		c, catcher, lf := crossExample(t)
		tg, err := item(t, "talent_subpoena").ChooseTargets(c, "T14", offseasontest.Stream(c, "T14", "talent_subpoena"))
		if err != nil || tg.Players[0] != catcher || tg.Team != "T05" || tg.Others[0] != lf {
			t.Fatalf("targets %+v %v", tg, err)
		}
		b, _ := json.Marshal(tg)
		got = append(got, string(b))
	}
	if got[0] != got[1] {
		t.Error("two searches differ")
	}
}

// Over random leagues with random ranks: the source always finished
// above, nobody at or below the receiver changes, the receiver never
// loses, the subpoena changes nobody else and the takeover exactly one
// player, who loses what the receiver gains. No lore in the changes.
func TestCrossTeamProperties(t *testing.T) {
	n := 200
	if testing.Short() {
		n = 20
	}
	r := repoRegistry(t)
	applied := map[string]int{}
	for seed := range uint64(n) {
		for _, id := range e195 {
			c := offseasontest.Context(t, seed, 8)
			ranks := rand.New(rand.NewPCG(seed, 5)).Perm(8)
			for i, tm := range c.League.Teams {
				tm.FinalRank = ranks[i] + 1
			}
			recv := c.League.Teams[int(seed)%8]
			before := c.League.Clone()
			changes := offseasontest.Apply(t, c, item(t, id), recv.ID)
			if len(changes) == 0 {
				continue
			}
			applied[id]++
			src := c.League.Team(changes[0].OtherTeamID)
			if src == nil || src.FinalRank >= recv.FinalRank {
				t.Fatalf("seed %d %s: source team %v didn't finish above %s", seed, id, changes[0].OtherTeamID, recv.ID)
			}
			var others []domain.PlayerID
			for pid, p := range c.League.Players {
				b := before.Players[pid]
				if reflect.DeepEqual(p, b) {
					continue
				}
				if p.TeamID == recv.ID {
					continue // the harness checked: nothing down, nothing past the cap
				}
				if c.League.Team(p.TeamID).FinalRank >= recv.FinalRank {
					t.Fatalf("seed %d %s: %s at or below the receiver changed", seed, id, pid)
				}
				others = append(others, pid)
			}
			if id == "talent_subpoena" && len(others) != 0 || id == "hostile_takeover" && len(others) != 1 {
				t.Fatalf("seed %d %s: %d other players changed", seed, id, len(others))
			}
			if id == "hostile_takeover" {
				gain, loss := changes[0], changes[1]
				for k, a := range gain.After.Attrs {
					if d := a - gain.Before.Attrs[k]; loss.Before.Attrs[k]-loss.After.Attrs[k] != d {
						t.Fatalf("seed %d: %s gained %d, the source lost %d", seed, k, d, loss.Before.Attrs[k]-loss.After.Attrs[k])
					}
				}
				if len(loss.After.Attrs) != len(gain.After.Attrs) {
					t.Fatalf("seed %d: different attributes moved", seed)
				}
			}
			m, _ := r.Get(id)
			js, _ := json.Marshal(changes)
			if strings.Contains(string(js), m.Meta().Faction) || strings.Contains(string(js), m.Meta().Origin) {
				t.Fatalf("%s: lore in the changes", id)
			}
		}
	}
	for _, id := range e195 {
		if applied[id] == 0 {
			t.Errorf("%s never applied", id)
		}
	}
}
