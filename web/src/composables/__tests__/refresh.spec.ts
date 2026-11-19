import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, shallowRef } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { BOX_REFRESH_MS, refreshOnHalfEnd } from '../useGameDetailData'
import { envelope } from '@/test/envelopes'
import type { EngineEvent } from '@/types/events'

afterEach(() => vi.useRealTimers())

describe('refreshOnHalfEnd', () => {
  it('refetches the box score after inning_end, at most every 10 s', async () => {
    vi.useFakeTimers()
    const client = new QueryClient()
    const spy = vi.spyOn(client, 'invalidateQueries').mockResolvedValue()
    const latest = shallowRef<EngineEvent | null>(null)
    mount(
      defineComponent({
        setup() {
          refreshOnHalfEnd(
            () => 'G1',
            () => latest.value,
          )
          return () => h('div')
        },
      }),
      { global: { plugins: [[VueQueryPlugin, { queryClient: client }]] } },
    )
    const send = async (seq: number, type: EngineEvent['type']) => {
      latest.value = { ...envelope(seq), type } as EngineEvent
      await Promise.resolve()
    }
    await send(1, 'pitch')
    expect(spy).not.toHaveBeenCalled()
    await send(2, 'inning_end')
    expect(spy).toHaveBeenCalledTimes(1)
    await send(3, 'inning_end') // too soon: waits
    expect(spy).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(BOX_REFRESH_MS)
    expect(spy).toHaveBeenCalledTimes(2)
    vi.advanceTimersByTime(BOX_REFRESH_MS)
    await send(4, 'game_end') // the game too
    expect(spy).toHaveBeenCalledTimes(4)
  })
})
