import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import ReplayControls from '../ReplayControls.vue'
import { createAppRouter } from '@/router'

const halves = [
  { key: '1-top', inning: 1, half: 'top' as const, index: 2 },
  { key: '1-bottom', inning: 1, half: 'bottom' as const, index: 40 },
]

function controls(over: Record<string, unknown> = {}) {
  return mount(ReplayControls, {
    props: {
      state: 'paused',
      speed: 1,
      cursor: 10,
      total: 100,
      halves,
      loading: false,
      live: false,
      gameId: 'G1',
      ...over,
    } as never,
    global: { plugins: [createAppRouter(createMemoryHistory())] },
  })
}

describe('ReplayControls', () => {
  it('emits play, speed and seeks', async () => {
    const w = controls()
    await w.get('[data-test=play]').trigger('click')
    await w.get('[data-speed="5"]').trigger('click')
    await w.get('[data-test=jump]').setValue('1-bottom')
    await w.get('[data-test=jump]').setValue('end')
    await w.get('[data-test=position]').setValue('42')
    expect(w.emitted('toggle')).toHaveLength(1)
    expect(w.emitted('speed')).toEqual([[5]])
    expect(w.emitted('seek')).toEqual([[40], [99], [42]])
  })

  it('shows its state accessibly', () => {
    const w = controls({ state: 'playing', speed: 2 })
    expect(w.get('[data-test=play]').text()).toBe('Pause')
    expect(w.get('[data-test=play]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-speed="2"]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-speed="1"]').attributes('aria-pressed')).toBe('false')
    expect(w.get('[data-test=progress]').text()).toBe('11 / 100')
    expect(w.get('[data-test=jump]').element).toHaveProperty('value', '1-top')
    expect(w.text()).toContain('Keyboard shortcuts')
  })

  it('offers the way back to live for a game in progress', () => {
    expect(controls({ live: true }).get('[data-test=back-to-live]').attributes('href')).toBe(
      '/games/G1',
    )
    expect(controls({ live: true, state: 'ended' }).get('[data-test=caught-up]').text()).toContain(
      'Caught up',
    )
    expect(controls().find('[data-test=back-to-live]').exists()).toBe(false)
  })
})
