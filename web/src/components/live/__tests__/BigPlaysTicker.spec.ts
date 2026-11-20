import { beforeEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import BigPlaysTicker from '../BigPlaysTicker.vue'
import { createAppRouter } from '@/router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { announceEnabled } from '@/utils/announce'
import { gameView, play, summaryState } from '@/test/liveTiles'

let pinia: Pinia

beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
  announceEnabled.value = true
  useLiveBoardStore().apply({
    kind: 'snapshot',
    data: { games: [gameView('G1'), gameView('G2')], slot: null },
  })
})

function mountTicker() {
  return mount(BigPlaysTicker, {
    global: { plugins: [pinia, createAppRouter(createMemoryHistory())] },
  })
}

const items = (w: ReturnType<typeof mountTicker>) => w.findAll('ol li')

describe('BigPlaysTicker', () => {
  it('is hidden with no big plays', () => {
    expect(mountTicker().find('[data-test=ticker]').exists()).toBe(false)
  })

  it('shows big plays newest first, linking to their games', async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    store.apply({ kind: 'play', data: play('G1', 11, { imp: 1 }) }) // not big
    store.apply({ kind: 'play', data: play('G1', 12, { imp: 2, txt: 'A double!' }) })
    store.apply({
      kind: 'play',
      data: play('G2', 11, { imp: 3, txt: 'A home run!\nThe crowd roars.' }),
    })
    await flushPromises()
    expect(items(w)).toHaveLength(2)
    expect(items(w)[0]!.text()).toContain('A home run!')
    expect(items(w)[0]!.text()).not.toContain('crowd') // first line only
    expect(items(w)[0]!.text()).toContain('BCN 3 · POR 2 · Top 6')
    expect(items(w)[0]!.attributes('data-imp')).toBe('3')
    // the biggest plays get the accent-2 frame; the others the line frame
    expect(items(w)[0]!.get('a').classes()).toContain('bg-accent-2')
    expect(items(w)[1]!.get('a').classes()).toContain('bg-line')
    expect(items(w)[0]!.get('a').attributes('aria-label')).toBe(
      'A home run! BCN 3, POR 2, top 6th. Open game',
    )
    expect(items(w).map((li) => li.get('a').attributes('href'))).toEqual(['/games/G2', '/games/G1'])
  })

  it('shows an ability chip on ability events (E9.4)', async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    store.apply({
      kind: 'play',
      data: play('G1', 12, {
        t: 'custom',
        sub: 'ability_triggered',
        ab: 'clutch_gene',
        imp: 2,
        txt: 'Clutch!',
      }),
    })
    store.apply({ kind: 'play', data: play('G1', 13, { imp: 2, txt: 'A double!' }) })
    await flushPromises()
    const chips = w.findAll('[data-test="ability-chip"]')
    expect(chips).toHaveLength(1)
    expect(chips[0]!.text()).toBe('Clutch Gene')
  })

  it('shows five in the scroller and the rest behind More highlights', async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    for (let seq = 11; seq < 41; seq++)
      store.apply({ kind: 'play', data: play('G1', seq, { imp: 2 }) })
    await flushPromises()
    expect(store.bigPlays).toHaveLength(20)
    expect(items(w)).toHaveLength(5)
    expect(w.get('[data-test=more]').text()).toBe('More highlights (15) →')
    await w.get('[data-test=more]').trigger('click')
    expect(items(w)).toHaveLength(20)
    expect(w.get('[data-test=more]').text()).toBe('Fewer highlights')
  })

  it("labels a game's last play FINAL, or F/10 after extras", async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    store.apply({
      kind: 'game_end',
      data: play('G1', 11, {
        t: 'game_end',
        imp: 3,
        txt: 'Ballgame.',
        s: summaryState({ inn: 10 }),
      }),
    })
    await flushPromises()
    expect(items(w)[0]!.text()).toContain('BCN 3 · POR 2 · F/10')
  })

  it('announces each new big play once, unless muted', async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    const announcer = () => w.find('[data-test=announcer]')
    store.apply({ kind: 'play', data: play('G1', 11, { imp: 3, txt: 'Gone!' }) })
    await flushPromises()
    expect(announcer().text()).toBe('Gone! BCN 3, POR 2, top 6th.')
    expect(announcer().attributes()).toMatchObject({ role: 'log', 'aria-live': 'polite' })

    // A reconnect snapshot announces nothing new.
    store.apply({
      kind: 'snapshot',
      data: { games: [gameView('G1', { lastSeq: 11 })], slot: null },
    })
    await flushPromises()
    expect(announcer().text()).toBe('Gone! BCN 3, POR 2, top 6th.')

    // visually hidden until focused: a screen-reader setting
    expect(w.get('button[aria-pressed]').classes()).toEqual(
      expect.arrayContaining(['sr-only', 'focus:not-sr-only']),
    )
    await w.get('button[aria-pressed]').trigger('click')
    expect(announceEnabled.value).toBe(false)
    expect(w.get('button[aria-pressed]').text()).toBe('Unmute announcements')
    store.apply({ kind: 'play', data: play('G1', 12, { imp: 3, txt: 'Again!' }) })
    await flushPromises()
    expect(announcer().text()).toBe('Gone! BCN 3, POR 2, top 6th.') // muted
    expect(items(w)).toHaveLength(2) // but still shown
  })

  it('a home run shows once, with the score after it, in the entry and the announcement (E7.1e)', async () => {
    const store = useLiveBoardStore()
    const w = mountTicker()
    const tied = summaryState({ score: [2, 2], inn: 6 })
    store.apply({
      kind: 'play',
      data: play('G1', 11, { t: 'home_run', imp: 3, rbi: 1, txt: 'Gone! BCN 3, POR 2.', s: tied }),
    })
    store.apply({
      kind: 'play',
      data: play('G1', 12, { t: 'runner_advance', imp: 1, s: tied }),
    })
    store.apply({
      kind: 'play',
      data: play('G1', 13, {
        t: 'run_scored',
        imp: 2,
        txt: 'Rivera scores.',
        s: summaryState({ score: [3, 2], inn: 6 }),
      }),
    })
    await flushPromises()
    expect(items(w)).toHaveLength(1)
    expect(items(w)[0]!.text()).toContain('BCN 3 · POR 2 · Top 6')
    expect(w.find('[data-test=announcer]').text()).toBe(
      'Gone! BCN 3, POR 2. BCN 3, POR 2, top 6th.',
    )
  })
})
