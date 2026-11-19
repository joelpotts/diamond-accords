import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import RatingBar from '../RatingBar.vue'
import PlayerCard from '../PlayerCard.vue'
import { createAppRouter } from '@/router'
import { byId } from '@/test/abilityFixtures'
import type { PlayerMeta } from '@/composables/useGamePlayers'

const router = createAppRouter(createMemoryHistory())
const card = (props: Record<string, unknown>) =>
  mount(PlayerCard, { props: props as never, global: { plugins: [router] } })

const rivera: PlayerMeta = {
  side: 'away',
  player: { id: 'p_9', firstName: 'Diego', lastName: 'Rivera', displayName: 'Diego Rivera' },
  order: 3,
  pos: 'CF',
  bats: 'L',
  throws: 'R',
  ratings: { batting: 55, power: 35, running: 75, overall: 60, pitching: 0 },
}
const okafor: PlayerMeta = {
  ...rivera,
  player: { ...rivera.player, id: 'p_1', displayName: 'Ade Okafor' },
  pos: 'P',
  ratings: { ...rivera.ratings!, pitching: 70 },
}

describe('RatingBar', () => {
  it.each([
    [35, 'low'],
    [50, 'mid'],
    [75, 'high'],
  ])('%i is %s, with the number and the average mark', (value, band) => {
    const w = mount(RatingBar, { props: { label: 'Power', value } })
    expect(w.get('[data-band]').attributes('data-band')).toBe(band)
    expect(w.get('[data-test=value]').text()).toBe(String(value))
    expect(w.get('[data-test=fill]').attributes('style')).toContain(`width: ${value}%`)
    expect(w.find('[data-test=average]').exists()).toBe(true)
  })
})

describe('PlayerCard', () => {
  it('shows the batter: name, position, hand, today, ratings', () => {
    const w = card({ role: 'batter', player: rivera, today: '1-for-2, 2B, BB, K' })
    expect(w.get('[data-test=name]').attributes('href')).toBe('/players/p_9')
    expect(w.text()).toContain('Diego Rivera · CF · Bats L')
    expect(w.get('[data-test=today]').text()).toBe('Today 1-for-2, 2B, BB, K')
    expect(w.findAll('[data-band]').map((b) => b.attributes('data-band'))).toEqual([
      'mid',
      'low',
      'high',
    ])
    expect(w.find('[data-test=season]').exists()).toBe(false)
  })

  it('shows the pitcher: throws, pitches, pitching and batting bars', () => {
    const w = card({
      role: 'pitcher',
      player: okafor,
      today: '5.1 IP, 4 H, 2 R, 1 BB, 6 K',
      pitches: 78,
    })
    expect(w.text()).toContain('Ade Okafor · P · Throws R')
    expect(w.get('[data-test=pitches]').text()).toBe('Pitches 78')
    expect(w.findAll('[data-band]')).toHaveLength(2)
    expect(w.text()).not.toContain('Stamina')
  })

  it('shows the season line when known', () => {
    expect(
      card({ role: 'batter', player: rivera, today: '', season: { avg: 0.287, hr: 14 } })
        .get('[data-test=season]')
        .text(),
    ).toBe('Season AVG .287 · HR 14')
    expect(
      card({ role: 'pitcher', player: okafor, today: '', season: { era: 3.411 } })
        .get('[data-test=season]')
        .text(),
    ).toBe('Season ERA 3.41')
  })

  it('handles loading and unknown players', () => {
    expect(
      card({ role: 'batter', today: '', loading: true }).find('[data-test=loading]').exists(),
    ).toBe(true)
    expect(card({ role: 'batter', today: '' }).get('[data-test=unknown]').text()).toBe(
      'Unknown player',
    )
  })

  it('shows the abilities as small badges, and none without them', () => {
    const w = card({
      role: 'batter',
      player: rivera,
      today: '0-for-0',
      abilities: [byId('clutch_gene'), byId('night_owl')],
    })
    const badges = w.findAll('[data-test=abilities] [data-test=ability-badge]')
    expect(badges.map((b) => b.text())).toEqual(['Clutch Gene', 'Night Owl'])
    expect(badges[0]!.classes()).toContain('text-xs')
    expect(w.get('[data-test=abilities]').attributes('aria-label')).toBe('Abilities')
    expect(
      card({ role: 'batter', player: rivera, today: '', abilities: [] })
        .find('[data-test=abilities]')
        .exists(),
    ).toBe(false)
    expect(
      card({ role: 'batter', player: rivera, today: '' }).find('[data-test=abilities]').exists(),
    ).toBe(false)
  })
})
