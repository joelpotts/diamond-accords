import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import LineScore from '../LineScore.vue'
import BoxScore from '../BoxScore.vue'
import { createAppRouter } from '@/router'
import type { LineScoreModel } from '@/game/lineScore'
import type { BoxScoreDTO, TeamBoxDTO } from '@/types/api'

const model = (away: number[], home: number[]): LineScoreModel => ({
  innings: { away, home },
  totals: {
    away: { r: away.reduce((a, b) => a + b, 0), h: 7, e: 1 },
    home: { r: home.reduce((a, b) => a + b, 0), h: 9, e: 0 },
  },
})
const cells = (w: ReturnType<typeof mount>, side: string) =>
  w.findAll(`[data-test=row-${side}] td`).map((td) => td.text())

describe('LineScore', () => {
  it('shows innings, R/H/E, the current half, and blanks for unplayed', () => {
    const w = mount(LineScore, {
      props: {
        model: model([0, 1, 0], [2, 0]),
        awayAbbrev: 'BCN',
        homeAbbrev: 'POR',
        current: { inning: 3, half: 'bottom' },
      },
    })
    expect(w.findAll('thead th')).toHaveLength(1 + 9 + 3)
    expect(cells(w, 'away').slice(0, 4)).toEqual(['0', '1', '0', ''])
    expect(cells(w, 'home').slice(-3)).toEqual(['2', '9', '0'])
    expect(w.findAll('[data-current]')).toHaveLength(1)
    expect(w.get('caption').text()).toBe('Line score')
    expect(w.findAll('th[scope=row]').map((t) => t.text())).toEqual(['BCN', 'POR'])
  })

  it('shows X when the home team leads and did not bat in the last half', () => {
    const w = mount(LineScore, {
      props: {
        model: model([0, 0, 0, 0, 0, 0, 0, 0, 1], [0, 0, 2, 0, 0, 0, 0, 0]),
        awayAbbrev: 'A',
        homeAbbrev: 'H',
        final: true,
      },
    })
    expect(cells(w, 'home')[8]).toBe('X')
    expect(w.findAll('[data-current]')).toHaveLength(0)
  })

  it('grows for extra innings', () => {
    const w = mount(LineScore, {
      props: {
        model: model(Array(11).fill(0), [...Array(10).fill(0), 1]),
        awayAbbrev: 'A',
        homeAbbrev: 'H',
        final: true,
      },
    })
    expect(w.findAll('thead th')).toHaveLength(1 + 11 + 3)
    expect(cells(w, 'home')[10]).toBe('1')
  })
})

const player = (id: string, last: string) => ({
  id,
  firstName: 'X',
  lastName: last,
  displayName: `X ${last}`,
})
const team = (abbrev: string, decision: 'W' | 'L'): TeamBoxDTO => ({
  team: { id: `t_${abbrev}`, abbrev, city: 'City', name: abbrev, colors: ['#000', '#fff'] },
  batting: [
    {
      player: player(`${abbrev}1`, 'Rivera'),
      order: 1,
      pos: 'CF',
      pa: 4,
      ab: 4,
      r: 1,
      h: 2,
      d2b: 1,
      d3b: 0,
      hr: 1,
      rbi: 2,
      bb: 0,
      so: 1,
      hbp: 0,
      sb: 0,
      cs: 0,
      sf: 0,
      sh: 0,
      lob: 1,
    },
    {
      player: player(`${abbrev}2`, 'Soto'),
      order: 2,
      pos: 'SS',
      pa: 4,
      ab: 3,
      r: 0,
      h: 1,
      d2b: 2,
      d3b: 0,
      hr: 0,
      rbi: 0,
      bb: 1,
      so: 0,
      hbp: 0,
      sb: 0,
      cs: 0,
      sf: 0,
      sh: 0,
      lob: 0,
    },
  ],
  pitching: [
    {
      player: player(`${abbrev}P`, 'Okafor'),
      ip: '6.1',
      outs: 19,
      bf: 25,
      h: 4,
      r: 2,
      er: 1,
      bb: 1,
      so: 6,
      hbp: 0,
      hr: 1,
      pitches: 92,
      strikes: 60,
      decision,
    },
  ],
  fielding: [{ player: player(`${abbrev}2`, 'Soto'), pos: 'SS', po: 2, a: 3, e: 1, dp: 1 }],
  totals: {
    pa: 8,
    ab: 7,
    r: 1,
    h: 3,
    d2b: 1,
    d3b: 0,
    hr: 1,
    rbi: 2,
    bb: 1,
    so: 1,
    hbp: 0,
    sb: 0,
    cs: 0,
    sf: 0,
    sh: 0,
    lob: 3,
    e: 1,
  },
})
const box: BoxScoreDTO = {
  gameId: 'G1',
  status: 'final',
  partial: false,
  asOfSeq: 600,
  teams: { away: team('BCN', 'W'), home: team('POR', 'L') },
  decisions: null,
}

describe('BoxScore', () => {
  const w = mount(BoxScore, {
    props: { box },
    global: { plugins: [createAppRouter(createMemoryHistory())] },
  })

  it('renders batting, pitching and notes for both teams', () => {
    expect(w.findAll('table')).toHaveLength(4)
    expect(w.findAll('caption').map((c) => c.text())).toEqual([
      'BCN batting',
      'BCN pitching',
      'POR batting',
      'POR pitching',
    ])
    expect(w.findAll('[data-test=ip]').map((c) => c.text())).toEqual(['6.1', '6.1'])
    expect(w.findAll('[data-test=decision]').map((c) => c.text())).toEqual(['(W)', '(L)'])
    const notes = w
      .get('[data-test=box-BCN]')
      .findAll('[data-test=note]')
      .map((n) => n.text())
    expect(notes).toEqual(['2B: Rivera, Soto 2', 'HR: Rivera', 'E: Soto', 'DP: Soto'])
    expect(w.get('[data-test=box-BCN] th[scope=row] a').attributes('href')).toBe('/players/BCN1')
  })
})
