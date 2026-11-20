// @vitest-environment node
import { describe, expect, it } from 'vitest'
import {
  BUNT_DISTANCE_FT,
  DEFAULT_DISTANCE_FT,
  DISTANCE_BANDS,
  SprayTracker,
  ZONE_DISTANCE_FT,
  countPoints,
  distanceFor,
  estimateFromContact,
  filterPoints,
  pairBallsInPlay,
  summaryLabel,
  toXY,
} from '../sprayModel'
import { fixtureEvents } from './fixture'
import type { EngineEvent } from '@/types/events'

let seq = 0
function ev(
  type: string,
  payload: Record<string, unknown>,
  half: 'top' | 'bottom' = 'top',
  inning = 1,
): EngineEvent {
  return {
    gameId: 'G',
    seq: ++seq,
    type,
    category: 'play',
    importance: 1,
    simTime: { inning, half, pitchOfPA: 0 },
    payload,
    state: {},
    source: 'engine',
  } as unknown as EngineEvent
}
const pa = () => ev('plate_appearance_start', { batterId: 'b', pitcherId: 'p', lineupSlot: 1 })
const bip = (over: Record<string, unknown> = {}, half: 'top' | 'bottom' = 'top') =>
  ev(
    'ball_in_play',
    {
      batterId: 'b',
      pitcherId: 'p',
      exitVelo: 90,
      launchAngle: 15,
      spray: -30,
      hitType: 'line_drive',
      quality: 'solid',
      zone: 'left_center_gap',
      fielderId: 'f',
      ...over,
    },
    half,
  )

describe('toXY', () => {
  it('puts a ball 300 ft out at -30° left of center', () => {
    const { x, y } = toXY(300, -30)
    expect(x).toBeCloseTo(-150, 1)
    expect(y).toBeCloseTo(259.8, 1)
  })
  it('puts right field on the right and center straight up', () => {
    expect(toXY(100, 45).x).toBeGreaterThan(0)
    expect(toXY(100, 0)).toEqual({ x: 0, y: 100 })
  })
})

describe('distanceFor priority', () => {
  const base = { hitType: 'fly_ball' as const, exitVelo: 95, launchAngle: 30, zone: 'center' }
  it('payload distance first', () => {
    expect(distanceFor({ ...base, payloadDistance: 321, homeRunDistance: 400 })).toEqual({
      distanceFt: 321,
      estimated: false,
    })
  })
  it('then the home run distance', () => {
    expect(distanceFor({ ...base, homeRunDistance: 410 })).toEqual({
      distanceFt: 410,
      estimated: false,
    })
  })
  it('then the EV/LA estimate', () => {
    expect(distanceFor(base)).toEqual({ distanceFt: 330, estimated: true })
  })
  it('then the zone centroid, when EV or LA is missing', () => {
    expect(distanceFor({ ...base, launchAngle: undefined })).toEqual({
      distanceFt: ZONE_DISTANCE_FT.center,
      estimated: true,
    })
    expect(distanceFor({ ...base, exitVelo: undefined, zone: 'nowhere' })).toEqual({
      distanceFt: DEFAULT_DISTANCE_FT,
      estimated: true,
    })
  })
})

describe('estimateFromContact', () => {
  it.each(Object.entries(DISTANCE_BANDS))('%s grows with exit velocity', (type, bands) => {
    let last = 0
    for (const b of bands) {
      const ev = Number.isFinite(b.below) ? b.below - 1 : 120
      const ft = estimateFromContact(type as keyof typeof DISTANCE_BANDS, ev, 20)!
      expect(ft).toBe(b.ft)
      expect(ft).toBeGreaterThanOrEqual(last)
      last = ft
    }
  })
  it('keeps each hit type in its range', () => {
    expect(estimateFromContact('ground_ball', 100, 0)).toBeLessThanOrEqual(140)
    expect(estimateFromContact('pop_up', 100, 70)).toBeLessThanOrEqual(180)
    expect(estimateFromContact('fly_ball', 100, 35)).toBeGreaterThanOrEqual(220)
  })
  it('a bunt rolls a few feet', () => {
    expect(estimateFromContact('ground_ball', 40, -10, true)).toBe(BUNT_DISTANCE_FT)
  })
})

describe('pairBallsInPlay', () => {
  it('pairs hits, outs, errors, sacrifices and home runs', () => {
    const events = [
      pa(),
      bip(),
      ev('hit', { batterId: 'b', kind: 'double', fielderId: 'f', zone: 'x' }),
      pa(),
      bip({ hitType: 'ground_ball', exitVelo: 80, launchAngle: 2 }),
      ev('error', { fielderId: 'f', kind: 'fielding' }),
      pa(),
      bip({ hitType: 'fly_ball', exitVelo: 100, launchAngle: 30 }, 'bottom'),
      ev('home_run', { batterId: 'b', distance: 432, zone: 'left_field', rbi: 1 }, 'bottom'),
      pa(),
      bip(),
      ev('out', { batterId: 'b', kind: 'groundout', fielderIds: ['f'], zone: 'x', outsOnPlay: 2 }),
      pa(),
      bip(),
      ev('sacrifice', { batterId: 'b', kind: 'fly' }),
    ]
    const pts = pairBallsInPlay(events)
    expect(pts.map((p) => p.outcome)).toEqual(['double', 'error', 'home_run', 'out', 'sacrifice'])
    expect(pts.map((p) => p.battingSide)).toEqual(['away', 'away', 'home', 'away', 'away'])
    // The home run's distance overrides the estimate; the rest are estimates.
    expect(pts[2]).toMatchObject({ distanceFt: 432, estimated: false })
    expect(pts[0]!.estimated).toBe(true)
  })

  it('leaves a ball with no outcome yet pending, then resolves it', () => {
    const t = new SprayTracker()
    const events = [pa(), bip()]
    expect(t.sync(events).map((p) => p.outcome)).toEqual(['pending'])
    events.push(ev('hit', { batterId: 'b', kind: 'single', fielderId: 'f', zone: 'x' }))
    expect(t.sync(events).map((p) => p.outcome)).toEqual(['single'])
  })

  it('does not give one plate appearance outcome to the next ball', () => {
    const pts = pairBallsInPlay([pa(), bip(), pa(), bip(), ev('hit', { kind: 'single' })])
    expect(pts.map((p) => p.outcome)).toEqual(['pending', 'single'])
  })

  it('takes a payload distance when the engine sends one', () => {
    const [p] = pairBallsInPlay([pa(), bip({ distance: 288 }), ev('out', { kind: 'flyout' })])
    expect(p).toMatchObject({ distanceFt: 288, estimated: false })
  })

  it('returns the same array while nothing changed, and a new one when it did', () => {
    const t = new SprayTracker()
    const events = [pa(), bip(), ev('out', { kind: 'flyout' })]
    const a = t.sync(events)
    expect(t.sync(events)).toBe(a)
    events.push(pa(), bip())
    expect(t.sync(events)).not.toBe(a)
  })

  it('starts over when events are replaced or loaded in front', () => {
    const t = new SprayTracker()
    const events = [pa(), bip(), ev('out', { kind: 'flyout' }), pa(), bip(), ev('out', {})]
    expect(t.sync(events)).toHaveLength(2)
    expect(t.sync(events.slice(3))).toHaveLength(1) // front trimmed
    expect(t.sync(events)).toHaveLength(2) // loaded in front again
    expect(t.sync(events.slice(0, 3))).toHaveLength(1) // scrubbed back
  })
})

describe('filtering and summary', () => {
  const pts = pairBallsInPlay([
    pa(),
    bip({ batterId: 'a' }),
    ev('hit', { kind: 'single' }),
    pa(),
    bip({ batterId: 'b' }, 'bottom'),
    ev('out', {}, 'bottom'),
    pa(),
    bip({ batterId: 'b' }, 'bottom'),
  ])
  it('filters by team and batter', () => {
    expect(filterPoints(pts, 'both')).toHaveLength(3)
    expect(filterPoints(pts, 'away')).toHaveLength(1)
    expect(filterPoints(pts, 'home')).toHaveLength(2)
    expect(filterPoints(pts, 'home', 'b')).toHaveLength(2)
    expect(filterPoints(pts, 'away', 'b')).toHaveLength(0)
  })
  it('counts and labels', () => {
    expect(countPoints(pts)).toEqual({ total: 3, hits: 1, outs: 1, errors: 0, pending: 1 })
    expect(summaryLabel(pts)).toBe('3 balls in play: 1 hit, 1 out, 1 in play')
    expect(summaryLabel([])).toBe('0 balls in play: 0 hits, 0 outs')
  })
})

describe('the recorded game', () => {
  it('plots one point per ball in play, none pending', () => {
    const n = fixtureEvents.filter((e) => e.type === 'ball_in_play').length
    const pts = pairBallsInPlay(fixtureEvents)
    expect(pts).toHaveLength(n)
    expect(pts.every((p) => p.outcome !== 'pending')).toBe(true)
  })
  it('agrees with the hits the box score counts', () => {
    const pts = pairBallsInPlay(fixtureEvents)
    const hits = fixtureEvents.filter((e) => e.type === 'hit' || e.type === 'home_run').length
    expect(countPoints(pts).hits).toBe(hits)
  })
  it('puts a left-field ball (negative spray) on the left', () => {
    const left = pairBallsInPlay(fixtureEvents).filter((p) => p.spray <= -20)
    expect(left.length).toBeGreaterThan(0)
    for (const p of left) expect(toXY(p.distanceFt, p.spray).x).toBeLessThan(0)
  })
})
