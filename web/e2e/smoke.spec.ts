import { expect, test } from '@playwright/test'

const pages = [
  { link: 'Schedule', path: '/schedule', heading: 'Schedule' },
  { link: 'Standings', path: '/standings', heading: 'Standings' },
  { link: 'Leaders', path: '/leaders', heading: 'Leaders' },
  { link: 'Offseason', path: '/offseason', heading: 'Offseason' },
  { link: 'History', path: '/history', heading: 'History' },
  { link: 'Admin', path: '/admin', heading: 'Admin' },
  { link: 'Live', path: '/', heading: 'Live' },
]

test('the nav reaches every page', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveTitle('Live · Diamond Accords')
  const nav = page.getByRole('navigation', { name: 'Main' })
  for (const p of pages) {
    await nav.getByRole('link', { name: p.link, exact: true }).click()
    await expect(page).toHaveURL(p.path)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(p.heading)
    await expect(nav.getByRole('link', { name: p.link, exact: true })).toHaveAttribute(
      'aria-current',
      'page',
    )
  }
})

test('routes with an id render', async ({ page }) => {
  // The game pages are real now (game-page.spec.ts, replay.spec.ts); with
  // no server here they say the game wasn't found.
  for (const [path, heading] of [
    ['/games/G1', /^(Game|Game not found)$/],
    // With no API server the replay page keeps its " Replay" heading
    // (template whitespace) instead of reaching "Game not found".
    ['/games/G1/replay', /^\s*(Replay.*|Game not found)$/],
    // The team and player pages (E12.4): loading, an error or not found.
    ['/teams/t_1', /^(Team|Team not found)$/],
    ['/players/p_1', /^(Player|Player not found)$/],
    // The gear pages (E20.3): a piece (loading, an error or not found) and
    // the Lost & Found, whose title never waits for the API.
    ['/gear/piston-bat-0042', /^(Gear|No such piece of gear)$/],
    ['/gear', /^Lost & Found$/],
  ] as const) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(heading)
  }
})

test('an unknown path shows the 404 page', async ({ page }) => {
  await page.goto('/no/such/page')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Page not found')
  await page.getByRole('link', { name: 'Back to the Live Board' }).click()
  await expect(page).toHaveURL('/')
})

test('the skip link jumps to the content', async ({ page }) => {
  await page.goto('/standings')
  await page.keyboard.press('Tab')
  const skip = page.getByRole('link', { name: 'Skip to content' })
  await expect(skip).toBeFocused()
  await expect(skip).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.locator('main#main')).toBeFocused()
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 360, height: 740 } })

  test('the nav scrolls sideways on its own, navigates, and the page never does', async ({
    page,
  }) => {
    await page.goto('/')
    const nav = page.getByRole('navigation', { name: 'Main' })
    await expect(nav).toBeVisible()
    const leaders = nav.getByRole('link', { name: 'Leaders' })
    await leaders.scrollIntoViewIfNeeded()
    await leaders.click()
    await expect(page).toHaveURL('/leaders')
    for (const path of ['/', '/leaders']) {
      await page.goto(path)
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - window.innerWidth,
      )
      expect(overflow).toBeLessThanOrEqual(0)
    }
  })
})
