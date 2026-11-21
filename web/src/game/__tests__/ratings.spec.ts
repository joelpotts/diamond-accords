import { describe, expect, it } from 'vitest'
import { applicableRatings, pitchLabel, ratingVerdict } from '../ratings'

const keys = (v: object | null | undefined) => applicableRatings(v).map((r) => r.key)

describe('applicableRatings', () => {
  it('keeps present values in display order', () => {
    // keys in a scrambled order: the output order is fixed
    const v = { pitching: 81, running: 35, overall: 70, power: 18, batting: 22 }
    expect(applicableRatings(v)).toEqual([
      { key: 'overall', label: 'Overall', value: 70 },
      { key: 'batting', label: 'Batting', value: 22 },
      { key: 'power', label: 'Power', value: 18 },
      { key: 'running', label: 'Running', value: 35 },
      { key: 'pitching', label: 'Pitching', value: 81 },
    ])
  })

  it('drops absent and zero values', () => {
    expect(keys({ batting: 60, power: 0, running: 50, overall: 55, fielding: 0 })).toEqual([
      'overall',
      'batting',
      'running',
    ])
    expect(keys({ batting: 60, catching: undefined, overall: 55 })).toEqual(['overall', 'batting'])
    expect(keys({ batting: -3, overall: Number.NaN })).toEqual([])
    expect(keys(null)).toEqual([])
    expect(keys(undefined)).toEqual([])
  })

  it('never shows stamina, fieldingByPos or unknown keys', () => {
    const v = {
      batting: 62,
      power: 71,
      running: 48,
      fielding: 55,
      stamina: 40,
      overall: 60,
      fieldingByPos: { SS: 58 },
      contact: 90,
    }
    expect(keys(v)).toEqual(['overall', 'batting', 'power', 'running', 'fielding'])
  })

  it('shows Catching for a catcher, after Fielding', () => {
    expect(
      keys({ batting: 44, power: 41, running: 25, fielding: 60, catching: 77, overall: 52 }),
    ).toEqual(['overall', 'batting', 'power', 'running', 'fielding', 'catching'])
  })
})

describe('pitchLabel', () => {
  it('names the API kinds, and passes unknown ones through', () => {
    expect(pitchLabel('FourSeam')).toBe('Four-seam fastball')
    expect(pitchLabel('Curve')).toBe('Curveball')
    expect(pitchLabel('Gyroball')).toBe('Gyroball')
  })
})

describe('ratingVerdict', () => {
  it('words a rating against the league average', () => {
    expect([70, 69, 55, 54, 45, 44, 30, 29, 1].map(ratingVerdict)).toEqual([
      'Great',
      'Above average',
      'Above average',
      'Average',
      'Average',
      'Below average',
      'Below average',
      'Poor',
      'Poor',
    ])
  })
})
