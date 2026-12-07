import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import OffseasonView from '../OffseasonView.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { AUDITED, NONE, OFF_TEAMS, offCycle, offseasonFetch } from '@/test/offseasonFixtures'

afterEach(() => vi.unstubAllGlobals())

const settle = async () => {
  for (let i = 0; i < 8; i++) await flushPromises()
}

async function mountAt(path: string, fetch: ReturnType<typeof offseasonFetch>) {
  vi.stubGlobal('fetch', fetch)
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  const w = mount(OffseasonView, {
    global: { plugins: [router, queryPlugin()] },
    attachTo: document.body,
  })
  await settle()
  return { w, router }
}

const ANIMATION = /animate-|transition/
const texts = (w: { findAll: (s: string) => { text: () => string }[] }, sel: string) =>
  w.findAll(sel).map((e) => e.text())

describe('OffseasonView (E23.1)', () => {
  it('with a Reveal: the Reveal by default, last place first, rare gear first, the Hopper last', async () => {
    const calls: string[] = []
    const { w } = await mountAt('/offseason', offseasonFetch(calls))
    expect(w.get('h1').text()).toBe('Offseason')
    expect(w.get('[data-test=subtitle]').text()).toBe('Season 2 · THE ACCORDS ARE OBSERVED.')
    expect(w.find('[data-test=reveal]').exists()).toBe(true)
    expect(w.find('[data-test=audit]').exists()).toBe(false)
    expect(w.get('[data-test=sky]').text()).toBe("Next season's sky: Warning-Light Red")

    const cards = w.findAll('[data-reveal]')
    expect(cards.map((c) => c.attributes('data-reveal'))).toEqual(
      [...OFF_TEAMS].reverse().map((t) => t.id),
    )
    // Last place: the Custom piece first (with its tag and special line),
    // then the item, then the Standard piece, then the team ability.
    const last = cards[0]!
    const html = last.html()
    const order = [
      'data-test="rare-gear"',
      'data-test="item"',
      'data-test="gear"',
      'data-test="team-ability"',
    ]
    const at = order.map((s) => html.indexOf(s))
    expect(at.every((i) => i >= 0)).toBe(true)
    expect([...at].sort((a, b) => a - b)).toEqual(at)
    expect(last.get('[data-rarity]').text()).toBe('Custom')
    expect(last.get('[data-test=rare-gear] a').text()).toBe(
      "A CUSTOM PIECE: the Bellweather Rams' Rex Calloway receives Hot Sauce's Thunderclap Bat.",
    )
    expect(last.get('[data-test=rare-gear] a').attributes('href')).toBe(
      '/gear/thunderclap-bat-0042',
    )
    expect(texts(last, '[data-test=change]')).toEqual([
      'Ana Duarte: Contact +5',
      'Rex Calloway learns Moonshot',
      'Rex Calloway forgets Night Owl.',
    ])
    expect(last.get('[data-test=drawn-from]').text()).toBe(
      'Drawn from: Batting Gloves, Spring Training, Lucky Charm.',
    )
    expect(cards[1]!.get('[data-rarity]').text()).toBe('Prototype')

    // A Settlement, with the seized piece.
    const fourth = w.get(`[data-reveal="${OFF_TEAMS[3]!.id}"]`)
    expect(fourth.get('[data-test=settlement]').text()).toContain(
      'Seized Property against the Helios Blackout',
    )
    expect(fourth.get('[data-test=gear]').text()).toContain('seizes')

    // The champion is last and the Hopper took it: no item.
    const champ = cards[19]!
    expect(champ.attributes('data-reveal')).toBe(OFF_TEAMS[0]!.id)
    expect(champ.find('[data-test=item]').exists()).toBe(false)
    expect(champ.get('[data-test=hopper-skips]').text()).toBe(
      'No item this week. The Hopper calls.',
    )

    // The Hopper section comes after every card.
    const page = w.html()
    expect(page.indexOf('data-test="hopper"')).toBeGreaterThan(page.lastIndexOf('data-reveal='))
    const hopper = w.get('[data-test=hopper]')
    expect(hopper.get('[data-test=third-crown]').text()).toBe('Third crown. The Hopper calls.')
    expect(hopper.findAll('[data-test=departed]')).toHaveLength(9)
    expect(hopper.findAll('[data-test=arrived]')).toHaveLength(9)
    expect(texts(hopper, '[data-test=from-hopper]')).toEqual([
      'FROM THE HOPPER: Milo "Second Wind" Mbeki, last seen with the Kilnworks Embers in Season 1.',
      'FROM THE HOPPER: Noor Mbeki, last seen with the Kilnworks Embers in Season 1.',
    ])
    expect(hopper.get('[data-test=new-faces]').text()).toBe(
      'Nine new faces for the OmniDyne Ironclads. Two of them are back from the Hopper.',
    )

    expect(page).not.toMatch(ANIMATION)
    expect(page).not.toMatch(/faction|origin/i)
    expect([...new Set(calls)].sort()).toEqual([
      '/api/v1/cycle',
      '/api/v1/seasons',
      '/api/v1/seasons/S2/offseason',
    ])
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('the toggle switches to the Audit (?view=audit)', async () => {
    const { w, router } = await mountAt('/offseason', offseasonFetch())
    const audit = w.findAll('[role=radio], button').find((b) => b.text() === 'Audit')!
    await audit.trigger('click')
    await settle()
    expect(router.currentRoute.value.query.view).toBe('audit')
    expect(w.find('[data-test=audit]').exists()).toBe(true)
    w.unmount()
  })

  it('with an Audit and no Reveal: the Audit, no toggle, the Reveal time as text', async () => {
    const calls: string[] = []
    const { w } = await mountAt('/offseason', offseasonFetch(calls, AUDITED, offCycle('audited')))
    expect(w.get('[data-test=subtitle]').text()).toBe('Season 2 · The Reveal: Sunday at 12:00 UTC')
    expect(w.find('[data-test=reveal]').exists()).toBe(false)
    expect(w.findAll('button').some((b) => b.text() === 'Reveal')).toBe(false)

    const results = w.findAll('[data-result]')
    expect(results.map((r) => r.attributes('data-result'))).toEqual([
      'Champion',
      'Runner-up',
      'Last place',
    ])
    expect(results[0]!.get('[data-test=crown-line]').text()).toBe(
      'A third crown for the OmniDyne Ironclads. Third crown. The Hopper calls.',
    )
    expect(w.findAll('[data-award]')).toHaveLength(8)
    expect(w.get('[data-award="most-foul-balls"]').text()).toContain('Goofy')
    expect(w.find('[data-award="most-hr"] a[href="/players/p_0"]').exists()).toBe(true)
    expect(texts(w, '[data-test=verdict-word]')).toEqual(['Upheld.', 'Upheld.', 'Dismissed.'])
    expect(w.findAll('[data-test=verdict]')[0]!.text()).toContain('4-2')

    const teams = w.findAll('[data-candidates]')
    expect(teams).toHaveLength(20)
    expect(teams[0]!.get('[data-test=no-candidates]').text()).toBe('Third crown. The Hopper calls.')
    expect(teams[1]!.get('[data-test=known-for]').text()).toBe(
      'Known for: Most Foul Balls, Most Triples, Fewest Errors.',
    )
    expect(teams[1]!.findAll('[data-test=candidate]')).toHaveLength(3)
    expect(w.html()).not.toMatch(/glossary|Reading this page/i)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('?season= shows a past offseason: a Reveal without a Hopper', async () => {
    const { w } = await mountAt('/offseason?season=S1', offseasonFetch())
    expect(w.get('[data-test=subtitle]').text()).toBe('Season 1 · THE ACCORDS ARE OBSERVED.')
    expect(w.find('[data-test=hopper]').exists()).toBe(false)
    expect(w.findAll('[data-test=hopper-skips]')).toHaveLength(0)
    expect(w.findAll('[data-test=item]')).toHaveLength(20)
    expect(w.find('[data-test=sky]').exists()).toBe(false)
    w.unmount()
  })

  it('the season picker lists completed seasons and switches', async () => {
    const { w, router } = await mountAt('/offseason', offseasonFetch())
    const picker = w.get('select[data-test=season-picker]')
    expect(picker.findAll('option').map((o) => o.text())).toEqual(['Season 2', 'Season 1'])
    await picker.setValue('S1')
    await settle()
    expect(router.currentRoute.value.query.season).toBe('S1')
    w.unmount()
  })

  it('with no Audit anywhere: "No offseason yet" with the Audit time', async () => {
    const { w } = await mountAt('/offseason', offseasonFetch([], NONE, offCycle('closed', 'S1')))
    expect(w.get('h1').text()).toBe('Offseason')
    expect(w.get('[data-test=empty]').text()).toContain('No offseason yet')
    expect(w.get('[data-test=empty]').text()).toContain('The Audit: Saturday at 00:00 UTC.')
    w.unmount()
  })

  it('a season with no Audit yet is empty; an unknown season is not found', async () => {
    let { w } = await mountAt('/offseason?season=S3', offseasonFetch())
    expect(w.find('[data-test=empty]').exists()).toBe(true)
    w.unmount()
    ;({ w } = await mountAt('/offseason?season=nope', offseasonFetch()))
    expect(w.find('[data-test=not-found]').exists()).toBe(true)
    w.unmount()
  })
})
