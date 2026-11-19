// Display helpers shared by the views.

import type { Half } from '@/types/events'

/** ordinal(6) → "6th", ordinal(21) → "21st", ordinal(12) → "12th". */
export function ordinal(n: number): string {
  const mod100 = Math.abs(n) % 100
  if (mod100 >= 11 && mod100 <= 13) return `${n}th`
  switch (Math.abs(n) % 10) {
    case 1:
      return `${n}st`
    case 2:
      return `${n}nd`
    case 3:
      return `${n}rd`
    default:
      return `${n}th`
  }
}

/**
 * inningLabel(6, 'top') → "Top 6th". Takes envelope halves (top/bottom)
 * and Live summary halves (T/B).
 */
export function inningLabel(inning: number, half: Half | 'T' | 'B'): string {
  const top = half === 'top' || half === 'T'
  return `${top ? 'Top' : 'Bottom'} ${ordinal(inning)}`
}

/**
 * avg(.2456) → ".246": a rate stat to three places, without the leading
 * zero below 1. ".---" when undefined (no at-bats).
 */
export function avg(value: number): string {
  if (!Number.isFinite(value)) return '.---'
  const s = value.toFixed(3)
  return s.startsWith('0.') ? s.slice(1) : s
}

/** ip(19) → "6.1": innings pitched from outs recorded (thirds after the dot). */
export function ip(outs: number): string {
  return `${Math.floor(outs / 3)}.${outs % 3}`
}
