import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick } from 'vue'
import { useAnnouncer } from '../useAnnouncer'
import { announceEnabled } from '@/utils/announce'

afterEach(() => {
  vi.useRealTimers()
  announceEnabled.value = true
})

describe('useAnnouncer', () => {
  it('posts a burst as one message, and nothing while muted', async () => {
    vi.useFakeTimers()
    const scope = effectScope()
    const a = scope.run(() => useAnnouncer(400))!
    a.say('One.')
    a.say('Two.')
    vi.advanceTimersByTime(300)
    a.say('Three.')
    expect(a.message.value).toBe('')
    vi.advanceTimersByTime(400)
    expect(a.message.value).toBe('One. Two. Three.')
    announceEnabled.value = false
    await nextTick()
    expect(a.message.value).toBe('')
    a.say('Muted.')
    vi.advanceTimersByTime(1000)
    expect(a.message.value).toBe('')
    scope.stop()
  })
})
