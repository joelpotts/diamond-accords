// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { batterLine, pitcherLine, tallyGame, type BatterToday } from '../tally'
import { fixtureBox, fixtureEvents } from './fixture'

describe('tally', () => {
  const t = tallyGame(fixtureEvents)

  it("matches the server's box score for every batter", () => {
    for (const side of fixtureBox.batting) {
      for (const l of side) {
        const mine = t.batters.get(String(l.playerId))!
        const want: BatterToday = {
          pa: Number(l.pa),
          ab: Number(l.ab),
          r: Number(l.r),
          h: Number(l.h),
          d2b: Number(l.d2b),
          d3b: Number(l.d3b),
          hr: Number(l.hr),
          rbi: Number(l.rbi),
          bb: Number(l.bb),
          so: Number(l.so),
          hbp: Number(l.hbp),
          sb: Number(l.sb),
        }
        expect({ id: l.playerId, ...mine }).toEqual({ id: l.playerId, ...want })
      }
    }
  })

  it("matches the server's box score for both pitchers", () => {
    for (const p of fixtureBox.pitching) {
      const mine = t.pitchers.get(String(p.playerId))!
      expect({ id: p.playerId, ...mine }).toEqual({
        id: p.playerId,
        outs: p.outs,
        h: p.h,
        r: p.r,
        er: p.er,
        bb: p.bb,
        so: p.so,
        hr: p.hr,
        pitches: p.pitches,
      })
    }
  })

  it("matches the server's errors for every fielder", () => {
    for (const side of fixtureBox.fielding)
      for (const f of side)
        expect([f.playerId, t.errors.get(String(f.playerId)) ?? 0]).toEqual([f.playerId, f.e])
  })

  it('formats the lines', () => {
    const l: BatterToday = {
      pa: 2,
      ab: 1,
      h: 1,
      d2b: 1,
      d3b: 0,
      hr: 0,
      rbi: 0,
      bb: 1,
      so: 0,
      hbp: 0,
      r: 0,
      sb: 0,
    }
    expect(batterLine(l)).toBe('1-for-1, 2B, BB')
    expect(batterLine({ ...l, pa: 3, ab: 2, so: 1 })).toBe('1-for-2, 2B, BB, K')
    expect(batterLine({ ...l, pa: 5, ab: 4, h: 3, hr: 2, rbi: 4, so: 2 })).toBe(
      '3-for-4, 2B, 2 HR, 4 RBI, BB, 2 K',
    )
    expect(batterLine(undefined)).toBe('No plate appearances yet')
    expect(pitcherLine({ outs: 16, h: 4, r: 2, er: 2, bb: 1, so: 6, hr: 0, pitches: 80 })).toBe(
      '5.1 IP, 4 H, 2 R, 1 BB, 6 K',
    )
    expect(pitcherLine(undefined)).toBe('0.0 IP, 0 H, 0 R, 0 BB, 0 K')
  })
})
