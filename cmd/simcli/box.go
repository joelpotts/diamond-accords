package main

// A minimal box score computed from the event stream, for simcli only.
// E6.3's stats.FromEvents replaces it (and this file is deleted then): no
// earned runs, decisions or fielding lines here.

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/narration"
)

type battingLine struct {
	id                                  domain.PlayerID
	pos                                 domain.Position
	ab, r, h, doubles, triples, hr, rbi int
	bb, so, hbp                         int
}

type pitchingLine struct {
	id                                   domain.PlayerID
	outs, h, r, bb, so, hr, hbp, pitches int
}

type boxScore struct {
	dir      narration.Directory
	abbrev   [2]string
	runs     [2][]int // per inning
	hits     [2]int
	errors   [2]int
	batting  [2][]*battingLine
	byID     map[domain.PlayerID]*battingLine
	pitching [2]*pitchingLine
	lastOuts int
	final    *events.GameEnd
}

func newBoxScore(away, home engine.TeamSnapshot, dir narration.Directory) *boxScore {
	b := &boxScore{dir: dir, byID: map[domain.PlayerID]*battingLine{}}
	for side, ts := range []engine.TeamSnapshot{away, home} {
		b.abbrev[side] = ts.Team.Abbrev
		for _, slot := range ts.Lineup() {
			l := &battingLine{id: slot.PlayerID, pos: slot.Position}
			b.batting[side] = append(b.batting[side], l)
			b.byID[slot.PlayerID] = l
		}
		b.pitching[side] = &pitchingLine{id: ts.Pitcher()}
	}
	return b
}

func sides(s events.StateSnapshot) (batting, fielding int) {
	if s.Half == events.Bottom {
		return 1, 0
	}
	return 0, 1
}

func (b *boxScore) observe(ev events.Event) {
	bat, fld := sides(ev.State)
	pit := b.pitching[fld]

	// Outs recorded, from the state: covers strikeouts, force outs, double
	// plays and doubled-off runners alike.
	if _, ok := ev.Payload.(events.InningStart); ok {
		b.lastOuts = 0
		b.runs[bat] = append(b.runs[bat], 0)
	}
	if ev.State.Outs > b.lastOuts {
		pit.outs += ev.State.Outs - b.lastOuts
		b.lastOuts = ev.State.Outs
	}

	switch p := ev.Payload.(type) {
	case events.Pitch:
		pit.pitches++
	case events.Strikeout:
		l := b.byID[p.BatterID]
		l.ab++
		l.so++
		pit.so++
	case events.Walk:
		b.byID[p.BatterID].bb++
		pit.bb++
	case events.HitByPitch:
		b.byID[p.BatterID].hbp++
		pit.hbp++
	case events.Hit:
		l := b.byID[p.BatterID]
		l.ab++
		l.h++
		switch p.Kind {
		case events.Double:
			l.doubles++
		case events.Triple:
			l.triples++
		}
		pit.h++
		b.hits[bat]++
	case events.HomeRun:
		l := b.byID[p.BatterID]
		l.ab++
		l.h++
		l.hr++
		pit.h++
		pit.hr++
		b.hits[bat]++
	case events.Out:
		b.byID[p.BatterID].ab++
	case events.Error:
		b.errors[fld]++
		if l, ok := b.byID[ev.State.BatterID]; ok {
			l.ab++ // reached on error
		}
	case events.RunScored:
		b.byID[p.RunnerID].r++
		if p.BatterID != "" {
			b.byID[p.BatterID].rbi++
		}
		pit.r++
		b.runs[bat][len(b.runs[bat])-1]++
	case events.GameEnd:
		b.final = &p
	}
}

func (b *boxScore) name(id domain.PlayerID) string {
	if p := b.dir.Person(id); p != nil {
		return p.First[:1] + ". " + p.Last
	}
	return string(id)
}

func (b *boxScore) write(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	innings := max(len(b.runs[0]), len(b.runs[1]))

	// Line score. A home half that wasn't played shows X.
	var head strings.Builder
	head.WriteString("\t")
	for i := range innings {
		fmt.Fprintf(&head, "%d\t", i+1)
	}
	head.WriteString(" R\tH\tE\t\n")
	fmt.Fprint(tw, head.String())
	for side := range 2 {
		fmt.Fprintf(tw, "%s\t", b.abbrev[side])
		total := 0
		for i := range innings {
			if i < len(b.runs[side]) {
				fmt.Fprintf(tw, "%d\t", b.runs[side][i])
				total += b.runs[side][i]
			} else {
				fmt.Fprint(tw, "X\t")
			}
		}
		fmt.Fprintf(tw, " %d\t%d\t%d\t\n", total, b.hits[side], b.errors[side])
	}
	fmt.Fprintln(tw)

	for side := range 2 {
		fmt.Fprintf(tw, "%s batting\tPOS\tAB\tR\tH\t2B\t3B\tHR\tRBI\tBB\tSO\tHBP\t\n", b.abbrev[side])
		for _, l := range b.batting[side] {
			fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", b.name(l.id), l.pos,
				l.ab, l.r, l.h, l.doubles, l.triples, l.hr, l.rbi, l.bb, l.so, l.hbp)
		}
		fmt.Fprintln(tw)
	}

	fmt.Fprintf(tw, "Pitching\tIP\tH\tR\tBB\tSO\tHR\tHBP\tPitches\t\n")
	for side := range 2 {
		p := b.pitching[side]
		fmt.Fprintf(tw, "%s (%s)\t%d.%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", b.name(p.id), b.abbrev[side],
			p.outs/3, p.outs%3, p.h, p.r, p.bb, p.so, p.hr, p.hbp, p.pitches)
	}
	return tw.Flush()
}
