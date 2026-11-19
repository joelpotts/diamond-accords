package bip

import (
	"fmt"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
)

var _ engine.OutcomeReplacer = (*TableResolver)(nil)

// ReplaceOutcome rebuilds a play for an outcome override (E8.4): the batter's
// result becomes to, and the runner moves, fielders and out kind follow from
// the same advancement rules as a normal play.
//
//   - to "out": the batter is out the way the ball was hit. A fly ball, line
//     drive or pop-up is caught and runners hold; a grounder is a throw-out at
//     first with forced runners moving up (no double play). No draws.
//   - to "single" or "double": runners advance by the table's rules. They
//     take the running stream's four rolls, as a normal play would.
//   - to "triple": the bases clear, the batter ending on third. No draws.
func (r *TableResolver) ReplaceOutcome(v engine.PlayView, cur engine.PlayOutcome, to string, fielder domain.PlayerID, streams engine.Streams) (engine.PlayOutcome, error) {
	out := cur
	out.Fielding, out.Throws = nil, nil
	out.SacFly, out.SacBunt, out.InfieldFly = false, false, false
	out.OutKind, out.ErrorKind, out.OverFenceFt = "", "", 0

	s := situation{outs: v.Outs}
	for i, id := range v.Bases {
		if id != "" {
			s.on[i] = true
			s.speed[i] = (v.Players.Eff(id, domain.Speed)+v.Players.Eff(id, domain.BaseRunning))/2 - 50
		}
	}
	zone := cur.BattedBall.Zone
	gapOrLine := strings.HasSuffix(zone, "_gap") || strings.HasSuffix(zone, "_line") || strings.HasSuffix(zone, "_hole") || zone == "up_the_middle"
	rolls := func() [4]float64 {
		rs := streams.Stream(rng.Running)
		return [4]float64{rs.Float64(), rs.Float64(), rs.Float64(), rs.Float64()}
	}

	switch to {
	case "single":
		out.Result, out.Moves = engine.ResultSingle, singleMoves(r.c, s, gapOrLine, rolls())
		out.FielderIDs = firstFielder(cur.FielderIDs)
	case "double":
		out.Result, out.Moves = engine.ResultDouble, doubleMoves(r.c, s, gapOrLine, rolls())
		out.FielderIDs = firstFielder(cur.FielderIDs)
	case "triple":
		out.Result, out.Moves = engine.ResultTriple, clearBases(s, 3)
		out.FielderIDs = firstFielder(cur.FielderIDs)
	case "out":
		if fielder == "" {
			return cur, fmt.Errorf("bip: override to out without a fielder")
		}
		out.Result = engine.ResultOut
		fi := &engine.FieldingInfo{FielderID: fielder}
		switch cur.BattedBall.HitType {
		case events.GroundBall:
			out.OutKind, out.FielderIDs = events.OutGround, []domain.PlayerID{fielder}
			if first := v.Defense[domain.Pos1B]; first != fielder {
				out.FielderIDs = append(out.FielderIDs, first)
			}
			out.Moves = append(forcedAhead(s), state.RunnerMove{From: 0, To: 1, Out: true})
		default:
			out.OutKind = events.OutFly
			switch cur.BattedBall.HitType {
			case events.LineDrive:
				out.OutKind = events.OutLine
			case events.PopUp:
				out.OutKind = events.OutPop
			}
			out.FielderIDs = []domain.PlayerID{fielder}
			out.Moves = []state.RunnerMove{{From: 0, To: 1, Out: true}}
			// A catch that took a dive: the moment the override is for.
			fi.Caught, fi.DiverID, fi.DiveMade = true, fielder, true
		}
		out.Fielding = fi
	default:
		return cur, fmt.Errorf("bip: override to %q", to)
	}
	return out, nil
}

func firstFielder(ids []domain.PlayerID) []domain.PlayerID {
	if len(ids) == 0 {
		return nil
	}
	return []domain.PlayerID{ids[0]}
}
