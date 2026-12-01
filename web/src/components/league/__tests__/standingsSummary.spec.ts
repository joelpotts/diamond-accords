import { describe, expect, it } from 'vitest'
import {
  diffText,
  divisionSummary,
  gbLine,
  gbText,
  lastTen,
  maxAbsDiff,
  pageSummary,
} from '../standingsSummary'
import { STANDINGS } from '@/test/leagueFixtures'
import type { StandingsRowDTO } from '@/types/api'

const div1 = STANDINGS.leagues[0]!.divisions[0]!.teams
const div2 = STANDINGS.leagues[1]!.divisions[0]!.teams
const withGb = (r: StandingsRowDTO, gb: string) => ({ ...r, gb })

describe('standings summaries', () => {
  it('summarises the page from the server rows', () => {
    expect(pageSummary(STANDINGS)).toBe('2 leagues · 2 divisions · 6 teams · 3 games played')
  })

  it("says who leads a division, by the second team's games back", () => {
    expect(divisionSummary(div1)).toBe('City 1 BCN lead by 1 game')
    expect(divisionSummary(div2)).toBe('City 4 OSL lead by .5 games')
    expect(divisionSummary([div1[0]!, withGb(div1[1]!, '-')])).toBe('Tied at the top')
    expect(divisionSummary([div1[0]!])).toBe('')
  })

  it('words games back for the leader and the rest', () => {
    expect(gbLine(div1[0]!)).toBe('Division leader')
    expect(gbLine(div1[1]!)).toBe('1 game back')
    expect(gbLine(div2[2]!)).toBe('1.5 games back')
    expect(gbText('-')).toBe('—')
    expect(gbText('2')).toBe('2')
  })

  it('shows the last ten oldest first (the server sends newest first)', () => {
    const r = { ...div1[0]!, last10: ['W', 'W', 'L'] }
    expect(lastTen(r)).toEqual({
      results: [false, true, true],
      text: '2-1',
      label: 'Last 3: 2 wins, 1 loss',
    })
  })

  it('formats and scales the run differential', () => {
    expect([diffText(41), diffText(0), diffText(-9)]).toEqual(['+41', '0', '-9'])
    expect(maxAbsDiff(STANDINGS)).toBe(2)
  })
})
