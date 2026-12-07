import { expect, test, type Page } from '@playwright/test'
import { emptyHistory, historyFetch, leagueHistory } from '../src/test/historyFixtures'
import { teamFetch } from '../src/test/teamFixtures'

// The History page (E23.2) against a mocked GET /history.
async function mock(page: Page, body = leagueHistory()) {
  const history = historyFetch([], body)
  const team = teamFetch()
  const admin: string[] = []
  await page.route('**/api/v1/**', async (route) => {
    const url = new URL(route.request().url())
    if (url.pathname.includes('/admin/')) admin.push(url.pathname)
    const res = url.pathname.startsWith('/api/v1/teams/')
      ? await team(url.pathname + url.search)
      : await history(url.pathname + url.search)
    await route.fulfill({
      status: res.status,
      contentType: 'application/json',
      body: await res.text(),
    })
  })
  return admin
}

async function noSideScroll(page: Page) {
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

    test('the champions, a sort, the records, the Hopper and a team link', async ({ page }) => {
      const admin = await mock(page)
      await page.goto('/history')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('History')
      await expect(page.getByText('6 seasons · 1 Hopper reset')).toBeVisible()

      if (phone) {
        await expect(page.getByTestId('champions-table')).toBeHidden()
        const s3 = page.locator('[data-season-card="S3"]')
        await expect(s3).toContainText('Hopper: Barcelona Comets')
        await expect(s3).toContainText('Sky: Comet Gold')
        const row = page.locator('[data-team-row="t_6"]')
        await row.getByRole('button').click()
        await expect(row.getByTestId('team-details')).toContainText('Last places')
      } else {
        const s3 = page.locator('tr[data-season="S3"]')
        await expect(s3.getByTestId('hopper-tag')).toHaveText('Hopper: Barcelona Comets')
        await expect(s3.getByTestId('crown-badge')).toHaveAttribute('data-crowns', '3')
        const teams = page.getByTestId('teams-table')
        await expect(teams.locator('th[aria-sort="descending"]')).toContainText('Titles')
        await teams.locator('[data-sort="lastPlaces"]').click()
        await teams.locator('[data-sort="lastPlaces"]').click()
        await expect(teams.locator('tbody tr').first()).toHaveAttribute('data-team', 't_6')
        const sortButton = teams.locator('[data-sort="crowns"]')
        expect(await sortButton.evaluate((el) => getComputedStyle(el).cursor)).toBe('pointer')
      }
      await expect(page.locator('[data-record]')).toHaveCount(7)
      await expect(page.getByTestId('pool-count')).toHaveText('In the Hopper: 17')
      await noSideScroll(page)

      // a champion links to the team in that season
      const link = phone
        ? page
            .locator('[data-season-card="S5"]')
            .getByRole('link', { name: 'Lisbon Larks' })
            .first()
        : page.locator('tr[data-season="S5"] [data-col="champion"]').getByRole('link')
      expect(await link.evaluate((el) => getComputedStyle(el).cursor)).toBe('pointer')
      await link.click()
      await expect(page).toHaveURL('/teams/t_3?season=S5')
      expect(admin).toEqual([])
    })

    test('an empty league says so', async ({ page }) => {
      await mock(page, emptyHistory())
      await page.goto('/history')
      await expect(page.getByTestId('empty')).toContainText('No seasons completed yet')
      await noSideScroll(page)
    })
  })
}

// Seven nav links fit one row at 1280px, even with the widest live status.
test('the nav fits one row at 1280px with the live status', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 700 })
  await page.route('**/api/v1/stream/live', (route) => route.fulfill({ status: 503, body: '' }))
  await mock(page)
  await page.goto('/')
  await expect(page.getByTestId('connection')).toContainText('Reconnecting')
  const tops = await page
    .locator('#main-nav a')
    .evaluateAll((as) => as.map((a) => Math.round(a.getBoundingClientRect().top)))
  expect(tops).toHaveLength(7)
  expect(new Set(tops).size).toBe(1)
})
