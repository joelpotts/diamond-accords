import { describe, expect, it } from 'vitest'
import { lastSeasonLine } from '../lastSeason'
import type { CareerDTO, CareerSeasonDTO } from '@/types/api'
import { PITCHING_LINE, TEAM_REF, batting } from '@/test/teamFixtures'

const row = (id: string, b = batting(10, 1), team = TEAM_REF): CareerSeasonDTO => ({
  season: { id, name: `Season ${id.slice(1)}` },
  team,
  batting: b,
})
const career = (...seasons: CareerSeasonDTO[]): CareerDTO => ({ seasons })

describe('lastSeasonLine (E17.3)', () => {
  const c = career(row('S1', batting(10, 0)), row('S2', batting(10, 2)), row('S3', batting(10, 5)))

  it("the game's season in the career: the season before it", () => {
    const l = lastSeasonLine(c, 'S2')
    expect(l).toMatchObject({ label: 'Last season', title: 'Season 1' })
    expect(l.line?.hr).toBe(0)
  })

  it("the game's season not in the career (sealed): the newest", () => {
    const l = lastSeasonLine(c, 'S4')
    expect(l).toMatchObject({ label: 'Last season', title: 'Season 3' })
    expect(l.line).toEqual({ avg: batting(10, 5).avg, hr: 5 })
  })

  it('an exhibition (no season): the newest', () => {
    expect(lastSeasonLine(c, null).title).toBe('Season 3')
    expect(lastSeasonLine(c).title).toBe('Season 3')
  })

  it('no earlier season: "First season" with no line', () => {
    expect(lastSeasonLine(c, 'S1')).toEqual({ label: 'First season' })
    expect(lastSeasonLine(career(), 'S9')).toEqual({ label: 'First season' })
    expect(lastSeasonLine(undefined, 'S9')).toEqual({ label: 'First season' })
  })

  it('two teams in one season: one line from the sums', () => {
    const a = { ...batting(10, 0), h: 3, ab: 10, hr: 1 }
    const b = { ...batting(5, 0), h: 4, ab: 10, hr: 2 }
    const l = lastSeasonLine(career(row('S1', a), row('S1', b, { ...TEAM_REF, id: 't_2' })), 'S2')
    expect(l.line).toEqual({ avg: 7 / 20, hr: 3 })
  })

  it("a pitcher's ERA, summed over two teams from earned runs and outs", () => {
    const p1 = { ...PITCHING_LINE, ip: '9.0', er: 3 }
    const p2 = { ...PITCHING_LINE, ip: '18.0', er: 3 }
    const l = lastSeasonLine(
      career(
        { ...row('S1'), pitching: p1 },
        { ...row('S1', batting(2), { ...TEAM_REF, id: 't_2' }), pitching: p2 },
      ),
      'S2',
    )
    expect(l.line?.era).toBeCloseTo(2)
    const one = lastSeasonLine(career({ ...row('S1'), pitching: PITCHING_LINE }))
    expect(one.line?.era).toBe(PITCHING_LINE.era)
  })
})
