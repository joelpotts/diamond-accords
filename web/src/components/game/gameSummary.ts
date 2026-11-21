// The Game page's wording and grouping (redesign), pure so it is
// unit-tested: the status line, the decisions under the score, the
// play-by-play as half-innings of tagged plays, the box score's notes and
// the glossary. No lore: the one-pitcher rule is never explained.

import type { EventItem, FeedItem } from '@/game/feedModel'
import type { BoxScoreDTO, GameDTO, PlayerRef, TeamBoxDTO } from '@/types/api'
import type { Half } from '@/types/events'
import { inningLabel, ordinal } from '@/utils/format'

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

export type Side = 'away' | 'home'
export interface Abbrevs {
  away: string
  home: string
}

/** "BCN 7 · POR 6" */
export const scoreLine = (a: Abbrevs, s: { away: number; home: number }): string =>
  `${a.away} ${s.away} · ${a.home} ${s.home}`

/** The tag over the score: "Final · 10 innings", "Live · Bot 6th", "Scheduled". */
export function statusLabel(
  status: 'pregame' | 'live' | 'final',
  gameStatus: GameDTO['status'] | undefined,
  at: { inning: number; half: Half } | undefined,
  innings: number,
): string {
  if (gameStatus === 'failed') return 'Stopped'
  if (gameStatus === 'aborted') return 'Stopped early'
  if (status === 'final') return innings > 9 ? `Final · ${innings} innings` : 'Final'
  if (status === 'pregame' || !at) return 'Scheduled'
  return `Live · ${at.half === 'top' ? 'Top' : 'Bot'} ${ordinal(at.inning)}`
}

// ---------------------------------------------------------------- decisions

export interface Decision {
  tag: 'W' | 'L' | 'HR'
  text: string
}

const fullName = (p: PlayerRef) => `${p.firstName} ${p.lastName}`

/** The winning and losing pitchers' lines and the home runs, from the box score. */
export function decisions(box: BoxScoreDTO | undefined): Decision[] {
  if (!box) return []
  const teams = [box.teams.away, box.teams.home]
  const pitcher = (id: string | undefined) => {
    for (const t of teams) {
      const line = t.pitching.find((p) => p.player.id === id)
      if (line) return { line, abbrev: t.team.abbrev }
    }
    return undefined
  }
  const out: Decision[] = []
  const w = pitcher(box.decisions?.w?.id)
  if (w)
    out.push({
      tag: 'W',
      text: `${fullName(w.line.player)} (${w.abbrev}) · ${w.line.ip} innings, ${plural(w.line.so, 'strikeout')}`,
    })
  const l = pitcher(box.decisions?.l?.id)
  if (l)
    out.push({
      tag: 'L',
      text: `${fullName(l.line.player)} (${l.abbrev}) · ${l.line.ip} innings, ${plural(l.line.r, 'run')}`,
    })
  const hrs = teams.flatMap((t) =>
    t.batting
      .filter((b) => b.hr > 0)
      .map((b) => `${b.player.lastName}${b.hr > 1 ? ` ${b.hr}` : ''} (${t.team.abbrev})`),
  )
  if (hrs.length) out.push({ tag: 'HR', text: hrs.join(', ') })
  return out
}

/** The decision chip beside a pitcher in the box score. */
export function decisionOf(box: BoxScoreDTO | undefined, playerId: string): 'W' | 'L' | undefined {
  if (box?.decisions?.w?.id === playerId) return 'W'
  if (box?.decisions?.l?.id === playerId) return 'L'
  return undefined
}

// ---------------------------------------------------------------- play-by-play

export type PlayKind = 'big' | 'run' | 'event' | 'play' | 'pitch'

/** The events that settle something: an at-bat's result, a run, a steal. */
const RESULTS = new Set<string>([
  'strikeout',
  'walk',
  'hit_by_pitch',
  'hit',
  'home_run',
  'out',
  'sacrifice',
  'error',
  'run_scored',
  'stolen_base',
  'caught_stealing',
  'wild_pitch',
  'passed_ball',
  'game_end',
])

export interface PlayEntry {
  key: string
  seq: number
  /** pitch: the build-up to a result, shown small and muted (all pitches only) */
  kind: PlayKind
  /** RUN SCORES, HOME RUN, FINAL, or a custom event's label */
  tag?: string
  text: string
  /** the announcers' aside (all pitches only) */
  note?: string
  ability?: EventItem['ability']
  /** the score after a play that changed it: "BCN 7 · POR 6" */
  score?: string
}

export interface HalfGroup {
  key: string
  inning: number
  half: Half
  /** "Bottom 10th · POR" */
  title: string
  /** runs the batting team scored in the half */
  runs: number
  /** the score at the end of the half (or now) */
  score: string
  /** newest first */
  entries: PlayEntry[]
}

/**
 * playGroups turns the feed (oldest first) into half-innings, newest first,
 * each with its plays newest first. `key` mode keeps what settles something
 * (each at-bat's result, runs, steals, the big moments, custom events);
 * `all` adds the build-up (every pitch, the batter stepping in, the ball in
 * play, the fielder) as `pitch` lines, and the announcers' asides.
 */
export function playGroups(
  items: readonly FeedItem[],
  abbrevs: Abbrevs,
  mode: 'key' | 'all',
): HalfGroup[] {
  const groups: HalfGroup[] = []
  let current: HalfGroup | null = null
  let prev = { away: 0, home: 0 }
  for (const it of items) {
    if (it.kind === 'separator') {
      current = {
        key: it.key,
        inning: it.inning,
        half: it.half,
        title: `${inningLabel(it.inning, it.half)} · ${it.half === 'top' ? abbrevs.away : abbrevs.home}`,
        runs: 0,
        score: scoreLine(abbrevs, prev),
        entries: [],
      }
      groups.push(current)
      continue
    }
    const after = it.score ?? prev
    const runs = after.away + after.home - (prev.away + prev.home)
    prev = after
    // Before the first pitch (game start, lineups): not a half-inning.
    if (!current) continue
    current.runs += Math.max(0, runs)
    current.score = scoreLine(abbrevs, after)
    const kind: PlayKind =
      it.imp >= 3
        ? 'big'
        : runs > 0
          ? 'run'
          : it.ability || it.badge
            ? 'event'
            : RESULTS.has(it.type) || it.imp >= 2
              ? 'play'
              : 'pitch'
    if (mode === 'key' && kind === 'pitch') continue
    const tag =
      kind === 'big'
        ? it.type === 'home_run'
          ? 'Home run'
          : it.type === 'game_end'
            ? 'Final'
            : 'Big play'
        : kind === 'run'
          ? runs > 1
            ? 'Runs score'
            : 'Run scores'
          : kind === 'event' && !it.ability
            ? it.badge
            : undefined
    current.entries.unshift({
      key: it.key,
      seq: it.seq,
      kind,
      tag,
      text: it.action,
      note: mode === 'all' ? it.color : undefined,
      ability: it.ability,
      score:
        it.score && (kind === 'big' || kind === 'run') ? scoreLine(abbrevs, it.score) : undefined,
    })
  }
  return groups.filter((g) => g.entries.length).reverse()
}

// ---------------------------------------------------------------- box score

export interface Note {
  label: string
  text: string
}

/** "Doubles: Rivera, Soto 2": the batting and fielding notes under a team's box. */
export function boxNotes(t: TeamBoxDTO): Note[] {
  const list = <L extends { player: PlayerRef }>(lines: readonly L[], pick: (l: L) => number) =>
    lines
      .filter((l) => pick(l) > 0)
      .map((l) => (pick(l) > 1 ? `${l.player.lastName} ${pick(l)}` : l.player.lastName))
      .join(', ')
  return [
    { label: 'Doubles', text: list(t.batting, (l) => l.d2b) },
    { label: 'Triples', text: list(t.batting, (l) => l.d3b) },
    { label: 'Home runs', text: list(t.batting, (l) => l.hr) },
    { label: 'Stolen', text: list(t.batting, (l) => l.sb) },
    { label: 'Errors', text: list(t.fielding, (l) => l.e) },
  ].filter((n) => n.text)
}

// ---------------------------------------------------------------- glossary

export function glossary(innings: number): { term: string; abbr: string; text: string }[] {
  return [
    {
      term: 'Line score',
      abbr: 'R · H · E',
      text: 'Runs in each inning, then the totals: runs (R), hits (H) and errors (E). A highlighted inning is one where that team scored.',
    },
    ...(innings > 9
      ? [
          {
            term: 'Final in extras',
            abbr: `F/${innings}`,
            text: `The game was tied after nine, so it went to extra innings. This one ended after the ${ordinal(innings)}.`,
          },
        ]
      : []),
    {
      term: 'Winning and losing pitcher',
      abbr: 'W · L',
      text: 'The winning team’s pitcher gets the W and the losing team’s pitcher the L.',
    },
    {
      term: 'Play-by-play markers',
      abbr: 'TAGS',
      text: 'Framed plays are the big moments (home runs, the final out). RUN SCORES marks a play that changed the score. Other tags mark something happening in the stadium or an ability at work.',
    },
    {
      term: 'Key plays and all pitches',
      abbr: 'VIEW',
      text: "Key plays shows each at-bat's result. All pitches adds every ball, strike and foul, plus the announcers' asides.",
    },
    {
      term: 'Announcements',
      abbr: 'A11Y',
      text: 'For screen readers: new plays are announced as they happen during a live game. A button at the top of the play-by-play, shown on keyboard focus, turns them off.',
    },
    {
      term: 'Box score: batting',
      abbr: 'AB R H RBI',
      text: 'At-bats, runs, hits, runs batted in, walks (BB) and strikeouts (SO) for each batter.',
    },
    {
      term: 'Box score: pitching',
      abbr: 'IP ER',
      text: 'Innings pitched, hits, runs, earned runs (not caused by errors), walks, strikeouts and home runs allowed.',
    },
    {
      term: 'Spray chart',
      abbr: 'CHART',
      text: 'Where every ball in play landed. Colour shows the result, shape shows the kind of contact. Faded marks are balls whose distance was estimated.',
    },
  ]
}
