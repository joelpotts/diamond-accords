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
    expect(w.text()).toContain('Game-day 2 starts in 12:34')
    expect(w.get('time').attributes('datetime')).toBe(slot.startsAt)
    expect(w.get('[data-test=countdown]').attributes('aria-label')).toMatch(
      /^Game-day 2 starts at /,
    )
    expect(w.findAll('li').map((li) => li.text().split(' ').slice(0, 3).join(' '))).toEqual([
      'BCN @ NYH',
      'POR @ MIL',
    ])
    vi.advanceTimersByTime(4000)
    await flushPromises()
    expect(w.get('[data-test=remaining]').text()).toBe('12:30')
    w.unmount()
  })

  it('shows hours, then "Starting soon…" at zero, never negative', async () => {
    vi.setSystemTime(new Date('2026-04-01T18:30:00Z'))
    const w = mount(NextSlotCountdown, { props: { next: { ...slot, gameDay: undefined } } })
    expect(w.text()).toContain('Next games start in 1:30:00')
    vi.setSystemTime(new Date('2026-04-01T20:00:05Z'))
    vi.advanceTimersByTime(1000)
    await flushPromises()
    expect(w.get('p').text()).toBe('Starting soon…')
    w.unmount()
  })
})
