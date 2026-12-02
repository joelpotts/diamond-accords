// The game pages' "Last season" box (E17.3): a player's line from the
// season before the game's, read from GET /players/{id}'s career (unsealed
// seasons only, oldest first). It means the same thing in every game,
// sealed or not, so it never switches meaning mid-week.

import type { CareerDTO, CareerSeasonDTO } from '@/types/api'
import type { SeasonLine } from '@/composables/useGamePlayers'
import { outs } from '@/components/player/playerSummary'

export interface LastSeason {
  /** "Last season", or "First season" with no earlier season */
  label: string
  /** the season's name, for a title attribute */
  title?: string
  line?: SeasonLine
}

/**
 * lastSeasonLine picks the newest career season strictly before the game's
 * season when that season is in the career, else the newest season (the
 * game's season is sealed or the game is an exhibition). A season played
 * for two teams is one line: AVG from the summed hits and at-bats, ERA from
 * the summed earned runs and outs.
 */
export function lastSeasonLine(
  career: CareerDTO | undefined,
  gameSeasonId?: string | null,
): LastSeason {
  const rows = career?.seasons ?? []
  const at = gameSeasonId ? rows.findIndex((r) => r.season.id === gameSeasonId) : -1
  const before = at >= 0 ? rows.slice(0, at) : rows
  const last = before.at(-1)
  if (!last) return { label: 'First season' }
  const season = before.filter((r) => r.season.id === last.season.id)
  return { label: 'Last season', title: last.season.name, line: combine(season) }
}

function combine(rows: CareerSeasonDTO[]): SeasonLine {
  const bat = rows.flatMap((r) => (r.batting ? [r.batting] : []))
  const pit = rows.flatMap((r) => (r.pitching ? [r.pitching] : []))
  const line: SeasonLine = {}
  if (bat.length) {
    const ab = bat.reduce((n, b) => n + b.ab, 0)
    const h = bat.reduce((n, b) => n + b.h, 0)
    line.hr = bat.reduce((n, b) => n + b.hr, 0)
    if (ab > 0) line.avg = bat.length === 1 ? bat[0]!.avg : h / ab
  }
  if (pit.length) {
    const o = pit.reduce((n, p) => n + outs(p.ip), 0)
    const er = pit.reduce((n, p) => n + p.er, 0)
    if (o > 0) line.era = pit.length === 1 ? pit[0]!.era : (27 * er) / o
  }
  return line
}
