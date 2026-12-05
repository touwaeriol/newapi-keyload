import { defineConfig, devices } from '@playwright/test'

import { fakeSiteKey, fakeSitePort } from './tests/helpers'

// End-to-end tests against a real KeyDispatch (backend + embedded frontend).
// By default Playwright starts tools/e2eserver: embedded PostgreSQL with a fresh database and
// the binary built by `make build`. Set E2E_BASE_URL to test an already running instance
// instead (its initial admin must match E2E_ADMIN_USERNAME / E2E_ADMIN_PASSWORD).
const port = Number(process.env.E2E_PORT ?? 3399)
// a fake remote new-api site (tools/fakesite) that sites in the push tests point to
const fakeSiteServer = {
  command: `go build -o e2e/.bin/fakesite ./tools/fakesite && exec ./e2e/.bin/fakesite -type newapi -addr 127.0.0.1:${fakeSitePort} -api-key ${fakeSiteKey} -user-id 1`,
  cwd: '..',
  url: `http://127.0.0.1:${fakeSitePort}/api/status`,
  timeout: 120_000,
  reuseExistingServer: false,
  stdout: 'pipe' as const,
  stderr: 'pipe' as const,
}
const externalBaseURL = process.env.E2E_BASE_URL
const baseURL = externalBaseURL ?? `http://127.0.0.1:${port}`

export default defineConfig({
  testDir: './tests',
  // tests share one database and create accounts: run them one after another
  workers: 1,
  fullyParallel: false,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  retries: process.env.CI ? 1 : 0,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  use: {
    baseURL,
    locale: 'en-US',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: externalBaseURL
    ? [fakeSiteServer]
    : [fakeSiteServer, {
        // build first and exec, so the SIGTERM below reaches e2eserver itself, which then stops
        // keydispatch and the embedded PostgreSQL (SIGKILL would leave postgres running)
        command: `go build -o e2e/.bin/e2eserver ./tools/e2eserver && exec ./e2e/.bin/e2eserver -bin ./keydispatch -addr 127.0.0.1:${port}`,
        cwd: '..',
        url: `${baseURL}/api/status`,
        timeout: 180_000,
        reuseExistingServer: false,
        stdout: 'pipe',
        stderr: 'pipe',
        gracefulShutdown: { signal: 'SIGTERM', timeout: 15_000 },
      }],
})
