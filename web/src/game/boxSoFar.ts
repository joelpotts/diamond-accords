// The box score up to a point in the game (the Replay page's "so far"),
// tallied from the events played (see tally.ts, which matches the server's
// box score) and shaped like GET /games/{id}/boxscore, so the same table
// shows it. Batters in lineup order; each team's one pitcher; errors.

import type { BoxScoreDTO, GameDTO, TeamBoxDTO, TeamRef } from '@/types/api'
import type { EngineEvent } from '@/types/events'
import { ip } from '@/utils/format'
import { tallyGame, type Tally } from './tally'

function teamBox(
  team: TeamRef,
  lineup: NonNullable<GameDTO['lineups']>['away'],
  t: Tally,
): TeamBoxDTO {
  const batting = lineup.map((l) => {
    const b = t.batters.get(l.player.id)
    return {
      player: l.player,
      order: l.order,
      pos: l.pos,
      pa: b?.pa ?? 0,
      ab: b?.ab ?? 0,
      r: b?.r ?? 0,
      h: b?.h ?? 0,
      d2b: b?.d2b ?? 0,
      d3b: b?.d3b ?? 0,
      hr: b?.hr ?? 0,
      rbi: b?.rbi ?? 0,
      bb: b?.bb ?? 0,
      so: b?.so ?? 0,
      hbp: b?.hbp ?? 0,
      sb: b?.sb ?? 0,
      cs: 0,
      sf: 0,
      sh: 0,
      lob: 0,
    }
  })
  const pitching = lineup
    .filter((l) => t.pitchers.has(l.player.id))
    .map((l) => {
      const p = t.pitchers.get(l.player.id)!
      return {
        player: l.player,
        ip: ip(p.outs),
        outs: p.outs,
        bf: 0,
        h: p.h,
        r: p.r,
        er: p.er,
        bb: p.bb,
        so: p.so,
        hbp: 0,
        hr: p.hr,
        pitches: p.pitches,
        strikes: 0,
      }
    })
  const fielding = lineup
    .filter((l) => t.errors.get(l.player.id))
    .map((l) => ({
      player: l.player,
      pos: l.pos,
      po: 0,
      a: 0,
      e: t.errors.get(l.player.id)!,
      dp: 0,
    }))
  const sum = (k: keyof (typeof batting)[number] & keyof TeamBoxDTO['totals']) =>
    batting.reduce((n, b) => n + (b[k] as number), 0)
  return {
    team,
    batting,
    pitching,
    fielding,
    totals: {
      pa: sum('pa'),
      ab: sum('ab'),
      r: sum('r'),
      h: sum('h'),
      d2b: sum('d2b'),
      d3b: sum('d3b'),
      hr: sum('hr'),
      rbi: sum('rbi'),
      bb: sum('bb'),
      so: sum('so'),
      hbp: sum('hbp'),
      sb: sum('sb'),
      cs: 0,
      sf: 0,
      sh: 0,
      lob: 0,
      e: fielding.reduce((n, f) => n + f.e, 0),
    },
  }
}

/**
 * boxSoFar is the box score after `events` (the game from its first event).
 * Undefined until the lineups are known. Partial until the game's end.
 */
export function boxSoFar(
  events: readonly EngineEvent[],
  game: GameDTO | undefined,
): BoxScoreDTO | undefined {
  if (!game?.lineups || events[0]?.seq !== 1) return undefined
  const t = tallyGame(events)
  const ended = events[events.length - 1]?.type === 'game_end'
  return {
    gameId: game.id,
    status: ended ? 'final' : 'in_progress',
    partial: !ended,
    asOfSeq: events[events.length - 1]?.seq ?? 0,
    teams: {
      away: teamBox(game.away, game.lineups.away, t),
      home: teamBox(game.home, game.lineups.home, t),
    },
    // decisions belong to the finished game
    decisions: ended ? game.decisions : null,
  }
}
