// Live Board fixtures for tests.

import type { LiveGameView, LiveSummary, LiveSummaryState, TeamInfo } from '@/types/liveSummary'

export const team = (abbrev: string, color = '#002D72'): TeamInfo => ({
  id: `t_${abbrev}`,
  abbrev,
  colors: [color, '#ffffff'],
})

export function summaryState(over: Partial<LiveSummaryState> = {}): LiveSummaryState {
  return {
    inn: 6,
    half: 'T',
    b: 1,
    st: 2,
    o: 1,
    bases: [1, 0, 0],
    score: [3, 2],
    bat: 'Rivera',
    pit: 'Okafor',
    pc: 78,
    ...over,
  }
}

export function gameView(g: string, over: Partial<LiveGameView> = {}): LiveGameView {
  return {
    g,
    status: 'live',
    away: team('BCN'),
    home: team('POR', '#FFC72C'),
    s: summaryState(),
    lastSeq: 10,
    lines: ['Older line.', 'Rivera lines one into the gap!\nThe crowd roars.'],
    ...over,
  }
}

export function play(g: string, seq: number, over: Partial<LiveSummary> = {}): LiveSummary {
  return {
    g,
    seq,
    t: 'pitch',
    imp: 0,
    txt: `${g} pitch ${seq}`,
    s: summaryState({ b: seq % 4 }),
    ...over,
  }
}
