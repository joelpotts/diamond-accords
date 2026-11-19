// Shapes the game components share, whatever the data came from (a Live
// stream summary or a full envelope).

import type { Half } from './events'

/** A team as a scorebug shows it. */
export interface TeamMeta {
  abbrev: string
  /** the primary colour, for the chip; neutral when absent */
  color?: string
  /** full name for screen readers ("Barcelona Bison"); the abbrev when absent */
  name?: string
}

/** The game situation: inning, count, outs, score and who's on base. */
export interface Situation {
  inning: number
  half: Half
  balls: number
  strikes: number
  outs: number
  score: { away: number; home: number }
  /** first, second, third: occupied or not */
  bases: [boolean, boolean, boolean]
}

export type ScoreBugStatus = 'pregame' | 'live' | 'final'
