import { expect, test, type Page } from '@playwright/test'
import { leagueFetch } from '../src/test/leagueFixtures'
import { sealedFetch } from '../src/test/sealedFixtures'

// The league pages (E12.3) against a mocked 6-team × 20-game season.
async function mockLeague(page: Page) {
  const answer = leagueFetch()
  await page.route('**/api/v1/**', async (route) => {
    const res = await answer(route.request().url())
    await route.fulfill({
      status: res.status,
      contentType: 'application/json',
      body: await res.text(),
    })
  })
}

async function noSideScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

test.beforeEach(async ({ page }) => mockLeague(page))

test('the schedule steps through game-days and lists a team', async ({ page }) => {
  await page.goto('/schedule')
  await expect(page.getByTestId('day-picker')).toHaveValue('3')
  await expect(page.locator('article[data-game]')).toHaveCount(3)
  await expect(page.getByTestId('live')).toHaveAttribute('href', '/games/S1-G0008')
  await expect(page.getByTestId('not-played')).toHaveText('Not played')

  await page.getByTestId('next-day').click()
  await expect(page).toHaveURL(/gameDay=4/)
  await expect(page.locator('article[data-game]').first()).toHaveAttribute('data-game', 'S1-G0010')
  await page.reload()
  await expect(page.getByTestId('day-picker')).toHaveValue('4')
  await page.getByRole('button', { name: 'Game-day 2, played' }).click()
  await expect(page).toHaveURL(/gameDay=2/)

  await page
    .getByRole('group', { name: 'Show the schedule' })
    .getByRole('button', { name: 'By team' })
    .click()
  await page.getByRole('button', { name: 'City 2 POR' }).click()
  await expect(page).toHaveURL(/view=team.*team=t_2|team=t_2.*view=team/)
  await expect(page.locator('li[data-game]')).toHaveCount(20)
  await page.locator('li[data-game="S1-G0001"]').getByRole('link').click()
  await expect(page).toHaveURL('/games/S1-G0001')
})

test('cut schedule controls show a focus ring', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/schedule')
  // the cut would clip the element's own ring: its unclipped parent draws it
  const ring = async (child: string) => {
    const el = page.locator(child)
    await el.focus()
    const s = await el.evaluate((e) => {
      const st = getComputedStyle(e.parentElement!)
      return `${st.outlineStyle} ${st.outlineWidth}`
    })
    expect(s).toBe('solid 3px')
  }
  await ring('[data-day="3"]')
  await ring('article[data-game="S1-G0007"] a[href$="/replay"]')
  await page.goto('/schedule?view=team&team=t_1')
  await ring('[data-team="t_2"]')
  await ring('li[data-game="S1-G0003"] a')
})

test('the standings show one league at a time and sort a column', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/standings')
  await expect(page.locator('table[data-division]')).toHaveCount(1)
  await page
    .getByRole('group', { name: 'League' })
    .getByRole('button', { name: 'League 2' })
    .click()
  await expect(page).toHaveURL(/league=League(\+|%20)2/)
  const div = page.locator('table[data-division="Division 2"]')
  await expect(div.locator('tbody tr').first()).toHaveAttribute('data-team', 't_4')
  await expect(div.locator('tbody tr').first().locator('[data-col="gb"]')).toHaveText('—')
  await div.locator('[data-sort="gb"]').click()
  await div.locator('[data-sort="gb"]').click()
  await expect(div.locator('th[aria-sort="descending"]')).toHaveCount(1)
  await expect(div.locator('tbody tr').first()).toHaveAttribute('data-team', 't_6')
})

test('a focused league tab shows its ring outside the cut', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/standings')
  const tab = page.getByRole('group', { name: 'League' }).getByRole('button', { name: 'League 2' })
  await tab.focus()
  const ring = await tab.evaluate((el) => {
    const s = getComputedStyle(el.parentElement!)
    return `${s.outlineStyle} ${s.outlineWidth}`
  })
  expect(ring).toBe('solid 3px')
})

test('the leaders feature a category, open its full board and switch tabs', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/leaders?tab=pitching')
  await expect(page.locator('[data-stat]')).toHaveCount(6)
  await expect(page.locator('[data-feature="era"] ol li')).toHaveCount(9)
  await page.locator('[data-stat="whip"]').getByRole('button', { name: 'Top 10 →' }).click()
  await expect(page).toHaveURL(/stat=whip/)
  await expect(page.locator('[data-feature="whip"]').getByTestId('qualified')).toBeVisible()
  await page.getByRole('link', { name: 'Full leaderboard →' }).click()
  await expect(page).toHaveURL(/full=1/)
  await expect(page.locator('[data-feature="whip"] ol li')).toHaveCount(11)
  // the spotlight keeps its own height at the top, not the long list's
  const spot = (await page.getByTestId('spotlight').boundingBox())!
  const list = (await page.locator('[data-feature="whip"] ol').boundingBox())!
  expect(spot.height).toBeLessThan(list.height / 2)
  expect(Math.abs(spot.y - list.y)).toBeLessThan(10)
  await page.getByRole('link', { name: '← Top 10 only' }).click()
  await expect(page).not.toHaveURL(/full=/)
  await page
    .getByRole('group', { name: 'Stat type' })
    .getByRole('button', { name: 'Batting' })
    .click()
  await expect(page.locator('[data-feature="hr"]')).toBeVisible()
  await expect(page.locator('[data-stat]')).toHaveCount(10)
})

test('buttons and the season picker show the hand cursor', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/leaders')
  const cursor = (sel: string) =>
    page
      .locator(sel)
      .first()
      .evaluate((e) => getComputedStyle(e).cursor)
  expect(await cursor('[data-test=pick]')).toBe('pointer')
  expect(await cursor('[role=group][aria-label="Stat type"] button')).toBe('pointer')
  expect(await cursor('[data-test=season-picker]')).toBe('pointer')
  expect(await cursor('[data-test=full]')).toBe('pointer') // links already did
})

test('cut leaders controls show a focus ring', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/leaders')
  const chip = page.locator('[data-chip="avg"]')
  await chip.focus()
  const s = await chip.evaluate((e) => {
    const st = getComputedStyle(e.parentElement!)
    return `${st.outlineStyle} ${st.outlineWidth}`
  })
  expect(s).toBe('solid 3px')
})

test('switching seasons reloads the view', async ({ page }) => {
  await page.goto('/standings')
  await page.getByTestId('season-picker').selectOption('S0')
  await expect(page).toHaveURL(/season=S0/)
  await expect(page.locator('table[data-division]')).toHaveCount(1)
})

test('an unknown season says so', async ({ page }) => {
  await page.goto('/leaders?season=nope')
  await expect(page.getByTestId('not-found')).toContainText('Season not found')
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 375, height: 740 } })

  test('nothing scrolls sideways', async ({ page }) => {
    for (const path of ['/schedule', '/standings', '/leaders', '/schedule?view=team&team=t_1']) {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await expect(
        page
          .locator('[data-game], table, [data-stat], [data-feature], [data-team-row]')
          .filter({ visible: true })
          .first(),
      ).toBeVisible()
      await noSideScroll(page)
    }
    // Phones get the standings as rows that open, not the table.
    await page.goto('/standings')
    await expect(page.locator('table').first()).toBeHidden()
    // E23.3: the crowns and the ability in the name line
    const leader = page.locator('[data-team-row="t_1"]')
    await expect(leader.getByTestId('crown-badge')).toHaveText('2 crowns')
    await expect(leader).toContainText('Underdog')
    await expect(page.getByTestId('footer-sky')).toHaveText('Sky: Warning-Light Red')
    await noSideScroll(page)
    const row = page.locator('[data-team-row="t_2"]')
    await row.getByRole('button').click()
    await expect(row.getByText('Last 10 games · 1-1')).toBeVisible()
    await row.getByRole('link', { name: 'Team page →' }).click()
    await expect(page).toHaveURL('/teams/t_2')
  })

  test('a 12-team head-to-head matrix scrolls inside its wrapper', async ({ page }) => {
    // One league of 12 teams, everyone 1-1 against everyone.
    const ids = Array.from({ length: 12 }, (_, i) => `t_${i + 1}`)
    const teams = ids.map((id, i) => ({
      team: {
        id,
        abbrev: `T${i + 1}`,
        city: `City ${i + 1}`,
        name: `T${i + 1}`,
        colors: ['#000000', '#ffffff'],
      },
      w: 11,
      l: 11,
      pct: '.500',
      gb: '-',
      streak: 'W1',
      last10: [],
      crowns: 0,
      teamAbilities: [],
    }))
    const records = ids.flatMap((a) =>
      ids.filter((b) => b !== a).map((b) => ({ team: a, opponent: b, w: 1, l: 1 })),
    )
    await page.route('**/api/v1/seasons/S1/standings', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          season: 'S1',
          leagues: [{ name: 'League 1', divisions: [{ name: 'Division 1', teams }] }],
        }),
      }),
    )
    await page.route('**/api/v1/seasons/S1/head-to-head', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ season: 'S1', records }),
      }),
    )
    await page.goto('/standings')
    const matrix = page.getByTestId('head-to-head')
    await expect(matrix.locator('tbody tr')).toHaveCount(12)
    const { client, scroll } = await matrix.evaluate((el) => ({
      client: el.clientWidth,
      scroll: el.scrollWidth,
    }))
    expect(scroll).toBeGreaterThan(client)
    await noSideScroll(page)
    // The team column stays put while the cells scroll.
    const rowHead = matrix.locator('tbody th').first()
    const before = (await rowHead.boundingBox())!.x
    await matrix.evaluate((el) => el.scrollBy(200, 0))
    expect((await rowHead.boundingBox())!.x).toBe(before)
    await expect(
      page.locator(
        '[data-test=h2h-panel] [class*="transition"], [data-test=h2h-panel] [class*="animate-"]',
      ),
    ).toHaveCount(0)
  })
})

test.describe('on a desktop', () => {
  test.use({ viewport: { width: 1280, height: 900 } })

  test("the standings show the league's head-to-head matrix", async ({ page }) => {
    await page.goto('/standings')
    const matrix = page.getByTestId('head-to-head')
    await expect(matrix.locator('caption')).toHaveText(
      "Head-to-head: the row team's wins and losses against the column team",
    )
    await expect(matrix.locator('[data-cell="t_1:t_2"]')).toHaveText('1-0')
    await expect(matrix.locator('[data-cell="t_1:other"]')).toHaveText('2-0')
    const link = matrix.getByRole('link', { name: 'City 2 POR' })
    expect(await link.evaluate((el) => getComputedStyle(el).cursor)).toBe('pointer')
    await noSideScroll(page)
    await link.click()
    await expect(page).toHaveURL('/teams/t_2')
  })

  test('E23.3: crowns and the team ability sit in the team cell; the footer has the sky', async ({
    page,
  }) => {
    await page.goto('/standings')
    const row = page.locator('table[data-division] tbody tr[data-team="t_1"]')
    await expect(row.getByTestId('crown-badge')).toHaveAttribute('data-crowns', '2')
    await expect(row.getByRole('link', { name: /, 2 crowns, Underdog, / })).toBeVisible()
    // the ability tag sits above the row link: its description opens on hover
    await row.getByTestId('team-ability').hover()
    await expect(page.getByRole('tooltip')).toContainText('trailing late')
    await expect(page.getByTestId('footer-sky')).toHaveText('Sky: Warning-Light Red')
    await noSideScroll(page)
  })

  test('the leader cards sit three or more to a row', async ({ page }) => {
    await page.goto('/leaders')
    const cards = page.locator('[data-stat]')
    await expect(cards).toHaveCount(10)
    const tops = await Promise.all(
      [0, 1, 2].map(async (i) => (await cards.nth(i).boundingBox())!.y),
    )
    expect(new Set(tops).size).toBe(1)
    await noSideScroll(page)
  })
})

// E17.3: a sealed season's Standings and Leaders pages.
for (const width of [375, 1280]) {
  test.describe(`a sealed season at ${width}px`, () => {
    test.use({ viewport: { width, height: 800 } })

    test('Standings: wins and losses only; Leaders: the notice, no requests', async ({ page }) => {
      const answer = sealedFetch(leagueFetch())
      const leaders: string[] = []
      // registered after the beforeEach mock, so this one answers first
      await page.route('**/api/v1/**', async (route) => {
        const url = route.request().url()
        if (url.includes('/leaders')) leaders.push(url)
        const res = await answer(url)
        await route.fulfill({
          status: res.status,
          contentType: 'application/json',
          body: await res.text(),
        })
      })
      await page.goto('/standings')
      await expect(page.getByTestId('sealed')).toContainText(
        'Everything but wins and losses is sealed until the Audit.',
      )
      await expect(
        page.locator(
          ['pct', 'gb', 'rs', 'ra', 'diff', 'streak', 'last10']
            .map((k) => `[data-col="${k}"]`)
            .join(', '),
        ),
      ).toHaveCount(0)
      await expect(page.locator('[data-test="division-summary"]')).toHaveCount(0)
      if (width < 1024) {
        // phone rows are links to the team: W-L, nothing to open
        const row = page.getByTestId('sealed-row').first()
        await expect(row).toHaveCSS('cursor', 'pointer')
        await row.click()
        await expect(page).toHaveURL(/\/teams\//)
        await page.goto('/standings')
      }
      await noSideScroll(page)

      await page.goto('/leaders')
      await expect(page.getByTestId('sealed')).toContainText(
        "This season's leaders are sealed until the Audit.",
      )
      await expect(page.getByTestId('cards')).toHaveCount(0)
      await noSideScroll(page)
      expect(leaders).toEqual([])
    })
  })
}
