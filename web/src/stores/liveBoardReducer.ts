// The Live Board's reducer: applies Live stream messages (E5.3) to the
// board. Pure apart from mutating the state it's given, so it tests without
// Pinia. It mutates in place on purpose: the store passes its reactive
// state, and a tile component holding an entry keeps the same object for as
// long as the game is on the board (plan §15.3).

import { markRaw } from 'vue'
import type {
  LiveGameStart,
  LiveSnapshot,
  LiveSummary,
  LiveSummaryState,
  SlotInfo,
  TeamInfo,
} from '@/types/liveSummary'

export type TileStatus = 'scheduled' | 'live' | 'final'

export interface TileLine {
  txt: string
  /** absent for lines that came in a snapshot */
  seq?: number
  t?: string
  imp?: number
}

export interface TileState {
  gameId: string
  status: TileStatus
  /** null until known (a game_start or snapshot from a server without team info) */
  away: TeamInfo | null
  home: TeamInfo | null
  /** RFC3339; absent for ad-hoc games */
  scheduledAt?: string
  lastSeq: number
  s: LiveSummaryState
  /** latest narration, oldest first, at most MAX_LINES */
  lines: TileLine[]
  /** when the latest big play (imp >= 2) arrived, ms since the epoch */
  lastImpAt?: number
  lastBigPlaySeq?: number
  /**
   * run_scored events still to come from the home run just played: the
   * ticker has already counted them in the home run's entry (E7.1e)
   */
  hrRunsLeft?: number
  /** when the board learned the game was final */
  finalAt?: number
}

export interface BigPlay {
  g: string
  seq: number
  t: string
  imp: number
  txt: string
  inn: number
  half: 'T' | 'B'
  /** the teams' abbreviations and the score [away, home] when it happened */
  away: string
  home: string
  score: [number, number]
  /** ability_triggered: the ability's ID, shown as a chip (E9.4) */
  ab?: string
  /** when it arrived, ms since the epoch: summaries carry no time */
  at: number
}

/**
 * The board's phase: a game is live; or none is, but there are finals or a
 * next slot to show (between game-day rounds); or there's nothing.
 */
export type BoardPhase = 'live' | 'between_rounds' | 'idle'

export function boardPhase(state: Pick<LiveBoardState, 'tiles' | 'nextSlot'>): BoardPhase {
  let finals = false
  for (const t of state.tiles.values()) {
    if (t.status === 'live') return 'live'
    if (t.status === 'final') finals = true
  }
  return finals || state.nextSlot ? 'between_rounds' : 'idle'
}

export interface LiveBoardState {
  tiles: Map<string, TileState>
  /** tile ids by scheduledAt, then id; changes only when tiles come or go */
  order: string[]
  /** newest first, at most MAX_BIG_PLAYS */
  bigPlays: BigPlay[]
  nextSlot: SlotInfo | null
  /** when the latest snapshot arrived */
  snapshotAt: number | null
  /** events for games the board doesn't have yet, at most MAX_PENDING each */
  pending: Map<string, LiveSummary[]>
  /** events ignored as already seen */
  staleIgnored: number
}

export type LiveMessage =
  | { kind: 'snapshot'; data: LiveSnapshot }
  | { kind: 'play'; data: LiveSummary }
  | { kind: 'game_start'; data: LiveGameStart }
  | { kind: 'game_end'; data: LiveSummary }
  | { kind: 'slot'; data: SlotInfo }

export const MAX_LINES = 5
export const MAX_BIG_PLAYS = 20
export const MAX_PENDING = 10
export const BIG_PLAY_IMPORTANCE = 2
/**
 * How long an ad-hoc game's (an exhibition's: no scheduledAt) Final tile
 * stays. No slot ever clears those; the server drops them on the same
 * schedule, so a reconnect doesn't bring them back.
 */
export const AD_HOC_FINAL_TTL_MS = 2 * 60_000

export function newBoardState(): LiveBoardState {
  return {
    tiles: new Map(),
    order: [],
    bigPlays: [],
    nextSlot: null,
    snapshotAt: null,
    pending: markRaw(new Map()), // bookkeeping, not displayed
    staleIgnored: 0,
  }
}

/** reduce applies one message to state. now stamps big plays and snapshots. */
export function reduce(state: LiveBoardState, msg: LiveMessage, now: number = Date.now()): void {
  switch (msg.kind) {
    case 'snapshot':
      applySnapshot(state, msg.data, now)
      break
    case 'game_start':
      gameStart(state, msg.data, now)
      break
    case 'play':
      applySummary(state, msg.data, now)
      break
    case 'game_end':
      if (applySummary(state, msg.data, now) !== 'unknown') {
        const tile = state.tiles.get(msg.data.g)
        if (tile && tile.status !== 'final') {
          tile.status = 'final'
          tile.finalAt = now
        }
      }
      break
    case 'slot':
      state.nextSlot = msg.data
      break
  }
}

function applySnapshot(state: LiveBoardState, snap: LiveSnapshot, now: number): void {
  const present = new Set<string>()
  for (const g of snap.games) {
    present.add(g.g)
    const fields = {
      status: g.status,
      away: g.away,
      home: g.home,
      scheduledAt: g.scheduledAt,
      lastSeq: g.lastSeq,
      s: g.s,
      lines: g.lines.map((txt) => ({ txt })),
      hrRunsLeft: 0, // a snapshot says nothing of a home run's runs to come
    }
    const tile = state.tiles.get(g.g)
    if (tile) {
      Object.assign(tile, fields) // same object: tile components keep it
      if (g.status !== 'final') tile.finalAt = undefined
      else tile.finalAt ??= now
    } else {
      state.tiles.set(g.g, {
        gameId: g.g,
        ...fields,
        finalAt: g.status === 'final' ? now : undefined,
      })
    }
  }
  // Deleting while iterating a Map is safe: later entries are still visited.
  for (const id of state.tiles.keys()) {
    if (!present.has(id)) state.tiles.delete(id)
  }
  state.nextSlot = snap.slot
  state.snapshotAt = now
  state.order = sortedOrder(state.tiles)
  // The snapshot covers whatever was waiting: apply only what's newer.
  const pending = [...state.pending]
  state.pending.clear()
  for (const [id, list] of pending) {
    if (state.tiles.has(id)) for (const ev of list) applySummary(state, ev, now)
  }
  // Big plays are not rebuilt from the snapshot (it would flood the ticker
  // on every reconnect); the list carries on.
}

function gameStart(state: LiveBoardState, ev: LiveGameStart, now: number): void {
  let tile = state.tiles.get(ev.g)
  if (!tile) {
    // A new round: the first game of the announced slot, or any game once
    // nothing is live. The last round's finals make way.
    const inSlot = state.nextSlot?.games.some((m) => m.g === ev.g) ?? false
    if (inSlot || boardPhase(state) === 'between_rounds') {
      for (const [id, t] of state.tiles) if (t.status === 'final') state.tiles.delete(id)
    }
    if (inSlot) state.nextSlot = null // it has started
    state.tiles.set(ev.g, {
      gameId: ev.g,
      status: 'live',
      away: ev.away ?? null,
      home: ev.home ?? null,
      scheduledAt: ev.scheduledAt,
      lastSeq: 0,
      s: ev.s,
      lines: [],
    })
    tile = state.tiles.get(ev.g)!
    state.order = sortedOrder(state.tiles)
  } else {
    tile.status = 'live'
    if (ev.away) tile.away = ev.away
    if (ev.home) tile.home = ev.home
    if (ev.scheduledAt && ev.scheduledAt !== tile.scheduledAt) {
      tile.scheduledAt = ev.scheduledAt
      state.order = sortedOrder(state.tiles)
    }
  }
  applySummary(state, ev, now)
  const waiting = state.pending.get(ev.g)
  if (waiting) {
    state.pending.delete(ev.g)
    for (const p of waiting) applySummary(state, p, now)
  }
}

type SummaryResult = 'applied' | 'stale' | 'unknown'

/** applySummary applies one game event's summary to its tile, if newer. */
function applySummary(state: LiveBoardState, ev: LiveSummary, now: number): SummaryResult {
  const tile = state.tiles.get(ev.g)
  if (!tile) {
    // Its game_start was missed (a reconnect race): hold it briefly.
    const list = state.pending.get(ev.g) ?? []
    list.push(ev)
    if (list.length > MAX_PENDING) list.shift()
    state.pending.set(ev.g, list)
    return 'unknown'
  }
  if (ev.seq <= tile.lastSeq) {
    state.staleIgnored++
    return 'stale'
  }
  tile.lastSeq = ev.seq
  tile.s = ev.s
  // A home run is followed by a run_scored for each of its runs. The ticker
  // shows the home run once, with the score after them, so those runs don't
  // get entries. Anything but the play's own running events (a hook's custom
  // event may come between them) ends it.
  const foldedRun = ev.t === 'run_scored' && (tile.hrRunsLeft ?? 0) > 0
  if (foldedRun) tile.hrRunsLeft!--
  else if (ev.t !== 'runner_advance' && ev.t !== 'run_scored' && ev.t !== 'custom') {
    tile.hrRunsLeft = 0
  }
  if (ev.t === 'home_run') tile.hrRunsLeft = ev.rbi ?? 0
  if (ev.txt) {
    tile.lines.push({ txt: ev.txt, seq: ev.seq, t: ev.t, imp: ev.imp })
    if (tile.lines.length > MAX_LINES) tile.lines.splice(0, tile.lines.length - MAX_LINES)
  }
  if (ev.imp >= BIG_PLAY_IMPORTANCE) {
    tile.lastImpAt = now
    tile.lastBigPlaySeq = ev.seq
    if (!foldedRun) addBigPlay(state, ev, tile, now)
  }
  return 'applied'
}

function addBigPlay(state: LiveBoardState, ev: LiveSummary, tile: TileState, now: number): void {
  if (state.bigPlays.some((b) => b.g === ev.g && b.seq === ev.seq)) return
  state.bigPlays.unshift({
    g: ev.g,
    seq: ev.seq,
    t: ev.t,
    imp: ev.imp,
    txt: ev.txt ?? '',
    inn: ev.s.inn,
    half: ev.s.half,
    // Copied: the ticker outlives the tile, and the score moves on.
    away: tile.away?.abbrev ?? 'AWAY',
    home: tile.home?.abbrev ?? 'HOME',
    score: scoreAfter(ev),
    ...(ev.ab ? { ab: ev.ab } : {}),
    at: now,
  })
  if (state.bigPlays.length > MAX_BIG_PLAYS) state.bigPlays.splice(MAX_BIG_PLAYS)
}

/**
 * scoreAfter is the score a ticker entry shows: the event's own, except a
 * home run's, whose state is before its runs (E7.1e).
 */
function scoreAfter(ev: LiveSummary): [number, number] {
  const score: [number, number] = [ev.s.score[0], ev.s.score[1]]
  if (ev.t === 'home_run' && ev.rbi) score[ev.s.half === 'T' ? 0 : 1] += ev.rbi
  return score
}

/**
 * expireFinals removes ad-hoc games' Final tiles older than ttl. Scheduled
 * games' finals stay until the next round starts. Returns whether any went.
 */
export function expireFinals(
  state: LiveBoardState,
  now: number,
  ttl = AD_HOC_FINAL_TTL_MS,
): boolean {
  let removed = false
  for (const [id, t] of state.tiles) {
    if (
      t.status === 'final' &&
      !t.scheduledAt &&
      t.finalAt !== undefined &&
      now - t.finalAt >= ttl
    ) {
      state.tiles.delete(id)
      removed = true
    }
  }
  if (removed) state.order = sortedOrder(state.tiles)
  return removed
}

function sortedOrder(tiles: Map<string, TileState>): string[] {
  return [...tiles.values()]
    .sort((a, b) => {
      const at = a.scheduledAt ?? ''
      const bt = b.scheduledAt ?? ''
      if (at !== bt) return at < bt ? -1 : 1
      return a.gameId < b.gameId ? -1 : a.gameId > b.gameId ? 1 : 0
    })
    .map((t) => t.gameId)
}
