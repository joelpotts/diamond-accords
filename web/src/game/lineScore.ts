// The line score (E7.6): runs per inning and R/H/E, seeded from the REST
// game (GET /games/{id}) and kept current from the game's events: runs are
// the change in score within a half-inning, so runs on any play (a wild
// pitch, a steal of home) count without special cases.

import type { EngineEvent, StateSnapshot } from '@/types/events'
import type { GameDTO } from '@/types/api'

export interface TeamRHE {
  r: number
  h: number
  e: number
}

export interface LineScoreModel {
  /** runs per inning played, away then home */
  innings: { away: number[]; home: number[] }
  totals: { away: TeamRHE; home: TeamRHE }
}

export function emptyLineScore(): LineScoreModel {
  return {
    innings: { away: [], home: [] },
    totals: { away: { r: 0, h: 0, e: 0 }, home: { r: 0, h: 0, e: 0 } },
  }
}

export function cloneLineScore(m: LineScoreModel): LineScoreModel {
  return {
    innings: { away: [...m.innings.away], home: [...m.innings.home] },
    totals: { away: { ...m.totals.away }, home: { ...m.totals.home } },
  }
}

/** fromApi seeds the model from a game's REST response. */
export function fromApi(g: GameDTO): LineScoreModel {
  const m = emptyLineScore()
  m.innings.away = [...g.lineScore.away]
  m.innings.home = [...g.lineScore.home]
  if (g.rhe) m.totals = { away: { ...g.rhe.away }, home: { ...g.rhe.home } }
  return m
}

/**
 * applyEvent adds one event to the model (in place). prev is the state
 * before it: the previous event's, or the REST response's for the first.
 */
export function applyEvent(m: LineScoreModel, ev: EngineEvent, prev: StateSnapshot | null): void {
  const { inning, half } = ev.simTime
  const batting = half === 'top' ? 'away' : 'home'
  const fielding = batting === 'away' ? 'home' : 'away'
  if (ev.type !== 'game_start' && ev.type !== 'lineups_announced') {
    const row = m.innings[batting]
    while (row.length < inning) row.push(0) // the half is being played
  }
  for (const side of ['away', 'home'] as const) {
    const d = ev.state.score[side] - (prev?.score[side] ?? 0)
    if (d > 0) {
      const row = m.innings[side]
      while (row.length < inning) row.push(0)
      row[inning - 1]! += d
      m.totals[side].r += d
    }
  }
  if (ev.type === 'hit' || ev.type === 'home_run') m.totals[batting].h++
  if (ev.type === 'error') m.totals[fielding].e++
}

/** seedFromEvents builds the model from a whole game's events (replay). */
export function seedFromEvents(events: readonly EngineEvent[]): LineScoreModel {
  const m = emptyLineScore()
  let prev: StateSnapshot | null = null
  for (const ev of events) {
    applyEvent(m, ev, prev)
    prev = ev.state
  }
  return m
}
