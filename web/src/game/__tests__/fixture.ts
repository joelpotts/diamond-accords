// The recorded game (web/src/test/fixtures, written by
// `go test ./internal/games -run TestWebFixture -update`): 587 narrated
// envelopes and the server's box score for them.

import { readFileSync } from 'node:fs'
import type { EngineEvent } from '@/types/events'

const dir = new URL('../../test/fixtures/', import.meta.url)

export const fixtureEvents: EngineEvent[] = readFileSync(new URL('game.ndjson', dir), 'utf8')
  .trim()
  .split('\n')
  .map((l) => JSON.parse(l) as EngineEvent)

/** The server's box score (stats.BoxScore JSON). */
export interface ServerBox {
  lineScore: [number[], number[]]
  totals: { r: number; h: number; e: number; lob: number }[]
  batting: Record<string, number | string>[][]
  pitching: Record<string, number | string>[]
  fielding: { playerId: string; e: number }[][]
  innings: number
}

export const fixtureBox: ServerBox = JSON.parse(
  readFileSync(new URL('game-boxscore.json', dir), 'utf8'),
)
