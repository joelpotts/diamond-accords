import { readFileSync } from 'node:fs'
import { expect, test, type Page } from '@playwright/test'

// The Live Game page against the recorded game (src/test/fixtures), served
// through mocked REST and stream responses. Each stream request gets the
// next chunk and ends, so EventSource reconnects (retry: 3000) and the page
// must continue without repeats or gaps.

const events = readFileSync(new URL('../src/test/fixtures/game.ndjson', import.meta.url), 'utf8')
  .trim()
  .split('\n')
  .map((l) => JSON.parse(l))
const teams = { away: events[0].payload.awayTeamId, home: events[0].payload.homeTeamId }
const lineups = events[1].payload
const lineup = (side: 'away' | 'home') =>
  lineups[side].entries.map((e: Record<string, string>, i: number) => ({
    player: {
      id: e.playerId,
      firstName: e.displayName.split(' ')[0],
      lastName: e.shortName,
      displayName: e.displayName,
    },
    order: i + 1,
    pos: e.position,
    bats: e.bats,
    throws: e.throws,
    ratings: {
      batting: 55,
      power: 50,
      running: 45,
      pitching: e.position === 'P' ? 60 : undefined,
      overall: 52,
    },
  }))
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#002D72', '#ffffff'],
})

function game(status: string, asOfSeq: number) {
  const st = events[asOfSeq - 1].state
  return {
    id: 'FIXTURE-1',
    kind: 'exhibition',
    seasonId: null,
    gameDay: null,
    status,
    scheduledAt: null,
    startedAt: null,
    endedAt: null,
    engineVersion: 'x',
    schemaVersion: 1,
    hooks: [],
    away: team(teams.away, 'AWY'),
    home: team(teams.home, 'HOM'),
    score: st.score,
    innings: 9,
    lineScore: { away: [], home: [] },
    rhe: null,
    decisions: null,
    state: null,
    partial: status !== 'final',
    asOfSeq: 0,
    lineups: { away: lineup('away'), home: lineup('home') },
  }
}

const frame = (event: string, data: unknown, id?: number) =>
  `${id !== undefined ? `id: ${id}\n` : ''}event: ${event}\ndata: ${JSON.stringify(data)}\n\n`
const name = (e: { type: string }) =>
  e.type === 'game_start' ? 'game_start' : e.type === 'game_end' ? 'game_end' : 'play'

async function mockGame(page: Page, status: 'in_progress' | 'final') {
  await page.route('**/api/v1/games/FIXTURE-1', (r) =>
    r.fulfill({ json: game(status, status === 'final' ? events.length : 60) }),
  )
  await page.route('**/api/v1/games/FIXTURE-1/boxscore', (r) =>
    r.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'x' } } }),
  )
  await page.route('**/api/v1/players/**', (r) =>
    r.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'x' } } }),
  )
  const streamRequests: string[] = []
  await page.route('**/api/v1/stream/games/FIXTURE-1*', (r) => {
    streamRequests.push(r.request().url())
    const n = streamRequests.length
    let body = 'retry: 3000\n\n'
    if (status === 'final') {
      body += frame(
        'snapshot',
        { state: events[events.length - 1].state, events: events.slice(-50), status: 'final' },
        events.length,
      )
    } else if (n === 1) {
      const snap = events.slice(0, 60)
      body += frame(
        'snapshot',
        { state: snap[59].state, events: snap.slice(-50), status: 'live' },
        60,
      )
      for (const e of events.slice(60, 90)) body += frame(name(e), e, e.seq)
    } else {
      // After a reconnect: the next 30, with an overlap the page must ignore.
      const from = 60 + 30 * (n - 1) - 5
      for (const e of events.slice(from, from + 35)) body += frame(name(e), e, e.seq)
    }
    return r.fulfill({ status: 200, headers: { 'Content-Type': 'text/event-stream' }, body })
  })
  return streamRequests
}

const seqs = (page: Page) =>
  page.$$eval('[data-test=feed-list] [data-seq]', (els) =>
    els.map((e) => Number((e as HTMLElement).dataset.seq)),
  )

test('a live game updates, across reconnects, with no repeated or missing plays', async ({
  page,
}) => {
  await mockGame(page, 'in_progress')
  // All pitches: every narrated event of the halves shown
  await page.goto('/games/FIXTURE-1?plays=all')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('City AWY at City HOM')
  await expect(page.getByTestId('status')).toContainText('Live')
  await expect(page.getByTestId('card-batter')).toContainText('Bats')
  await expect(page.getByTestId('card-pitcher')).toContainText('pitches')
  const first = Math.max(...(await seqs(page)))
  // The second stream request (after retry: 3000) brings later plays.
  await expect
    .poll(async () => Math.max(...(await seqs(page))), { timeout: 10_000 })
    .toBeGreaterThan(first)
  // The feed shows each narrated event once, newest first, contiguous by
  // narrated seq (no repeats from the overlap).
  const shown = await seqs(page)
  expect(new Set(shown).size).toBe(shown.length)
  const narrated = events.filter((e) => e.narration?.trim()).map((e) => e.seq)
  const expected = narrated
    .filter((s) => s >= Math.min(...shown) && s <= Math.max(...shown))
    .reverse()
  expect(shown).toEqual(expected)
  await expect(page).toHaveTitle(/^AWY \d+ – HOM \d+ · (Top|Bot) \d+/)
})

test('the choices go in the URL: the panel, the plays shown, the phone tabs', async ({ page }) => {
  await mockGame(page, 'in_progress')
  await page.goto('/games/FIXTURE-1')
  await expect(page.getByTestId('line-score')).toBeVisible()
  await page
    .getByRole('group', { name: 'Panel' })
    .getByRole('button', { name: 'Spray chart' })
    .click()
  await expect(page).toHaveURL(/tab=spray/)
  await expect(page.getByTestId('spray-chart')).toBeVisible()
  await page
    .getByRole('group', { name: 'Plays shown' })
    .getByRole('button', { name: 'All pitches' })
    .click()
  await expect(page).toHaveURL(/plays=all/)
  // On a phone: one section at a time
  await page.setViewportSize({ width: 375, height: 900 })
  await expect(page.getByTestId('feed')).toBeHidden()
  await page.getByRole('group', { name: 'Section' }).getByRole('button', { name: 'Plays' }).click()
  await expect(page).not.toHaveURL(/tab=/)
  await expect(page.getByTestId('feed')).toBeVisible()
  await expect(page.getByTestId('spray-chart')).toBeHidden()
})

test('a final game shows Final and a replay link', async ({ page }) => {
  await mockGame(page, 'final')
  await page.goto('/games/FIXTURE-1')
  await expect(page.getByTestId('status')).toHaveText('Final')
  await expect(page.getByTestId('situation')).toHaveCount(0)
  await page.getByTestId('replay-link').click()
  await expect(page).toHaveURL('/games/FIXTURE-1/replay')
})

test('an unknown game says so', async ({ page }) => {
  await page.route('**/api/v1/games/nope', (r) =>
    r.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'game not found' } } }),
  )
  await page.goto('/games/nope')
  await expect(page.getByRole('heading', { name: 'Game not found' })).toBeVisible()
})

test('leaving the page closes the stream', async ({ page }) => {
  const requests = await mockGame(page, 'in_progress')
  await page.goto('/games/FIXTURE-1')
  await expect(page.getByTestId('feed-list').locator('[data-seq]').first()).toBeVisible()
  await page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('link', { name: 'Standings' })
    .click()
  const count = requests.length
  await page.waitForTimeout(4000) // a still-open EventSource would reconnect within 3 s
  expect(requests.length).toBe(count)
})

for (const [width, cols] of [
  [375, 1],
  [1280, 2],
] as const) {
  test(`${cols} column(s) at ${width}px, no sideways scroll`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await mockGame(page, 'in_progress')
    await page.goto('/games/FIXTURE-1')
    await expect(page.getByTestId('feed-list').locator('[data-seq]').first()).toBeVisible()
    const columns = await page
      .getByTestId('game-columns')
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    expect(columns).toBe(cols)
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
    ).toBeLessThanOrEqual(0)
  })
}
