import { expect, test, type Page } from '@playwright/test'
import { leagueFetch } from '../src/test/leagueFixtures'
import { playerDetail, teamFetch } from '../src/test/teamFixtures'

// The team and player pages (E12.4), reached from the Leaders page: the home
// run leader → the player page → the team link → the team page →
// a player in the lineup. The API is mocked.
async function mock(page: Page) {
  await page.route('**/api/v1/stream/live', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
      body: `retry: 3000\n\nevent: snapshot\ndata: ${JSON.stringify({ games: [], slot: null })}\n\n`,
    }),
  )
  const league = leagueFetch()
  const team = teamFetch()
  const admin: string[] = []
  await page.route('**/api/v1/**', async (route) => {
    const url = new URL(route.request().url())
    if (url.pathname.includes('/admin/')) admin.push(url.pathname)
    let res: Response
    if (url.pathname.startsWith('/api/v1/players/p_hr_')) {
      // the leader is the shortstop
      const p = playerDetail('p_ss', Number(url.searchParams.get('gameLogOffset') ?? 0))!
      res = new Response(JSON.stringify({ ...p, id: url.pathname.split('/').at(-1) }))
    } else if (/\/api\/v1\/(teams\/|players\/)/.test(url.pathname)) {
      res = await team(url.pathname + url.search)
    } else {
      res = await league(url.pathname + url.search)
    }
    await route.fulfill({
      status: res.status,
      contentType: 'application/json',
      body: await res.text(),
    })
  })
  return admin
}

async function noPageScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

for (const { name, width, phone } of [
  { name: 'on a phone', width: 375, phone: true },
  { name: 'on a desktop', width: 1280, phone: false },
]) {
  test.describe(name, () => {
    test.use({ viewport: { width, height: 900 } })

    // The Live page no longer has a leaders panel (the redesign): start from
    // the Leaders page.
    test('Leaders → player → team → player', async ({ page }) => {
      const admin = await mock(page)
      await page.goto('/leaders')
      await page.locator('[data-player="p_hr_0"] a').first().click()

      // The player page
      await expect(page).toHaveURL('/players/p_hr_0')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(/Sam Rivera/)
      const ratings = page.getByTestId('ratings')
      await expect(ratings).toContainText('Fielding')
      await expect(ratings).not.toContainText('Pitching')
      await expect(page.getByTestId('ratings-radar')).toBeVisible() // lazy chunk loaded
      await expect(page.getByTestId('game-log-row')).toHaveCount(20)
      await page.getByTestId('load-more').click()
      await expect(page.getByTestId('game-log-row')).toHaveCount(25)
      await noPageScroll(page)

      // The team page
      await page.getByTestId('team-link').click()
      await expect(page).toHaveURL('/teams/t_1')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('Barcelona Comets')
      await expect(page.getByTestId('team-pitcher')).toContainText('Pitches every game')
      await expect(page.getByTestId('lineup-row')).toHaveCount(9)
      // the lineup table scrolls inside its box, never the page
      await noPageScroll(page)
      const box = await page.getByTestId('lineup').evaluate((t) => {
        const wrap = t.parentElement!
        return {
          table: t.scrollWidth,
          wrap: wrap.clientWidth,
          overflow: getComputedStyle(wrap).overflowX,
        }
      })
      expect(box.overflow).toBe('auto')
      if (phone) expect(box.table).toBeGreaterThan(box.wrap)

      // Tabs by keyboard
      await page.getByRole('tab', { name: 'Lineup' }).focus()
      await page.keyboard.press('ArrowRight')
      await expect(page).toHaveURL('/teams/t_1?tab=stats')
      await expect(page.getByRole('tab', { name: 'Stats' })).toBeFocused()
      await expect(page.getByTestId('team-totals')).toContainText('52 / 30')
      await noPageScroll(page)

      // Back to a player from the lineup
      await page.keyboard.press('ArrowLeft')
      await page.getByTestId('lineup-row').nth(6).getByRole('link').click()
      await expect(page).toHaveURL('/players/p_c')
      await expect(page.getByTestId('ratings')).toContainText('Catching')
      await expect(page.getByTestId('ability-empty')).toHaveText('No special abilities')

      expect(admin).toEqual([])
    })
  })
}

test('a missing team and player say so', async ({ page }) => {
  await mock(page)
  await page.goto('/teams/nope')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Team not found')
  await page.goto('/players/nope')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Player not found')
})
