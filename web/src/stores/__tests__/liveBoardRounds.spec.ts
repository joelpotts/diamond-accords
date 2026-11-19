import { describe, expect, it } from 'vitest'
import {
  AD_HOC_FINAL_TTL_MS,
  boardPhase,
  expireFinals,
  newBoardState,
  reduce,
} from '../liveBoardReducer'
import { gameView, play, summaryState, team } from '@/test/liveTiles'
import type { SlotInfo } from '@/types/liveSummary'

const slot = (...games: string[]): SlotInfo => ({
  gameDay: 2,
  startsAt: '2026-04-01T20:00:00Z',
  games: games.map((g) => ({ g, away: team('A'), home: team('H') })),
})

const scheduled = (g: string, i: number) => gameView(g, { scheduledAt: `2026-04-01T19:0${i}:00Z` })

describe('rounds', () => {
  it('a round ends, the slot is announced, and the next round clears the finals', () => {
    const b = newBoardState()
    expect(boardPhase(b)).toBe('idle')
    reduce(
      b,
      { kind: 'snapshot', data: { games: [scheduled('R1a', 1), scheduled('R1b', 2)], slot: null } },
      1,
    )
    expect(boardPhase(b)).toBe('live')
    reduce(b, { kind: 'play', data: play('R1a', 11) })
    reduce(b, { kind: 'game_end', data: play('R1a', 12, { t: 'game_end', imp: 3 }) }, 100)
    expect(boardPhase(b)).toBe('live') // R1b still going
    reduce(b, { kind: 'game_end', data: play('R1b', 11, { t: 'game_end', imp: 3 }) }, 200)
    expect(boardPhase(b)).toBe('between_rounds')
    expect([...b.tiles.values()].map((t) => [t.status, t.finalAt])).toEqual([
      ['final', 100],
      ['final', 200],
    ])

    reduce(b, { kind: 'slot', data: slot('R2a', 'R2b') })
    expect(b.nextSlot?.gameDay).toBe(2)

    reduce(b, {
      kind: 'game_start',
      data: { ...play('R2a', 1, { t: 'game_start' }), scheduledAt: '2026-04-01T20:00:00Z' },
    })
    expect([...b.tiles.keys()]).toEqual(['R2a'])
    expect(b.order).toEqual(['R2a'])
    expect(b.nextSlot).toBeNull()
    expect(boardPhase(b)).toBe('live')
    // The second game of the round leaves the first alone.
    reduce(b, { kind: 'game_start', data: play('R2b', 1, { t: 'game_start' }) })
    expect([...b.tiles.keys()].sort()).toEqual(['R2a', 'R2b'])
  })

  it("an exhibition starting while others are live doesn't clear their finals", () => {
    const b = newBoardState()
    reduce(b, { kind: 'snapshot', data: { games: [gameView('X1'), gameView('X2')], slot: null } })
    reduce(b, { kind: 'game_end', data: play('X1', 11, { t: 'game_end' }) })
    reduce(b, { kind: 'game_start', data: play('X3', 1, { t: 'game_start' }) })
    expect([...b.tiles.keys()].sort()).toEqual(['X1', 'X2', 'X3'])
  })

  it('with nothing live, any new game clears the finals', () => {
    const b = newBoardState()
    reduce(b, {
      kind: 'snapshot',
      data: { games: [gameView('X1', { status: 'final' })], slot: null },
    })
    expect(boardPhase(b)).toBe('between_rounds')
    reduce(b, { kind: 'game_start', data: play('X2', 1, { t: 'game_start' }) })
    expect([...b.tiles.keys()]).toEqual(['X2'])
  })

  it('a slot alone is between rounds', () => {
    const b = newBoardState()
    reduce(b, { kind: 'slot', data: slot('N1') })
    expect(boardPhase(b)).toBe('between_rounds')
  })
})

describe('expireFinals', () => {
  it('drops ad-hoc finals after the TTL and keeps scheduled ones', () => {
    const b = newBoardState()
    reduce(
      b,
      {
        kind: 'snapshot',
        data: { games: [gameView('X1'), scheduled('S1', 1), gameView('X2')], slot: null },
      },
      0,
    )
    reduce(b, { kind: 'game_end', data: play('X1', 11, { t: 'game_end' }) }, 1000)
    reduce(b, { kind: 'game_end', data: play('S1', 11, { t: 'game_end' }) }, 1000)
    expect(expireFinals(b, 1000 + AD_HOC_FINAL_TTL_MS - 1)).toBe(false)
    expect(expireFinals(b, 1000 + AD_HOC_FINAL_TTL_MS)).toBe(true)
    expect([...b.tiles.keys()].sort()).toEqual(['S1', 'X2'])
    expect(b.order).toEqual(['X2', 'S1'])
  })

  it('counts a final from a snapshot from when it arrived, and a reconnect keeps the time', () => {
    const b = newBoardState()
    reduce(
      b,
      { kind: 'snapshot', data: { games: [gameView('X1', { status: 'final' })], slot: null } },
      5000,
    )
    reduce(
      b,
      { kind: 'snapshot', data: { games: [gameView('X1', { status: 'final' })], slot: null } },
      9000,
    )
    expect(b.tiles.get('X1')!.finalAt).toBe(5000)
    expect(expireFinals(b, 5000 + AD_HOC_FINAL_TTL_MS)).toBe(true)
  })
})

describe('big play entries', () => {
  it('copy the teams and the score at the time', () => {
    const b = newBoardState()
    reduce(b, { kind: 'snapshot', data: { games: [gameView('G1')], slot: null } })
    reduce(b, {
      kind: 'play',
      data: play('G1', 11, { imp: 3, t: 'home_run', s: summaryState({ score: [4, 2] }) }),
    })
    reduce(b, { kind: 'play', data: play('G1', 12, { s: summaryState({ score: [9, 2] }) }) })
    expect(b.bigPlays[0]).toMatchObject({
      away: 'BCN',
      home: 'POR',
      score: [4, 2],
      inn: 6,
      half: 'T',
    })
  })
})
