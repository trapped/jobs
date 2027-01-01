import { defineConfig } from '@playwright/test'
const port = process.env['JOBS_TEST_PORT'] ?? '8773'
const baseURL = 'http://127.0.0.1:' + port
const db = process.env['JOBS_TEST_DATABASE_URL'] ?? ''
if (!db || !new URL(db).pathname.endsWith('_test')) throw Error('Use a disposable *_test database')
export default defineConfig({
  testDir: './tests',
  workers: 1,
  timeout: 90000,
  expect: { timeout: 15000 },
  use: { baseURL, actionTimeout: 15000, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  projects: [
    { name: 'desktop', use: { browserName: 'chromium', viewport: { width: 1440, height: 940 } } },
    {
      name: 'mobile',
      use: {
        browserName: 'webkit',
        navigationTimeout: 25000,
        viewport: { width: 390, height: 844 },
        hasTouch: true,
        isMobile: true,
      },
    },
  ],
  webServer: {
    command:
      process.env['JOBS_TEST_COMPILED'] === '1'
        ? 'JOBS_BROWSER_FIXTURE=1 ./tmp/browser-seed -test.run=^TestBrowserSeed$ && ./tmp/browser-jobs'
        : 'JOBS_BROWSER_FIXTURE=1 go test -count=1 -run ^TestBrowserSeed$ ./internal/app && go run ./cmd/jobs',
    url: baseURL + '/healthz',
    env: {
      PORT: port,
      BASE_URL: baseURL,
      DATABASE_URL: db,
      BIFROST_URL: '',
      BIFROST_API_KEY: '',
      BIFROST_CA: '',
      JOBS_AI_MODEL: '',
      DECISIONS: 'off',
      JOBS_MCP_HOST: '',
      JOBS_MCP_API_KEY: '',
      JOBS_CATALOG_DIR: '',
      DIST_DIR: 'dist',
      BIND: '127.0.0.1',
      JOBS_BROWSERLESS_URL: '',
      JOBS_BROWSERLESS_TOKEN: '',
      SEARXNG_URL: '',
      JOBS_CRAWL: 'false',
    },
    timeout: 300000,
  },
})
