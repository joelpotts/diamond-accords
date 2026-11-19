import { describe, expect, it } from 'vitest'
import { fromEnvelopeState, fromSummaryState } from '../stateAdapters'
import type { StateSnapshot } from '@/types/events'
import type { LiveSummaryState } from '@/types/liveSummary'

export const envelopeState: StateSnapshot = {
  inning: 6,
  half: 'top',
  outs: 1,
  balls: 1,
  strikes: 2,
  bases: ['p_1', null, 'p_3'],
  score: { away: 3, home: 2 },
  batterId: 'p_9',
  pitcherId: 'p_20',
  pitchCount: 78,
}

export const summaryState: LiveSummaryState = {
  inn: 6,
  half: 'T',
  b: 1,
  st: 2,
  o: 1,
  bases: [1, 0, 1],
  score: [3, 2],
  bat: 'Rivera',
  pit: 'Okafor',
  pc: 78,
}

describe('state adapters', () => {
  it('give the same situation from either shape', () => {
    const want = {
      inning: 6,
      half: 'top',
      balls: 1,
      strikes: 2,
      outs: 1,
      score: { away: 3, home: 2 },
      bases: [true, false, true],
    }
    expect(fromEnvelopeState(envelopeState)).toEqual(want)
    expect(fromSummaryState(summaryState)).toEqual(want)
  })

  it('maps the bottom half and the score order', () => {
    expect(fromSummaryState({ ...summaryState, half: 'B', score: [0, 7] })).toMatchObject({
      half: 'bottom',
      score: { away: 0, home: 7 },
    })
  })
})
