import { describe, expect, it } from 'vitest'
import { toFeedItems } from '@/game/feedModel'
import { envelope } from '@/test/envelopes'
import { boxNotes, decisionOf, decisions, glossary, playGroups, statusLabel } from '../gameSummary'
import type { BoxScoreDTO, TeamBoxDTO } from '@/types/api'
import type { EngineEvent, Half } from '@/types/events'

const AB = { away: 'SNK', home: 'NCK' }

// One event: its type, importance, narration and the score after it.
function ev(
  seq: number,
  type: EngineEvent['type'],
  imp: number,
  narration: string,
  at: { inning: number; half: Half },
  score: [number, number],
  source = 'engine',
): EngineEvent {
  const e = envelope(seq, 'G1', type)
  return {
    ...e,
    type,
    importance: imp,
    narration,
    source,
    simTime: { ...e.simTime, inning: at.inning, half: at.half },
    state: {
      ...e.state,
      inning: at.inning,
      half: at.half,
      score: { away: score[0], home: score[1] },
    },
  } as EngineEvent
}

const top1 = { inning: 1, half: 'top' as Half }
const bot1 = { inning: 1, half: 'bottom' as Half }
const EVENTS = [
  ev(1, 'inning_start', 1, 'On to the top of the 1st.', top1, [0, 0]),
  ev(2, 'plate_appearance_start', 1, 'Now batting, Rivera.', top1, [0, 0]),
  ev(3, 'pitch', 0, 'Ball one.\nHe likes it low.', top1, [0, 0]),
  ev(4, 'home_run', 3, 'Rivera hits it out!', top1, [1, 0]),
  ev(5, 'out', 1, 'Soto grounds out.', top1, [1, 0]),
  ev(6, 'inning_start', 1, 'Bottom of the 1st.', bot1, [1, 0]),
  ev(7, 'hit', 1, 'Okafor doubles, and two runs score!', bot1, [1, 2]),
  ev(8, 'custom', 1, 'The crowd holds up their lighters.', bot1, [1, 2], 'hook:flavor_event'),
]

describe('statusLabel', () => {
  it('reads the game', () => {
    expect(statusLabel('final', 'final', undefined, 10)).toBe('Final · 10 innings')
    expect(statusLabel('final', 'final', undefined, 9)).toBe('Final')
    expect(statusLabel('live', 'in_progress', { inning: 6, half: 'bottom' }, 6)).toBe(
      'Live · Bot 6th',
    )
    expect(statusLabel('pregame', 'scheduled', undefined, 9)).toBe('Scheduled')
    expect(statusLabel('final', 'failed', undefined, 4)).toBe('Stopped')
  })
})

describe('playGroups', () => {
  const items = toFeedItems(EVENTS)

  it('groups by half-inning, newest first, with runs and the score', () => {
    const g = playGroups(items, AB, 'key')
    expect(g.map((x) => x.title)).toEqual(['Bottom 1st · NCK', 'Top 1st · SNK'])
    expect(g.map((x) => [x.runs, x.score])).toEqual([
      [2, 'SNK 1 · NCK 2'],
      [1, 'SNK 1 · NCK 0'],
    ])
  })

  it('key plays keep the results and big moments, tagged, newest first', () => {
    const [bottom, top] = playGroups(items, AB, 'key')
    expect(top!.entries.map((e) => [e.kind, e.tag, e.text])).toEqual([
      ['play', undefined, 'Soto grounds out.'],
      ['big', 'Home run', 'Rivera hits it out!'],
    ])
    expect(top!.entries[1]!.score).toBe('SNK 1 · NCK 0')
    expect(bottom!.entries.map((e) => [e.kind, e.tag])).toEqual([
      ['event', 'Flavor Event'],
      ['run', 'Runs score'],
    ])
  })

  it('all pitches add the build-up and the asides', () => {
    const [, top] = playGroups(items, AB, 'all')
    const pitch = top!.entries.find((e) => e.seq === 3)!
    expect(pitch).toMatchObject({ kind: 'pitch', text: 'Ball one.', note: 'He likes it low.' })
    expect(top!.entries.find((e) => e.seq === 2)!.kind).toBe('pitch')
  })
})

const player = (id: string, last: string) => ({
  id,
  firstName: 'Ann',
  lastName: last,
  displayName: `Ann ${last}`,
})
function teamBox(
  abbrev: string,
  pitcher: string,
  batters: [string, Partial<TeamBoxDTO['batting'][number]>][],
): TeamBoxDTO {
  const zero = {
    pa: 4,
    ab: 4,
    r: 0,
    h: 0,
    d2b: 0,
    d3b: 0,
    hr: 0,
    rbi: 0,
    bb: 0,
    so: 0,
    hbp: 0,
    sb: 0,
    cs: 0,
    sf: 0,
    sh: 0,
    lob: 0,
  }
  return {
    team: { id: abbrev, abbrev, city: 'City', name: abbrev, colors: ['#000', '#fff'] },
    batting: batters.map(([last, over], i) => ({
      player: player(last, last),
      order: i + 1,
      pos: 'CF',
      ...zero,
      ...over,
    })),
    pitching: [
      {
        player: player(pitcher, pitcher),
        ip: '10.0',
        outs: 30,
        bf: 40,
        h: 10,
        r: 7,
        er: 6,
        bb: 2,
        so: 11,
        hbp: 0,
        hr: 1,
        pitches: 130,
        strikes: 90,
      },
    ],
    fielding: [{ player: player('Fang', 'Fang'), pos: 'C', po: 1, a: 0, e: 1, dp: 0 }],
    totals: { ...zero, e: 1 } as TeamBoxDTO['totals'],
  }
}
const BOX: BoxScoreDTO = {
  gameId: 'G1',
  status: 'final',
  partial: false,
  asOfSeq: 1,
  teams: {
    away: teamBox('SNK', 'Moth', [
      ['Waffle', { hr: 1, d2b: 1 }],
      ['Mustard', { hr: 2, sb: 1 }],
    ]),
    home: teamBox('NCK', 'Brisket', [['Tusk', { hr: 1 }]]),
  },
  decisions: { w: player('Moth', 'Moth'), l: player('Brisket', 'Brisket') },
}

describe('decisions', () => {
  it('reads the winner, the loser and the home runs', () => {
    expect(decisions(BOX)).toEqual([
      { tag: 'W', text: 'Ann Moth (SNK) · 10.0 innings, 11 strikeouts' },
      { tag: 'L', text: 'Ann Brisket (NCK) · 10.0 innings, 7 runs' },
      { tag: 'HR', text: 'Waffle (SNK), Mustard 2 (SNK), Tusk (NCK)' },
    ])
    expect(decisions(undefined)).toEqual([])
    expect(decisionOf(BOX, 'Moth')).toBe('W')
    expect(decisionOf(BOX, 'Brisket')).toBe('L')
    expect(decisionOf(BOX, 'Waffle')).toBeUndefined()
  })
})

describe('boxNotes', () => {
  it('names the doubles, home runs, steals and errors', () => {
    expect(boxNotes(BOX.teams.away)).toEqual([
      { label: 'Doubles', text: 'Waffle' },
      { label: 'Home runs', text: 'Waffle, Mustard 2' },
      { label: 'Stolen', text: 'Mustard' },
      { label: 'Errors', text: 'Fang' },
    ])
  })
})

describe('glossary', () => {
  it('explains extras only after extras, and never the lore', () => {
    expect(glossary(9).map((g) => g.term)).not.toContain('Final in extras')
    const ten = glossary(10)
    expect(ten.find((g) => g.term === 'Final in extras')).toMatchObject({
      abbr: 'F/10',
      text: expect.stringContaining('after the 10th'),
    })
    expect(JSON.stringify(ten)).not.toMatch(/Iron Arm|Clause|one pitcher/i)
  })
})
