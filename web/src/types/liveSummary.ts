// The Live stream's message types (GET /api/v1/stream/live), mirroring
// internal/realtime/summary.go. Keep the two in step; SUMMARY_VERSION is
// realtime.SummaryVersion.

export const SUMMARY_VERSION = 1

/** The minimal state a Live Board tile shows. Counts are always present. */
export interface LiveSummaryState {
  /** inning, from 1 */
  inn: number
  /** top or bottom */
  half: 'T' | 'B'
  /** balls */
  b: number
  /** strikes */
  st: number
  /** outs */
  o: number
  /** 1 when occupied: first, second, third */
  bases: [number, number, number]
  /** [away, home] */
  score: [number, number]
  /** batter's display name */
  bat: string
  /** pitcher's display name */
  pit: string
  /** current pitcher's pitch count; absent when 0 */
  pc?: number
}

/** One game event on the Live stream (`event: play`, `game_start`, `game_end`). */
export interface LiveSummary {
  /** game ID */
  g: string
  /** per-game sequence; dedupe on it */
  seq: number
  /** event type */
  t: string
  /** importance 0-3 */
  imp: number
  /** a custom event's subtype (E8.3); absent for other events */
  sub?: string
  /** ability_triggered: the ability's ID, e.g. clutch_gene (E9.4) */
  ab?: string
  /** home_run: the runs it scores (the ticker adds them to `s.score`, which is before them); absent otherwise (E7.1e) */
  rbi?: number
  /** narration; absent when empty */
  txt?: string
  s: LiveSummaryState
}

/**
 * The Live stream's `game_start`: the summary plus the new tile's teams
 * and start time (absent when the server has none).
 */
export interface LiveGameStart extends LiveSummary {
  away?: TeamInfo
  home?: TeamInfo
  /** RFC3339 */
  scheduledAt?: string
}

/** The Live stream's messages, by SSE event name. */
export interface LiveStreamMessages {
  snapshot: LiveSnapshot
  play: LiveSummary
  game_start: LiveGameStart
  game_end: LiveSummary
  slot: SlotInfo
}

export interface TeamInfo {
  id: string
  abbrev: string
  colors: [string, string]
}

/** One game's tile, as sent in the snapshot. */
export interface LiveGameView {
  g: string
  status: 'live' | 'final'
  away: TeamInfo
  home: TeamInfo
  s: LiveSummaryState
  lastSeq: number
  /** latest narration lines, oldest first (at most 5) */
  lines: string[]
  /** RFC3339; absent for ad-hoc games */
  scheduledAt?: string
}

export interface SlotMatchup {
  g: string
  away: TeamInfo
  home: TeamInfo
  /** RFC3339; starts are staggered within a slot */
  scheduledAt?: string
}

/** The next game-day slot (`event: slot`). */
export interface SlotInfo {
  /** the season's game-day number, when known */
  gameDay?: number
  /** RFC3339 */
  startsAt: string
  games: SlotMatchup[]
}

/** The first message on the Live stream (`event: snapshot`). */
export interface LiveSnapshot {
  games: LiveGameView[]
  slot: SlotInfo | null
}
