// The spray chart's model (E12.5): every ball in play of a game, paired
// with its outcome and placed on the field. Pure; no Vue.
//
// Field coordinates (plan §6.4, E2b.2): feet from home plate, +x toward
// right field, +y toward straightaway center. A spray angle is degrees from
// center, negative toward left field.

import type { EngineEvent, HitType } from '@/types/events'

export type SprayOutcome =
  | 'single'
  | 'double'
  | 'triple'
  | 'home_run'
  | 'out'
  | 'error'
  | 'sacrifice'
  /** no outcome event yet: the play is still happening */
  | 'pending'

export interface SprayPoint {
  seq: number
  batterId: string
  pitcherId: string
  /** which team is batting: away in the top half */
  battingSide: 'away' | 'home'
  inning: number
  half: 'top' | 'bottom'
  hitType: HitType
  quality: string
  zone: string
  exitVelo: number
  launchAngle: number
  spray: number
  bunt: boolean
  outcome: SprayOutcome
  distanceFt: number
  /** true when the distance is a guess (not from the engine) */
  estimated: boolean
}

export interface XY {
  x: number
  y: number
}

/** toXY places a ball that landed distanceFt away at sprayDeg. */
export function toXY(distanceFt: number, sprayDeg: number): XY {
  const rad = (sprayDeg * Math.PI) / 180
  return { x: distanceFt * Math.sin(rad), y: distanceFt * Math.cos(rad) }
}

/**
 * Typical landing distance by hit type and exit velocity (mph): the first
 * band whose `below` is above the exit velocity wins. A guess until the
 * engine sends a distance; tune with calibration data (E13).
 */
export const DISTANCE_BANDS: Record<HitType, { below: number; ft: number }[]> = {
  ground_ball: [
    { below: 70, ft: 60 },
    { below: 85, ft: 90 },
    { below: 95, ft: 115 },
    { below: Infinity, ft: 140 },
  ],
  line_drive: [
    { below: 80, ft: 180 },
    { below: 95, ft: 230 },
    { below: 105, ft: 270 },
    { below: Infinity, ft: 300 },
  ],
  fly_ball: [
    { below: 80, ft: 220 },
    { below: 90, ft: 270 },
    { below: 100, ft: 330 },
    { below: 105, ft: 370 },
    { below: Infinity, ft: 400 },
  ],
  pop_up: [
    { below: 60, ft: 60 },
    { below: 75, ft: 110 },
    { below: Infinity, ft: 160 },
  ],
}

/** A bunt rolls a few feet whatever the hit type says. */
export const BUNT_DISTANCE_FT = 35

/** Where a ball in each zone usually lands, for events with no EV or LA. */
export const ZONE_DISTANCE_FT: Record<string, number> = {
  pitcher: 55,
  catcher: 25,
  first_base: 95,
  second_base: 130,
  shortstop: 125,
  third_base: 95,
  first_base_line: 100,
  third_base_line: 100,
  infield_in: 70,
  shortstop_hole: 120,
  up_the_middle: 150,
  left_line: 300,
  left_field: 290,
  left_center_gap: 340,
  center: 320,
  right_center_gap: 340,
  right_field: 290,
  right_line: 300,
  warning_track: 380,
  deep: 380,
  upper_deck: 460,
}
/** Used for a zone this table doesn't know. */
export const DEFAULT_DISTANCE_FT = 200

/** estimateFromContact is the EV/LA lookup; undefined when either is missing. */
export function estimateFromContact(
  hitType: HitType,
  exitVelo: number | undefined,
  launchAngle: number | undefined,
  bunt = false,
): number | undefined {
  if (exitVelo === undefined || launchAngle === undefined) return undefined
  if (bunt) return BUNT_DISTANCE_FT
  const bands = DISTANCE_BANDS[hitType]
  return bands?.find((b) => exitVelo < b.below)?.ft
}

/**
 * distanceFor says how far a ball went and whether that is a guess, in
 * this order: the ball_in_play's own `distance`, a paired home run's
 * `distance`, the EV/LA estimate, the zone's usual distance.
 */
export function distanceFor(p: {
  payloadDistance?: number
  homeRunDistance?: number
  hitType: HitType
  exitVelo?: number
  launchAngle?: number
  bunt?: boolean
  zone: string
}): { distanceFt: number; estimated: boolean } {
  if (p.payloadDistance !== undefined) return { distanceFt: p.payloadDistance, estimated: false }
  if (p.homeRunDistance !== undefined) return { distanceFt: p.homeRunDistance, estimated: false }
  const est = estimateFromContact(p.hitType, p.exitVelo, p.launchAngle, p.bunt)
  if (est !== undefined) return { distanceFt: est, estimated: true }
  return { distanceFt: ZONE_DISTANCE_FT[p.zone] ?? DEFAULT_DISTANCE_FT, estimated: true }
}

interface Raw {
  point: SprayPoint
  payloadDistance?: number
  exitVelo?: number
  launchAngle?: number
}

function place(raw: Raw, homeRunDistance?: number): SprayPoint {
  const p = raw.point
  const { distanceFt, estimated } = distanceFor({
    payloadDistance: raw.payloadDistance,
    homeRunDistance,
    hitType: p.hitType,
    exitVelo: raw.exitVelo,
    launchAngle: raw.launchAngle,
    bunt: p.bunt,
    zone: p.zone,
  })
  return { ...p, distanceFt, estimated }
}

const finite = (n: unknown): number | undefined =>
  typeof n === 'number' && Number.isFinite(n) ? n : undefined

/**
 * SprayTracker pairs balls in play with their outcomes as events arrive.
 * sync() takes the whole ordered event list and only looks at events it
 * hasn't seen (memoised by seq); it starts over if the list was replaced
 * (a snapshot, a replay seek, older events loaded in front).
 */
export class SprayTracker {
  private points: SprayPoint[] = []
  private raws: Raw[] = []
  private firstSeq = 0
  private lastSeq = 0
  /** index of the ball waiting for its outcome in this plate appearance */
  private open = -1

  /** sync reads new events and returns the points, a new array when they changed. */
  sync(events: readonly EngineEvent[]): readonly SprayPoint[] {
    const first = events[0]?.seq ?? 0
    const last = events[events.length - 1]?.seq ?? 0
    if (first !== this.firstSeq || last < this.lastSeq) this.reset(first)
    let changed = false
    for (const ev of events) {
      if (ev.seq <= this.lastSeq) continue
      this.lastSeq = ev.seq
      if (this.apply(ev)) changed = true
    }
    if (changed) this.points = [...this.points]
    return this.points
  }

  private reset(first: number): void {
    this.points = []
    this.raws = []
    this.open = -1
    this.firstSeq = first
    this.lastSeq = 0
  }

  private apply(ev: EngineEvent): boolean {
    switch (ev.type) {
      case 'plate_appearance_start':
        this.open = -1
        return false
      case 'ball_in_play': {
        const p = ev.payload
        const raw: Raw = {
          payloadDistance: finite((p as { distance?: unknown }).distance),
          exitVelo: finite(p.exitVelo),
          launchAngle: finite(p.launchAngle),
          point: {
            seq: ev.seq,
            batterId: p.batterId,
            pitcherId: p.pitcherId,
            battingSide: ev.simTime.half === 'top' ? 'away' : 'home',
            inning: ev.simTime.inning,
            half: ev.simTime.half,
            hitType: p.hitType,
            quality: p.quality,
            zone: p.zone,
            exitVelo: p.exitVelo,
            launchAngle: p.launchAngle,
            spray: finite(p.spray) ?? 0,
            bunt: p.bunt === true,
            outcome: 'pending',
            distanceFt: 0,
            estimated: true,
          },
        }
        this.raws.push(raw)
        this.points.push(place(raw))
        this.open = this.points.length - 1
        return true
      }
      case 'hit':
        return this.resolve(ev.payload.kind)
      case 'home_run':
        return this.resolve('home_run', finite(ev.payload.distance))
      case 'out':
        return this.resolve('out')
      case 'error':
        return this.resolve('error')
      case 'sacrifice':
        return this.resolve('sacrifice')
      default:
        return false
    }
  }

  private resolve(outcome: SprayOutcome, homeRunDistance?: number): boolean {
    if (this.open < 0) return false
    const raw = this.raws[this.open]!
    this.points[this.open] = { ...place(raw, homeRunDistance), outcome }
    this.open = -1
    return true
  }
}

/**
 * pairBallsInPlay pairs each ball_in_play with the first outcome event
 * (hit, home_run, out, error, sacrifice) before the next plate appearance;
 * one still waiting for its outcome is `pending`.
 */
export function pairBallsInPlay(events: readonly EngineEvent[]): SprayPoint[] {
  return [...new SprayTracker().sync(events)]
}

export type TeamFilter = 'both' | 'away' | 'home'

/** filterPoints keeps one team's (or both teams') balls, optionally one batter's. */
export function filterPoints(
  points: readonly SprayPoint[],
  team: TeamFilter,
  batterId?: string,
): SprayPoint[] {
  return points.filter(
    (p) => (team === 'both' || p.battingSide === team) && (!batterId || p.batterId === batterId),
  )
}

export const isHit = (o: SprayOutcome): boolean =>
  o === 'single' || o === 'double' || o === 'triple' || o === 'home_run'

export interface SprayCounts {
  total: number
  hits: number
  outs: number
  errors: number
  pending: number
}

export function countPoints(points: readonly SprayPoint[]): SprayCounts {
  const c: SprayCounts = { total: points.length, hits: 0, outs: 0, errors: 0, pending: 0 }
  for (const p of points) {
    if (isHit(p.outcome)) c.hits++
    else if (p.outcome === 'out' || p.outcome === 'sacrifice') c.outs++
    else if (p.outcome === 'error') c.errors++
    else c.pending++
  }
  return c
}

/** summaryLabel is the chart's text alternative: "12 balls in play: 4 hits, 8 outs". */
export function summaryLabel(points: readonly SprayPoint[]): string {
  const c = countPoints(points)
  const parts = [
    `${c.hits} ${c.hits === 1 ? 'hit' : 'hits'}`,
    `${c.outs} ${c.outs === 1 ? 'out' : 'outs'}`,
  ]
  if (c.errors) parts.push(`${c.errors} ${c.errors === 1 ? 'error' : 'errors'}`)
  if (c.pending) parts.push(`${c.pending} in play`)
  return `${c.total} ${c.total === 1 ? 'ball' : 'balls'} in play: ${parts.join(', ')}`
}

export const OUTCOME_LABEL: Record<SprayOutcome, string> = {
  single: 'Single',
  double: 'Double',
  triple: 'Triple',
  home_run: 'Home run',
  out: 'Out',
  error: 'Error',
  sacrifice: 'Sacrifice',
  pending: 'In play',
}

/** Colours by outcome, as theme tokens (the design's four: out, hit, home run, error). */
export const OUTCOME_COLOR: Record<SprayOutcome, string> = {
  out: 'var(--muted)',
  sacrifice: 'var(--muted)',
  single: 'var(--accent-2)',
  double: 'var(--accent-2)',
  triple: 'var(--accent-2)',
  home_run: 'var(--accent)',
  error: 'var(--text)',
  pending: 'var(--line)',
}

export const HIT_TYPE_LABEL: Record<HitType, string> = {
  ground_ball: 'Ground ball',
  line_drive: 'Line drive',
  fly_ball: 'Fly ball',
  pop_up: 'Pop-up',
}

export type MarkerShape = 'circle' | 'triangle' | 'square' | 'diamond'
export const HIT_TYPE_SHAPE: Record<HitType, MarkerShape> = {
  ground_ball: 'circle',
  line_drive: 'triangle',
  fly_ball: 'square',
  pop_up: 'diamond',
}

/** markerPath draws a shape of radius r around (cx, cy) as an SVG path. */
export function markerPath(shape: MarkerShape, cx: number, cy: number, r: number): string {
  switch (shape) {
    case 'circle':
      return `M${cx - r} ${cy}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0z`
    case 'triangle':
      return `M${cx} ${cy - r}L${cx + r} ${cy + r * 0.8}L${cx - r} ${cy + r * 0.8}z`
    case 'square':
      return `M${cx - r * 0.85} ${cy - r * 0.85}h${r * 1.7}v${r * 1.7}h${-r * 1.7}z`
    case 'diamond':
      return `M${cx} ${cy - r * 1.2}L${cx + r * 1.2} ${cy}L${cx} ${cy + r * 1.2}L${cx - r * 1.2} ${cy}z`
  }
}

/** Fence: 330 ft down the lines, 400 to center (a generic park). */
export function fenceDistance(sprayDeg: number): number {
  return 330 + 70 * Math.cos((sprayDeg * Math.PI) / 90)
}
