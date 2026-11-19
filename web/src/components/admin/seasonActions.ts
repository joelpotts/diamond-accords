// Which season controls are available in each status (E11.7). The server
// enforces the same rules (409 invalid_state); the panel only enables the
// buttons that can work.

import type { SeasonStatus } from '@/types/api'

export interface SeasonActions {
  start: boolean
  pause: boolean
  resume: boolean
  /** change the pace multiplier */
  speed: boolean
  fastForward: boolean
}

export function seasonActions(status: SeasonStatus | undefined): SeasonActions {
  switch (status) {
    case 'scheduled':
      return { start: true, pause: false, resume: false, speed: true, fastForward: true }
    case 'running':
      return { start: false, pause: true, resume: false, speed: true, fastForward: true }
    case 'paused':
      return { start: false, pause: false, resume: true, speed: true, fastForward: true }
    default:
      return { start: false, pause: false, resume: false, speed: false, fastForward: false }
  }
}

/** The weekdays a season may rest on, Monday first (UTC names the API takes). */
export const WEEKDAYS = [
  'monday',
  'tuesday',
  'wednesday',
  'thursday',
  'friday',
  'saturday',
  'sunday',
] as const

export interface SeasonForm {
  name: string
  teams: string
  gamesPerTeam: string
  slotMinutes: string
  /** local datetime-input value, read as UTC */
  startsAt: string
  seed: string
  restDays: string[]
}

/** validateSeasonForm returns the first problem with the form, or ''. */
export function validateSeasonForm(f: SeasonForm): string {
  const whole = (s: string) => /^\d+$/.test(s.trim())
  if (!whole(f.teams) || Number(f.teams) < 2) return 'Teams must be a whole number, at least 2.'
  if (!whole(f.gamesPerTeam) || Number(f.gamesPerTeam) < 1)
    return 'Games per team must be a whole number, at least 1.'
  if (!whole(f.slotMinutes) || Number(f.slotMinutes) < 1)
    return 'The slot length must be a whole number of minutes, at least 1.'
  if (!f.startsAt) return 'Choose a start time.'
  if (f.restDays.length >= 7) return 'Leave at least one day to play on.'
  if (f.seed.trim() && !/^\d{1,20}$/.test(f.seed.trim()))
    return 'The seed must be a whole number, or blank.'
  return ''
}
