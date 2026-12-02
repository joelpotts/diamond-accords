import { describe, expect, it } from 'vitest'
import { auditTime, avg, inningLabel, ip, ordinal } from '../format'

describe('format', () => {
  it('ordinal', () => {
    const cases: [number, string][] = [
      [1, '1st'],
      [2, '2nd'],
      [3, '3rd'],
      [4, '4th'],
      [6, '6th'],
      [10, '10th'],
      [11, '11th'],
      [12, '12th'],
      [13, '13th'],
      [21, '21st'],
      [22, '22nd'],
      [23, '23rd'],
      [101, '101st'],
      [111, '111th'],
      [0, '0th'],
    ]
    for (const [n, want] of cases) expect(ordinal(n)).toBe(want)
  })

  it('inningLabel', () => {
    expect(inningLabel(6, 'top')).toBe('Top 6th')
    expect(inningLabel(9, 'bottom')).toBe('Bottom 9th')
    expect(inningLabel(1, 'T')).toBe('Top 1st')
    expect(inningLabel(12, 'B')).toBe('Bottom 12th')
  })

  it('avg', () => {
    expect(avg(0.2456)).toBe('.246')
    expect(avg(0.3)).toBe('.300')
    expect(avg(0)).toBe('.000')
    expect(avg(1)).toBe('1.000')
    expect(avg(NaN)).toBe('.---')
  })

  it('ip', () => {
    expect(ip(19)).toBe('6.1')
    expect(ip(27)).toBe('9.0')
    expect(ip(2)).toBe('0.2')
    expect(ip(0)).toBe('0.0')
  })
})

describe('auditTime (E17.3)', () => {
  it('the weekday and time in UTC', () => {
    expect(auditTime('2026-12-19T00:00:00Z')).toBe('Saturday at 00:00 UTC')
    expect(auditTime('2026-12-17T14:30:00+02:00')).toBe('Thursday at 12:30 UTC')
  })
  it('an unreadable time: empty', () => {
    expect(auditTime('soon')).toBe('')
  })
})
