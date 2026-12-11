import { expect, test } from '@playwright/test'

// E14.3: the production build served by the Go binary (or the image), not
// by Vite. Skipped unless PROD_URL is set; run it with
// `PROD_URL=http://localhost:8080 npm run test:e2e:prod`.
test.skip(!process.env.PROD_URL, 'set PROD_URL to a running server that embeds the app')

test('the app loads from the server, under its CSP, and the live stream sends a snapshot', async ({
  page,
}) => {
  const problems: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error') problems.push(m.text())
  })
  page.on('pageerror', (e) => problems.push(e.message))

  const res = await page.goto('/')
  expect(res?.headers()['content-security-policy']).toContain("default-src 'self'")
  await expect(page).toHaveTitle('Live · Diamond Accords')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Live')

  // The Live Board's own stream reaches the page: a snapshot arrives.
  const snapshot = await page.evaluate(
    () =>
      new Promise<string>((resolve, reject) => {
        const es = new EventSource('/api/v1/stream/live')
        es.addEventListener('snapshot', (e) => {
          es.close()
          resolve((e as MessageEvent).data)
        })
        es.onerror = () => reject(new Error('the stream failed'))
        setTimeout(() => reject(new Error('no snapshot in 10 s')), 10_000)
      }),
  )
  expect(JSON.parse(snapshot)).toBeTruthy()
  expect(problems).toEqual([]) // no CSP violations, no failed scripts
})

test('deep links return the app, missing files and API paths 404', async ({ page, request }) => {
  await page.goto('/schedule')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Schedule')
  await page.goto('/games/G1')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^(Game|Game not found)$/)

  expect((await request.get('/assets/nope.js')).status()).toBe(404)
  const api = await request.get('/api/v1/nope')
  expect(api.status()).toBe(404)
  expect((await api.json()).error.code).toBe('not_found')
})
