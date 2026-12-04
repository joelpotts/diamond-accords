import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, type Router } from 'vue-router'
import { createAppRouter } from '@/router'
import PlayerView from '../PlayerView.vue'
import GearView from '../GearView.vue'
import LostAndFoundView from '../LostAndFoundView.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { playerId, teamFetch } from '@/test/teamFixtures'
import { gearFetch } from '@/test/gearFixtures'

afterEach(() => vi.unstubAllGlobals())

const settle = async () => {
  for (let i = 0; i < 6; i++) await flushPromises()
}

async function mountAt(component: object, path: string, props: Record<string, unknown> = {}) {
  const router: Router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  const w = mount(component, {
    props,
    global: { plugins: [router, queryPlugin()] },
    attachTo: document.body,
  })
  await settle()
  return { w, router }
}

const ANIMATION = /animate-|transition/

describe('PlayerView gear (E20.3)', () => {
  it('shows Bat, Glove and Kit: each piece with its badge, effect and provenance, or Empty', async () => {
    const calls: string[] = []
    vi.stubGlobal('fetch', teamFetch(calls))
    const ss = playerId('SS')
    const { w } = await mountAt(PlayerView, `/players/${ss}`, { id: ss })
    const slots = w.findAll('[data-test="gear-slots"] [data-slot]')
    expect(slots.map((s) => s.get('dt').text())).toEqual(['Bat', 'Glove', 'Kit'])
    const bat = slots[0]!
    expect(bat.get('[data-test="gear-link"]').text()).toBe("Hot Sauce's Thunderclap Bat")
    expect(bat.get('[data-test="gear-link"]').attributes('href')).toBe('/gear/piston-bat-0042')
    expect(bat.get('[data-test="gear-link"]').classes()).toContain('cursor-pointer')
    expect(bat.get('[data-rarity]').text()).toBe('Custom')
    expect(bat.get('[data-test="gear-serial"]').text()).toBe('Piston Bat #0042')
    expect(bat.get('[data-test="gear-effect"]').text()).toBe('Power +4 · Gap +2')
    expect(bat.get('[data-test="gear-provenance"]').text()).toBe('Issued before Season 1')
    expect(slots[1]!.get('[data-rarity]').text()).toBe('Prototype')
    expect(slots[1]!.get('[data-test="gear-provenance"]').text()).toBe(
      'Stolen from the Helios Blackout, Season 3',
    )
    expect(slots[2]!.get('[data-test="gear-empty"]').text()).toBe('Empty')
    expect(w.get('[data-test="lost-and-found-link"]').attributes('href')).toBe('/gear')
    expect(w.get('[data-test="gear"]').html()).not.toMatch(ANIMATION)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('a player without gear: three empty slots', async () => {
    vi.stubGlobal('fetch', teamFetch())
    const c = playerId('C')
    const { w } = await mountAt(PlayerView, `/players/${c}`, { id: c })
    expect(w.findAll('[data-test="gear-empty"]')).toHaveLength(3)
    w.unmount()
  })
})

describe('GearView', () => {
  it('shows the piece, its holder and its history', async () => {
    const calls: string[] = []
    vi.stubGlobal('fetch', gearFetch(calls))
    const { w } = await mountAt(GearView, '/gear/recoil-glove-0001', {
      serial: 'recoil-glove-0001',
    })
    expect(calls).toEqual(['/api/v1/gear/recoil-glove-0001'])
    expect(w.get('h1').text()).toBe('Recoil Glove MK-II')
    expect(w.get('[data-rarity]').text()).toBe('Prototype')
    expect(w.get('[data-test="serial-name"]').text()).toBe('Recoil Glove #0001')
    expect(w.get('[data-test="type-name"]').text()).toBe('Recoil Glove')
    expect(w.get('[data-test="effect"]').text()).toBe(
      'ArmStrength +4 · ArmAccuracy +2 · Cannon Arm',
    )
    expect(w.get('[data-test="holder-link"]').attributes('href')).toBe('/players/p_ss')
    expect(w.get('[data-test="holder-team-link"]').text()).toBe('Gulp City Snackhawks')
    expect(w.findAll('[data-test="history"] li').map((l) => l.text())).toEqual([
      'Issued before Season 1',
      'Stolen from the Helios Blackout, Season 3',
    ])
    expect(w.get('[data-test="lost-and-found-link"]').attributes('href')).toBe('/gear')
    expect(w.html()).not.toMatch(ANIMATION)
    expect(w.text()).not.toMatch(/faction|origin/i)
    w.unmount()
  })

  it('an unknown serial: No such piece of gear', async () => {
    vi.stubGlobal('fetch', gearFetch())
    const { w } = await mountAt(GearView, '/gear/nope-0001', { serial: 'nope-0001' })
    expect(w.get('[data-test="not-found"] h1').text()).toBe('No such piece of gear')
    w.unmount()
  })
})

describe('LostAndFoundView', () => {
  it('pages the Lost & Found 50 at a time', async () => {
    const calls: string[] = []
    vi.stubGlobal('fetch', gearFetch(calls, 60))
    const { w, router } = await mountAt(LostAndFoundView, '/gear')
    expect(w.get('h1').text()).toBe('Lost & Found')
    expect(calls).toEqual(['/api/v1/gear/lost-and-found?limit=50&offset=0'])
    const rows = w.findAll('[data-test="lost-and-found-table"] tbody tr')
    expect(rows).toHaveLength(50)
    expect(rows[0]!.findAll('td').map((td) => td.text())).toEqual([
      'Bat',
      'Gavel Bat #0001Standard',
      'Contact +3',
      'Season 2',
    ])
    expect(w.get('[data-test="previous"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="next"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.page).toBe('2')
    expect(calls).toContain('/api/v1/gear/lost-and-found?limit=50&offset=50')
    expect(w.findAll('[data-test="lost-and-found-table"] tbody tr')).toHaveLength(10)
    expect(w.get('[data-test="next"]').attributes('disabled')).toBeDefined()
    expect(w.html()).not.toMatch(ANIMATION)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('an empty Lost & Found says so', async () => {
    vi.stubGlobal('fetch', gearFetch([], 0))
    const { w } = await mountAt(LostAndFoundView, '/gear')
    expect(w.get('[data-test="empty"]').text()).toBe('Nothing here. Everything has been claimed.')
    w.unmount()
  })
})
