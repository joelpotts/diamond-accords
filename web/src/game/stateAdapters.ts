// The two state shapes the frontend receives, converted to one Situation:
// the Live stream's compact summary (`half: 'T'`, `score: [away, home]`) and
// the full envelope's state (`half: 'top'`, `score: {away, home}`).

import type { StateSnapshot } from '@/types/events'
import type { LiveSummaryState } from '@/types/liveSummary'
import type { Situation } from '@/types/game'

export function fromSummaryState(s: LiveSummaryState): Situation {
  return {
    inning: s.inn,
    half: s.half === 'T' ? 'top' : 'bottom',
    balls: s.b,
    strikes: s.st,
    outs: s.o,
    score: { away: s.score[0], home: s.score[1] },
    bases: [s.bases[0] === 1, s.bases[1] === 1, s.bases[2] === 1],
  }
}

export function fromEnvelopeState(s: StateSnapshot): Situation {
  return {
    inning: s.inning,
    half: s.half,
    balls: s.balls,
    strikes: s.strikes,
    outs: s.outs,
    score: { away: s.score.away, home: s.score.home },
    bases: [s.bases[0] !== null, s.bases[1] !== null, s.bases[2] !== null],
  }
}
