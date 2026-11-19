import { afterEach, describe, expect, it, vi } from 'vitest'
import { getLeaders, getSchedule, getSeason, getSeasons, getStandings, getTeams } from '../league'

const urls: string[] = []
afterEach(() => {
  vi.unstubAllGlobals()
  urls.length = 0
})

describe('league api', () => {
  it('builds each request', async () => {
    vi.stubGlobal('fetch', async (u: string) => {
      urls.push(u)
      return new Response('{}', { status: 200 })
    })
    await getSeasons()
    await getSeason('2026 S1')
    await getSchedule('S1', { gameDay: 3, limit: 200 })
    await getSchedule('S1', { team: 't_1', limit: 50, offset: 50 })
    await getSchedule('S1')
    await getStandings('S1')
    await getLeaders('S1', 'era', 50)
    await getTeams()
    expect(urls).toEqual([
      '/api/v1/seasons',
      '/api/v1/seasons/2026%20S1',
      '/api/v1/seasons/S1/schedule?gameDay=3&limit=200',
      '/api/v1/seasons/S1/schedule?team=t_1&limit=50&offset=50',
      '/api/v1/seasons/S1/schedule',
      '/api/v1/seasons/S1/standings',
      '/api/v1/seasons/S1/leaders?stat=era&limit=50',
      '/api/v1/teams',
    ])
  })
})
