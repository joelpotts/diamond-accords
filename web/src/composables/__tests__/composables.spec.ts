import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useHighlight } from '../useHighlight'
import { useNow } from '../useNow'

afterEach(() => vi.useRealTimers())

describe('useHighlight', () => {
  it('lights for 3 s after a change, restarts on another, and ignores the first value', async () => {
    vi.useFakeTimers()
    const seq = ref<number | undefined>(5)
    const scope = effectScope()
    const on = scope.run(() => useHighlight(() => seq.value))!
    await nextTick()
    expect(on.value).toBe(false)
    seq.value = 6
    await nextTick()
    expect(on.value).toBe(true)
    vi.advanceTimersByTime(2000)
    seq.value = 7 // restarts
    await nextTick()
    vi.advanceTimersByTime(2000)
    expect(on.value).toBe(true)
    vi.advanceTimersByTime(1000)
    expect(on.value).toBe(false)
    seq.value = undefined // a tile going away doesn't light up
    await nextTick()
    expect(on.value).toBe(false)
    scope.stop()
    expect(vi.getTimerCount()).toBe(0)
  })
})

describe('useNow', () => {
  it('ticks every second while used, with one timer for all users', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-04-01T19:00:00Z'))
    const a = effectScope()
    const b = effectScope()
    const nowA = a.run(() => useNow())!
    const nowB = b.run(() => useNow())!
    expect(vi.getTimerCount()).toBe(1)
    vi.advanceTimersByTime(2000)
    expect(nowA.value).toBe(Date.parse('2026-04-01T19:00:02Z'))
    expect(nowB.value).toBe(nowA.value)
    a.stop()
    expect(vi.getTimerCount()).toBe(1)
    b.stop()
    expect(vi.getTimerCount()).toBe(0)
  })
})
