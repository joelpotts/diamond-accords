import { expect, test, type Page } from '@playwright/test'

// The Live Board against a mocked Live stream: each request to the stream
// gets one canned response (retry, a snapshot, some plays), then the
// response ends, so EventSource reconnects 3 s later and gets the next.

const team = (abbrev: string, color: string) => ({
  id: `t_${abbrev}`,
  abbrev,
  colors: [color, '#ffffff'],
})
const state = (score: [number, number], inn = 3) => ({
  inn,
  half: 'T',
  b: 1,
  st: 1,
  o: 0,
  bases: [1, 0, 0],
  score,
  bat: 'Rivera',
  pit: 'Okafor',
  pc: 40,
})
const tile = (g: string, i: number) => ({
  g,
  status: 'live',
  away: team(`A${i}`, '#002D72'),
  home: team(`H${i}`, '#FFC72C'),
  s: state([i, 0]),
  lastSeq: 10,
  lines: [`${g} warming up.`],
  scheduledAt: `2026-04-01T19:0${i}:00Z`,
})
const frame = (event: string, data: unknown) => `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`

async function mockLiveStream(page: Page, responses: string[][]) {
  let n = 0
  await page.route('**/api/v1/stream/live', (route) => {
    const body = responses[Math.min(n++, responses.length - 1)]!
    return route.fulfill({
      status: 200,
      headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
      body: 'retry: 3000\n\n' + body.join(''),
    })
  })
}

const games = ['G1', 'G2', 'G3', 'G4', 'G5', 'G6']
const firstConnect = [
  frame('snapshot', { games: games.map((g, i) => tile(g, i + 1)), slot: null }),
  frame('play', {
    g: 'G3',
    seq: 11,
    t: 'hit',
    imp: 2,
    txt: 'G3 lines one into the gap!',
    s: state([7, 0], 4),
  }),
]

test('tiles render, update, and open their game', async ({ page }) => {
  await mockLiveStream(page, [firstConnect])
  await page.goto('/')
  const tiles = page.locator('[data-game]')
  await expect(tiles).toHaveCount(6)
  await expect(tiles.first()).toHaveAttribute('data-game', 'G1') // schedule order
  const g3 = page.locator('[data-game=G3]')
  await expect(g3).toHaveAccessibleName('A3 7, H3 0, top 4th. Open game')
  await expect(g3).toContainText('G3 lines one into the gap!')
  await expect(g3).toContainText('AT BAT')
  await expect(g3).toContainText('Rivera')

  // Keyboard: focus the tile and press Enter.
  await g3.focus()
  await expect(g3).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL('/games/G3')
})

test('reconnecting rebuilds the board from the new snapshot', async ({ page }) => {
  await mockLiveStream(page, [
    firstConnect,
    [frame('snapshot', { games: [tile('G2', 2), tile('G7', 7)], slot: null })],
  ])
  // Record every status the header shows: a mocked response ends at once,
  // so each "Live" lasts only until the stream ends again.
  await page.addInitScript(() => {
    const seen: string[] = []
    ;(window as unknown as { statuses: string[] }).statuses = seen
    new MutationObserver(() => {
      const text = document.querySelector('[data-test=connection]')?.textContent?.trim() ?? ''
      if (text && text !== seen[seen.length - 1]) seen.push(text)
    }).observe(document, { subtree: true, childList: true, characterData: true })
  })
  await page.goto('/')
  await expect(page.locator('[data-game]')).toHaveCount(6)
  // The first response ends; the browser reconnects after retry: 3000 and
  // gets a different snapshot, which replaces the board.
  await expect(page.locator('[data-game=G7]')).toBeVisible({ timeout: 10_000 })
  await expect(page.locator('[data-game]')).toHaveCount(2)
  const statuses = await page.evaluate(() => (window as unknown as { statuses: string[] }).statuses)
  const firstLive = statuses.indexOf('Live')
  const reconnecting = statuses.indexOf('Reconnecting…', firstLive)
  expect(firstLive).toBeGreaterThanOrEqual(0)
  expect(reconnecting).toBeGreaterThan(firstLive)
  expect(statuses.indexOf('Live', reconnecting)).toBeGreaterThan(reconnecting)
})

test('the empty state links to admin and the schedule', async ({ page }) => {
  await mockLiveStream(page, [[frame('snapshot', { games: [], slot: null })]])
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'No games right now' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'View schedule' })).toHaveAttribute(
    'href',
    '/schedule',
  )
  await expect(page.getByTestId('empty').getByRole('link', { name: 'Admin' })).toHaveAttribute(
    'href',
    '/admin',
  )
})

test('the sort choice is remembered', async ({ page }) => {
  await mockLiveStream(page, [firstConnect])
  await page.goto('/')
  await expect(page.locator('[data-game]').first()).toHaveAttribute('data-game', 'G1')
  await page.getByLabel('Sort').selectOption('close')
  // Closest first: every game is i-0, so G1 (1-0) leads; G3 is now 7-0, last.
  await expect(page.locator('[data-game]').last()).toHaveAttribute('data-game', 'G3')
  await page.reload()
  await expect(page.getByLabel('Sort')).toHaveValue('close')
})

for (const [width, cols] of [
  [375, 1],
  // 370px-minimum cards in a 1280px container: three across from desktop up
  [1280, 3],
  [1920, 3],
] as const) {
  test(`${cols} column(s) at ${width}px, no sideways scroll`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 })
    await mockLiveStream(page, [firstConnect])
    await page.goto('/')
    await expect(page.locator('[data-game]')).toHaveCount(6)
    const columns = await page
      .getByTestId('board')
      .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    expect(columns).toBe(cols)
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
  })
}

test('no sideways scroll at 360px', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await mockLiveStream(page, [firstConnect])
  await page.goto('/')
  await expect(page.locator('[data-game]')).toHaveCount(6)
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth),
  ).toBeLessThanOrEqual(0)
})

// A big play that arrives after the tiles are drawn: the second response
// (after the reconnect) brings one for G1.
const bigPlayLater = [
  firstConnect,
  [
    frame('snapshot', {
      games: games.map((g, i) => ({ ...tile(g, i + 1), lastSeq: 11 })),
      slot: null,
    }),
    frame('play', {
      g: 'G1',
      seq: 12,
      t: 'home_run',
      imp: 3,
      txt: 'G1 sends one over the wall!',
      s: state([4, 0], 5),
    }),
  ],
]

test('big plays fill the ticker and light their tile', async ({ page }) => {
  await mockLiveStream(page, bigPlayLater)
  await page.goto('/')
  const ticker = page.getByTestId('ticker')
  await expect(ticker).toContainText('G3 lines one into the gap!')
  const g1 = page.locator('[data-game=G1]')
  await expect(g1).toHaveAttribute('data-highlight', 'true', { timeout: 10_000 })
  await expect(ticker.locator('li').first()).toContainText('G1 sends one over the wall!')
  // The redesign is still: the frame turns accent-2, nothing animates.
  expect(await g1.evaluate((el) => getComputedStyle(el).animationName)).toBe('none')
  expect(await g1.evaluate((el) => el.classList.contains('bg-accent-2'))).toBe(true)
  await expect(g1).toHaveAttribute('data-highlight', 'false', { timeout: 5000 })
  await ticker.locator('li').first().getByRole('link').click()
  await expect(page).toHaveURL('/games/G1')
})

test.describe('with reduced motion', () => {
  test.use({ reducedMotion: 'reduce' })

  test('the highlight is a static ring, not an animation', async ({ page }) => {
    await mockLiveStream(page, bigPlayLater)
    await page.goto('/')
    const g1 = page.locator('[data-game=G1]')
    await expect(g1).toHaveAttribute('data-highlight', 'true', { timeout: 10_000 })
    expect(await g1.evaluate((el) => getComputedStyle(el).animationName)).toBe('none')
    expect(await g1.evaluate((el) => getComputedStyle(el).borderColor)).not.toBe('')
  })
})

test('between rounds: finals and a countdown to the next slot', async ({ page }) => {
  const startsAt = new Date(Date.now() + 10 * 60_000).toISOString()
  await mockLiveStream(page, [
    [
      frame('snapshot', {
        games: games.slice(0, 2).map((g, i) => ({ ...tile(g, i + 1), status: 'final' })),
        slot: {
          gameDay: 2,
          startsAt,
          games: [{ g: 'N1', away: team('BCN', '#000'), home: team('NYH', '#fff') }],
        },
      }),
    ],
  ])
  await page.setViewportSize({ width: 375, height: 900 })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Game-day 2 starts in' })).toBeVisible()
  await expect(page.getByTestId('remaining')).toHaveText(/^(9|10):\d\d$/)
  await expect(page.getByTestId('countdown')).toContainText('BCN at NYH')
  await expect(page.getByRole('heading', { name: 'Final scores' })).toBeVisible()
  await expect(page.locator('[data-status=final]')).toHaveCount(2)
  // Phone: the countdown sits above the finals, one column.
  const countdownBottom = await page
    .getByTestId('countdown')
    .evaluate((el) => el.getBoundingClientRect().bottom)
  const firstTileTop = await page
    .locator('[data-game]')
    .first()
    .evaluate((el) => el.getBoundingClientRect().top)
  expect(countdownBottom).toBeLessThan(firstTileTop)
})

// Eight big plays with texts of very different lengths.
const manyBigPlays = [
  [
    frame('snapshot', { games: games.map((g, i) => tile(g, i + 1)), slot: null }),
    ...Array.from({ length: 8 }, (_, i) =>
      frame('play', {
        g: games[i % 6],
        seq: 11 + i,
        t: 'single',
        imp: 2,
        txt:
          i % 2
            ? 'Short.'
            : 'A long, winding play that goes on and on, past the mound, around the bases and into the gap in right-center field!',
        s: state([i % 6, 0]),
      }),
    ),
  ],
]

for (const width of [1440, 390]) {
  test(`at ${width}px the ticker shows one row with no sideways scroll; More adds rows`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 })
    await mockLiveStream(page, manyBigPlays)
    await page.goto('/')
    const list = page.getByTestId('ticker-list')
    await expect(list.locator('li').first()).toBeVisible()
    const rows = () =>
      list.evaluate(
        (el) => new Set([...el.children].map((li) => li.getBoundingClientRect().top)).size,
      )
    expect(await list.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    expect(await rows()).toBe(1)
    const shown = await list.locator('li').count()
    await expect(page.getByTestId('more')).toHaveText(`More highlights (${8 - shown}) →`)
    // Every card in the row is the same height, whatever its text.
    const heights = await list.evaluate((el) => [...el.children].map((li) => li.clientHeight))
    expect(new Set(heights).size).toBe(1)

    await page.getByTestId('more').click()
    await expect(list.locator('li')).toHaveCount(8)
    expect(await rows()).toBeGreaterThan(1)
    expect(await list.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
  })
}

test('a game card is the same height whatever its latest play says', async ({ page }) => {
  // One column, so each card's height is its own: G1's line is short, G2's long.
  await page.setViewportSize({ width: 390, height: 900 })
  await mockLiveStream(page, [
    [
      frame('snapshot', {
        games: [
          { ...tile('G1', 1), lines: ['Ball one.'] },
          {
            ...tile('G2', 2),
            lines: [
              'A long, winding play that goes on and on, past the mound, around the bases, into the gap in right-center and all the way to the wall before anyone can reach it!',
            ],
          },
        ],
        slot: null,
      }),
    ],
  ])
  await page.goto('/')
  const height = (g: string) =>
    page.locator(`[data-game=${g}]`).evaluate((el) => el.getBoundingClientRect().height)
  await expect(page.locator('[data-game]')).toHaveCount(2)
  expect(await height('G1')).toBe(await height('G2'))
})

test('the mute toggle is for screen readers: hidden until it has keyboard focus', async ({
  page,
}) => {
  await mockLiveStream(page, manyBigPlays)
  await page.goto('/')
  const mute = page.getByRole('button', { name: 'Mute announcements' })
  await expect(mute).toHaveCount(1)
  expect(await mute.evaluate((el) => el.getBoundingClientRect().width)).toBeLessThanOrEqual(1)
  await mute.focus()
  expect(await mute.evaluate((el) => el.getBoundingClientRect().width)).toBeGreaterThan(40)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Unmute announcements' })).toBeFocused()
})

// Cut (clip-path) elements can't show their own focus outline: their
// unclipped wrapper draws it. Check it really is drawn.
const wrapperRing = (el: Element) => {
  const s = getComputedStyle(el.parentElement!)
  return `${s.outlineStyle} ${s.outlineWidth}`
}

test('keyboard focus on a cut card, a highlight or a nav item is drawn outside the cut', async ({
  page,
}) => {
  await mockLiveStream(page, manyBigPlays)
  await page.goto('/')
  const card = page.locator('[data-game=G1]')
  await card.focus()
  expect(await card.evaluate(wrapperRing)).toBe('solid 3px')
  const highlight = page.getByTestId('ticker-list').getByRole('link').first()
  await highlight.focus()
  expect(await highlight.evaluate(wrapperRing)).toBe('solid 3px')
  const nav = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Live' })
  await nav.focus()
  expect(await nav.evaluate(wrapperRing)).toBe('solid 3px')
  // A mouse click doesn't draw it (focus-visible only).
  await page.mouse.click(5, 300)
  expect(await card.evaluate(wrapperRing)).toMatch(/^none /)
})
