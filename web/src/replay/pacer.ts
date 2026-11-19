// The replay pacer (E7.8): plays a game's stored events back at the pace
// the live viewers saw, waiting each event's displayMs / speed after
// applying it. Framework-free, with an injectable clock for tests.

import type { EngineEvent, Half } from '@/types/events'

export type PacerState = 'idle' | 'playing' | 'paused' | 'ended'
export type Speed = 1 | 2 | 5 | 10
export const SPEEDS: readonly Speed[] = [1, 2, 5, 10]

export interface Clock {
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(handle: unknown): void
  now(): number
}

const realClock: Clock = {
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
  now: () => Date.now(),
}

export interface PacerOptions {
  /** the events loaded so far, in seq order (more may arrive: call notify) */
  events: () => readonly EngineEvent[]
  /** apply the event at index, the one after the last applied */
  apply: (ev: EngineEvent, index: number) => void
  /** jump: show the game as it was after the event at index */
  seek: (index: number) => void
  /** whether every event has been loaded */
  complete: () => boolean
  /** called after any change of state, speed or cursor */
  onChange?: () => void
  clock?: Clock
}

/** A half-inning's first event, for scrubbing. */
export interface HalfStart {
  key: string
  inning: number
  half: Half
  index: number
}

export interface Pacer {
  readonly state: PacerState
  readonly speed: Speed
  /** index of the last applied event; -1 before start */
  readonly cursor: number
  start(index?: number): void
  play(): void
  pause(): void
  toggle(): void
  setSpeed(s: Speed): void
  seekToIndex(index: number): void
  seekToSeq(seq: number): void
  seekToInning(inning: number, half: Half): void
  /** the next / previous event; the next / previous half-inning */
  step(delta: 1 | -1): void
  stepHalf(delta: 1 | -1): void
  /** the half-innings in the loaded events, in order */
  halves(): HalfStart[]
  /** more events arrived */
  notify(): void
  dispose(): void
}

const DEFAULT_MS = 1000

export function createPacer(o: PacerOptions): Pacer {
  const clock = o.clock ?? realClock
  let state: PacerState = 'idle'
  let speed: Speed = 1
  let cursor = -1
  let timer: unknown = null
  let deadline = 0
  let remaining: number | null = null // ms left of a paused wait, at the current speed
  let waitingForData = false
  let halvesCache: { n: number; list: HalfStart[] } = { n: -1, list: [] }

  const changed = () => o.onChange?.()
  const waitAfter = (i: number) => (o.events()[i]?.displayMs || DEFAULT_MS) / speed

  function clear(): void {
    if (timer !== null) clock.clearTimeout(timer)
    timer = null
  }

  function schedule(ms: number): void {
    clear()
    deadline = clock.now() + ms
    timer = clock.setTimeout(advance, ms)
  }

  function advance(): void {
    timer = null
    const evs = o.events()
    if (cursor + 1 < evs.length) {
      cursor++
      o.apply(evs[cursor]!, cursor)
      remaining = null
      schedule(waitAfter(cursor))
    } else if (o.complete()) {
      state = 'ended'
    } else {
      waitingForData = true // more is loading: carry on when it arrives
    }
    changed()
  }

  function seekToIndex(index: number): void {
    const evs = o.events()
    if (!evs.length) return
    const i = Math.min(Math.max(index, 0), evs.length - 1)
    clear()
    cursor = i
    remaining = null
    waitingForData = false
    o.seek(i)
    if (state === 'ended' || state === 'idle') state = 'paused'
    if (state === 'playing') schedule(waitAfter(i))
    changed()
  }

  function halves(): HalfStart[] {
    const evs = o.events()
    if (halvesCache.n === evs.length) return halvesCache.list
    const list: HalfStart[] = []
    const seen = new Set<string>()
    evs.forEach((ev, index) => {
      if (ev.type === 'game_start' || ev.type === 'lineups_announced') return
      const key = `${ev.simTime.inning}-${ev.simTime.half}`
      if (!seen.has(key)) {
        seen.add(key)
        list.push({ key, inning: ev.simTime.inning, half: ev.simTime.half, index })
      }
    })
    halvesCache = { n: evs.length, list }
    return list
  }

  return {
    get state() {
      return state
    },
    get speed() {
      return speed
    },
    get cursor() {
      return cursor
    },
    start(index = 0) {
      state = 'paused'
      seekToIndex(index)
    },
    play() {
      if (state === 'playing' || cursor < 0) return
      if (state === 'ended') return
      state = 'playing'
      schedule(remaining ?? waitAfter(cursor))
      remaining = null
      changed()
    },
    pause() {
      if (state !== 'playing') return
      remaining = timer !== null ? Math.max(0, deadline - clock.now()) : null
      clear()
      waitingForData = false
      state = 'paused'
      changed()
    },
    toggle() {
      if (state === 'playing') this.pause()
      else this.play()
    },
    setSpeed(s) {
      if (s === speed) return
      const ratio = speed / s
      if (state === 'playing' && timer !== null) {
        const left = Math.max(0, deadline - clock.now())
        speed = s
        schedule(left * ratio)
      } else {
        if (remaining !== null) remaining *= ratio
        speed = s
      }
      changed()
    },
    seekToIndex,
    seekToSeq(seq) {
      const i = o.events().findIndex((e) => e.seq === seq)
      if (i >= 0) seekToIndex(i)
    },
    seekToInning(inning, half) {
      const h = halves().find((x) => x.inning === inning && x.half === half)
      if (h) seekToIndex(h.index)
    },
    step(delta) {
      seekToIndex(cursor + delta)
    },
    stepHalf(delta) {
      const list = halves()
      // the half the cursor is in
      let at = -1
      for (let i = 0; i < list.length; i++) if (list[i]!.index <= cursor) at = i
      const target =
        delta > 0 ? list[at + 1] : at >= 0 && list[at]!.index < cursor ? list[at] : list[at - 1]
      if (target) seekToIndex(target.index)
      else if (delta < 0) seekToIndex(0)
    },
    halves,
    notify() {
      if (state === 'playing' && waitingForData) {
        waitingForData = false
        advance()
      }
      changed()
    },
    dispose() {
      clear()
      state = 'idle'
    },
  }
}
