import { expect, test, type Page } from '@playwright/test'

// The admin page (E7.7) against mocked admin, team and live-game routes.
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#000', '#fff'],
  league: 'L1',
  division: 'D1',
})

async function mockAdmin(page: Page) {
  const posted: { auth: string | null; body: unknown }[] = []
  await page.route('**/api/v1/teams', (r) =>
    r.fulfill({ json: { teams: [team('t_1', 'BCN'), team('t_2', 'POR')] } }),
  )
  await page.route('**/api/v1/games/live', (r) => r.fulfill({ json: { games: [] } }))
  await page.route('**/api/v1/admin/ping', (r) =>
    r.request().headers()['authorization'] === 'Bearer s3cret'
      ? r.fulfill({ json: { ok: true } })
      : r.fulfill({ status: 401, json: { error: { code: 'unauthorized', message: 'bad token' } } }),
  )
  await page.route('**/api/v1/admin/exhibition', (r) => {
    posted.push({
      auth: r.request().headers()['authorization'] ?? null,
      body: r.request().postDataJSON(),
    })
    return r.fulfill({
      status: 201,
      json: {
        gameId: 'EX-9',
        status: 'in_progress',
        mode: 'live',
        seed: '7',
        streamUrl: '',
        gameUrl: '',
      },
    })
  })
  return posted
}

test('sign in, start an exhibition, and follow the link (at 375px)', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 900 })
  const posted = await mockAdmin(page)
  await page.goto('/admin')
  await page.getByLabel('Admin token').fill('wrong')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Token rejected')).toBeVisible()
  await page.getByLabel('Admin token').fill('s3cret')
  await page.getByRole('button', { name: 'Save' }).click()

  await page.getByLabel('Away team').selectOption('t_1')
  await page.getByLabel('Home team').selectOption('t_1')
  await page.getByRole('button', { name: 'Start exhibition' }).click()
  await expect(page.getByText('Choose two different teams.')).toBeVisible()
  expect(posted).toHaveLength(0)

  await page.getByLabel('Home team').selectOption('t_2')
  await page.getByRole('button', { name: 'Start exhibition' }).click()
  await expect(page.getByText('Game started.')).toBeVisible()
  expect(posted).toEqual([
    { auth: 'Bearer s3cret', body: { awayTeamId: 't_1', homeTeamId: 't_2', mode: 'live' } },
  ])
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0)
  await page.getByRole('link', { name: 'Watch live' }).click()
  await expect(page).toHaveURL('/games/EX-9')
})
