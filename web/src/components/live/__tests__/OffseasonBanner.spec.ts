import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import OffseasonBanner from '../OffseasonBanner.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { offCycle, offseasonFetch } from '@/test/offseasonFixtures'
import type { PublicCycleDTO } from '@/types/api'

afterEach(() => vi.unstubAllGlobals())

async function mountWith(cycle: PublicCycleDTO) {
  const calls: string[] = []
  vi.stubGlobal('fetch', offseasonFetch(calls, {}, cycle))
  const router = createAppRouter(createMemoryHistory())
  const w = mount(OffseasonBanner, { global: { plugins: [router, queryPlugin()] } })
  for (let i = 0; i < 4; i++) await flushPromises()
  return { w, calls }
}

describe('OffseasonBanner (E23.1)', () => {
  it.each([
    ['audited', 'The Audit is in.'],
    ['revealed', 'The Reveal is out.'],
  ] as const)('%s: the banner and a button to the Offseason', async (state, title) => {
    const { w, calls } = await mountWith(offCycle(state))
    expect(w.get('[data-test=offseason-banner]').text()).toContain(title)
    expect(w.get('[data-test=offseason-link]').attributes('href')).toBe('/offseason')
    expect(calls).toEqual(['/api/v1/cycle'])
    w.unmount()
  })

  it("closed: the season is over, with the Audit's time and no button", async () => {
    const { w } = await mountWith(offCycle('closed'))
    const banner = w.get('[data-test=offseason-banner]')
    expect(banner.text()).toContain('The season is over.')
    expect(banner.text()).toContain('The Audit: Saturday at 00:00 UTC.')
    expect(w.find('[data-test=offseason-link]').exists()).toBe(false)
    w.unmount()
  })

  it('nothing while a season runs or without a cycle', async () => {
    for (const c of [offCycle('running'), { enabled: false }, { enabled: true }]) {
      const { w } = await mountWith(c)
      expect(w.find('[data-test=offseason-banner]').exists()).toBe(false)
      w.unmount()
    }
  })
})
