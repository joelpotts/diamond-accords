import { describe, expect, it } from 'vitest'
import { emptyHistory, leagueHistory } from '../../../test/historyFixtures'
import { DEFAULT_SORT, firstDir, historySummary, sortTeams, teamSortValue } from '../historySort'

const ids = (rows: { team: { abbrev: string } }[]) => rows.map((r) => r.team.abbrev)

describe('sortTeams', () => {
  const teams = leagueHistory().teams

  it('defaults to titles, most first', () => {
    expect(DEFAULT_SORT).toEqual({ key: 'titles', dir: 'desc' })
    expect(ids(sortTeams(teams, 'titles', 'desc'))).toEqual([
      'BCN',
      'POR',
      'LIS',
      'OSL',
      'GCS',
      'DDS',
    ])
  })

  it('keeps the server order on ties, either way', () => {
    // OSL, GCS and DDS have no titles: they stay in the server's order
    expect(ids(sortTeams(teams, 'titles', 'asc'))).toEqual([
      'OSL',
      'GCS',
      'DDS',
      'LIS',
      'POR',
      'BCN',
    ])
  })

  it('sorts by crowns, the all-time percentage, seasons, last places and name', () => {
    expect(ids(sortTeams(teams, 'crowns', 'desc')).slice(0, 2)).toEqual(['POR', 'LIS'])
    expect(ids(sortTeams(teams, 'pct', 'desc'))).toEqual(['BCN', 'POR', 'LIS', 'OSL', 'GCS', 'DDS'])
    expect(ids(sortTeams(teams, 'lastPlaces', 'desc'))[0]).toBe('DDS')
    expect(ids(sortTeams(teams, 'team', 'asc'))).toEqual(['BCN', 'DDS', 'GCS', 'LIS', 'OSL', 'POR'])
  })

  it('reads a team without seasons as 0%', () => {
    expect(teamSortValue(emptyHistory().teams[0]!, 'pct')).toBe(0)
  })

  it('opens names and last places A-Z / fewest first, the rest most first', () => {
    expect([firstDir('team'), firstDir('lastPlaces'), firstDir('titles'), firstDir('pct')]).toEqual(
      ['asc', 'asc', 'desc', 'desc'],
    )
  })
})

describe('historySummary', () => {
  it('counts seasons and resets', () => {
    expect(historySummary(leagueHistory())).toBe('6 seasons · 1 Hopper reset')
    const h = leagueHistory()
    h.seasons = h.seasons.slice(0, 1)
    h.hopper.resets = []
    expect(historySummary(h)).toBe('1 season · 0 Hopper resets')
  })
})
