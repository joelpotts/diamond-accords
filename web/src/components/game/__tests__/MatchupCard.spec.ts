import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import MatchupCard from '../MatchupCard.vue'
import type { LastSeason } from '@/game/lastSeason'
import type { PlayerMeta } from '@/composables/useGamePlayers'

const player: PlayerMeta = {
  player: { id: 'p_1', firstName: 'Sam', lastName: 'Abe', displayName: 'Sam Abe' },
  order: 1,
  pos: 'CF',
  bats: 'R',
  throws: 'R',
  ratings: null,
  side: 'away',
}

const mountCard = (props: { role: 'batter' | 'pitcher'; last?: LastSeason }) =>
  mount(MatchupCard, {
    props: { today: '', player, ...props },
    global: { plugins: [createAppRouter(createMemoryHistory())] },
  })

describe('MatchupCard: the last season box (E17.3)', () => {
  it("a batter's last season: AVG · HR, with the season's name as a title", () => {
    const w = mountCard({
      role: 'batter',
      last: { label: 'Last season', title: 'Season 4', line: { avg: 0.3125, hr: 7 } },
    })
    expect(w.get('[data-test="last-label"]').text()).toBe('Last season')
    expect(w.get('[data-test="last-label"]').attributes('title')).toBe('Season 4')
    expect(w.get('[data-test="season"]').text()).toBe('.313 AVG · 7 HR')
  })

  it("a pitcher's: ERA", () => {
    const w = mountCard({ role: 'pitcher', last: { label: 'Last season', line: { era: 3.1 } } })
    expect(w.get('[data-test="season"]').text()).toBe('3.10 ERA')
  })

  it('a first season: "First season" and a dash', () => {
    const w = mountCard({ role: 'batter', last: { label: 'First season' } })
    expect(w.get('[data-test="last-label"]').text()).toBe('First season')
    expect(w.get('[data-test="season"]').text()).toBe('—')
  })

  it('before the player loads: "Last season" and a dash', () => {
    const w = mountCard({ role: 'batter' })
    expect(w.get('[data-test="last-label"]').text()).toBe('Last season')
    expect(w.get('[data-test="season"]').text()).toBe('—')
  })
})
