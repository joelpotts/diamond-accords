import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import Button from '../Button.vue'
import SelectField from '../SelectField.vue'
import StatBar from '../StatBar.vue'
import Pill from '../Pill.vue'
import NumberChip from '../NumberChip.vue'
import Glossary from '../Glossary.vue'
import GameCard from '../GameCard.vue'
import SectionTitle from '../SectionTitle.vue'

const router = () => ({ global: { plugins: [createAppRouter(createMemoryHistory())] } })

describe('DsButton', () => {
  it('draws a cut variant inside an unclipped focus-ring wrapper', () => {
    const w = mount(Button, {
      props: { to: '/schedule', size: 'lg' },
      attrs: { class: 'self-start', 'data-test': 'go' },
      slots: { default: 'View schedule' },
      ...router(),
    })
    // the wrapper takes the layout class and draws the ring; the link the rest
    expect(w.classes()).toEqual(expect.arrayContaining(['focus-ring-wrap', 'self-start']))
    const a = w.get('a')
    expect(a.attributes('href')).toBe('/schedule')
    expect(a.attributes('data-test')).toBe('go')
    expect(a.classes()).toEqual(expect.arrayContaining(['cut-md', 'bg-accent', 'min-h-12']))
    expect(a.classes()).not.toContain('self-start')
  })

  it('makes a typed button, passing disabled and listeners through', async () => {
    const disabled = mount(Button, { props: { variant: 'raised' }, attrs: { disabled: true } })
    expect(disabled.get('button').attributes('disabled')).toBeDefined()
    expect(disabled.get('button').classes()).toContain('bg-raised')

    let clicks = 0
    const w = mount(Button, { props: { variant: 'raised' }, attrs: { onClick: () => clicks++ } })
    expect(w.get('button').attributes('type')).toBe('button')
    await w.get('button').trigger('click')
    expect(clicks).toBe(1)
  })

  it('draws the uncut variants on the element itself, with its own focus ring', () => {
    const outline = mount(Button, {
      props: { variant: 'outline', pressed: true },
      attrs: { class: 'w-full' },
      slots: { default: 'Showing above' },
    })
    expect(outline.element.tagName).toBe('BUTTON')
    expect(outline.classes()).toEqual(
      expect.arrayContaining(['focus-ring', 'bg-accent-2', 'w-full']),
    )
    expect(outline.classes()).not.toContain('border-2')
    const link = mount(Button, { props: { variant: 'link', to: '/' }, ...router() })
    expect(link.element.tagName).toBe('A')
    expect(link.classes()).toEqual(expect.arrayContaining(['text-link', 'focus-ring']))
  })

  it('renders a plain span inside a card that is itself the link', () => {
    const w = mount(Button, { props: { as: 'span', variant: 'secondary', size: 'sm' } })
    const inner = w.get('span > span')
    expect(inner.attributes('type')).toBeUndefined()
    expect(inner.classes()).toEqual(expect.arrayContaining(['bg-accent-2', 'py-2.5']))
  })
})

describe('DsSelectField', () => {
  it('labels the select and reads a number model back as a number', async () => {
    const w = mount(SelectField<number>, {
      props: { label: 'Go to', modelValue: 1, 'onUpdate:modelValue': () => {} },
      attrs: { 'data-test': 'day-picker' },
      slots: { default: '<option value="1">1</option><option value="2">2</option>' },
    })
    expect(w.get('label').text()).toContain('Go to')
    const select = w.get('select')
    expect(select.attributes('data-test')).toBe('day-picker')
    await select.setValue('2')
    expect(w.emitted('update:modelValue')?.[0]).toEqual([2])
  })

  it('hides the label on phones only and has a compact phone size', () => {
    const w = mount(SelectField<string>, {
      props: { label: 'Theme', modelValue: 'a', hideLabel: 'mobile', compact: 'mobile' },
    })
    expect(w.get('label > span').classes()).toEqual(['sr-only', 'md:not-sr-only'])
    expect(w.get('select').classes()).toEqual(expect.arrayContaining(['text-sm', 'md:text-[15px]']))
  })
})

describe('DsStatBar', () => {
  const fill = (w: ReturnType<typeof mount>) => w.get('[data-test=bar-fill]')
  it('fills from the left, clamped to the track', () => {
    expect(fill(mount(StatBar, { props: { value: 0.5 } })).attributes('style')).toContain(
      'width: 50%',
    )
    expect(fill(mount(StatBar, { props: { value: 1.7 } })).attributes('style')).toContain(
      'width: 100%',
    )
    expect(
      mount(StatBar, { props: { value: 0.5 } })
        .find('[data-test=bar-tick]')
        .exists(),
    ).toBe(false)
  })

  it('grows from the centre tick when diverging: right and accent-2 up, left and muted down', () => {
    const up = mount(StatBar, { props: { value: 0.5, diverging: true } })
    expect(fill(up).attributes('style')).toContain('left: 50%')
    expect(fill(up).attributes('style')).toContain('width: 25%')
    expect(fill(up).classes()).toContain('bg-accent-2')
    const down = mount(StatBar, { props: { value: -1, diverging: true } })
    expect(fill(down).attributes('style')).toContain('right: 50%')
    expect(fill(down).attributes('style')).toContain('width: 50%')
    expect(fill(down).classes()).toContain('bg-muted')
    expect(down.find('[data-test=bar-tick]').exists()).toBe(true)
    expect(down.attributes('aria-hidden')).toBe('true')
  })
})

describe('DsPill and DsNumberChip', () => {
  it('outlines the muted pill in two cut layers, with attributes on the text', () => {
    const w = mount(Pill, {
      props: { tone: 'muted' },
      attrs: { 'data-col': 'streak' },
      slots: { default: 'L2' },
    })
    expect(w.classes()).toEqual(expect.arrayContaining(['cut-sm', 'bg-line', 'p-0.5']))
    const inner = w.get('[data-col=streak]')
    expect(inner.text()).toBe('L2')
    expect(inner.classes()).toContain('cut-sm-in')
    const win = mount(Pill, { attrs: { 'data-col': 'streak' }, slots: { default: 'W3' } })
    expect(win.get('[data-col=streak]').classes()).toContain('bg-accent-2')
  })

  it('cuts and fills only the highlighted number', () => {
    expect(mount(NumberChip, { props: { highlight: true } }).classes()).toContain('cut-sm')
    expect(mount(NumberChip).classes()).toEqual(expect.arrayContaining(['text-muted']))
    expect(mount(NumberChip).classes()).not.toContain('cut-sm')
  })
})

describe('DsGlossary', () => {
  const items = [
    { term: 'Wins', abbr: 'W', text: 'Games won.' },
    { term: 'Losses', abbr: 'L', text: 'Games lost.' },
  ]
  it('lists the cards, marking the current one', () => {
    const w = mount(Glossary, { props: { items, current: 'L' } })
    const cards = w.findAll('dl > div')
    expect(cards.map((c) => c.get('dt').text())).toEqual(['Wins W', 'Losses L'])
    expect(cards[1]!.classes()).toContain('border-accent-2')
    expect(cards[0]!.classes()).toContain('border-line')
    expect(w.classes()).toContain('grid')
  })

  it('hides the list on phones only when collapsed', () => {
    const w = mount(Glossary, { props: { items, collapsed: true } })
    expect(w.classes()).toEqual(expect.arrayContaining(['hidden', 'md:grid']))
  })
})

describe('DsGameCard', () => {
  const teams = [
    { key: 'away', abbrev: 'AAA', name: 'Away Team', score: 2, leading: false },
    { key: 'home', abbrev: 'HHH', name: 'Home Team', score: 5, leading: true },
  ]
  it('shows both teams, the leader in bold, and the status slot', () => {
    const w = mount(GameCard, { props: { teams }, slots: { status: '<span>FINAL</span>' } })
    expect(w.text()).toContain('FINAL')
    expect(w.get('[data-test=home] [data-test=team-name]').classes()).toContain('font-bold')
    expect(w.get('[data-test=away] [data-test=team-name]').classes()).toContain('text-muted')
    expect(w.findAll('[data-test=score]').map((s) => s.text())).toEqual(['2', '5'])
  })

  it('leaves the scores out before the game and uses the smaller Schedule size', () => {
    const w = mount(GameCard, { props: { teams, showScore: false, size: 'md' } })
    expect(w.find('[data-test=score]').exists()).toBe(false)
    expect(w.get('[data-test=home]').attributes('data-side')).toBe('home')
  })
})

describe('DsSectionTitle', () => {
  it('puts an eyebrow over the larger panel heading', () => {
    const w = mount(SectionTitle, {
      props: { eyebrow: 'Skyline League', size: 'lg' },
      slots: { default: 'Heights' },
    })
    expect(w.get('.label-mono').text()).toBe('Skyline League')
    expect(w.get('h2').classes()).toContain('text-[22px]')
    expect(w.get('h2').text()).toBe('Heights')
  })
})
