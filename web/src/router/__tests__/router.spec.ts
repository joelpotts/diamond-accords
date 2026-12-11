import { describe, expect, it } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter, routes } from '../index'

describe('router', () => {
  const router = createAppRouter(createMemoryHistory())

  it('resolves every route', () => {
    const cases: [string, string][] = [
      ['/', 'live-board'],
      ['/games/G1', 'game'],
      ['/games/G1/replay', 'game-replay'],
      ['/schedule', 'schedule'],
      ['/standings', 'standings'],
      ['/teams/t_1', 'team'],
      ['/players/p_1', 'player'],
      ['/leaders', 'leaders'],
      ['/offseason', 'offseason'],
      ['/history', 'history'],
      ['/gear', 'lost-and-found'],
      ['/gear/piston-bat-0042', 'gear'],
      ['/admin', 'admin'],
      ['/no/such/page', 'not-found'],
    ]
    for (const [path, name] of cases) expect(router.resolve(path).name).toBe(name)
    expect(router.resolve('/games/G1').params.id).toBe('G1')
    expect(router.resolve('/gear/piston-bat-0042').params.serial).toBe('piston-bat-0042')
    expect(cases.map((c) => c[1]).sort()).toEqual(routes.map((r) => String(r.name)).sort())
  })

  it('lazy-loads every view and loads each one', async () => {
    for (const r of routes) {
      expect(typeof r.component).toBe('function')
      const mod = await (r.component as () => Promise<{ default: unknown }>)()
      expect(mod.default).toBeTruthy()
    }
  })

  it('sets the page title', async () => {
    await router.push('/standings')
    expect(document.title).toBe('Standings · Diamond Accords')
    await router.push('/nope')
    expect(document.title).toBe('Not found · Diamond Accords')
  })
})
