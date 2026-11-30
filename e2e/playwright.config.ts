import { defineConfig, devices } from '@playwright/test'

const port = Number(process.env.E2E_PORT || 8788)
export const baseURL = `http://127.0.0.1:${port}`
export const adminState = '.auth/admin.json'

// The tests share one server, one database and one AI queue. They run one
// after the other, and each spec file uses its own project key.
export default defineConfig({
  testDir: './tests',
  outputDir: './test-results',
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    // Makes the first admin account in the browser and keeps the session.
    { name: 'setup', testMatch: /first-start\.setup\.ts/ },
    {
      name: 'chromium',
      dependencies: ['setup'],
      use: { ...devices['Desktop Chrome'], storageState: adminState },
    },
  ],
  webServer: [
    {
      command: 'node standins/server.mjs',
      port: Number(process.env.E2E_AI_PORT || 8790),
      reuseExistingServer: false,
    },
    {
      // Empties the test database, then starts bin/testgem. Build it first: make build.
      command: './scripts/serve.sh',
      url: `${baseURL}/api/session`,
      reuseExistingServer: false,
      timeout: 60_000,
      stdout: 'pipe',
    },
  ],
})
