import { describe, expect, it } from 'vitest'
import { BATTING_COLS, PITCHING_COLS, careerTable, careerTables } from '../careerRows'
import { LAST_SEASON, OTHER_TEAM, career, lineup } from '@/test/teamFixtures'

const entry = (pos: string) => lineup().find((e) => e.position === pos)!

describe('careerRows (E17.3)', () => {
  it('one row per season and team, a Career row with two or more', () => {
    const t = careerTable(career(entry('SS')), 'batting')
    expect(t.rows.map((r) => [r.season.id, r.team.abbrev])).toEqual([
      [LAST_SEASON.id, 'BCN'],
      [LAST_SEASON.id, OTHER_TEAM.abbrev],
    ])
    expect(t.cols).toBe(BATTING_COLS)
    expect(Object.keys(t.rows[0]!.cells)).toEqual(BATTING_COLS.map((c) => c.key))
    // the server's sums: AVG from the summed hits and at-bats
    const c = career(entry('SS'))
    expect(t.total?.avg).toBe(`.${Math.round((1000 * c.batting!.h) / c.batting!.ab)}`)
    expect(t.total?.g).toBe('25')
  })

  it('one row: no Career row', () => {
    expect(careerTable(career(entry('CF')), 'batting').total).toBeUndefined()
  })

  it('a pitcher gets both tables; a fielder only batting', () => {
    expect(careerTables(career(entry('P'))).map((t) => t.kind)).toEqual(['batting', 'pitching'])
    expect(careerTables(career(entry('CF'))).map((t) => t.kind)).toEqual(['batting'])
    const pit = careerTables(career(entry('P')))[1]!
    expect(pit.cols).toBe(PITCHING_COLS)
    expect(pit.rows[0]!.cells).toMatchObject({ wl: '11-9', era: '3.12', ip: '170.1' })
  })

  it('an empty or missing career: no tables', () => {
    expect(careerTables({ seasons: [] })).toEqual([])
    expect(careerTables(undefined)).toEqual([])
  })
})
