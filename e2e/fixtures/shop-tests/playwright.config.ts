import { defineConfig } from '@playwright/test'

// A small Playwright project that stands in for the test repository of a team.
// The e2e test "06-playwright-results.spec.ts" runs it as a separate process, with
// the real reporter from the folder reporter/. Its tests use no browser, and
// some of them fail on purpose.
export default defineConfig({
  testDir: './tests',
  outputDir: './test-results',
  workers: 1,
  retries: 1,
  projects: [{ name: 'chromium' }],
  reporter: [['../../../reporter/index.js', {}]],
})
