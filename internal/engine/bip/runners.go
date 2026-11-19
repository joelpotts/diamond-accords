package bip

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/state"
)

// The runners (E2b.4, plan §6.4 steps 8–9): every runner decides whether to
// take a base from his own read of the race against the throw, and the
// fielder throws where he can get somebody. Nobody coaches the bases
// (README assumption 4): a decision reads the play, the outs and the base,
// never the score or the inning. Runners are decided lead runner first;
// none passes the runner ahead or stops short of a base he's forced to.
//
// The running stream's four draws are one read per runner (index = his
// base) and a spare for the batter; the fielding stream keeps the race's
// three.

// runnerView is a runner on the play.
type runnerView struct {
	base    int // 1-3
	id      domain.PlayerID
	br      float64 // BaseRunning
	perBase float64 // seconds base to base
	turn    float64 // seconds rounding a base
	roll    float64 // his read (running stream)
}

// timedMove is a runner move and when it happens: arriving, or the tag.
type timedMove struct {
	m state.RunnerMove
	t float64
}

// play collects a ball in play's moves (lead runner first) and throws.
type play struct {
	moves  []timedMove
	throws []engine.ThrowInfo
}

// add records a move; a runner who holds his base doesn't move.
func (p *play) add(m state.RunnerMove, t float64) {
	if m.From == m.To && !m.Out {
		return
	}
	p.moves = append(p.moves, timedMove{m, t})
}

// finish orders the moves for the rules core: lead runner first, which
// keeps bases free before anyone arrives. When a tag out (not a force, not
// the batter before first) is the play's third out, only the runs that
// crossed before it count, so everything else that happens after it is
// dropped: the inning is over (a timing play).
func (p *play) finish(outsBefore int) []state.RunnerMove {
	outs, cut := outsBefore, -1.0
	for _, tm := range p.moves {
		if tm.m.Out {
			outs++
			if outs == 3 && !tm.m.Force && (tm.m.From != 0 || tm.m.To != 1) {
				cut = tm.t
			}
		}
	}
	var out []state.RunnerMove
	var batter *state.RunnerMove
	for _, tm := range p.moves {
		switch {
		case cut >= 0 && tm.m.From == 0 && !tm.m.Out:
			b := tm.m
			batter = &b // last: after the third out it doesn't happen
		case cut >= 0 && !tm.m.Out && (tm.m.To != 4 || tm.t >= cut):
		default:
			out = append(out, tm.m)
		}
	}
	if batter != nil {
		out = append(out, *batter)
	}
	return out
}

// runners are the runners on base, lead runner first. Base to base by
// Speed, the turns by BaseRunning.
func (rc *race) runners(rolls [4]float64) []runnerView {
	var out []runnerView
	for b := 3; b >= 1; b-- {
		id := rc.v.Bases[b-1]
		if id == "" {
			continue
		}
		speed, br := rc.v.Players.Eff(id, domain.Speed), rc.v.Players.Eff(id, domain.BaseRunning)
		out = append(out, runnerView{
			base: b, id: id, br: br, roll: rolls[b],
			perBase: rc.run.BaseS * (1 - float64(rc.run.SpeedK*(speed-50))/50),
			turn:    rc.run.TurnS * (1 - float64(rc.run.TurnK*(br-50))/50),
		})
	}
	return out
}

// throwTime is fielder i's throw from p to a base: getting rid of it, the
// flight, and the cutoff man on a long one.
func (rc *race) throwTime(i int, p Point, base int) (float64, bool) {
	d := p.dist(baseOf[base])
	t := rc.transfer(i) + d/rc.throwSpeed(i)
	if d > rc.run.RelayFt {
		return t + rc.run.RelayS, true
	}
	return t, false
}

// readThrow is the throw a runner expects from fielder i at p to a base:
// from that spot, by an arm he reads only partly (armRead: 0 an average
// arm, 1 the real one). So a strong arm catches some who test it
// (outfield assists) and a weak one lets them take more.
func (rc *race) readThrow(i int, p Point, base int) float64 {
	d := p.dist(baseOf[base])
	tr := rc.c.Transfer.Base
	if isOutfield(rc.def[i].Pos) {
		tr = rc.c.OutfieldTransfer.Base
	}
	avg := tr + d/rc.c.Throw.Base
	actual, _ := rc.throwTime(i, p, base)
	if d > rc.run.RelayFt {
		avg += rc.run.RelayS
	}
	return avg + float64(rc.run.ArmRead*(actual-avg))
}

// goMargin is how much a runner wants to read before going to base, by
// the outs. No score, no inning: nobody coaches the bases.
func (rc *race) goMargin(base, outs int) float64 {
	o := min(max(outs, 0), 2)
	switch base {
	case 2:
		return rc.run.GoSecond[o]
	case 3:
		return rc.run.GoThird[o]
	}
	return rc.run.GoHome[o]
}

// decide: the runner reads margin (the throw's arrival minus his) with an
// error that shrinks as his BaseRunning rises, and goes when he reads more
// than he wants for that base with these outs.
func (rc *race) decide(r runnerView, margin float64, base, outs int) bool {
	sd := rc.run.ReadSD[0] + float64((rc.run.ReadSD[1]-rc.run.ReadSD[0])*(prob.Clamp(r.br, 1, 100)-1))/99
	read := margin + float64(sd*prob.NormalQuantile(prob.Clamp(r.roll, 1e-6, 1-1e-6)))
	return read > rc.goMargin(base, outs)
}

// arrive is when a runner starting at start from his base reaches base.
func (rc *race) arrive(r runnerView, start float64, base int) float64 {
	n := float64(base - r.base)
	return start + float64(r.perBase*n) + r.turn*math.Max(n-1, 0)
}

// throwAt records a throw by fielder i from p at time t at a runner going
// to base, arriving at arr. A tag play adds the tag. It returns whether he
// was out and when.
func (rc *race) throwAt(pl *play, i int, p Point, t float64, r domain.PlayerID, base int, arr float64, tag bool) (bool, float64) {
	tt, relay := rc.throwTime(i, p, base)
	ball := t + tt
	if tag {
		ball += rc.run.TagS
	}
	out := ball < arr
	info := engine.ThrowInfo{FielderID: rc.def[i].ID, ReceiverID: rc.def[index(coverer(base, rc.def[i].Pos))].ID, ToBase: base,
		RunnerID: r, Out: out, Relay: relay, Assist: out && isOutfield(rc.def[i].Pos)}
	if math.Abs(arr-ball) < rc.c.CloseMargin {
		info.Margin = events.MarginClosePlay
		if base == 4 {
			info.Margin = events.MarginClosePlayAtPlate
		}
	}
	pl.throws = append(pl.throws, info)
	return out, ball
}

// hitRunners: the batter has a hit to batterTo (decided by the race's time
// budget), the ball in fielder i's hand at p at time t. Runners take what
// they read they can; the fielder throws at the lead runner going for an
// extra base.
func (rc *race) hitRunners(pl *play, rs []runnerView, batterTo int, i int, p Point, t float64, air bool, hang float64) {
	outs := rc.v.Outs
	// The least each runner must take: one base ahead of whoever is forced
	// behind him.
	var least [4]int
	trail := batterTo
	for b := 1; b <= 3; b++ {
		if rc.v.Bases[b-1] == "" {
			continue
		}
		least[b] = b
		if trail >= b {
			least[b] = min(trail+1, 4)
		}
		trail = least[b]
	}
	limit := 4
	type plan struct {
		r     runnerView
		to    int
		arr   float64
		extra bool
	}
	var plans []plan
	for _, r := range rs {
		start := rc.run.JumpS
		if air && outs < 2 { // part way until it lands
			start = math.Max(start, hang-r.perBase/2)
		}
		to := min(least[r.base], limit)
		for next := to + 1; next <= limit; next++ {
			tt := rc.readThrow(i, p, next)
			if !rc.decide(r, t+tt-rc.arrive(r, start, next), next, outs) {
				break
			}
			to = next
		}
		plans = append(plans, plan{r, to, rc.arrive(r, start, to), to > least[r.base]})
		if to < 4 { // home holds anyone
			limit = to - 1
		}
	}
	// The throw: at the lead runner taking an extra base.
	thrown := -1
	for k, pn := range plans {
		if pn.extra {
			thrown = k
			break
		}
	}
	for k, pn := range plans {
		if k == thrown {
			out, at := rc.throwAt(pl, i, p, t, pn.r.id, pn.to, pn.arr, true)
			if out {
				pl.add(state.RunnerMove{From: pn.r.base, To: pn.to, Out: true}, at)
				continue
			}
		}
		pl.add(state.RunnerMove{From: pn.r.base, To: pn.to}, pn.arr)
	}
	pl.add(state.RunnerMove{From: 0, To: batterTo}, rc.homeToFirst()+rc.c.BaseS*float64(batterTo-1))
}

// coverer is who takes the throw at base on a force: the shortstop at
// second on balls to the right side, else the second baseman; the third
// baseman at third (the shortstop if he made the play); the catcher home.
func coverer(base int, fielder domain.Position) domain.Position {
	switch base {
	case 2:
		return pivotFor(fielder)
	case 3:
		if fielder == domain.Pos3B {
			return domain.PosSS
		}
		return domain.Pos3B
	case 4:
		return domain.PosC
	}
	return domain.Pos1B
}

// index is the race index of the fielder at pos.
func index(pos domain.Position) int {
	for i, p := range fieldOrder {
		if p == pos {
			return i
		}
	}
	return 0
}

// groundRunners: a grounder fielded cleanly by fielder i at p at time t.
// Forced runners run; the others go if they read it. The fielder takes the
// lead runner when his throw beats him by leadRunnerMargin, then the
// pivot turns two if he can; otherwise the sure out at first (the race's
// throw), or nobody when the batter beats it.
func (rc *race) groundRunners(pl *play, rs []runnerView, res FieldingResult, out *engine.PlayOutcome) {
	outs := rc.v.Outs
	i, p, t := res.Fielder, res.At, res.Time
	var forced [4]bool
	forced[1] = rc.v.Bases[0] != ""
	forced[2] = forced[1] && rc.v.Bases[1] != ""
	forced[3] = forced[2] && rc.v.Bases[2] != ""
	start := rc.run.GroundJumpS // reading it off the bat
	if outs == 2 {
		start = rc.run.JumpS // running on contact
	}
	type plan struct {
		r   runnerView
		to  int
		arr float64
	}
	var plans []plan
	free := 4 // the lowest base a runner ahead holds
	for _, r := range rs {
		to := r.base
		next := r.base + 1
		switch {
		case forced[r.base]:
			to = next
		case next < free || next == 4:
			tt := rc.readThrow(i, p, next)
			if rc.decide(r, t+tt-rc.arrive(r, start, next), next, outs) {
				to = next
			}
		}
		plans = append(plans, plan{r, to, rc.arrive(r, start, to)})
		free = to
		if to == 4 {
			free = 5 // home holds anyone
		}
	}

	pos := rc.def[i].Pos
	first := rc.def[index(domain.Pos1B)].ID
	batterArr := rc.homeToFirst()
	lead := -1 // the runner the fielder goes after
	for k, pn := range plans {
		if pn.to == pn.r.base {
			continue
		}
		tt, _ := rc.throwTime(i, p, pn.to)
		ball := t + tt
		if !forced[pn.r.base] {
			ball += rc.run.TagS
		}
		if pn.arr-ball > rc.run.LeadRunnerMargin {
			lead = k // the lead-most runner he can get
			break
		}
	}

	switch {
	case lead >= 0:
		pn := plans[lead]
		isForce := forced[pn.r.base]
		_, at := rc.throwAt(pl, i, p, t, pn.r.id, pn.to, pn.arr, !isForce)
		cov := coverer(pn.to, pos)
		dp := false
		if isForce && outs < 2 {
			// The pivot: the coverer's turn and throw to first.
			c := index(cov)
			turn := math.Max(0.2, rc.run.PivotS.Base-float64(rc.run.PivotS.K*(rc.eff(c, domain.Hands)-50))/50)
			relay := at + turn + baseOf[pn.to].dist(firstBase)/rc.throwSpeed(c)
			dp = relay < batterArr
			info := engine.ThrowInfo{FielderID: rc.def[c].ID, ReceiverID: first, ToBase: 1, RunnerID: rc.v.BatterID, Out: dp}
			if math.Abs(batterArr-relay) < rc.c.CloseMargin {
				info.Margin = events.MarginClosePlay
			}
			pl.throws = append(pl.throws, info)
		}
		for k, q := range plans {
			if k == lead {
				pl.add(state.RunnerMove{From: q.r.base, To: q.to, Out: true, Force: isForce}, at)
				continue
			}
			pl.add(state.RunnerMove{From: q.r.base, To: q.to}, q.arr)
		}
		out.Result = engine.ResultOut
		switch {
		case dp:
			pl.add(state.RunnerMove{From: 0, To: 1, Out: true}, batterArr)
			out.OutKind, out.FielderIDs = events.OutDP, []domain.PlayerID{rc.def[i].ID, rc.def[index(cov)].ID, first}
		case isForce:
			pl.add(state.RunnerMove{From: 0, To: 1}, batterArr)
			out.OutKind, out.FielderIDs = events.OutForce, []domain.PlayerID{rc.def[i].ID, rc.def[index(cov)].ID}
		default:
			pl.add(state.RunnerMove{From: 0, To: 1}, batterArr)
			out.OutKind, out.FielderIDs = events.OutTag, []domain.PlayerID{rc.def[i].ID, rc.def[index(cov)].ID}
		}
	case res.BatterOut:
		for _, q := range plans {
			pl.add(state.RunnerMove{From: q.r.base, To: q.to}, q.arr)
		}
		pl.add(state.RunnerMove{From: 0, To: 1, Out: true}, batterArr)
		if res.Close {
			pl.throws = append(pl.throws, engine.ThrowInfo{FielderID: rc.def[i].ID, ReceiverID: first, ToBase: 1, RunnerID: rc.v.BatterID, Out: true,
				Margin: events.MarginClosePlay})
		}
		out.Result, out.OutKind, out.FielderIDs = engine.ResultOut, events.OutGround, []domain.PlayerID{rc.def[i].ID}
		if rc.def[i].ID != first {
			out.FielderIDs = append(out.FielderIDs, first)
		}
	default: // he beat the throw: an infield single
		for _, q := range plans {
			pl.add(state.RunnerMove{From: q.r.base, To: q.to}, q.arr)
		}
		pl.add(state.RunnerMove{From: 0, To: 1}, batterArr)
		if res.Close {
			pl.throws = append(pl.throws, engine.ThrowInfo{FielderID: rc.def[i].ID, ReceiverID: first, ToBase: 1, RunnerID: rc.v.BatterID,
				Margin: events.MarginClosePlay})
		}
		out.Result = engine.ResultSingle
	}
}

// catchRunners: a ball caught by fielder i at p at time t. With fewer than
// two outs after it, a liner an infielder caught (or a popped-up bunt,
// E2b.6: the runners broke) may double a runner off his base; otherwise runners may tag up and race the throw. It reports a
// sacrifice fly: a run scored from third on a caught fly.
func (rc *race) catchRunners(pl *play, rs []runnerView, res FieldingResult, hit events.HitType, bunt bool) (sac bool) {
	i, p, t := res.Fielder, res.At, res.Time
	pl.add(state.RunnerMove{From: 0, To: 1, Out: true}, t)
	outs := rc.v.Outs + 1
	if outs >= 3 || len(rs) == 0 {
		return false
	}
	if (hit == events.LineDrive || bunt) && !isOutfield(rc.def[i].Pos) {
		// Off with the pitch on a liner or a bunt: back to the base.
		// Back to the base: the throw there against the runner's return.
		r := rs[0]
		back := t + rc.run.ReturnS*(1+float64(0.5*(50-prob.Clamp(r.br, 1, 100)))/50)
		if bunt {
			back += 0.4 * r.perBase // he broke with the pitch: well off the base
		}
		tt, _ := rc.throwTime(i, p, r.base)
		if t+tt < back {
			rc.throwAt(pl, i, p, t, r.id, r.base, back, false)
			pl.add(state.RunnerMove{From: r.base, To: r.base, Out: true}, t+tt)
			return false
		}
		return false
	}
	if hit == events.PopUp {
		return false
	}
	type plan struct {
		r   runnerView
		to  int
		arr float64
	}
	var plans []plan
	free := 4
	for _, r := range rs {
		to, next := r.base, r.base+1
		start := t + rc.run.TagUpS
		if next < free || next == 4 {
			tt := rc.readThrow(i, p, next)
			if rc.decide(r, t+tt-rc.arrive(r, start, next), next, outs) {
				to = next
			}
		}
		plans = append(plans, plan{r, to, rc.arrive(r, start, to)})
		free = to
		if to == 4 {
			free = 5
		}
	}
	thrown := false
	for _, pn := range plans {
		if pn.to == pn.r.base {
			continue
		}
		if !thrown { // at the lead runner tagging
			thrown = true
			if out, at := rc.throwAt(pl, i, p, t, pn.r.id, pn.to, pn.arr, true); out {
				pl.add(state.RunnerMove{From: pn.r.base, To: pn.to, Out: true}, at)
				continue
			}
		}
		pl.add(state.RunnerMove{From: pn.r.base, To: pn.to}, pn.arr)
		if pn.r.base == 3 && pn.to == 4 && hit == events.FlyBall {
			sac = true
		}
	}
	return sac
}
