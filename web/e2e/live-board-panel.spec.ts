import { expect, test, type Page } from '@playwright/test'
import { leagueFetch } from '../src/test/leagueFixtures'

// The Live Board's side panel (E12.2) with a mocked Live stream and season
// endpoints.
const team = (id: string, abbrev: string) => ({ id, abbrev, colors: ['#002D72', '#ffffff'] })
const tile = (g: string, away: string, home: string, i: number) => ({
  g,
  status: 'live',
  away: team(away, away.toUpperCase()),
  home: team(home, home.toUpperCase()),
  s: {
    inn: 3,
    half: 'T',
    b: 1,
    st: 1,
    o: 0,
    bases: [0, 0, 0],
    score: [i, 0],
    bat: 'Rivera',
    pit: 'Okafor',
    pc: 40,
  },
  lastSeq: 10,
  lines: [`${g} warming up.`],
  scheduledAt: '2026-01-05T00:04:00Z',
})

async function mock(page: Page) {
  const games = [
    tile('G1', 't_1', 't_4', 1),
    tile('G2', 't_2', 't_5', 2),
    tile('G3', 't_3', 't_6', 3),
  ]
  await page.route('**/api/v1/stream/live', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
      body: `retry: 3000\n\nevent: snapshot\ndata: ${JSON.stringify({ games, slot: null })}\n\n`,
    }),
  )
  const answer = leagueFetch()
  await page.route(/\/api\/v1\/(seasons|teams)/, async (route) => {
    const res = await answer(route.request().url())
    await route.fulfill({
      status: res.status,
      contentType: 'application/json',
      body: await res.text(),
    })
  })
}

test.describe('on a desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } })

  test('the panel sits beside a grid of at least 3 columns', async ({ page }) => {
    await mock(page)
    await page.goto('/')
    const panel = page.getByTestId('side-panel')
    await expect(panel).toBeVisible()
    await expect(page.getByTestId('side-panel-toggle')).toBeHidden()
    await expect(page.locator('[data-test="standings-snippet"] table').first()).toBeVisible()
    await expect(page.locator('[data-test="leaders-snippet"] li')).toHaveCount(5)
    const tiles = page.locator('[data-test="board"] > li')
    await expect(tiles).toHaveCount(3)
    const boxes = await Promise.all([0, 1, 2].map(async (i) => (await tiles.nth(i).boundingBox())!))
    expect(new Set(boxes.map((b) => b.y)).size).toBe(1) // three across
    const p = (await panel.boundingBox())!
    expect(p.x).toBeGreaterThan(Math.max(...boxes.map((b) => b.x + b.width)))
    await page.getByRole('link', { name: 'Full standings' }).click()
    await expect(page).toHaveURL('/standings?season=S1')
  })
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 375, height: 800 } })

  test('the panel is a collapsed section under the tiles', async ({ page }) => {
    await mock(page)
    await page.goto('/')
    const toggle = page.getByTestId('side-panel-toggle')
    await expect(toggle).toBeVisible()
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await expect(page.getByTestId('side-panel-body')).toBeHidden()
    const lastTile = (await page.locator('[data-test="board"] > li').last().boundingBox())!
    expect((await toggle.boundingBox())!.y).toBeGreaterThan(lastTile.y)
    await toggle.click()
    await expect(page.getByTestId('side-panel-body')).toBeVisible()
    await expect(page.locator('[data-test="standings-snippet"] table:visible')).toHaveCount(1) // one division at a time
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
  })
})
