import { describe, expect, it } from 'vitest'
import type { ScheduleGameDTO } from '@/types/api'
import {
  dayMeta,
  dayState,
  extraMark,
  nextGame,
  nextLine,
  teamGame,
  teamRecord,
} from '../scheduleSummary'

let id = 0
function game(over: Partial<ScheduleGameDTO> = {}): ScheduleGameDTO {
  id++
  return {
    gameId: `G${id}`,
    gameDay: id,
    status: 'scheduled',
    away: { id: 'a', abbrev: 'AAA' },
    home: { id: 'h', abbrev: 'HHH' },
    ...over,
  }
}
const final = (away: number, home: number, over: Partial<ScheduleGameDTO> = {}) =>
  game({ status: 'final', awayScore: away, homeScore: home, innings: 9, ...over })

describe('dayState', () => {
  it('splits the season around the current game-day', () => {
    expect([1, 2, 3].map((n) => dayState(n, 2, 'running'))).toEqual([
      'played',
      'current',
      'upcoming',
    ])
  })
  it('marks every day played once the season is over', () => {
    expect(dayState(9, 2, 'completed')).toBe('played')
  })
})

describe('dayMeta', () => {
  // no scheduledAt: the line is the state alone
  it('says a finished day is all final, and how many went extra', () => {
    expect(dayMeta([final(1, 2), final(3, 2, { innings: 11 })], false)).toBe(
      '2 games, all final · 1 went extra',
    )
    expect(dayMeta([final(1, 2)], false)).toBe('1 game, all final')
  })
  it('counts live games first', () => {
    expect(dayMeta([final(1, 2), game({ status: 'in_progress' })], true)).toBe('2 games · 1 live')
  })
  it('names games that were not played', () => {
    expect(dayMeta([final(1, 2), game({ status: 'failed' })], false)).toBe('1 final · 1 not played')
  })
  it('marks the current day before it starts', () => {
    expect(dayMeta([game(), game()], true)).toBe('Current · 2 games scheduled')
    expect(dayMeta([game(), game()], false)).toBe('2 games scheduled')
  })
  it('starts with the first pitch when there is one', () => {
    expect(dayMeta([game({ scheduledAt: '2026-01-09T18:10:00Z' })], false)).toMatch(
      / · 1 game scheduled$/,
    )
  })
})

describe('team records', () => {
  const rows = [
    final(5, 2), // 'h' at home loses
    final(1, 4), // home win
    final(2, 6, { away: { id: 'h', abbrev: 'HHH' }, home: { id: 'x', abbrev: 'XXX' } }), // away loss
    final(7, 3, { away: { id: 'h', abbrev: 'HHH' }, home: { id: 'x', abbrev: 'XXX' } }), // away win
    final(8, 1, { away: { id: 'h', abbrev: 'HHH' }, home: { id: 'x', abbrev: 'XXX' } }), // away win
    game({ status: 'failed' }),
    game({ away: { id: 'h', abbrev: 'HHH' }, home: { id: 'y', abbrev: 'YYY' } }),
    game(),
  ].map((g) => teamGame(g, 'h'))

  it('reads each game from the team side', () => {
    expect(rows[0]).toMatchObject({ home: true, opp: { abbrev: 'AAA' }, win: false, mine: 2 })
    expect(rows[2]).toMatchObject({ home: false, opp: { abbrev: 'XXX' }, win: false, mine: 2 })
    expect(rows[5]!.win).toBeUndefined()
  })
  it('counts home and away and the current streak', () => {
    expect(teamRecord(rows)).toEqual({
      w: 3,
      l: 2,
      homeW: 1,
      homeL: 1,
      awayW: 2,
      awayL: 1,
      streak: 'W2',
    })
    expect(teamRecord([]).streak).toBe('')
  })
  it('finds the next game, skipping the one not played', () => {
    const next = nextGame(rows)
    expect(next).toBe(rows[6])
    expect(nextLine(next)).toBe(`Next: game-day ${rows[6]!.game.gameDay}, at YYY`)
    expect(nextLine(undefined)).toBe('Season complete')
  })
})

describe('extraMark', () => {
  it('marks finals past nine innings', () => {
    expect(extraMark(final(3, 2, { innings: 10 }))).toBe('F/10')
    expect(extraMark(final(3, 2))).toBe('')
    expect(extraMark(game({ innings: 10 }))).toBe('')
  })
})
