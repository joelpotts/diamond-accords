import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import PlayByPlayFeed from '../PlayByPlayFeed.vue'
import { announceEnabled } from '@/utils/announce'
import { envelope } from '@/test/envelopes'
import type { EngineEvent } from '@/types/events'

function ev(
  seq: number,
  over: Partial<EngineEvent> & { inning?: number; half?: 'top' | 'bottom' } = {},
): EngineEvent {
  const base = envelope(seq)
  const { inning = 1, half = 'top', ...rest } = over
  return {
    ...base,
    simTime: { ...base.simTime, inning, half },
    narration: `Play ${seq}.`,
    importance: 1,
    state: { ...base.state, score: { away: 0, home: 0 } },
    ...rest,
  } as EngineEvent
}

beforeEach(() => {
  vi.useFakeTimers()
  announceEnabled.value = true
})
afterEach(() => vi.useRealTimers())

function feed(events: EngineEvent[], props: Record<string, unknown> = {}) {
  const state = reactive({ events, resetKey: 0 })
  const w = mount(PlayByPlayFeed, {
    props: {
      events: state.events,
      resetKey: state.resetKey,
      awayAbbrev: 'BCN',
      homeAbbrev: 'POR',
      ...props,
    },
  })
  return { w, state }
}
const rows = (w: ReturnType<typeof feed>['w']) =>
  w
    .findAll('[data-test=feed-list] li')
    .map((li) => (li.attributes('data-test') === 'separator' ? `# ${li.text()}` : li.text()))

describe('PlayByPlayFeed', () => {
  it('shows newest first, each half under its heading', () => {
    const { w } = feed([ev(1), ev(2), ev(3, { half: 'bottom' }), ev(4, { half: 'bottom' })])
    expect(rows(w)).toEqual([
      '# Bottom 1st',
      'Play 4.',
      'Play 3.',
      '# Top 1st',
      'Play 2.',
      'Play 1.',
    ])
    expect(w.get('[data-test=feed-list]').attributes('aria-label')).toBe('Play-by-play')
  })

  it('styles by importance, badges custom events, shows score changes and colour lines', () => {
    const { w } = feed([
      ev(1, { importance: 0 }),
      ev(2, { importance: 2 }),
      ev(3, {
        importance: 3,
        narration: 'Gone!\nWhat a shot.',
        state: { ...envelope(3).state, score: { away: 1, home: 0 } },
      }),
      ev(4, { source: 'ability:clutch_gene' }),
    ])
    const classes = (seq: number) => w.get(`[data-seq="${seq}"]`).classes()
    expect(classes(1)).toContain('text-xs')
    expect(classes(2)).toContain('border-l-4')
    expect(classes(3)).toContain('bg-amber-50')
    expect(w.get('[data-seq="3"] [data-test=score]').text()).toBe('BCN 1, POR 0')
    expect(w.get('[data-seq="3"] [data-test=color]').text()).toBe('What a shot.')
    expect(w.get('[data-seq="4"] [data-test=badge]').text()).toBe('Ability: Clutch Gene')
  })

  it('announces new plays once, not a snapshot, and not when muted', async () => {
    const { w } = feed([ev(1), ev(2)])
    const announcer = () => w.get('[data-test=feed-announcer]')
    await w.setProps({ events: [ev(1), ev(2), ev(3), ev(4), ev(5)] })
    vi.advanceTimersByTime(1000)
    await flushPromises()
    expect(announcer().text()).toBe('Play 3. Play 4. Play 5.')
    expect(announcer().attributes('aria-live')).toBe('polite')

    // A snapshot replaces the events: rebuilt, nothing said.
    await w.setProps({ events: [ev(40), ev(41)], resetKey: 1 })
    vi.advanceTimersByTime(1000)
    await flushPromises()
    expect(announcer().text()).toBe('Play 3. Play 4. Play 5.')
    expect(rows(w)).toEqual(['# Top 1st', 'Play 41.', 'Play 40.'])

    await w.get('input[type=checkbox]').setValue(false)
    expect(localStorage.getItem('a11y.announce')).toBe('off')
    expect(announcer().attributes('aria-live')).toBe('off')
    expect(announcer().text()).toBe('')
    await w.setProps({ events: [ev(40), ev(41), ev(42)] })
    vi.advanceTimersByTime(1000)
    await flushPromises()
    expect(announcer().text()).toBe('')
  })

  it('shows the latest maxItems plays, then more on request', async () => {
    const many = Array.from({ length: 1000 }, (_, i) => ev(i + 1))
    const { w } = feed(many)
    expect(w.findAll('[data-seq]')).toHaveLength(300)
    expect(w.get('[data-seq]').attributes('data-seq')).toBe('1000')
    await w.get('button').trigger('click')
    expect(w.findAll('[data-seq]')).toHaveLength(400)
  })

  it('shows an ability_triggered event with its badge and its narration line; imp 2 is a big play', () => {
    const triggered = ev(5, {
      type: 'custom',
      source: 'ability:clutch_gene',
      importance: 2,
      narration: 'Big spot, and Rivera lives for these.',
      payload: {
        subtype: 'ability_triggered',
        abilityId: 'clutch_gene',
        abilityName: 'Clutch Gene',
        polarity: 'positive',
      },
    } as Partial<EngineEvent>)
    const { w } = feed([ev(4), triggered])
    const li = w.get('[data-seq="5"]')
    expect(li.get('[data-test=ability-badge]').text()).toBe('Clutch Gene')
    expect(li.find('[data-test=badge]').exists()).toBe(false) // the badge replaces the label
    expect(li.text()).toContain('Big spot, and Rivera lives for these.')
    expect(li.attributes('data-imp')).toBe('2')
    expect(li.classes().join(' ')).toContain('border-sky-500')
  })
})
