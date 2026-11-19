// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadEvents } from '../loadEvents'
import { fixtureEvents } from '@/game/__tests__/fixture'

afterEach(() => vi.unstubAllGlobals())

describe('loadEvents', () => {
  it('pages through the whole log', async () => {
    const urls: string[] = []
    vi.stubGlobal('fetch', async (u: string) => {
      urls.push(u)
      const q = new URL(u, 'http://x').searchParams
      const after = Number(q.get('after'))
      const limit = Number(q.get('limit'))
      const page = fixtureEvents.slice(after, after + limit)
      const body = {
        gameId: 'G',
        events: page,
        nextAfter: page.at(-1)?.seq ?? null,
        hasMore: after + limit < fixtureEvents.length,
        gameStatus: 'final',
      }
      return new Response(JSON.stringify(body))
    })
    const pages: number[] = []
    const log = loadEvents('G', {
      pageSize: 250,
      onPage: () => pages.push(log.events.value.length),
    })
    await log.finished
    expect(log.done.value).toBe(true)
    expect(log.events.value.map((e) => e.seq)).toEqual(fixtureEvents.map((e) => e.seq))
    expect(urls).toEqual([
      '/api/v1/games/G/events?after=0&limit=250',
      '/api/v1/games/G/events?after=250&limit=250',
      '/api/v1/games/G/events?after=500&limit=250',
    ])
    expect(pages.slice(0, 3)).toEqual([250, 500, fixtureEvents.length])
    expect(log.status.value).toBe('final')
  })

  it('reports an error', async () => {
    vi.stubGlobal('fetch', async () => new Response('{}', { status: 500 }))
    const log = loadEvents('G')
    await log.finished
    expect(log.error.value).toBeTruthy()
    expect(log.done.value).toBe(false)
  })
})
