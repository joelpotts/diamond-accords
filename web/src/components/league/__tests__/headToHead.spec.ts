import { describe, expect, it } from 'vitest'
import { matrix } from '../headToHead'
import { HEAD_TO_HEAD, STANDINGS } from '@/test/leagueFixtures'

const league1 = STANDINGS.leagues[0]!.divisions.flatMap((d) => d.teams)
const league2 = STANDINGS.leagues[1]!.divisions.flatMap((d) => d.teams)

describe('matrix', () => {
  it("lays out each row team's record against each column team", () => {
    const m = matrix(league1, league2, HEAD_TO_HEAD.records)
    expect(m.map((r) => r.team.id)).toEqual(['t_1', 't_2', 't_3'])
    expect(m.map((r) => r.cells)).toEqual([
      ['self', { w: 1, l: 0 }, { w: 1, l: 0 }],
      [{ w: 0, l: 1 }, 'self', { w: 1, l: 0 }],
      [{ w: 0, l: 1 }, { w: 0, l: 1 }, 'self'],
    ])
  })

  it('totals the games against the other league', () => {
    const m = matrix(league1, league2, HEAD_TO_HEAD.records)
    expect(m.map((r) => r.other)).toEqual([
      { w: 2, l: 0 },
      { w: 0, l: 1 },
      { w: 0, l: 0 },
    ])
  })

  it("leaves a pair that hasn't met empty, in the order given", () => {
    const rows = [...league2].reverse() // t_6, t_5, t_4
    const m = matrix(rows, [], HEAD_TO_HEAD.records)
    expect(m[0]!.cells).toEqual(['self', null, { w: 0, l: 1 }])
    expect(m[1]!.cells).toEqual([null, 'self', { w: 1, l: 1 }])
    expect(m.every((r) => r.other.w === 0 && r.other.l === 0)).toBe(true)
  })

  it('is empty without teams, and all null without records', () => {
    expect(matrix([], league2, HEAD_TO_HEAD.records)).toEqual([])
    expect(matrix(league1, [], []).map((r) => r.cells.filter((c) => c === null).length)).toEqual([
      2, 2, 2,
    ])
  })
})
