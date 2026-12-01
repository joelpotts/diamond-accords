import { describe, expect, it } from 'vitest'
import { pickCurrentSeason } from '../useSeason'
import type { SeasonDTO } from '@/types/api'

const s = (id: string, status: SeasonDTO['status'], startsAt?: string): SeasonDTO => ({
  id,
  name: id,
  status,
  startsAt,
  statsSealed: false,
})

describe('pickCurrentSeason', () => {
  it('prefers running, then paused, then scheduled, then the newest', () => {
    expect(pickCurrentSeason([s('a', 'completed'), s('b', 'scheduled'), s('c', 'running')])).toBe(
      'c',
    )
    expect(pickCurrentSeason([s('a', 'completed'), s('b', 'paused'), s('c', 'scheduled')])).toBe(
      'b',
    )
    expect(
      pickCurrentSeason([
        s('a', 'scheduled', '2026-01-05T00:00:00Z'),
        s('b', 'scheduled', '2026-02-02T00:00:00Z'),
      ]),
    ).toBe('b')
    expect(
      pickCurrentSeason([
        s('2026-S1', 'completed'),
        s('2026-S2', 'completed'),
        s('exhibition', 'draft'),
      ]),
    ).toBe('2026-S2')
    expect(pickCurrentSeason([])).toBe('')
  })
})
