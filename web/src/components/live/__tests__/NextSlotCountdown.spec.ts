import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import NextSlotCountdown from '../NextSlotCountdown.vue'
import { team } from '@/test/liveTiles'
import type { SlotInfo } from '@/types/liveSummary'

const slot: SlotInfo = {
  gameDay: 2,
  startsAt: '2026-04-01T20:00:00Z',
  games: [
    { g: 'N1', away: team('BCN'), home: team('NYH'), scheduledAt: '2026-04-01T20:02:00Z' },
    { g: 'N2', away: team('POR'), home: team('MIL') },
  ],
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-04-01T19:47:26Z'))
})
afterEach(() => vi.useRealTimers())

describe('NextSlotCountdown', () => {
  it('counts down to the slot and lists its games', async () => {
    const w = mount(NextSlotCountdown, { props: { next: slot } })
    expect(w.get('#next-up').text()).toBe('Game-day 2 starts in')
    expect(w.get('[data-test=remaining]').text()).toBe('12:34')
    expect(w.get('time').attributes('datetime')).toBe(slot.startsAt)
    expect(w.get('section').attributes('aria-labelledby')).toBe('next-up')
    // each matchup reads as one sentence; the badges are decoration
    expect(w.findAll('li .sr-only').map((s) => s.text().split(',')[0])).toEqual([
      'BCN at NYH',
      'POR at MIL',
    ])
    expect(w.findAll('li [data-test=team-badge]')).toHaveLength(4)
    vi.advanceTimersByTime(4000)
    await flushPromises()
    expect(w.get('[data-test=remaining]').text()).toBe('12:30')
    w.unmount()
  })

  it('shows hours, then "Starting soon…" at zero, never negative', async () => {
    vi.setSystemTime(new Date('2026-04-01T18:30:00Z'))
    const w = mount(NextSlotCountdown, { props: { next: { ...slot, gameDay: undefined } } })
    expect(w.get('#next-up').text()).toBe('Next games start in')
    expect(w.get('[data-test=remaining]').text()).toBe('1:30:00')
    vi.setSystemTime(new Date('2026-04-01T20:00:05Z'))
    vi.advanceTimersByTime(1000)
    await flushPromises()
    expect(w.get('#next-up').text()).toBe('Starting soon')
    expect(w.find('[data-test=remaining]').exists()).toBe(false)
    w.unmount()
  })
})
