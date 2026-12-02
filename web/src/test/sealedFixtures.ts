// Sealed answers (E17.1, E17.3): wraps a fixture fetch (leagueFetch,
// teamFetch) so season S1 answers the way the server does while its stats
// are sealed. S0 stays open, so picking it shows its numbers. Relative
// imports: the e2e tests use it too.

type Fetch = (u: string) => Promise<Response>

/** the planned Audit of the sealed fixtures: a Saturday, far ahead */
export const UNSEALS = '2099-12-19T00:00:00Z'

/** sealedFetch answers like base, then removes what the server seals for S1. */
export function sealedFetch(base: Fetch, unsealsAt = UNSEALS): Fetch {
  return async (u) => {
    const res = await base(u)
    if (!res.ok) return res
    const url = new URL(u, 'http://x')
    const path = url.pathname.replace(/^\/api\/v1/, '')
    const season = url.searchParams.get('season')
    const body = await res.json()
    const seal = { sealed: true, unsealsAt }
    if (path === '/seasons') {
      for (const s of body.seasons)
        if (s.id === 'S1') Object.assign(s, { statsSealed: true, unsealsAt })
    } else if (path === '/seasons/S1') {
      Object.assign(body, { statsSealed: true, unsealsAt })
    } else if (season && season !== 'S1') {
      // another season: as it is
    } else if (/^\/teams\/[^/]+$/.test(path)) {
      delete body.stats
      for (const e of body.lineup) {
        delete e.batting
        delete e.pitching
      }
      Object.assign(body, seal)
    } else if (/^\/players\/[^/]+$/.test(path)) {
      body.season = { id: body.season.id, ...seal }
      body.gameLog = { ...body.gameLog, items: [], total: 0 }
    } else if (path === '/seasons/S1/standings') {
      for (const l of body.leagues)
        for (const d of l.divisions)
          for (const r of d.teams) {
            delete r.rs
            delete r.ra
            delete r.diff
          }
      Object.assign(body, seal)
    } else if (path === '/seasons/S1/leaders') {
      Object.assign(body, { rows: [], ...seal })
    }
    return new Response(JSON.stringify(body), { status: 200 })
  }
}
