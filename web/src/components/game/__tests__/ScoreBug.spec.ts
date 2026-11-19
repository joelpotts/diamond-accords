import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ScoreBug from '../ScoreBug.vue'
import { fromEnvelopeState, fromSummaryState } from '@/game/stateAdapters'
import type { Situation, ScoreBugStatus, TeamMeta } from '@/types/game'

const away: TeamMeta = { abbrev: 'BCN', color: '#002D72', name: 'Barcelona' }
const home: TeamMeta = { abbrev: 'POR', color: '#FFC72C', name: 'Portland' }

function bug(s: Situation, status: ScoreBugStatus = 'live', extra: Record<string, unknown> = {}) {
  return mount(ScoreBug, {
    props: {
      away,
      home,
      score: s.score,
      inning: s.inning,
      half: s.half,
      balls: s.balls,
      strikes: s.strikes,
      outs: s.outs,
      status,
      ...extra,
    },
  })
}

const sixthTop = fromEnvelopeState({
  inning: 6,
  half: 'top',
  outs: 1,
  balls: 1,
  strikes: 2,
  bases: [null, null, null],
  score: { away: 3, home: 2 },
  batterId: 'b',
  pitcherId: 'p',
  pitchCount: 0,
})

const lit = (w: ReturnType<typeof bug>) => w.findAll('[data-on=true]').length

describe('ScoreBug', () => {
  it('shows a live game from envelope state', () => {
    const w = bug(sixthTop)
    expect(w.get('[data-test=away-score]').text()).toBe('3')
    expect(w.get('[data-test=away-score]').classes()).toContain('font-bold')
    expect(w.get('[data-test=home-score]').classes()).not.toContain('font-bold')
    expect(w.get('[data-test=inning] polygon').attributes('points')).toBe('5,0 10,8 0,8') // up: top
    expect(w.get('[data-test=inning]').text()).toContain('6th')
    expect(w.find('[aria-label="1 ball, 2 strikes, 1 out"]').exists()).toBe(true)
    expect(lit(w)).toBe(4) // B1 + S2 + O1
    expect(w.text()).toContain('Barcelona') // md shows names
  })

  it('renders the same from the Live summary', () => {
    const fromSummary = fromSummaryState({
      inn: 6,
      half: 'T',
      b: 1,
      st: 2,
      o: 1,
      bases: [0, 0, 0],
      score: [3, 2],
      bat: '',
      pit: '',
    })
    expect(bug(fromSummary).html()).toBe(bug(sixthTop).html())
  })

  it('clamps out-of-range counts without errors', () => {
    const w = bug({ ...sixthTop, balls: 4, strikes: 3, outs: 3 })
    expect(lit(w)).toBe(7)
  })

  it('shows Final, or F/10, and no count', () => {
    const w = bug(sixthTop, 'final', { innings: 9 })
    expect(w.get('[data-test=final]').text()).toBe('Final')
    expect(w.find('[data-test=inning]').exists()).toBe(false)
    expect(lit(w)).toBe(0)
    expect(bug(sixthTop, 'final', { innings: 10 }).get('[data-test=final]').text()).toBe('F/10')
  })

  it('shows Pregame with the start time and no score', () => {
    const w = bug(sixthTop, 'pregame', { scheduledAt: '2026-04-01T19:05:00Z' })
    expect(w.get('[data-test=pregame]').text()).toMatch(/^Pregame · \d/)
    expect(w.find('[data-test=away-score]').exists()).toBe(false)
    expect(lit(w)).toBe(0)
  })

  it.each([
    [sixthTop, 'live', {}, 'Barcelona 3, Portland 2. Top of the 6th, 1 out, count 1 and 2.'],
    [
      { ...sixthTop, half: 'bottom', outs: 2, inning: 9 },
      'live',
      {},
      'Barcelona 3, Portland 2. Bottom of the 9th, 2 outs, count 1 and 2.',
    ],
    [
      { ...sixthTop, outs: 0 },
      'live',
      {},
      'Barcelona 3, Portland 2. Top of the 6th, 0 outs, count 1 and 2.',
    ],
    [sixthTop, 'final', { innings: 9 }, 'Barcelona 3, Portland 2. Final.'],
    [sixthTop, 'final', { innings: 11 }, 'Barcelona 3, Portland 2. Final, 11 innings.'],
  ] as const)('labels %#', (s, status, extra, label) => {
    const w = bug(s as Situation, status, extra)
    expect(w.get('[role=group]').attributes('aria-label')).toBe(label)
  })

  it('uses the abbreviation when there is no name', () => {
    const w = mount(ScoreBug, {
      props: {
        away: { abbrev: 'BCN' },
        home: { abbrev: 'POR' },
        score: { away: 1, home: 0 },
        inning: 1,
        half: 'top',
        balls: 0,
        strikes: 0,
        outs: 0,
        status: 'live',
        size: 'sm',
      },
    })
    expect(w.get('[role=group]').attributes('aria-label')).toMatch(/^BCN 1, POR 0\./)
    expect(w.text()).not.toContain('undefined')
  })

  it('keeps the B, S and O letters visible (not colour alone)', () => {
    const w = bug(sixthTop)
    expect(w.findAll('[aria-label$="out"] span.font-semibold').map((s) => s.text())).toEqual([
      'B',
      'S',
      'O',
    ])
  })
})
