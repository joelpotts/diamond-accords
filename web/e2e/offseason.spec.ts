import { expect, test, type Page } from '@playwright/test'
import {
  AUDITED,
  OFF_TEAMS,
  offCycle,
  offseasonFetch,
  type OffseasonScenario,
} from '../src/test/offseasonFixtures'
import type { PublicCycleDTO } from '../src/types/api'

// The Offseason page and the Live page's weekend banner (E23.1) against a
// mocked 20-team league.
async function mock(page: Page, scenario?: OffseasonScenario, cycle?: PublicCycleDTO) {
  const answer = offseasonFetch([], scenario, cycle)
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

for (const width of [375, 1280]) {
  test(`the Reveal at ${width}px: last place first, rare gear first, the Hopper last`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 })
    await mock(page)
    await page.goto('/offseason')
    await expect(page).toHaveTitle('Offseason · Diamond Accords')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Offseason')
    const cards = page.locator('[data-reveal]')
    await expect(cards).toHaveCount(20)
    await expect(cards.first()).toHaveAttribute('data-reveal', OFF_TEAMS[19]!.id)
    await expect(cards.last()).toHaveAttribute('data-reveal', OFF_TEAMS[0]!.id)
    await expect(cards.first().getByTestId('rare-gear')).toContainText('A CUSTOM PIECE:')
    await expect(page.getByTestId('from-hopper')).toHaveCount(2)
    await expect(page.getByTestId('from-hopper').first()).toHaveText(/^FROM THE HOPPER: /)
    // The Hopper is below the last card.
    const lastCard = await cards.last().boundingBox()
    const hopper = await page.getByTestId('hopper').boundingBox()
    expect(hopper!.y).toBeGreaterThan(lastCard!.y)
    await noSideScroll(page)
  })

  test(`the Audit at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await mock(page, AUDITED, offCycle('audited'))
    await page.goto('/offseason')
    await expect(page.getByTestId('subtitle')).toHaveText(
      'Season 2 · The Reveal: Sunday at 12:00 UTC',
    )
    await expect(page.locator('[data-award]')).toHaveCount(8)
    await expect(page.getByTestId('verdict')).toHaveCount(3)
    await expect(page.locator('[data-candidates]')).toHaveCount(20)
    await expect(page.getByRole('button', { name: 'Reveal' })).toHaveCount(0)
    await noSideScroll(page)
  })
}

test('the toggle switches between the Reveal and the Audit', async ({ page }) => {
  await mock(page)
  await page.goto('/offseason')
  await page.getByRole('button', { name: 'Audit', exact: true }).click()
  await expect(page).toHaveURL(/view=audit/)
  await expect(page.locator('[data-award]')).toHaveCount(8)
})

test('the Live page links to the Offseason on a weekend', async ({ page }) => {
  await mock(page)
  await page.goto('/')
  await expect(page.getByTestId('offseason-banner')).toContainText('The Reveal is out.')
  await page.getByTestId('offseason-link').click()
  await expect(page).toHaveURL('/offseason')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Offseason')
})

test('no banner while a season runs', async ({ page }) => {
  await mock(page, undefined, offCycle('running', 'S3'))
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Live')
  await expect(page.getByTestId('offseason-banner')).toHaveCount(0)
})
