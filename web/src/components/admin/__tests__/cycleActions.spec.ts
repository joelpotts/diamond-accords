import { describe, expect, it } from 'vitest'
import {
  advanceLabel,
  canAdvance,
  canRetry,
  stateLabel,
  utcTime,
  waitingSentence,
} from '../cycleActions'
import type { CycleStatusDTO } from '@/types/api'

// E16.5: the weekly cycle panel's rules.

const running: CycleStatusDTO = {
  enabled: true,
  season: { id: 'S3', number: 3, status: 'running' },
  state: 'running',
  next: { step: 'close', dueAt: null, waitingFor: 'games' },
  failed: null,
  history: [],
  canAdvance: true,
}
const at = (patch: Partial<CycleStatusDTO>): CycleStatusDTO => ({ ...running, ...patch })

describe('cycleActions', () => {
  it('names the state', () => {
    expect(stateLabel(running)).toBe('Playing')
    expect(stateLabel(at({ state: 'closed' }))).toBe('Closed')
    expect(stateLabel(at({ state: 'audited' }))).toBe('Audited')
    expect(stateLabel(at({ state: 'revealed' }))).toBe('Revealed')
    expect(stateLabel({ enabled: true })).toBe('Before season 1')
  })

  it('says what the next step waits for', () => {
    expect(waitingSentence(running)).toBe('Waiting for the games to finish')
    expect(
      waitingSentence(at({ next: { step: 'close', dueAt: null, waitingFor: 'paused' } })),
    ).toBe('Paused: resume the season to finish it')
    expect(
      waitingSentence(
        at({ next: { step: 'audit', dueAt: '2026-12-19T00:00:00Z', waitingFor: 'time' } }),
      ),
    ).toBe('Due Sat 19 Dec 00:00 UTC')
    expect(
      waitingSentence(
        at({ next: { step: 'audit', dueAt: '2026-12-19T00:00:00Z', waitingFor: 'nothing' } }),
      ),
    ).toBe('Due now')
  })

  it('labels Advance by what it will do', () => {
    expect(advanceLabel(running)).toBe('Fast-forward the remaining games')
    expect(advanceLabel(at({ next: { step: 'close', dueAt: null, waitingFor: 'nothing' } }))).toBe(
      'Close the season now',
    )
    expect(advanceLabel(at({ next: { step: 'audit', dueAt: 'x', waitingFor: 'time' } }))).toBe(
      'Run the Audit now',
    )
    expect(advanceLabel(at({ next: { step: 'reveal', dueAt: 'x', waitingFor: 'time' } }))).toBe(
      'Run the Reveal now',
    )
    expect(
      advanceLabel(at({ next: { step: 'next_season', dueAt: 'x', waitingFor: 'time' } })),
    ).toBe('Start season 4 now')
    expect(
      advanceLabel({
        enabled: true,
        next: { step: 'first_season', dueAt: 'x', waitingFor: 'nothing' },
      }),
    ).toBe('Start season 1 now')
  })

  it('enables Advance only in dev, with nothing failing and the season not paused', () => {
    expect(canAdvance(running)).toBe(true)
    expect(canAdvance(at({ canAdvance: false }))).toBe(false)
    expect(canAdvance(at({ next: { step: 'close', dueAt: null, waitingFor: 'paused' } }))).toBe(
      false,
    )
    const failed = {
      step: 'audit' as const,
      attempts: 2,
      error: 'x',
      lastAttemptAt: 'x',
      retryAt: '2026-12-19T00:03:00Z',
    }
    expect(canAdvance(at({ failed }))).toBe(false)
    expect(
      canRetry(at({ failed, next: { step: 'audit', dueAt: 'x', waitingFor: 'nothing' } })),
    ).toBe(true)
    expect(canRetry(at({ failed, next: { step: 'audit', dueAt: 'x', waitingFor: 'time' } }))).toBe(
      false,
    )
    expect(canRetry(running)).toBe(false)
  })

  it('writes UTC times the same in every time zone', () => {
    expect(utcTime('2026-12-21T09:05:00Z')).toBe('Mon 21 Dec 09:05 UTC')
  })
})
