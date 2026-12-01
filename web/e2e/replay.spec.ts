import { readFileSync } from 'node:fs'
import { expect, test, type Page } from '@playwright/test'

// Replay (E7.8) of the recorded game, through mocked REST: GET /games/{id}
// and the paged event log.
const events = readFileSync(new URL('../src/test/fixtures/game.ndjson', import.meta.url), 'utf8')
  .trim()
  .split('\n')
  .map((l) => JSON.parse(l))
const last = events[events.length - 1]
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#002D72', '#ffffff'],
})

async function mockReplay(page: Page) {
  await page.route('**/api/v1/games/FIXTURE-1', (r) =>
    r.fulfill({
      json: {
        id: 'FIXTURE-1',
        kind: 'exhibition',
        seasonId: null,
        gameDay: null,
        status: 'final',
        scheduledAt: null,
        startedAt: null,
        endedAt: null,
        engineVersion: 'x',
        schemaVersion: 1,
        hooks: [],
        away: team(events[0].payload.awayTeamId, 'AWY'),
        home: team(events[0].payload.homeTeamId, 'HOM'),
        score: last.state.score,
        innings: 9,
        lineScore: { away: [], home: [] },
        rhe: null,
        decisions: null,
        state: last.state,
        partial: false,
        asOfSeq: events.length,
        lineups: null,
      },
    }),
  )
  await page.route('**/api/v1/games/FIXTURE-1/events*', (r) => {
    const q = new URL(r.request().url()).searchParams
    const after = Number(q.get('after'))
    const limit = Number(q.get('limit'))
    const slice = events.slice(after, after + limit)
    return r.fulfill({
      json: {
        gameId: 'FIXTURE-1',
        events: slice,
        nextAfter: slice.at(-1)?.seq ?? null,
        hasMore: after + limit < events.length,
        gameStatus: 'final',
      },
    })
  })
  await page.route('**/api/v1/games/FIXTURE-1/boxscore', (r) =>
    r.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'x' } } }),
  )
}

const progress = (page: Page) => page.getByTestId('progress').textContent()

test('plays at 10x, jumps to an inning, and ends on the final score', async ({ page }) => {
  await mockReplay(page)
  await page.goto('/games/FIXTURE-1/replay')
  await expect(page.getByTestId('progress')).toHaveText(new RegExp(`^Play 1 of ${events.length} ·`))
  await page.getByRole('button', { name: '10×' }).click()
  await page.getByTestId('play').click()
  await expect
    .poll(async () => Number((await progress(page))?.match(/Play (\d+)/)?.[1]))
    .toBeGreaterThan(5)
  await page.getByTestId('play').click() // pause
  await expect(page).toHaveURL(/seq=\d+&speed=10/)

  await page.getByTestId('jump').selectOption('6-top')
  await expect(page.getByTestId('situation')).toContainText(/Top\s*6th/)
  await expect(page.getByTestId('progress')).toContainText('Top 6th')
  const i = events.findIndex((e) => e.simTime.inning === 6 && e.simTime.half === 'top')
  await expect(page).toHaveURL(new RegExp(`seq=${events[i].seq}`))

  await page.getByTestId('jump').selectOption('end')
  const board = page.getByTestId('scoreboard')
  await expect(board.locator('[data-side=away] [data-test=score]')).toHaveText(
    String(last.state.score.away),
  )
  await expect(board.locator('[data-side=home] [data-test=score]')).toHaveText(
    String(last.state.score.home),
  )
})

test('a shared link restores the position and speed, paused', async ({ page }) => {
  await mockReplay(page)
  await page.goto('/games/FIXTURE-1/replay?seq=300&speed=5')
  await expect(page.getByTestId('progress')).toHaveText(
    new RegExp(`^Play 300 of ${events.length} ·`),
  )
  await expect(page.getByRole('button', { name: '5×' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByTestId('play')).toHaveText('Play')
  // Keyboard: the next play.
  await page.locator('body').press('ArrowRight')
  await expect(page.getByTestId('progress')).toHaveText(
    new RegExp(`^Play 301 of ${events.length} ·`),
  )
})

test('works at 375px: controls wrap, no sideways scroll', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 900 })
  await mockReplay(page)
  await page.goto('/games/FIXTURE-1/replay')
  await expect(page.getByTestId('replay-controls')).toBeVisible()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0)
})

// The spray chart (E12.5) follows the replay: only balls in play up to the
// position are plotted.
test('the spray chart shows only the balls in play played so far', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 900 })
  await mockReplay(page)
  await page.goto('/games/FIXTURE-1/replay?seq=300&speed=5&tab=spray')
  const upTo = (seq: number) =>
    events.filter((e) => e.type === 'ball_in_play' && e.seq <= seq).length
  await expect(page.getByTestId('spray-point')).toHaveCount(upTo(300))
  await page.getByTestId('jump').selectOption('end')
  await expect(page.getByTestId('spray-point')).toHaveCount(upTo(last.seq))
  await page.getByTestId('spray-team').getByRole('button', { name: 'AWY' }).click()
  const away = events.filter((e) => e.type === 'ball_in_play' && e.simTime.half === 'top').length
  await expect(page.getByTestId('spray-point')).toHaveCount(away)
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0)
})
