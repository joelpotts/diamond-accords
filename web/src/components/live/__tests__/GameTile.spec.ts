import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import GameTile from '../GameTile.vue'
import { createAppRouter } from '@/router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { gameView, summaryState } from '@/test/liveTiles'
import type { LiveGameView } from '@/types/liveSummary'

let pinia: Pinia

async function mountTile(view: LiveGameView) {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/')
  useLiveBoardStore().apply({ kind: 'snapshot', data: { games: [view], slot: null } })
  const wrapper = mount(GameTile, {
    props: { gameId: view.g },
    global: { plugins: [pinia, router] },
  })
  return { wrapper, router }
}

beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
})

describe('GameTile', () => {
  it('shows a live game', async () => {
    const { wrapper } = await mountTile(gameView('G1'))
    const link = wrapper.get('a')
    expect(link.attributes('href')).toBe('/games/G1')
    expect(link.attributes('aria-label')).toBe('BCN 3, POR 2, top 6th. Open game')
    expect(wrapper.get('[data-test=inning]').text()).toContain('6th')
    expect(wrapper.get('[data-test=inning] .sr-only').text()).toBe('Top 6th')
    expect(wrapper.get('[data-test=away]').text()).toBe('BCN3')
    expect(wrapper.get('[data-test=home]').text()).toBe('POR2')
    expect(wrapper.get('[data-test=away-score]').classes()).toContain('font-bold') // the leader
    expect(wrapper.get('[data-test=home-score]').classes()).not.toContain('font-bold')
    expect(wrapper.get('[data-test=matchup]').text()).toMatch(/AB Rivera\s*P Okafor \(78\)/)
    expect(wrapper.get('[role=img][aria-label^="1 ball"]').attributes('aria-label')).toBe(
      '1 ball, 2 strikes, 1 out',
    )
    expect(wrapper.get('svg[role=img]').attributes('aria-label')).toBe('Runner on first')
    // The last two lines, first line of each only.
    expect(wrapper.findAll('[data-test=lines] li').map((li) => li.text())).toEqual([
      'Older line.',
      'Rivera lines one into the gap!',
    ])
  })

  it('shows a final game without the count', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { status: 'final', s: summaryState({ inn: 9, half: 'B', score: [2, 5] }) }),
    )
    expect(wrapper.get('[data-test=final]').text()).toBe('Final')
    expect(wrapper.find('[data-test=inning]').exists()).toBe(false)
    expect(wrapper.find('[aria-label$="out"]').exists()).toBe(false)
    expect(wrapper.find('[data-test=matchup]').exists()).toBe(false)
    expect(wrapper.get('a').attributes('aria-label')).toBe('BCN 2, POR 5, final. Open game')
  })

  it('says F/10 after extra innings', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { status: 'final', s: summaryState({ inn: 10 }) }),
    )
    expect(wrapper.get('[data-test=final]').text()).toBe('F/10')
  })

  it('copes with a tile that has no team info yet', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { away: undefined as never, home: undefined as never }),
    )
    expect(wrapper.get('[data-test=away]').text()).toContain('AWAY')
  })

  it('follows the store', async () => {
    const { wrapper } = await mountTile(gameView('G1'))
    useLiveBoardStore().apply({
      kind: 'play',
      data: {
        g: 'G1',
        seq: 11,
        t: 'home_run',
        imp: 3,
        txt: 'Gone!',
        s: summaryState({ score: [5, 2], bases: [0, 0, 0] }),
      },
    })
    await flushPromises()
    expect(wrapper.get('[data-test=away]').text()).toBe('BCN5')
    expect(wrapper.get('svg[role=img]').attributes('aria-label')).toBe('Bases empty')
    const lines = wrapper.findAll('[data-test=lines] li')
    expect(lines[lines.length - 1]?.text()).toBe('Gone!')
  })

  it('navigates to the game', async () => {
    const { wrapper, router } = await mountTile(gameView('G1'))
    await wrapper.get('a').trigger('click')
    // The game view is lazy-loaded: the navigation ends once it has loaded.
    await vi.waitFor(() => expect(router.currentRoute.value.fullPath).toBe('/games/G1'), {
      timeout: 5000,
    })
  })

  it('renders nothing for an unknown game', () => {
    const router = createAppRouter(createMemoryHistory())
    const wrapper = mount(GameTile, {
      props: { gameId: 'nope' },
      global: { plugins: [pinia, router] },
    })
    expect(wrapper.find('a').exists()).toBe(false)
  })
})
