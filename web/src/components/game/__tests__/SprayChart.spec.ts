import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SprayChart from '../SprayChart.vue'
import ndjson from '../../../test/fixtures/game.ndjson?raw'
import { pairBallsInPlay } from '@/game/sprayModel'
import type { EngineEvent } from '@/types/events'
import type { PlayerMeta } from '@/composables/useGamePlayers'

// The recorded game (jsdom can't read files, so it comes in as text).
const fixtureEvents = ndjson
  .trim()
  .split('\n')
  .map((l) => JSON.parse(l) as EngineEvent)

const players = new Map<string, PlayerMeta>([
  [
    'p_3',
    {
      side: 'away',
      order: 3,
      pos: 'CF',
      player: { id: 'p_3', firstName: 'Ann', lastName: 'Cole', displayName: 'Ann Cole' },
    },
  ] as unknown as [string, PlayerMeta],
])

const mountChart = (events = fixtureEvents) =>
  mount(SprayChart, {
    props: { events, players, awayAbbrev: 'AAA', homeAbbrev: 'HHH' },
    attachTo: document.body,
  })

describe('SprayChart', () => {
  it('draws a marker per ball in play, and the label and table agree', () => {
    const pts = pairBallsInPlay(fixtureEvents)
    const w = mountChart()
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(pts.length)
    expect(w.findAll('[data-test=spray-row]')).toHaveLength(pts.length)
    expect(w.get('[data-test=spray-svg]').attributes('aria-label')).toMatch(
      new RegExp(`^${pts.length} balls in play: \\d+ hits, \\d+ outs`),
    )
    expect(w.get('[data-test=spray-svg]').attributes('role')).toBe('img')
  })

  it('shows estimated points faded, coloured by result in theme tokens', () => {
    const w = mountChart()
    const faded = w.findAll('[data-estimated=true] path[opacity="0.4"]')
    expect(faded.length).toBeGreaterThan(0)
    expect(w.findAll('[data-estimated=false] path[opacity="1"]').length).toBeGreaterThan(0)
    for (const p of w.findAll('[data-test=spray-point] path'))
      expect(p.attributes('fill')).toMatch(/^var\(--/)
  })

  it('the team filter hides the other team', async () => {
    const w = mountChart()
    const away = pairBallsInPlay(fixtureEvents).filter((p) => p.battingSide === 'away').length
    await w.get('[data-test=spray-team] [data-value=away]').trigger('click')
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(away)
    expect(w.get('[data-test=spray-svg]').attributes('aria-label')).toContain(`${away} balls`)
    await w.get('[data-test=spray-team] [data-value=home]').trigger('click')
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(
      pairBallsInPlay(fixtureEvents).length - away,
    )
  })

  it('the batter filter keeps one batter, named from the lineups', async () => {
    const w = mountChart()
    const opts = w.findAll('[data-test=spray-batter] option').map((o) => o.text())
    expect(opts).toContain('Ann Cole')
    await w.get('[data-test=spray-batter]').setValue('p_3')
    const n = pairBallsInPlay(fixtureEvents).filter((p) => p.batterId === 'p_3').length
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(n)
  })

  it('every point is focusable with a tooltip, and arrows move between them', async () => {
    const w = mountChart()
    const pts = w.findAll('[data-test=spray-point]')
    expect(pts.filter((p) => p.attributes('tabindex') === '0')).toHaveLength(1)
    await pts[0]!.trigger('focus')
    expect(w.get('[data-test=spray-tooltip]').text()).toMatch(
      /^Top 1 · .+ · .+ · .+, [\d.]+ mph, -?[\d.]+° · ~?\d+ ft$/,
    )
    await pts[0]!.trigger('keydown', { key: 'ArrowRight' })
    expect(document.activeElement).toBe(pts[1]!.element)
    w.unmount()
  })

  it('puts a ball hit toward left field on the left half', () => {
    const w = mountChart()
    const i = pairBallsInPlay(fixtureEvents).findIndex((p) => p.spray <= -20)
    expect(i).toBeGreaterThanOrEqual(0)
    const d = w.findAll('[data-test=spray-point]')[i]!.get('path').attributes('d')!
    expect(Number(d.match(/^M(-?[\d.]+)/)![1])).toBeLessThan(0)
  })

  it('says so when nothing has been hit', () => {
    const w = mountChart([])
    expect(w.text()).toContain('No balls in play yet.')
    expect(w.get('[data-test=spray-svg]').attributes('aria-label')).toBe(
      '0 balls in play: 0 hits, 0 outs',
    )
  })

  it('has a legend for colour, shape and fading, and no animation', () => {
    const w = mountChart()
    const t = w.get('[data-test=spray-legend]').text()
    for (const s of ['Out', 'Hit', 'Home run', 'Error', 'Ground ball', 'Pop-up', 'estimated']) {
      expect(t).toContain(s)
    }
    expect(w.html()).not.toMatch(/animate|transition/)
  })
})
