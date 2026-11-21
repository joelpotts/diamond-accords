import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AbilityItem from '@/components/ds/AbilityItem.vue'
import { shippedAbilities } from '@/test/abilityFixtures'

describe('the shipped abilities', () => {
  it('are all there', () => {
    expect(shippedAbilities).toHaveLength(21)
    expect(new Set(shippedAbilities.map((a) => a.id)).size).toBe(21)
  })

  it.each(shippedAbilities.map((a) => [a.id, a] as const))(
    '%s renders its name and description, and nothing else',
    (_id, a) => {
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
