import { defineConfig, devices } from '@playwright/test'

// E14.3: the same browser against a running production server (PROD_URL),
// not the Vite dev server. See e2e/prod.spec.ts.
export default defineConfig({
  testDir: './e2e',
  testMatch: 'prod.spec.ts',
  reporter: process.env.CI ? 'github' : 'list',
  use: {
    baseURL: process.env.PROD_URL ?? 'http://localhost:8080',
    testIdAttribute: 'data-test',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
})
