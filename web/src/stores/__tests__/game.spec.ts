import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { MAX_EVENTS, useGameStore } from '../game'
import { envelope } from '@/test/envelopes'

beforeEach(() => setActivePinia(createPinia()))

describe('game store', () => {
  it('applies in order and ignores duplicates', () => {
    const s = useGameStore('G1')
    const results = [1, 2, 3, 2, 3, 4].map((seq) => s.applyEvent(envelope(seq)))
    expect(results).toEqual(['applied', 'applied', 'applied', 'duplicate', 'duplicate', 'applied'])
    expect(s.events.map((e) => e.seq)).toEqual([1, 2, 3, 4])
    expect(s.duplicatesIgnored).toBe(2)
    expect(s.lastSeq).toBe(4)
    expect(s.state?.balls).toBe(0) // seq 4's state
  })

  it("reports a gap and doesn't apply past it", () => {
    const s = useGameStore('G1')
    s.applyEvent(envelope(1))
    s.applyEvent(envelope(2))
    expect(s.applyEvent(envelope(5))).toBe('gap')
    expect(s.lastSeq).toBe(2)
    expect(s.gapsDetected).toBe(1)
  })

  it('a snapshot replaces everything', () => {
    const s = useGameStore('G1')
    for (const seq of [1, 2, 3]) s.applyEvent(envelope(seq))
    const evs = [envelope(40), envelope(41), envelope(42)]
    s.applySnapshot({ state: evs[2]!.state, events: evs, status: 'live' }, 42)
    expect(s.events.map((e) => e.seq)).toEqual([40, 41, 42])
    expect(s.lastSeq).toBe(42)
    expect(s.status).toBe('live')
    expect(s.applyEvent(envelope(43))).toBe('applied')
    // Without an id, lastSeq is the latest event's.
    s.applySnapshot({ state: null, events: [envelope(7)], status: 'final' })
    expect(s.lastSeq).toBe(7)
    expect(s.status).toBe('final')
  })

  it('a scheduled game starts pregame and goes live, then final', () => {
    const s = useGameStore('G1')
    s.applySnapshot({ state: null, events: [], status: 'scheduled' }, 0)
    expect(s.status).toBe('pregame')
    expect(s.latest).toBeNull()
    s.applyEvent(envelope(1, 'G1', 'game_start'))
    expect(s.status).toBe('live')
    s.applyEvent(envelope(2, 'G1', 'game_end'))
    expect(s.status).toBe('final')
  })

  it('keeps at most MAX_EVENTS events, dropping the oldest', () => {
    const s = useGameStore('G1')
    for (let seq = 1; seq <= MAX_EVENTS + 5; seq++) s.applyEvent(envelope(seq))
    expect(s.events).toHaveLength(MAX_EVENTS)
    expect(s.events[0]!.seq).toBe(6)
    expect(s.latest?.seq).toBe(MAX_EVENTS + 5)
  })

  it('groups by half-inning and exposes the batter and pitcher', () => {
    const s = useGameStore('G1')
    for (const seq of [1, 2, 3]) s.applyEvent(envelope(seq))
    const total = [...s.byInning.values()].reduce((n, list) => n + list.length, 0)
    expect(total).toBe(3)
    expect(s.currentBatterId).toBe(s.state?.batterId)
    expect(s.currentPitcherId).toBe(s.state?.pitcherId)
  })

  it('separate games have separate stores; reset clears one', () => {
    const a = useGameStore('A')
    const b = useGameStore('B')
    a.applyEvent(envelope(1, 'A'))
    expect(b.lastSeq).toBe(0)
    expect(useGameStore('A')).toBe(a)
    a.reset()
    expect(a.lastSeq).toBe(0)
    expect(a.events).toHaveLength(0)
  })
})
