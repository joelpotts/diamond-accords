import { expect, test, type Page } from '@playwright/test'
import { leagueFetch } from '../src/test/leagueFixtures'
import { playerDetail, teamFetch } from '../src/test/teamFixtures'
import { sealedFetch } from '../src/test/sealedFixtures'

// The team and player pages (E12.4), reached from the Leaders page: the home
// run leader → the player page → the team link → the team page →
// a player in the lineup. The API is mocked.
async function mock(page: Page, sealed = false) {
  await page.route('**/api/v1/stream/live', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
      body: `retry: 3000\n\nevent: snapshot\ndata: ${JSON.stringify({ games: [], slot: null })}\n\n`,
    }),
  )
  // sealed (E17.3): season S1's stats are sealed until the Audit
  const league = sealed ? sealedFetch(leagueFetch()) : leagueFetch()
  const team = sealed ? sealedFetch(teamFetch()) : teamFetch()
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
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(/Sam .*Rivera/)
      const ratings = page.getByTestId('ratings')
      await expect(ratings).toContainText('Fielding')
      await expect(ratings).not.toContainText('Pitching')
      await expect(page.getByTestId('abilities')).toContainText('Clutch Gene')
      await expect(page.getByTestId('game-log-row')).toHaveCount(20)
      await page.getByTestId('load-more').click()
      await expect(page.getByTestId('game-log-row')).toHaveCount(25)
      // a log card is cut, so its unclipped li draws the focus ring
      const card = page.getByTestId('game-log-row').first()
      await card.getByRole('link').focus()
      await page.keyboard.press('Shift+Tab')
      await page.keyboard.press('Tab')
      await expect(card).toHaveCSS('outline-style', 'solid')
      await expect(card).toHaveCSS('outline-width', '3px')
      // E23.3: the Hopper's comings and goings in the History section
      await expect(page.getByTestId('player-history')).toContainText(
        'Season 1: entered the Hopper from the Porto Pilots',
      )
      await noPageScroll(page)

      // The team page
      await page.getByTestId('team-link').click()
      await expect(page).toHaveURL('/teams/t_1')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('Barcelona Comets')
      await expect(page.getByTestId('team-streak')).toContainText('W') // from the standings
      await expect(page.getByTestId('team-pitcher')).toContainText('9th in the batting order')
      // E23.3: crowns, the team ability and the all-time tiles
      await expect(page.getByTestId('team-header').getByTestId('crown-badge')).toHaveAttribute(
        'data-crowns',
        '2',
      )
      await expect(page.getByTestId('team-abilities')).toContainText('Grudge')
      await expect(page.getByTestId('team-all-time')).toContainText('412-386')
      if (phone) {
        // the nine as rows that open; the cards are for wider screens
        await expect(page.locator('[data-player-row]')).toHaveCount(9)
        await expect(page.getByTestId('lineup-cards')).toBeHidden()
      } else {
        const cards = page.getByTestId('lineup-cards').locator('article')
        await expect(cards).toHaveCount(9)
        // an ability's description opens on hover, inside the window
        await page.locator('article[data-player="p_ss"] [data-test="ability-tag"]').hover()
        const tip = page.getByRole('tooltip')
        await expect(tip).toContainText('+12 Contact')
        const box = (await tip.boundingBox())!
        expect(box.x + box.width).toBeLessThanOrEqual(width)
      }
      await noPageScroll(page)

      // The Stats tab, in ?tab=
      const view = page.getByRole('group', { name: 'View' })
      await view.getByRole('button', { name: 'Stats' }).click()
      await expect(page).toHaveURL('/teams/t_1?tab=stats')
      const totals = phone
        ? page.locator('[data-stat-row="totals"]')
        : page.getByTestId('team-totals')
      await expect(totals).toContainText('.268')
      await noPageScroll(page)

      // E23.3: the History tab, newest Reveal first
      await view.getByRole('button', { name: 'History' }).click()
      await expect(page).toHaveURL('/teams/t_1?tab=history')
      const seasons = page.locator('[data-history]')
      await expect(seasons).toHaveCount(2)
      await expect(seasons.first()).toContainText('Season 3 · 1st · 68-46')
      await expect(seasons.first()).toContainText('Third crown. The Hopper calls.')
      await expect(seasons.nth(1)).toContainText('Remedial Batting Clinic')
      const gearLink = seasons.nth(1).getByRole('link').first()
      expect(await gearLink.evaluate((el) => getComputedStyle(el).cursor)).toBe('pointer')
      await noPageScroll(page)

      // Back to a player from the lineup
      await view.getByRole('button', { name: 'Lineup' }).click()
      await expect(page).toHaveURL('/teams/t_1')
      if (phone) {
        const row = page.locator('[data-player-row="p_c"]')
        await row.getByRole('button').click()
        await row.getByRole('link', { name: 'Player page →' }).click()
      } else {
        await page.locator('article[data-player="p_c"]').getByRole('link').first().click()
      }
      await expect(page).toHaveURL('/players/p_c')
      await expect(page.getByTestId('ratings')).toContainText('Catching')
      await expect(page.getByTestId('ability-empty')).toHaveText('No special abilities')

      expect(admin).toEqual([])
    })

    // E17.3: a sealed season shows the notice, never its numbers; the career
    // table scrolls inside its wrapper.
    test('a sealed season: Team and Player pages', async ({ page }) => {
      const admin = await mock(page, true)
      await page.goto('/teams/t_1')
      await expect(page.getByTestId('team-diff')).toContainText('Sealed')
      await expect(page.getByTestId('pitcher-season')).toHaveText('Sealed until the Audit.')
      await noPageScroll(page)
      await page.goto('/teams/t_1?tab=stats')
      await expect(page.getByTestId('sealed')).toHaveCount(2)
      await expect(page.getByTestId('sealed').first()).toContainText('THE LEDGER IS SEALED.')
      await expect(page.getByTestId('team-batting')).toHaveCount(0)
      await noPageScroll(page)

      await page.goto('/players/p_ss')
      await expect(page.getByTestId('player-sealed')).toContainText('Sealed')
      await expect(page.getByTestId('season-sealed')).toContainText('sealed until the Audit')
      await expect(page.getByTestId('log-sealed')).toContainText(
        "This season's game log is sealed until the Audit.",
      )
      await expect(page.getByTestId('game-log-row')).toHaveCount(0)
      await expect(page.getByTestId('load-more')).toHaveCount(0)
      const career = page.getByTestId('career-batting')
      await expect(career.getByTestId('career-row')).toHaveCount(2)
      await expect(career.getByTestId('career-total')).toContainText('Career')
      await expect(career.getByTestId('career-season').first()).toHaveCSS('cursor', 'pointer')
      await noPageScroll(page)
      if (phone) {
        // the table is wider than the phone: its wrapper scrolls, not the page
        const scrolls = await career.evaluate((t) => {
          const wrap = t.parentElement!
          return wrap.scrollWidth > wrap.clientWidth
        })
        expect(scrolls).toBe(true)
      }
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
