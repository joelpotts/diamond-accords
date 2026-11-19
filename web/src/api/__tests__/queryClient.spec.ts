import { describe, expect, it } from 'vitest'
import { ApiError } from '../client'
import { createQueryClient, qk, shouldRetry } from '../queryClient'

describe('query client', () => {
  it('retries once, never a 4xx', () => {
    expect(shouldRetry(0, new ApiError(404, 'not_found', ''))).toBe(false)
    expect(shouldRetry(0, new ApiError(422, 'invalid_roster', ''))).toBe(false)
    expect(shouldRetry(0, new ApiError(503, 'unavailable', ''))).toBe(true)
    expect(shouldRetry(0, new ApiError(0, 'network_error', ''))).toBe(true)
    expect(shouldRetry(1, new ApiError(503, 'unavailable', ''))).toBe(false)
  })

  it('has the default options', () => {
    const q = createQueryClient().getDefaultOptions().queries
    expect(q?.staleTime).toBe(30_000)
    expect(q?.refetchOnWindowFocus).toBe(false)
    expect(q?.retry).toBe(shouldRetry)
  })

  it('nests keys under their parent', () => {
    expect(qk.boxscore('G1').slice(0, 2)).toEqual(qk.game('G1'))
    expect(qk.team('t_1').slice(0, 1)).toEqual(qk.teams())
    expect(qk.standings('S1')).toEqual(['standings', 'S1'])
  })
})
