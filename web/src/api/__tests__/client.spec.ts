import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, apiGet, apiPost, buildUrl } from '../client'
import { clearAdminToken, getAdminToken, setAdminToken } from '../adminToken'

const fetchMock = vi.fn<typeof fetch>()

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function lastCall(): { url: string; init: RequestInit } {
  const [url, init] = fetchMock.mock.lastCall ?? []
  return { url: String(url), init: init ?? {} }
}

function headers(): Record<string, string> {
  return lastCall().init.headers as Record<string, string>
}

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
  clearAdminToken()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('buildUrl', () => {
  it('prefixes /api/v1 and skips empty params', () => {
    expect(buildUrl('/teams')).toBe('/api/v1/teams')
    expect(buildUrl('teams')).toBe('/api/v1/teams')
    expect(
      buildUrl('/games', {
        season: 'S1',
        team: '',
        day: undefined,
        x: null,
        limit: 0,
        final: false,
      }),
    ).toBe('/api/v1/games?season=S1&limit=0&final=false')
  })

  it('repeats array params and encodes values', () => {
    expect(buildUrl('/stream/live', { games: ['a b', 'c&d', ''] })).toBe(
      '/api/v1/stream/live?games=a+b&games=c%26d',
    )
  })
})

describe('apiGet / apiPost', () => {
  it('parses a JSON success', async () => {
    fetchMock.mockResolvedValue(json(200, { engineVersion: 'v1' }))
    await expect(apiGet<{ engineVersion: string }>('/version')).resolves.toEqual({
      engineVersion: 'v1',
    })
    expect(lastCall().url).toBe('/api/v1/version')
    expect(lastCall().init.method).toBe('GET')
    expect(lastCall().init.body).toBeUndefined()
  })

  it('posts a JSON body', async () => {
    fetchMock.mockResolvedValue(json(201, { gameId: 'EX-1' }))
    await apiPost('/admin/exhibition', { awayTeamId: 't_1' })
    expect(lastCall().init.method).toBe('POST')
    expect(lastCall().init.body).toBe('{"awayTeamId":"t_1"}')
    expect(headers()['Content-Type']).toBe('application/json')
  })

  it('returns undefined for an empty body', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }))
    await expect(apiPost('/x')).resolves.toBeUndefined()
  })

  it('throws ApiError with the code and message of an error body', async () => {
    fetchMock.mockResolvedValue(
      json(404, { error: { code: 'not_found', message: 'game not found' } }),
    )
    const err = await apiGet('/games/nope').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 404, code: 'not_found', message: 'game not found' })
  })

  it('falls back to http_<status> for a non-JSON error', async () => {
    fetchMock.mockResolvedValue(
      new Response('<h1>Bad Gateway</h1>', { status: 502, statusText: 'Bad Gateway' }),
    )
    await expect(apiGet('/teams')).rejects.toMatchObject({
      status: 502,
      code: 'http_502',
      message: 'Bad Gateway',
    })
  })

  it('falls back for JSON that is not the error shape', async () => {
    fetchMock.mockResolvedValue(json(500, { oops: true }))
    await expect(apiGet('/teams')).rejects.toMatchObject({ status: 500, code: 'http_500' })
  })

  it('reports a network failure as status 0', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    await expect(apiGet('/teams')).rejects.toMatchObject({ status: 0, code: 'network_error' })
  })

  it('reports a success that is not JSON', async () => {
    fetchMock.mockResolvedValue(new Response('not json', { status: 200 }))
    await expect(apiGet('/teams')).rejects.toMatchObject({ code: 'invalid_response' })
  })

  it('rethrows the caller’s own abort', async () => {
    fetchMock.mockRejectedValue(new DOMException('aborted', 'AbortError'))
    await expect(apiGet('/teams')).rejects.toMatchObject({ name: 'AbortError' })
  })
})

describe('admin token', () => {
  it('is sent only with {admin: true}', async () => {
    setAdminToken('s3cret')
    fetchMock.mockImplementation(async () => json(200, {}))
    await apiGet('/teams')
    expect(headers().Authorization).toBeUndefined()
    await apiGet('/admin/runners', undefined, { admin: true })
    expect(headers().Authorization).toBe('Bearer s3cret')
    await apiPost('/admin/exhibition', {}, { admin: true })
    expect(headers().Authorization).toBe('Bearer s3cret')
  })

  it('is left out when none is stored', async () => {
    fetchMock.mockResolvedValue(json(200, {}))
    await apiGet('/admin/runners', undefined, { admin: true })
    expect(headers().Authorization).toBeUndefined()
  })

  it('survives storage that throws', () => {
    const spy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('SecurityError')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('QuotaExceededError')
    })
    expect(() => setAdminToken('x')).not.toThrow()
    expect(getAdminToken()).toBeNull()
    expect(spy).toHaveBeenCalled()
    vi.restoreAllMocks()
  })
})
