import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ConnectionStatus from '@/components/common/ConnectionStatus.vue'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { readableTextColor, relativeLuminance } from '@/utils/color'

beforeEach(() => setActivePinia(createPinia()))

describe('ConnectionStatus', () => {
  it('follows the Live stream', async () => {
    const store = useLiveBoardStore()
    const w = mount(ConnectionStatus)
    expect(w.text()).toBe('')
    expect(w.find('[aria-live=polite]').exists()).toBe(true)
    for (const [state, text] of [
      ['connecting', 'Connecting…'],
      ['open', 'Live'],
      ['reconnecting', 'Reconnecting…'],
    ] as const) {
      store.connection = state
      await w.vm.$nextTick()
      expect(w.text()).toBe(text)
    }
  })
})

describe('team colours', () => {
  it('picks readable text', () => {
    expect(readableTextColor('#002D72')).toBe('#ffffff') // dark blue
    expect(readableTextColor('#FFC72C')).toBe('#000000') // gold
    expect(readableTextColor('#fff')).toBe('#000000')
    expect(relativeLuminance('#000000')).toBe(0)
    expect(relativeLuminance('nonsense')).toBe(0)
  })
})
