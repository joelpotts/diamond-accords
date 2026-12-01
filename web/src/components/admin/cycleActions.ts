// The weekly cycle panel's rules (E16.5): labels and which buttons work.
// The server enforces the same rules (403 dev_only, 409 invalid_state); the
// panel only enables the buttons that can work.

import type { CycleState, CycleStatusDTO, CycleStep } from '@/types/api'

const STATE_LABELS: Record<CycleState, string> = {
  running: 'Playing',
  closed: 'Closed',
  audited: 'Audited',
  revealed: 'Revealed',
}

/** stateLabel is the cycle's state in words. */
export function stateLabel(s: CycleStatusDTO): string {
  return s.state ? STATE_LABELS[s.state] : 'Before season 1'
}

const STEP_LABELS: Record<CycleStep, string> = {
  first_season: 'First season',
  close: 'Close',
  audit: 'Audit',
  reveal: 'Reveal',
  next_season: 'Next season',
}

/** stepLabel is a step's name in words. */
export const stepLabel = (step: CycleStep): string => STEP_LABELS[step]

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const two = (n: number) => String(n).padStart(2, '0')

/** utcTime is "Sat 19 Dec 00:00 UTC". */
export function utcTime(iso: string): string {
  const d = new Date(iso)
  return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`
}

/** localTime is the same instant in the browser's time zone, "Sat 19 Dec 01:00". */
export function localTime(iso: string): string {
  const d = new Date(iso)
  return `${DAYS[d.getDay()]} ${d.getDate()} ${MONTHS[d.getMonth()]} ${two(d.getHours())}:${two(d.getMinutes())}`
}

/** waitingSentence says what the next step waits for. */
export function waitingSentence(s: CycleStatusDTO): string {
  switch (s.next?.waitingFor) {
    case 'games':
      return 'Waiting for the games to finish'
    case 'paused':
      return 'Paused: resume the season to finish it'
    case 'time':
      return s.next.dueAt ? `Due ${utcTime(s.next.dueAt)}` : 'Waiting'
    case 'nothing':
      return 'Due now'
  }
  return ''
}

/** advanceLabel says what Advance will do. */
export function advanceLabel(s: CycleStatusDTO): string {
  const next = s.next
  if (!next) return 'Advance'
  switch (next.step) {
    case 'first_season':
      return 'Start season 1 now'
    case 'close':
      return next.waitingFor === 'nothing'
        ? 'Close the season now'
        : 'Fast-forward the remaining games'
    case 'audit':
      return 'Run the Audit now'
    case 'reveal':
      return 'Run the Reveal now'
    case 'next_season':
      return `Start season ${(s.season?.number ?? 0) + 1} now`
  }
}

/** canAdvance: dev only, nothing failing, and the season not paused. */
export function canAdvance(s: CycleStatusDTO): boolean {
  return !!s.canAdvance && !s.failed && s.next?.waitingFor !== 'paused'
}

/** canRetry: a step is failing and is due apart from its backoff. */
export function canRetry(s: CycleStatusDTO): boolean {
  return !!s.failed && s.next?.waitingFor === 'nothing'
}
