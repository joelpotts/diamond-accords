import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AbilityBadge from '../AbilityBadge.vue'
import AbilityItem from '@/components/ds/AbilityItem.vue'
import { byId, negativeFixture, shippedAbilities } from '@/test/abilityFixtures'

const badge = (ability = byId('clutch_gene'), size?: 'sm' | 'md') =>
  mount(AbilityBadge, { props: { ability, size }, attachTo: document.body })

describe('AbilityBadge', () => {
  it('shows the name, and the description on hover, focus and tap', async () => {
    const a = byId('clutch_gene')
    const w = badge(a)
    const btn = w.get('[data-test=ability-badge]')
    expect(btn.text()).toBe('Clutch Gene')
    expect(w.find('[role=tooltip]').exists()).toBe(false)

    await btn.trigger('mouseenter')
    expect(w.get('[role=tooltip]').text()).toBe(a.description)
    await btn.trigger('mouseleave')
    expect(w.find('[role=tooltip]').exists()).toBe(false)

    await btn.trigger('focus')
    expect(w.get('[role=tooltip]').text()).toBe(a.description)
    await btn.trigger('blur')
    expect(w.find('[role=tooltip]').exists()).toBe(false)

    // A tap toggles it, and Escape closes it.
    await btn.trigger('click')
    expect(btn.attributes('aria-expanded')).toBe('true')
    expect(w.find('[role=tooltip]').exists()).toBe(true)
    await btn.trigger('keydown', { key: 'Escape' })
    expect(w.find('[role=tooltip]').exists()).toBe(false)
    await btn.trigger('click')
    await btn.trigger('click')
    expect(w.find('[role=tooltip]').exists()).toBe(false)
    w.unmount()
  })

  it('is a focusable button whose tooltip is described by id (keyboard reachable)', async () => {
    const w = badge()
    const btn = w.get('button')
    expect(btn.attributes('type')).toBe('button')
    expect(btn.attributes('tabindex')).toBeUndefined() // a native button is in the tab order
    expect(btn.attributes('aria-describedby')).toBeUndefined()
    btn.element.focus()
    await btn.trigger('focus')
    const tip = w.get('[role=tooltip]')
    expect(btn.attributes('aria-describedby')).toBe(tip.attributes('id'))
    expect(btn.text()).toBe('Clutch Gene') // the accessible name is the ability's name
    w.unmount()
  })

  it('styles a negative ability apart, and says so to a screen reader', () => {
    const pos = badge(byId('night_owl'))
    const neg = badge(negativeFixture)
    expect(pos.get('[data-polarity]').attributes('data-polarity')).toBe('positive')
    expect(neg.get('[data-polarity]').attributes('data-polarity')).toBe('negative')
    expect(pos.get('button').classes().join(' ')).toContain('sky')
    expect(neg.get('button').classes().join(' ')).toContain('rose')
    expect(neg.get('.sr-only').text()).toBe('(drawback)')
    expect(pos.find('.sr-only').exists()).toBe(false)
    pos.unmount()
    neg.unmount()
  })

  it('has two sizes', () => {
    expect(badge(byId('night_owl'), 'sm').get('button').classes()).toContain('text-xs')
    expect(badge(byId('night_owl'), 'md').get('button').classes()).toContain('text-sm')
  })

  it('is plain text when there is no description (a feed line has only a name)', () => {
    const w = mount(AbilityBadge, {
      props: { ability: { id: 'clutch_gene', name: 'Clutch Gene' } },
    })
    expect(w.find('button').exists()).toBe(false)
    expect(w.get('[data-test=ability-badge]').text()).toBe('Clutch Gene')
  })
})

// The starters and the first catalog batch, all 21.
describe('the shipped abilities', () => {
  it('are all there', () => {
    expect(shippedAbilities).toHaveLength(21)
    expect(new Set(shippedAbilities.map((a) => a.id)).size).toBe(21)
  })

  it.each(shippedAbilities.map((a) => [a.id, a] as const))(
    '%s renders its name and description, and nothing else',
    async (_id, a) => {
      const w = mount(AbilityBadge, { props: { ability: a, size: 'md' } })
      await w.get('button').trigger('click')
      expect(w.text()).toBe(`${a.name}${a.description}`)
      // The Player page's item: the name, when it applies, the description.
      const item = mount(AbilityItem, { props: { ability: a } })
      expect(item.get('h3').text()).toBe(a.name)
      expect(item.get('p').text()).toBe(a.description)
    },
  )

  // §5.2: the lore, proc chances and amounts never reach the client.
  it('carry no faction, origin, proc chance or modifier fields', () => {
    const allowed = ['id', 'name', 'description', 'polarity', 'owner']
    for (const a of shippedAbilities) {
      expect(Object.keys(a).filter((k) => !allowed.includes(k))).toEqual([])
      expect(['positive', 'negative']).toContain(a.polarity)
    }
    const json = JSON.stringify(shippedAbilities).toLowerCase()
    for (const word of [
      'faction',
      'origin',
      'procchance',
      'proc_chance',
      'omnidyne',
      'synthexa',
      'gulp',
    ]) {
      expect(json).not.toContain(word)
    }
  })

  it('are all boons for now', () => {
    expect(shippedAbilities.every((a) => a.polarity === 'positive')).toBe(true)
  })
})
