import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import GameTile from '../GameTile.vue'
import { createAppRouter } from '@/router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { gameView, summaryState } from '@/test/liveTiles'
import { queryPlugin } from '@/test/queryPlugin'
import type { LiveGameView } from '@/types/liveSummary'

let pinia: Pinia

// GET /teams: full names for the abbreviations the stream carries.
const teamsFetch = vi.fn<typeof fetch>(
  async () =>
    new Response(
      JSON.stringify({
        teams: [
          {
            id: 't_BCN',
            abbrev: 'BCN',
            city: 'Beacon',
            name: 'Comets',
            colors: ['#002D72', '#fff'],
            league: 'L',
            division: 'D',
          },
          {
            id: 't_POR',
            abbrev: 'POR',
            city: 'Port',
            name: 'Rovers',
            colors: ['#FFC72C', '#000'],
            league: 'L',
            division: 'D',
          },
        ],
      }),
      { status: 200 },
    ),
)

async function mountTile(view: LiveGameView) {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/')
  useLiveBoardStore().apply({ kind: 'snapshot', data: { games: [view], slot: null } })
  const wrapper = mount(GameTile, {
    props: { gameId: view.g },
    global: { plugins: [pinia, router, queryPlugin()] },
  })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
  vi.stubGlobal('fetch', teamsFetch)
})
afterEach(() => vi.unstubAllGlobals())

describe('GameTile', () => {
  it('shows a live game as a card', async () => {
    const { wrapper } = await mountTile(gameView('G1'))
    const link = wrapper.get('a')
    expect(link.attributes('href')).toBe('/games/G1')
    expect(link.attributes('aria-label')).toBe('Beacon Comets 3, Port Rovers 2, top 6th. Open game')
    expect(wrapper.get('[data-test=status-tag]').text()).toBe('Live')
    expect(wrapper.get('[data-test=inning]').text()).toBe('Top 6th')
    // Full names from /teams; the leader in full colour, the trailing team muted.
    expect(wrapper.get('[data-test=away]').text()).toBe('BCNBeacon Comets3')
    expect(wrapper.get('[data-test=away]').attributes('data-leading')).toBe('true')
    expect(wrapper.get('[data-test=home]').attributes('data-leading')).toBe('false')
    expect(wrapper.get('[data-test=home] [data-test=score]').classes()).toContain('text-muted')
    // The team colour comes from the stream, never from a token.
    expect(wrapper.get('[data-test=home] [data-test=team-badge]').attributes('style')).toContain(
      'background-color: rgb(255, 199, 44)',
    )
    expect(wrapper.get('[data-test=count]').text()).toBe('1-2')
    expect(wrapper.get('[data-test=count]').attributes('aria-label')).toBe('1 ball, 2 strikes')
    expect(wrapper.get('[aria-label="1 out"]').findAll('[data-on=true]')).toHaveLength(1)
    expect(wrapper.get('[aria-label^="Runner"]').attributes('aria-label')).toBe('Runner on 1st')
    expect(wrapper.get('[data-test=matchup]').text()).toMatch(
      /AT BAT\s*Rivera\s*PITCHING\s*Okafor\s*78 pitches/,
    )
    // Only the latest line (its first line), in a box of fixed height.
    const latest = wrapper.get('[data-test=latest-play]')
    expect(latest.text()).toBe('Rivera lines one into the gap!')
    expect(latest.classes()).toEqual(expect.arrayContaining(['line-clamp-3', 'h-[4.125em]']))
    expect(wrapper.text()).not.toContain('Older line.')
    expect(wrapper.find('[data-test=box-score]').exists()).toBe(false)
  })

  it('keeps the same parts, at the same heights, whatever the plays say', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { lines: [], s: summaryState({ bat: '', pit: '', pc: undefined }) }),
    )
    // Before the first narration and with no batter yet, every part is
    // still there, so the first play doesn't push the card taller.
    expect(wrapper.get('[data-test=latest-play]').text()).toBe('')
    expect(wrapper.get('[data-test=matchup]').text()).toContain('AT BAT')
    expect(wrapper.get('[data-test=pitches]').classes()).toContain('h-5')
  })

  it('shows a final game without the situation, with the box score link', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { status: 'final', s: summaryState({ inn: 9, half: 'B', score: [2, 5] }) }),
    )
    expect(wrapper.get('[data-test=status-tag]').text()).toBe('Final')
    expect(wrapper.find('[data-test=inning]').exists()).toBe(false)
    expect(wrapper.find('[data-test=situation]').exists()).toBe(false)
    expect(wrapper.find('[data-test=matchup]').exists()).toBe(false)
    expect(wrapper.get('[data-test=box-score]').text()).toBe('Box score / Replay →')
    expect(wrapper.get('a').attributes('aria-label')).toBe(
      'Beacon Comets 2, Port Rovers 5, final. Open game',
    )
  })

  it('says how many innings after extras', async () => {
    const { wrapper } = await mountTile(
      gameView('G1', { status: 'final', s: summaryState({ inn: 10 }) }),
    )
    expect(wrapper.get('[data-test=inning]').text()).toBe('10th inn.')
  })

  it('falls back to the abbreviation, or AWAY/HOME without team info', async () => {
    teamsFetch.mockImplementationOnce(async () => new Response('{}', { status: 500 }))
    const { wrapper } = await mountTile(gameView('G1'))
    expect(wrapper.get('[data-test=away]').text()).toBe('BCNBCN3')
    const bare = await mountTile(
      gameView('G2', { away: undefined as never, home: undefined as never }),
    )
    expect(bare.wrapper.get('[data-test=away]').text()).toContain('AWAY')
  })

  it('follows the store, and frames a big play in accent-2', async () => {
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
    expect(wrapper.get('[data-test=away] [data-test=score]').text()).toBe('5')
    expect(wrapper.get('[aria-label^="Bases"]').attributes('aria-label')).toBe('Bases empty')
    expect(wrapper.get('[data-test=latest-play]').text()).toBe('Gone!')
    expect(wrapper.get('a').attributes('data-highlight')).toBe('true')
    expect(wrapper.get('a').classes()).toContain('bg-accent-2')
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
      global: { plugins: [pinia, router, queryPlugin()] },
    })
    expect(wrapper.find('a').exists()).toBe(false)
  })
})
