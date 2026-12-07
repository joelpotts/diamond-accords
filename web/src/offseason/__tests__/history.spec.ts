import { describe, expect, it } from 'vitest'
import type { TeamRef } from '../../types/api'
import { ownChangeLine, playerHistoryLines, seasonHeading } from '../history'
import { playerHistory, SS, teamHistory } from '../../test/historyFixtures'

describe('seasonHeading', () => {
  it('reads "Season 9 · 3rd · 68-46"', () => {
    const [s3, s2] = teamHistory().seasons
    expect(seasonHeading(s3!)).toBe('Season 3 · 1st · 68-46')
    expect(seasonHeading(s2!)).toBe('Season 2 · 3rd · 60-54')
    expect(seasonHeading({ ...s2!, number: 0, rank: 0 })).toBe('S2 · 60-54')
  })
})

describe('ownChangeLine', () => {
  it("drops the player's own name", () => {
    expect(ownChangeLine({ kind: 'attribute', player: SS, label: 'Contact', delta: 5 })).toBe(
      'Contact +5',
    )
    expect(ownChangeLine({ kind: 'ability', player: SS, label: 'Moonshot' })).toBe('Moonshot')
    expect(ownChangeLine({ kind: 'forget', player: SS, label: 'Night Owl' })).toBe(
      'forgets Night Owl',
    )
    expect(ownChangeLine({ kind: 'pitch', player: SS, label: 'Slider', detail: 'grade 52' })).toBe(
      'adds a Slider (grade 52)',
    )
    expect(ownChangeLine({ kind: 'position', player: SS, label: 'SS', detail: 'from 2B' })).toBe(
      'moves to SS (from 2B)',
    )
  })
})

const SNACKHAWKS: TeamRef = {
  id: 't_9',
  abbrev: 'GCS',
  city: 'Gulp City',
  name: 'Snackhawks',
  colors: ['#000000', '#ffffff'],
}

describe('playerHistoryLines', () => {
  it('merges changes, gear and the Hopper by season, oldest first', () => {
    const lines = playerHistoryLines(playerHistory('p_ss'), {
      inPool: false,
      events: [
        { seasonNumber: 3, kind: 'entered', team: SNACKHAWKS },
        { seasonNumber: 1, kind: 'returned', team: SNACKHAWKS },
      ],
    })
    expect(lines.map((l) => l.seasonNumber)).toEqual([1, 2, 2, 2, 3])
    expect(lines[0]!.text).toBe('Season 1: back from the Hopper with the Gulp City Snackhawks')
    expect(lines[3]!.serial).toBe('piston-bat-0042')
    expect(lines[4]!.text).toBe('Season 3: entered the Hopper from the Gulp City Snackhawks')
  })

  it('is empty without history or Hopper events', () => {
    expect(playerHistoryLines(undefined, undefined)).toEqual([])
    expect(playerHistoryLines(playerHistory('p_c'), undefined)).toEqual([])
  })
})
