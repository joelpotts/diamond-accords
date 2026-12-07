import { describe, expect, it } from 'vitest'
import type { GrievanceDTO, TeamRef } from '../../../types/api'
import {
  filedSeries,
  fullName,
  namedSeries,
  seriesLine,
  standingsGrievance,
  toPlay,
  verdictText,
} from '../grievanceText'

const team = (id: string, abbrev: string, city: string, name: string): TeamRef => ({
  id,
  abbrev,
  city,
  name,
  colors: ['#111111', '#eeeeee'],
})
const gavels = team('lg', 'LGV', 'Litigrate', 'Gavels')
const commuters = team('mc', 'MCO', 'Maglev', 'Commuters')
const g = (over: Partial<GrievanceDTO> = {}): GrievanceDTO => ({
  plaintiff: commuters,
  defendant: gavels,
  stakes: 'the rights to the color teal',
  series: { plaintiffWins: 3, defendantWins: 2, remaining: 7 },
  verdict: null,
  ...over,
})

describe('grievanceText', () => {
  it('names teams in full', () => {
    expect(fullName(gavels)).toBe('Litigrate Gavels')
  })

  it('counts the games to play', () => {
    expect(toPlay(7)).toBe('7 to play')
    expect(toPlay(1)).toBe('1 to play')
    expect(toPlay(0)).toBe('')
  })

  it('words the verdicts', () => {
    expect(verdictText('upheld')).toBe('Upheld')
    expect(verdictText('dismissed')).toBe('Dismissed')
  })

  it('ends the line with the series, the games left or the verdict', () => {
    expect(seriesLine(3, 2, 7, null)).toBe('Series 3-2, 7 to play.')
    expect(seriesLine(2, 4, 0, null)).toBe('Series 2-4.')
    expect(seriesLine(6, 6, 0, 'dismissed')).toBe('Series 6-6. Dismissed.')
    expect(seriesLine(7, 5, 0, 'upheld')).toBe('Series 7-5. Upheld.')
  })

  it("puts the team's own wins first", () => {
    expect(filedSeries(g())).toBe('Series 3-2, 7 to play.')
    expect(namedSeries(g())).toBe('Series 2-3, 7 to play.')
  })

  it('words the standings entry', () => {
    expect(
      standingsGrievance({ defendant: gavels, plaintiffWins: 3, defendantWins: 2, remaining: 1 }),
    ).toBe('vs LGV 3-2')
    expect(standingsGrievance(undefined)).toBe('–')
  })
})
