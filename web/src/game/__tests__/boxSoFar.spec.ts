// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { boxSoFar } from '../boxSoFar'
import { fixtureBox, fixtureEvents } from './fixture'
import type { GameDTO, LineupPlayerDTO } from '@/types/api'

// The recorded game's lineups as GET /games/{id} has them.
const lu = fixtureEvents[1]!.payload as unknown as Record<
  'away' | 'home',
  { entries: { playerId: string; displayName: string; shortName: string; position: string }[] }
>
const lineup = (side: 'away' | 'home'): LineupPlayerDTO[] =>
  lu[side].entries.map((e, i) => ({
    player: { id: e.playerId, firstName: 'A', lastName: e.shortName, displayName: e.displayName },
    order: i + 1,
    pos: e.position,
    bats: 'R',
    throws: 'R',
    ratings: null,
  }))
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#000', '#fff'] as [string, string],
})
const game = {
  id: 'FIXTURE-1',
  away: team('t_1', 'AWY'),
  home: team('t_2', 'HOM'),
  decisions: { w: { id: 'p_1', firstName: 'A', lastName: 'W', displayName: 'A W' } },
  lineups: { away: lineup('away'), home: lineup('home') },
} as unknown as GameDTO

describe('boxSoFar', () => {
  it('is the server box score at the end of the game', () => {
    const b = boxSoFar(fixtureEvents, game)!
    expect(b.partial).toBe(false)
    expect(b.decisions?.w?.id).toBe('p_1')
    const sides = [b.teams.away, b.teams.home]
    fixtureBox.batting.forEach((lines, i) => {
      for (const want of lines) {
        const got = sides[i]!.batting.find((l) => l.player.id === want.playerId)!
        for (const k of ['ab', 'r', 'h', 'd2b', 'hr', 'rbi', 'bb', 'so', 'sb'] as const)
          expect([want.playerId, k, got[k]]).toEqual([want.playerId, k, Number(want[k])])
      }
    })
    for (const want of fixtureBox.pitching) {
      const got = sides.flatMap((s) => s.pitching).find((p) => p.player.id === want.playerId)!
      expect({ ip: got.ip, h: got.h, r: got.r, er: got.er, bb: got.bb, so: got.so }).toEqual({
        ip: `${Math.floor(Number(want.outs) / 3)}.${Number(want.outs) % 3}`,
        h: want.h,
        r: want.r,
        er: want.er,
        bb: want.bb,
        so: want.so,
      })
    }
    expect(b.teams.away.totals.r).toBe(fixtureBox.totals[0]!.r)
  })

  it('is partial mid-game, with no decisions, and needs the game from its start', () => {
    const mid = fixtureEvents.slice(0, 300)
    const b = boxSoFar(mid, game)!
    expect(b.partial).toBe(true)
    expect(b.decisions).toBeNull()
    expect(b.teams.away.totals.r).toBe(mid[mid.length - 1]!.state.score.away)
    expect(boxSoFar(fixtureEvents.slice(10), game)).toBeUndefined()
    expect(boxSoFar(fixtureEvents, { ...game, lineups: null })).toBeUndefined()
  })
})
