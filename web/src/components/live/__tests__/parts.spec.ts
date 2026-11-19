import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import MiniDiamond from '../MiniDiamond.vue'
import CountIndicator from '@/components/game/CountIndicator.vue'
import ConnectionStatus from '@/components/common/ConnectionStatus.vue'
import TeamChip from '@/components/common/TeamChip.vue'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { readableTextColor, relativeLuminance } from '@/utils/color'

beforeEach(() => setActivePinia(createPinia()))

describe('MiniDiamond', () => {
  it.each([
    [[false, false, false], 'Bases empty'],
    [[true, false, false], 'Runner on first'],
    [[false, false, true], 'Runner on third'],
    [[true, false, true], 'Runners on first and third'],
    [[false, true, true], 'Runners on second and third'],
    [[true, true, true], 'Bases loaded'],
  ])('%j → %s', ([first, second, third], label) => {
    const w = mount(MiniDiamond, { props: { first: first!, second: second!, third: third! } })
    expect(w.get('svg').attributes('aria-label')).toBe(label)
    expect(w.findAll('[data-on=true]')).toHaveLength([first, second, third].filter(Boolean).length)
  })
})

describe('CountIndicator', () => {
  it('lights the count and clamps it', () => {
    const w = mount(CountIndicator, { props: { balls: 3, strikes: 1, outs: 2, size: 'sm' } })
    expect(w.findAll('[data-on=true]')).toHaveLength(6)
    expect(w.get('[role=img]').attributes('aria-label')).toBe('3 balls, 1 strike, 2 outs')
    const over = mount(CountIndicator, { props: { balls: 4, strikes: 3, outs: 3 } })
    expect(over.findAll('[data-on=true]')).toHaveLength(7)
    const under = mount(CountIndicator, { props: { balls: -1, strikes: NaN, outs: 0 } })
    expect(under.findAll('[data-on=true]')).toHaveLength(0)
  })
})

describe('ConnectionStatus', () => {
  it('follows the Live stream', async () => {
    const store = useLiveBoardStore()
    const w = mount(ConnectionStatus)
    expect(w.text()).toBe('')
    expect(w.find('[aria-live=polite]').exists()).toBe(true)
    for (const [state, text] of [
      ['connecting', 'Connecting…'],
      ['open', 'Live'],
      ['reconnecting', 'Reconnecting…'],
    ] as const) {
      store.connection = state
      await w.vm.$nextTick()
      expect(w.text()).toBe(text)
    }
  })
})

describe('team colours', () => {
  it('picks readable text', () => {
    expect(readableTextColor('#002D72')).toBe('#ffffff') // dark blue
    expect(readableTextColor('#FFC72C')).toBe('#000000') // gold
    expect(readableTextColor('#fff')).toBe('#000000')
    expect(relativeLuminance('#000000')).toBe(0)
    expect(relativeLuminance('nonsense')).toBe(0)
  })

  it('TeamChip uses it', () => {
    const w = mount(TeamChip, { props: { abbrev: 'NAS', color: '#FFC72C' } })
    expect(w.get('span').attributes('style')).toContain('color: rgb(0, 0, 0)')
    expect(w.get('span').classes()).not.toContain('ring-1')
    // White would vanish on a white card: it gets an outline.
    expect(
      mount(TeamChip, { props: { abbrev: 'CAL', color: '#FFFFFF' } })
        .get('span')
        .classes(),
    ).toContain('ring-1')
  })
})
