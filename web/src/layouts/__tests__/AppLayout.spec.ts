import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createPinia, setActivePinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { FakeEventSource } from '@/test/fakeEventSource'
import { leagueFetch } from '@/test/leagueFixtures'
import AppLayout from '../AppLayout.vue'
import { createAppRouter } from '@/router'

async function mountAt(path: string) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(AppLayout, {
    // The pages under the layout read the API through Vue Query.
    global: {
      plugins: [
        router,
        pinia,
        [
          VueQueryPlugin,
          { queryClient: new QueryClient({ defaultOptions: { queries: { retry: false } } }) },
        ],
      ],
    },
    slots: { status: '<span data-test="status">Live</span>' },
  })
  await flushPromises()
  return { wrapper, router }
}

// The Live page opens the Live stream.
beforeEach(() => {
  FakeEventSource.reset()
  vi.stubGlobal('EventSource', FakeEventSource)
  return () => vi.unstubAllGlobals()
})

describe('AppLayout', () => {
  it('has the nav links, the skip link and the status slot', async () => {
    const { wrapper } = await mountAt('/')
    const labels = wrapper.findAll('#main-nav a').map((a) => a.text())
    expect(labels).toEqual([
      'Live',
      'Schedule',
      'Standings',
      'Leaders',
      'Offseason',
      'History',
      'Admin',
    ])
    expect(wrapper.find('a[href="#main"]').text()).toBe('Skip to content')
    expect(wrapper.find('main#main').exists()).toBe(true)
    expect(wrapper.find('[data-test="status"]').exists()).toBe(true)
  })

  it('marks only the current page', async () => {
    const { wrapper, router } = await mountAt('/standings')
    const current = () => wrapper.findAll('#main-nav a[aria-current="page"]').map((a) => a.text())
    expect(current()).toEqual(['Standings'])
    await router.push('/')
    await flushPromises()
    expect(current()).toEqual(['Live'])
    await router.push('/games/G1')
    await flushPromises()
    expect(current()).toEqual([])
  })

  it('renders the routed view', async () => {
    const { wrapper } = await mountAt('/nope')
    expect(wrapper.find('main h1').text()).toBe('Page not found')
  })

  it('picks a theme: data-theme, the footer line and storage follow', async () => {
    const { wrapper } = await mountAt('/')
    const select = wrapper.find<HTMLSelectElement>('[data-test="theme-select"]')
    expect(select.findAll('option').map((o) => o.text())).toEqual([
      'Accord Arcade',
      'OmniDyne',
      'Synthexa',
      'NovaCast',
      'Aurelian',
      'Gulp',
      'Helios',
    ])
    expect(wrapper.find('[data-test="footer"]').text()).toContain('Accord League')
    await select.setValue('gulp')
    await flushPromises()
    expect(document.documentElement.dataset.theme).toBe('gulp')
    expect(localStorage.getItem('baseball-sim.theme')).toBe('gulp')
    expect(wrapper.find('[data-test="footer"]').text()).toBe('Gulp Corporation · “Gulp It Down!”')
    await select.setValue('accord')
  })

  it('keeps pages that are not redesigned in the legacy panel', async () => {
    const { wrapper, router } = await mountAt('/admin')
    expect(wrapper.find('[data-test="legacy-page"]').exists()).toBe(true)
    await router.push('/leaders') // the Leaders page is redesigned
    await flushPromises()
    expect(wrapper.find('[data-test="legacy-page"]').exists()).toBe(false)
  })

  it("E23.3: the footer shows the current season's sky, from the one GET /seasons", async () => {
    const calls: string[] = []
    vi.stubGlobal('fetch', leagueFetch(calls))
    const { wrapper } = await mountAt('/standings')
    for (let i = 0; i < 4; i++) await flushPromises()
    const sky = wrapper.get('[data-test="footer-sky"]')
    expect(sky.text()).toBe('Sky: Warning-Light Red')
    const swatch = sky.get('[aria-hidden="true"]')
    expect(swatch.attributes('style')).toContain('background-color: rgb(200, 16, 46)')
    expect(calls.filter((c) => c === '/api/v1/seasons')).toHaveLength(1)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
  })

  it('E23.3: no sky, no sky line', async () => {
    vi.stubGlobal(
      'fetch',
      async () =>
        new Response(JSON.stringify({ seasons: [{ id: 'S1', name: 'Dev', status: 'running' }] })),
    )
    const { wrapper } = await mountAt('/nope')
    for (let i = 0; i < 4; i++) await flushPromises()
    expect(wrapper.find('[data-test="footer-sky"]').exists()).toBe(false)
  })
})
