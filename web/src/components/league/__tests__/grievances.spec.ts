import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import StandingsTable from '../StandingsTable.vue'
import TeamGrievances from '../../team/TeamGrievances.vue'
import TeamView from '../../../views/TeamView.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { STANDINGS, TEAMS } from '@/test/leagueFixtures'
import { TEAM_REF, teamFetch } from '@/test/teamFixtures'
import type { GrievanceDTO, StandingsRowDTO, TeamRef } from '@/types/api'

// E21.1: the Standings table's Grievance column and phone details, and the
// team page's Grievances block.

afterEach(() => vi.unstubAllGlobals())

const ref = (i: number): TeamRef => {
  const { id, abbrev, city, name, colors } = TEAMS[i]!
  return { id, abbrev, city, name, colors }
}
/** division 1 with t_1 v t_2 (3-2, 7 to play) and t_2 v t_3; t_3 filed none */
const rows = (): StandingsRowDTO[] =>
  STANDINGS.leagues[0]!.divisions[0]!.teams.map((r, i) =>
    i < 2
      ? {
          ...r,
          grievance: {
            defendant: ref(i + 1),
            plaintiffWins: 3 - i,
            defendantWins: 2,
            remaining: 7,
          },
        }
      : r,
  )

async function mountTable(props: { rows: StandingsRowDTO[]; sealed?: boolean }) {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/standings')
  await router.isReady()
  return mount(StandingsTable, {
    props: { league: 'League 1', division: 'Division 1', maxDiff: 5, ...props },
    global: { plugins: [router, queryPlugin()] },
  })
}

describe('the Standings Grievance column', () => {
  it('shows each filing as "vs [XXX] W-L", a dash without one, and never sorts', async () => {
    const w = await mountTable({ rows: rows() })
    const th = w.findAll('thead th').at(-1)!
    expect(th.text()).toContain('Grievance')
    expect(th.get('abbr').text()).toBe('GRV')
    expect(th.find('button').exists()).toBe(false)
    expect(th.attributes('aria-sort')).toBeUndefined()
    const cells = w.findAll('[data-col="grievance"]')
    expect(cells.map((c) => c.attributes('aria-label') ?? c.text())).toEqual([
      'vs POR 3-2',
      'vs LIS 2-2',
      '–',
    ])
    expect(cells[0]!.text()).toBe('vsPOR3-2') // three pieces: vs, the badge, the series
  })

  it('stays while the season is sealed', async () => {
    const w = await mountTable({ rows: rows(), sealed: true })
    expect(w.get('[data-col="grievance"]').attributes('aria-label')).toBe('vs POR 3-2')
    expect(w.findAll('[data-test="sealed-grievance"]').map((c) => c.text())).toEqual([
      'Grievance: vs POR 3-2',
      'Grievance: vs LIS 2-2',
    ])
  })

  it('adds the filing to the phone details', async () => {
    const w = await mountTable({ rows: rows() })
    await w.get('[data-team-row="t_1"] button').trigger('click')
    const details = w.get('[data-test="row-details"]').text()
    expect(details).toContain('Grievance')
    expect(details).toContain('vs POR 3-2')
  })

  it('has no column when the season filed none', async () => {
    const w = await mountTable({ rows: STANDINGS.leagues[0]!.divisions[0]!.teams })
    expect(w.find('[data-col="grievance"]').exists()).toBe(false)
    expect(w.text()).not.toContain('Grievance')
  })
})

const grievance = (over: Partial<GrievanceDTO> = {}): GrievanceDTO => ({
  plaintiff: ref(0),
  defendant: ref(1),
  stakes: 'the rights to the color teal',
  series: { plaintiffWins: 3, defendantWins: 2, remaining: 7 },
  verdict: null,
  ...over,
})

describe('the team page Grievances block', () => {
  it('shows both lines with links to the other teams', async () => {
    const router = createAppRouter(createMemoryHistory())
    await router.push('/teams/t_1')
    await router.isReady()
    const named = grievance({
      plaintiff: ref(2),
      defendant: ref(0),
      stakes: 'a pigeon that may or may not be a drone',
      series: { plaintiffWins: 4, defendantWins: 2, remaining: 0 },
    })
    const w = mount(TeamGrievances, {
      props: { filed: grievance(), named },
      global: { plugins: [router] },
    })
    expect(w.get('[data-test="grievance-filed"]').text()).toBe(
      'Grievance vs. the City 2 POR: the rights to the color teal. Series 3-2, 7 to play.',
    )
    expect(w.get('[data-test="grievance-named"]').text()).toBe(
      'Named by the City 3 LIS: a pigeon that may or may not be a drone. Series 2-4.',
    )
    const links = w.findAll('a')
    expect(links.map((a) => a.attributes('href'))).toEqual(['/teams/t_2', '/teams/t_3'])
    expect(links.every((a) => a.classes('cursor-pointer'))).toBe(true)
  })

  it('shows a verdict once there is one, and only the lines that exist', async () => {
    const router = createAppRouter(createMemoryHistory())
    const w = mount(TeamGrievances, {
      props: { filed: grievance({ verdict: 'upheld' }), named: null },
      global: { plugins: [router] },
    })
    expect(w.get('[data-test="grievance-filed"]').text()).toContain('Series 3-2. Upheld.')
    expect(w.find('[data-test="grievance-named"]').exists()).toBe(false)
  })

  it('sits on the team page when the team has Grievances', async () => {
    const base = teamFetch()
    vi.stubGlobal('fetch', async (input: string) => {
      const res = await base(input)
      if (!input.includes(`/teams/${TEAM_REF.id}`)) return res
      const body = await res.json()
      body.grievances = { filed: grievance({ plaintiff: TEAM_REF }), named: null }
      return new Response(JSON.stringify(body), { status: 200 })
    })
    const router = createAppRouter(createMemoryHistory())
    await router.push(`/teams/${TEAM_REF.id}`)
    await router.isReady()
    const w = mount(TeamView, {
      props: { id: TEAM_REF.id },
      global: { plugins: [router, queryPlugin()] },
    })
    for (let i = 0; i < 6; i++) await flushPromises()
    expect(w.get('[data-test="team-grievances"]').text()).toContain('Grievance vs. the City 2 POR')
    w.unmount()
  })

  it('has no block without Grievances', async () => {
    vi.stubGlobal('fetch', teamFetch())
    const router = createAppRouter(createMemoryHistory())
    await router.push(`/teams/${TEAM_REF.id}`)
    await router.isReady()
    const w = mount(TeamView, {
      props: { id: TEAM_REF.id },
      global: { plugins: [router, queryPlugin()] },
    })
    for (let i = 0; i < 6; i++) await flushPromises()
    expect(w.find('[data-test="team-page"]').exists()).toBe(true)
    expect(w.find('[data-test="team-grievances"]').exists()).toBe(false)
    w.unmount()
  })
})
