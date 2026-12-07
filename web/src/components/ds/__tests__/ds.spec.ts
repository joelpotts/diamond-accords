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
import GlossarySection from '../GlossarySection.vue'
import GameCard from '../GameCard.vue'
import SectionTitle from '../SectionTitle.vue'
import StatTile from '../StatTile.vue'
import RatingRow from '../RatingRow.vue'
import AbilityTag from '../AbilityTag.vue'
import Overall from '../Overall.vue'
import PositionTag from '../PositionTag.vue'
import EmptyState from '../EmptyState.vue'
import TeamBadge from '../TeamBadge.vue'
import MonoTag from '../MonoTag.vue'
import ToggleGroup from '../ToggleGroup.vue'
import RatingDetailRow from '../RatingDetailRow.vue'
import AbilityItem from '../AbilityItem.vue'
import CrownBadge from '../CrownBadge.vue'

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

  it('cuts and fills only the toned numbers, at the design sizes', () => {
    const lead = mount(NumberChip, { props: { tone: 'accent-2', size: 40 } })
    expect(lead.classes()).toEqual(expect.arrayContaining(['cut-sm', 'bg-accent-2', 'size-10']))
    expect(mount(NumberChip, { props: { tone: 'inverse' } }).classes()).toContain('bg-text')
    expect(mount(NumberChip).classes()).toEqual(expect.arrayContaining(['text-muted', 'size-8']))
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

  it('hides the list when collapsed', () => {
    const w = mount(Glossary, { props: { items, collapsed: true } })
    expect(w.classes()).toContain('hidden')
    expect(w.classes()).not.toContain('grid')
  })
})

describe('DsGlossarySection', () => {
  const items = [
    { term: 'Wins', abbr: 'W', text: 'Games won.' },
    { term: 'Losses', abbr: 'L', text: 'Games lost.' },
  ]
  it('is folded away until the toggle opens it, on every screen', async () => {
    const w = mount(GlossarySection, { props: { items, title: 'Reading the standings' } })
    expect(w.get('h2').text()).toContain('Reading the standings')
    const toggle = w.get('[data-test=glossary-toggle]')
    expect(toggle.classes()).not.toContain('md:hidden')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.attributes('aria-controls')).toBe('glossary-list')
    expect(toggle.text()).toBe('Show all 2')
    expect(w.get('[data-test=glossary]').classes()).toContain('hidden')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.text()).toBe('Hide')
    expect(w.get('[data-test=glossary]').classes()).toContain('grid')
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

describe('Team page pieces', () => {
  it('shows a stat tile value above its label, with the code when abbreviated', () => {
    const w = mount(StatTile, {
      props: { label: 'Earned run avg.', value: '2.94', abbr: 'ERA', variant: 'abbreviated' },
    })
    expect(w.classes()).toContain('flex-col-reverse')
    expect(w.get('dt').text()).toBe('Earned run avg. ERA')
    expect(w.get('dd').text()).toBe('2.94')
    expect(
      mount(StatTile, { props: { label: 'x', value: 1, variant: 'highlight' } })
        .get('dd')
        .classes(),
    ).toContain('text-link')
  })

  it('draws a rating against the league average: accent-2 from 50, muted below, a tick at 50', () => {
    const hi = mount(RatingRow, { props: { label: 'Power', value: 71 } })
    expect(hi.get('[data-test=rating-value]').text()).toBe('71')
    expect(hi.get('[data-test=bar-fill]').attributes('style')).toContain('width: 71%')
    expect(hi.get('[data-test=bar-fill]').classes()).toContain('bg-accent-2')
    expect(hi.find('[data-test=bar-tick]').exists()).toBe(true)
    const lo = mount(RatingRow, {
      props: { label: 'Running', value: 40, size: 'lg', track: 'surface' },
    })
    expect(lo.get('[data-test=bar-fill]').classes()).toContain('bg-muted')
    expect(lo.get('[aria-hidden]').classes()).toEqual(
      expect.arrayContaining(['h-2.5', 'bg-surface']),
    )
  })

  it('opens an ability tag description on focus and closes it on Escape', async () => {
    const ability = {
      id: 'a',
      name: 'Speed Demon',
      description: '+10 Running.',
      polarity: 'positive' as const,
    }
    // the description is teleported to the body, clear of a card's clip-path
    const w = mount(AbilityTag, { props: { ability }, attachTo: document.body })
    const tip = () => document.body.querySelector('[role=tooltip]')
    expect(tip()).toBeNull()
    await w.get('button').trigger('focus')
    expect(tip()!.textContent).toBe('+10 Running.')
    expect(w.get('button').attributes('aria-describedby')).toBe(tip()!.id)
    await w.get('button').trigger('keydown', { key: 'Escape' })
    expect(tip()).toBeNull()
    w.unmount()
    const neg = mount(AbilityTag, {
      props: { ability: { ...ability, polarity: 'negative' as const } },
    })
    expect(neg.get('button').text()).toBe('Speed Demon (drawback)')
    expect(neg.get('button').classes()).not.toContain('bg-raised')
  })

  it('labels the overall rating and sizes the position', () => {
    expect(mount(Overall, { props: { value: 62, size: 'lg' } }).attributes('aria-label')).toBe(
      'Overall 62',
    )
    expect(
      mount(PositionTag, { props: { size: 'sm' }, slots: { default: 'CF' } }).classes(),
    ).toContain('h-[30px]')
  })

  it('makes the empty state heading the h1 when asked', () => {
    const w = mount(EmptyState, { props: { id: 'x', title: 'Team not found', level: 1 } })
    expect(w.get('h1').text()).toBe('Team not found')
    expect(
      mount(EmptyState, { props: { id: 'y', title: 'z' } })
        .find('h2')
        .exists(),
    ).toBe(true)
  })
})

describe('Player page pieces', () => {
  it('rings a team badge in two cut layers, the colour on the inner one', () => {
    const w = mount(TeamBadge, {
      props: { abbrev: 'HAM', color: '#E0251B', size: 'xs', ring: true },
    })
    expect(w.classes()).toEqual(expect.arrayContaining(['cut-sm', 'bg-line', 'p-0.5']))
    const inner = w.get('[data-test=team-badge]')
    expect(inner.classes()).toEqual(expect.arrayContaining(['cut-sm-in', 'w-11']))
    expect(inner.attributes('style')).toContain('background-color')
  })

  it('lays a season tile out with the name and code left and the number right', () => {
    const w = mount(StatTile, {
      props: { label: 'Batting average', abbr: 'AVG', value: '.354', variant: 'season' },
    })
    expect(w.get('dt').text()).toBe('Batting average')
    expect(w.text()).toContain('AVG')
    expect(w.get('dd').text()).toBe('.354')
    expect(w.get('dd').classes()).toContain('text-[30px]')
  })

  it('explains a rating: description, verdict in link colour from 50, the 12px bar', () => {
    const w = mount(RatingDetailRow, {
      props: { label: 'Running', value: 72, description: 'Speed.' },
    })
    expect(w.text()).toContain('Speed.')
    expect(w.get('[data-test=verdict]').text()).toBe('Great')
    expect(w.get('[data-test=verdict]').classes()).toContain('text-link')
    expect(w.get('[aria-hidden]').classes()).toContain('h-3')
    const low = mount(RatingDetailRow, { props: { label: 'Power', value: 41 } })
    expect(low.get('[data-test=verdict]').text()).toBe('Below average')
    expect(low.get('[data-test=verdict]').classes()).toContain('text-muted')
  })

  it('tags an ability with when it applies, and marks a drawback', () => {
    const ability = {
      id: 'x',
      name: 'Speed Demon',
      description: '+10 Running.',
      polarity: 'positive' as const,
      owner: 'runner' as const,
    }
    const w = mount(AbilityItem, { props: { ability } })
    expect(w.get('h3').text()).toBe('Speed Demon')
    expect(w.get('[data-test=ability-when]').text()).toBe('Baserunning')
    expect(w.get('p').text()).toBe('+10 Running.')
    const neg = mount(AbilityItem, {
      props: { ability: { ...ability, polarity: 'negative' as const }, boxed: true },
    })
    expect(neg.get('h3').text()).toBe('Speed Demon (drawback)')
    expect(neg.get('[data-test=ability-when]').text()).toBe('Drawback')
    expect(neg.classes()).toContain('border-muted')
  })

  it('draws a chip as a thin-lined count', () => {
    expect(mount(MonoTag, { props: { variant: 'chip' } }).classes()).toEqual(
      expect.arrayContaining(['border', 'text-[10px]', 'text-text']),
    )
  })
})

describe('Game page pieces', () => {
  it('MonoTag tones colour fills and outlines', () => {
    const tag = (
      variant: 'fill' | 'outline',
      tone: 'muted' | 'accent' | 'accent-2' | 'link' | 'text',
    ) => mount(MonoTag, { props: { variant, tone }, slots: { default: 'X' } }).classes()
    expect(tag('fill', 'muted')).toEqual(expect.arrayContaining(['bg-raised', 'text-muted']))
    expect(tag('fill', 'accent')).toEqual(expect.arrayContaining(['bg-accent', 'text-on-accent']))
    expect(tag('fill', 'accent-2')).toEqual(
      expect.arrayContaining(['bg-accent-2', 'text-on-accent-2']),
    )
    expect(tag('outline', 'link')).toEqual(
      expect.arrayContaining(['border-2', 'border-link', 'text-link']),
    )
    expect(tag('outline', 'text')).toEqual(expect.arrayContaining(['border-line', 'text-text']))
  })

  it('ToggleGroup dense narrows the buttons on phones and keeps labels on one line', () => {
    const options = [
      { value: 'a', label: 'Box score' },
      { value: 'b', label: 'Spray chart' },
    ]
    const plain = mount(ToggleGroup, { props: { label: 'X', options, modelValue: 'a' } })
    expect(plain.get('button').classes()).toContain('px-5')
    const dense = mount(ToggleGroup, {
      props: { label: 'X', options, modelValue: 'a', dense: true },
    })
    expect(dense.get('button').classes()).toEqual(
      expect.arrayContaining(['px-2', 'md:px-5', 'whitespace-nowrap']),
    )
  })
})

describe('DsCrownBadge', () => {
  it('draws nothing for 0, one crown per crown, and names them for screen readers', () => {
    expect(
      mount(CrownBadge, { props: { crowns: 0 } })
        .find('[data-test="crown-badge"]')
        .exists(),
    ).toBe(false)
    const one = mount(CrownBadge, { props: { crowns: 1 } })
    expect(one.findAll('svg')).toHaveLength(1)
    expect(one.get('.sr-only').text()).toBe('1 crown')
    const two = mount(CrownBadge, { props: { crowns: 2, size: 'md' } })
    expect(two.findAll('svg')).toHaveLength(2)
    expect(two.findAll('svg').every((s) => s.attributes('aria-hidden') === 'true')).toBe(true)
    expect(two.get('.sr-only').text()).toBe('2 crowns')
    expect(two.get('svg').classes()).toContain('h-[18px]')
    // static, and no tooltip saying what crowns lead to
    expect(two.html()).not.toMatch(/animate-|transition|title=/)
  })
})
