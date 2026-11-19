import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPacer } from '../pacer'
import { envelope } from '@/test/envelopes'
import type { EngineEvent, Half } from '@/types/events'

function ev(seq: number, displayMs: number, inning = 1, half: Half = 'top'): EngineEvent {
  const e = envelope(seq)
  return { ...e, displayMs, simTime: { ...e.simTime, inning, half } } as EngineEvent
}

let events: EngineEvent[]
let applied: number[]
let seeks: number[]
let complete: boolean

function pacer() {
  applied = []
  seeks = []
  return createPacer({
    events: () => events,
    apply: (e) => applied.push(e.seq),
    seek: (i) => seeks.push(events[i]!.seq),
    complete: () => complete,
  })
}

beforeEach(() => {
  vi.useFakeTimers()
  complete = true
  events = [
    ev(1, 1000),
    ev(2, 500),
    ev(3, 2000, 1, 'bottom'),
    ev(4, 1000, 2, 'top'),
    ev(5, 1000, 2, 'bottom'),
  ]
})
afterEach(() => vi.useRealTimers())

describe('pacer', () => {
  it('starts paused at the first event, then waits each displayMs', () => {
    const p = pacer()
    p.start()
    expect([p.state, p.cursor, seeks]).toEqual(['paused', 0, [1]])
    p.play()
    vi.advanceTimersByTime(999)
    expect(applied).toEqual([])
    vi.advanceTimersByTime(1) // seq 1 showed for 1000 ms
    expect(applied).toEqual([2])
    vi.advanceTimersByTime(500)
    expect(applied).toEqual([2, 3])
  })

  it('divides the waits by the speed', () => {
    const p = pacer()
    p.setSpeed(10)
    p.start()
    p.play()
    vi.advanceTimersByTime(100)
    expect(applied).toEqual([2])
    vi.advanceTimersByTime(50)
    expect(applied).toEqual([2, 3])
  })

  it('rescales the wait in progress when the speed changes, skipping and repeating nothing', () => {
    const p = pacer()
    p.start()
    p.play()
    vi.advanceTimersByTime(400) // 600 ms left at 1x
    p.setSpeed(2) // 300 ms left
    vi.advanceTimersByTime(299)
    expect(applied).toEqual([])
    vi.advanceTimersByTime(1)
    expect(applied).toEqual([2])
    vi.advanceTimersByTime(250) // seq 2's 500 ms at 2x
    expect(applied).toEqual([2, 3])
  })

  it('pauses at once and resumes where it was', () => {
    const p = pacer()
    p.start()
    p.play()
    vi.advanceTimersByTime(700)
    p.pause()
    vi.advanceTimersByTime(10_000)
    expect([p.state, applied]).toEqual(['paused', []])
    p.play()
    vi.advanceTimersByTime(299)
    expect(applied).toEqual([])
    vi.advanceTimersByTime(1) // the 300 ms that were left
    expect(applied).toEqual([2])
  })

  it('ends after the last event', () => {
    const p = pacer()
    p.setSpeed(10)
    p.start()
    p.play()
    vi.advanceTimersByTime(10_000)
    expect([p.state, applied]).toEqual(['ended', [2, 3, 4, 5]])
    p.play() // nothing to play
    expect(p.state).toBe('ended')
    p.seekToIndex(0) // a seek after the end pauses there
    expect(p.state).toBe('paused')
  })

  it('waits for more events while they load', () => {
    complete = false
    events = events.slice(0, 2)
    const p = pacer()
    p.setSpeed(10)
    p.start()
    p.play()
    vi.advanceTimersByTime(1000)
    expect([p.state, applied]).toEqual(['playing', [2]])
    events = [...events, ev(3, 1000)]
    complete = true
    p.notify()
    expect(applied).toEqual([2, 3])
  })

  it('seeks by seq, inning and step', () => {
    const p = pacer()
    p.start()
    p.seekToSeq(4)
    expect(seeks.at(-1)).toBe(4)
    p.seekToInning(1, 'bottom')
    expect(seeks.at(-1)).toBe(3)
    expect(p.halves().map((h) => h.key)).toEqual(['1-top', '1-bottom', '2-top', '2-bottom'])
    p.stepHalf(1)
    expect(seeks.at(-1)).toBe(4)
    p.step(1)
    expect(seeks.at(-1)).toBe(5)
    // At the start of the bottom of the 2nd, "previous half" is the top of the 2nd...
    p.stepHalf(-1)
    expect(seeks.at(-1)).toBe(4)
    // ...and from inside a half, its own start.
    p.step(1)
    p.seekToSeq(2)
    p.stepHalf(-1)
    expect(seeks.at(-1)).toBe(1)
    p.step(-1) // already at the first event
    expect(p.cursor).toBe(0)
  })

  it('a seek while playing carries on from there', () => {
    const p = pacer()
    p.start()
    p.play()
    vi.advanceTimersByTime(500)
    p.seekToSeq(3) // seq 3 shows for 2000 ms
    vi.advanceTimersByTime(1999)
    expect(applied).toEqual([])
    vi.advanceTimersByTime(1)
    expect(applied).toEqual([4])
  })

  it('dispose stops the timer', () => {
    const p = pacer()
    p.start()
    p.play()
    p.dispose()
    vi.advanceTimersByTime(10_000)
    expect(applied).toEqual([])
    expect(vi.getTimerCount()).toBe(0)
  })
})
