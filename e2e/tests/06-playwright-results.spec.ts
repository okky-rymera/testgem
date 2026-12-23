import { execFile } from 'node:child_process'
import path from 'node:path'

import { expect, type Page } from '@playwright/test'

import { baseURL } from '../playwright.config'
import { Api, sendReport, type T, test } from './lib'

// API tokens, the Playwright reporter package (reporter/), and the Automation page.
//
// These tests start a second Playwright process on the small project in
// fixtures/shop-tests. That process uses the real reporter, which sends its
// results to the test server.

test.describe.configure({ mode: 'serial' })

const fixture = path.resolve(import.meta.dirname, '../fixtures/shop-tests')
const playwrightCli = path.resolve(import.meta.dirname, '../node_modules/@playwright/test/cli.js')

/** Runs the Playwright project of the fixture as CI does. Gives all that it printed. */
function runFixture(env: Record<string, string>, args: string[] = []): Promise<string> {
  return new Promise((resolve) => {
    execFile(
      process.execPath,
      [playwrightCli, 'test', ...args],
      {
        cwd: fixture,
        // A clean environment: nothing of this test process must reach the other one.
        env: { PATH: process.env.PATH ?? '', HOME: process.env.HOME ?? '', CI: '1', TESTGEM_URL: baseURL, TESTGEM_REPO_ROOT: fixture, ...env },
      },
      // Some tests of the fixture fail on purpose, so an exit code that is not 0 is normal.
      (_err, stdout, stderr) => resolve(stdout + stderr),
    )
  })
}

let api: Api
let token = ''
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

const runList = (page: Page) => page.getByRole('complementary', { name: 'Cases in this run' })
const openCase = (page: Page) => page.getByRole('region').getByRole('heading', { level: 2 })

/** The 4 cases that the tests of the fixture report for. */
async function fixtureCases(key: string) {
  await api.newCase(key, 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { tags: ['smoke'] })
  await api.newCase(key, 'Pay with a gift card', [['Enter the code.', 'The balance shows.']], { tags: ['smoke'] })
  await api.newCase(key, 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    tags: ['smoke'],
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { card: 'Visa' } },
      { row_key: '', values: { card: 'Mastercard' } },
    ],
  })
  await api.newCase(key, 'Refund an order', [['Select Refund.', 'The refund is made.']], { tags: ['smoke'] })
}

test('a member makes an API token, and testgem shows it one time only', async ({ page }) => {
  await page.goto('/settings')
  await expect(page.getByText('No tokens yet.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'New token' })).toBeDisabled()
  await page.getByLabel('Token name').fill('GitHub Actions')
  await page.getByRole('button', { name: 'New token' }).click()

  const fresh = page.getByRole('status').filter({ hasText: 'Copy the token now. testgem does not show it again.' })
  token = (await fresh.locator('code').innerText()).trim()
  expect(token).toMatch(/^tgm_/)

  const row = page.getByRole('listitem').filter({ hasText: 'GitHub Actions' })
  await expect(row).toContainText(`tgm_••••${token.slice(-4)}`)
  await expect(row).toContainText('not used yet')

  // After a reload the token is gone from the screen. Only its last characters stay.
  await page.reload()
  await expect(page.getByText(token)).toBeHidden()
  await expect(page.getByRole('listitem').filter({ hasText: 'GitHub Actions' })).toBeVisible()
})

test('the Automation page says how to connect Playwright before the first report', async ({ page }) => {
  await api.project('Playwright Shop', 'PW')
  await fixtureCases('PW')

  await page.goto('/p/PW/automation')
  await expect(page.getByRole('heading', { name: 'Connect Playwright' })).toBeVisible()
  await expect(page.getByText("reporter: [['list'], ['@testgem/playwright', { project: 'PW' }]],")).toBeVisible()
  await expect(page.getByText(`TESTGEM_URL=${baseURL}`)).toBeVisible()
  await expect(page.getByText("{ tag: '@PW-TC1' }")).toBeVisible()
  await expect(page.getByText('0% of the 4 test cases are automated.')).toBeVisible()
})

test('the reporter sends a CI run, and testgem shows its results on each case', async ({ page }) => {
  const out = await runFixture({ TESTGEM_TOKEN: token, TESTGEM_PROJECT: 'PW', TESTGEM_RUN_KEY: 'ci-job-1', TESTGEM_RUN_TYPE: 'smoke', TESTGEM_BRANCH: 'main', TESTGEM_COMMIT: '9c41e07' })
  // The reporter prints one line with the link to the run, and one line for the files.
  expect(out).toContain(`testgem: 4 cases updated in ${baseURL}/p/PW/runs/1 · 1 tests link no case, see why in ${baseURL}/p/PW/automation`)
  // Each try of a failed test has its own files (the file of the test, and the error notes of Playwright).
  expect(out).toMatch(/testgem: \d+ files of failed tests added/)

  // ---- The Automation page ----
  await page.goto('/p/PW/automation')
  await expect(page.getByRole('heading', { name: 'Playwright is connected' })).toBeVisible()
  await expect(page.getByText('100% of the 4 test cases are automated.')).toBeVisible()
  const unlinked = page.locator('section').filter({ has: page.getByRole('heading', { name: 'In code, no case' }) })
  await expect(unlinked.getByRole('listitem')).toHaveCount(1)
  await expect(unlinked.getByRole('listitem')).toContainText('checkout.spec.ts › shows the order history')
  await expect(unlinked.getByRole('listitem')).toContainText('tests/checkout.spec.ts:')
  const last = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Last report from CI' }) })
  await expect(last.getByRole('link')).toContainText('RUN-1')
  await expect(last.getByRole('link').getByTitle('The pass rule of the run is not met')).toHaveText('Failed')
  await last.getByRole('link').click()

  // ---- The run: it has the run type from its name, and it closed by itself ----
  await expect(page).toHaveURL(/\/p\/PW\/runs\/1$/)
  await expect(page.getByText('Playwright CI')).toBeVisible()
  await expect(page.getByText('Smoke', { exact: true })).toBeVisible()
  await expect(page.getByText('2 passed', { exact: true })).toBeVisible()
  await expect(page.getByText('2 failed', { exact: true })).toBeVisible()
  await expect(page.getByText(/The pass rule is not met\. 50% passed\./)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Reopen run' })).toBeVisible()
  // The report: pass rate by browser, the flaky test, the slowest tests.
  const browsers = page.locator('section').filter({ has: page.getByRole('heading', { name: 'By browser' }) })
  await expect(browsers).toContainText('chromium')
  await expect(browsers).toContainText('3 of 5 passed')
  await expect(browsers).toContainText('1 test passed only after a retry (flaky).')
  await expect(page.getByRole('heading', { name: 'Slowest tests' })).toBeVisible()

  // ---- A failed case: the test, its error, its file ----
  await page.getByRole('tab', { name: 'All · 4' }).click()
  await runList(page).getByRole('button', { name: /Pay with a gift card/ }).click()
  await expect(openCase(page)).toHaveText('Pay with a gift card')
  const tests = page.locator('div').filter({ has: page.getByRole('heading', { name: 'Playwright tests' }) }).last()
  await expect(tests).toContainText('checkout.spec.ts › pays with a gift card')
  await expect(tests).toContainText('tests/checkout.spec.ts:')
  await expect(tests).toContainText('the gift card balance must show')
  await expect(tests).toContainText('1 retry')
  await expect(page.getByRole('heading', { name: /Screenshots and files · \d+/ })).toBeVisible()
  const evidence = page.getByRole('listitem').filter({ hasText: 'evidence.txt' }).first()
  await expect(evidence).toBeVisible()
  // The file opens from the server.
  const href = await evidence.getByRole('link', { name: 'File · download' }).getAttribute('href')
  const file = await page.request.get(href!)
  expect(await file.text()).toBe('The balance field is empty.')

  // ---- A case with data rows: each row has the result of its own test ----
  await runList(page).getByRole('button', { name: /Pay with a card/ }).click()
  const rows = page.getByRole('tablist', { name: 'Data rows' })
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toContainText('Passed')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toContainText('Failed')
  // Each tab shows the ID of its row: the tag of its test.
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toContainText('PW-TC3-1')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toContainText('PW-TC3-2')
  await rows.getByRole('tab', { name: /Row 2/ }).click()
  await expect(page.getByText('connect ECONNREFUSED 10.0.0.5:443')).toBeVisible()

  // ---- The flaky test: passed, with a mark ----
  await expect(runList(page).getByRole('button', { name: /Refund an order/ })).toContainText('Playwright · flaky')
  await runList(page).getByRole('button', { name: /Refund an order/ }).click()
  await expect(page.locator('div').filter({ has: page.getByRole('heading', { name: 'Playwright tests' }) }).last()).toContainText('Flaky')

  // ---- The case list: the cases are automated now, and one is flaky ----
  await page.goto('/p/PW/cases')
  for (const n of [1, 2, 3, 4]) await expect(page.getByRole('link', { name: new RegExp(`^PW-TC${n}\\b`) })).toContainText('Automated')
  // The search page has a filter for the flaky cases, with its count.
  await page.goto('/p/PW/search')
  const flaky = page.getByRole('group', { name: 'Status' }).getByRole('checkbox', { name: /^Flaky/ })
  await flaky.click()
  await expect(page.getByRole('group', { name: 'Status' }).locator('label', { hasText: 'Flaky' })).toContainText('1')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/PW-TC4/])

  // The Automation tab of the case shows the test file that reports for it, also before testgem read its code.
  await page.goto('/p/PW/cases/1?tab=code')
  await expect(page.getByRole('region', { name: 'Check of the test' })).toContainText('tests/checkout.spec.ts:')

  // The token shows that it was used.
  await page.goto('/settings')
  await expect(page.getByRole('listitem').filter({ hasText: 'GitHub Actions' })).toContainText(/used (just now|\d+ \w+ ago)/)
})

test('the shards of one CI job go in one run, and the run closes when the last shard reports', async ({ page }) => {
  await api.project('Playwright Shards', 'SHRD')
  await fixtureCases('SHRD')
  const env = { TESTGEM_TOKEN: token, TESTGEM_PROJECT: 'SHRD', TESTGEM_RUN_KEY: 'ci-job-2' }

  const first = await runFixture(env, ['--shard=1/2'])
  expect(first).toContain(`${baseURL}/p/SHRD/runs/1`)
  await page.goto('/p/SHRD/runs/1')
  // One shard is still missing, so the run is open.
  await expect(page.getByText('In progress')).toBeVisible()
  await expect(page.getByText('Playwright CI')).toBeVisible()

  const second = await runFixture(env, ['--shard=2/2'])
  // The second shard goes in the same run.
  expect(second).toContain(`${baseURL}/p/SHRD/runs/1`)
  await page.reload()
  await expect(page.getByText(/The pass rule is not met\./)).toBeVisible()
  await expect(page.getByText('2 passed', { exact: true })).toBeVisible()
  await expect(page.getByText('2 failed', { exact: true })).toBeVisible()
  await expect(page.getByText('0 to do', { exact: true })).toBeVisible()

  const runs = await api.call<T.RunSummary[]>('GET', '/projects/SHRD/runs?status=all')
  expect(runs).toHaveLength(1)
})

test('a Playwright result in an open CI run offers no step screenshots of a person', async ({ page }) => {
  await api.project('Playwright Shots', 'PWSH')
  await api.newCase('PWSH', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  // One shard of two: the run stays open, so a person could still mark the steps.
  const receipt = await sendReport('PWSH', token, [{ title: 'pay', tags: ['@PWSH-TC1'], status: 'failed', error: 'The order is not confirmed.' }], {
    shard_total: 2,
  })

  await page.goto(`/p/PWSH/runs/${receipt.run}`)
  await expect(page.getByText('In progress')).toBeVisible()
  const step = page.getByRole('group', { name: 'Step 1' })
  await expect(step.getByRole('button', { name: 'Mark step 1 passed' })).toBeVisible()
  await expect(step.getByRole('button', { name: 'Add screenshots of what you saw at step 1' })).toBeHidden()
})

test('the reporter does not send results from a developer machine', async () => {
  await api.project('Playwright Local', 'LOC')
  await fixtureCases('LOC')
  // No CI variable and no run key: this is a run on a developer machine.
  const out = await runFixture({ CI: '', TESTGEM_TOKEN: token, TESTGEM_PROJECT: 'LOC' })
  expect(out).not.toContain('testgem:')
  const runs = await api.call<T.RunSummary[]>('GET', '/projects/LOC/runs?status=all')
  expect(runs).toHaveLength(0)
})

test('a tag with the old key of a project still reports for its case', async ({ page }) => {
  await api.project('Playwright Old Key', 'OLDT')
  await api.newCase('OLDT', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.call('PATCH', '/projects/OLDT', { key: 'NEWT' })

  // The tests in the repository still have the tag with the old key.
  const receipt = await sendReport('NEWT', token, [{ title: 'checkout.spec.ts › pays with a saved card', tags: ['@OLDT-TC1'], status: 'passed' }])
  expect(receipt.linked).toBe(1)
  expect(receipt.unlinked).toBe(0)

  await page.goto(`/p/NEWT/runs/${receipt.run}`)
  await expect(page.getByText('1 passed', { exact: true })).toBeVisible()
  await expect(openCase(page)).toHaveText('Pay with a saved card')
  await page.goto('/p/NEWT/cases')
  await expect(page.getByRole('link', { name: /^NEWT-TC1\b/ })).toContainText('Automated')
})

test('a row tag reports for the row with its ID after a move, and a tag in an old form shows why it links nothing', async ({ page }) => {
  await api.project('Playwright Row IDs', 'ROWT')
  await api.newCase('ROWT', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { card: 'Visa' } },
      { row_key: '', values: { card: 'Amex' } },
    ],
  })
  // Amex goes first. Visa keeps its ID ROWT-TC1-1.
  const c = await api.call<T.Case>('GET', '/projects/ROWT/cases/1')
  await api.call('PUT', '/projects/ROWT/cases/1', {
    base_version: c.version,
    title: c.title,
    preconditions: [],
    priority: c.priority,
    owner_id: c.owner_id,
    tags: c.tags,
    steps: [{ kind: 'inline', action: 'Pay with {card}.', expected: 'The order is confirmed.' }],
    params: c.params,
    rows: [c.rows[1], c.rows[0]],
  })

  const receipt = await sendReport('ROWT', token, [
    { title: 'pays with Visa', tags: ['@ROWT-TC1-1'], status: 'passed', file: 'tests/pay.spec.ts', line: 3 },
    { title: 'pays the old way', tags: ['@ROWT-TC1:2'], status: 'passed', file: 'tests/pay.spec.ts', line: 9 },
    { title: 'pays with a gone card', tags: ['@ROWT-TC1-9'], status: 'passed', file: 'tests/pay.spec.ts', line: 15 },
  ])
  expect(receipt.unlinked).toBe(2)

  // The run: the result is on Visa (row 2 now, ID ROWT-TC1-1), not on the row at place 1. Amex (ROWT-TC1-2) has
  // no test, so the CI run leaves it out, and says so.
  const run = await api.call<T.Run>('GET', `/projects/ROWT/runs/${receipt.run}`)
  expect(run.items[0].results.map((r) => `${r.row_number}:${r.status}`)).toEqual(['1:passed'])
  expect(run.items[0].left_out_rows).toEqual([2])
  await page.goto(`/p/ROWT/runs/${receipt.run}`)
  await expect(page.getByRole('note')).toContainText('1 row has no test, so it is not in this run: ROWT-TC1-2.')

  // The case editor shows the ID of each row, and a click copies it. A new row has no ID until the save.
  await page.goto('/p/ROWT/cases/1')
  await expect(page.getByRole('button', { name: 'Copy ID ROWT-TC1-2' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Copy ID ROWT-TC1-1' })).toBeVisible()
  await page.getByRole('button', { name: '+ Add row' }).click()
  await expect(page.getByRole('row').last()).toContainText('New')
  await page.getByLabel('Row 3 card').fill('Diners')
  await page.getByRole('button', { name: 'Save as version 3' }).click()
  await expect(page.getByText('Saved as version 3')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Copy ID ROWT-TC1-3' })).toBeVisible()

  // The Automation page says why the two tags link nothing.
  await page.goto('/p/ROWT/automation')
  const unlinked = page.locator('section').filter({ has: page.getByRole('heading', { name: 'In code, no case' }) })
  await expect(unlinked.getByRole('listitem').filter({ hasText: 'pays the old way' })).toContainText(
    'Old tag form @ROWT-TC1:2. Write @ROWT-TC1-1, the ID of the row at place 2 now.',
  )
  await expect(unlinked.getByRole('listitem').filter({ hasText: 'pays with a gone card' })).toContainText(
    'The tag @ROWT-TC1-9 names a data row that ROWT-TC1 does not have.',
  )
})

test('a revoked token stops to work, and the test run of the team still ends normally', async ({ page }) => {
  await page.goto('/settings')
  const row = page.getByRole('listitem').filter({ hasText: 'GitHub Actions' })
  page.once('dialog', (d) => d.accept())
  await row.getByRole('button', { name: 'Revoke' }).click()
  await expect(page.getByText('No tokens yet.')).toBeVisible()

  const out = await runFixture({ TESTGEM_TOKEN: token, TESTGEM_PROJECT: 'PW', TESTGEM_RUN_KEY: 'ci-job-3' })
  expect(out).toContain('testgem: the results were not saved (401): The API token is not valid.')
  // No new run was made.
  const runs = await api.call<T.RunSummary[]>('GET', '/projects/PW/runs?status=all')
  expect(runs).toHaveLength(1)
})

test('the Automation page lists the CI pipelines, and a flaky case goes into quarantine', async ({ page }) => {
  await api.project('Quarantine', 'QUAR')
  await api.newCase('QUAR', 'Stable case', [['Do it.', 'It works.']])
  await api.newCase('QUAR', 'Flaky case', [['Do it.', 'It works sometimes.']])
  const token = await api.token('quarantine')
  const report = (flaky: 'passed' | 'failed') =>
    sendReport('QUAR', token, [
      { title: 'stable', tags: ['@QUAR-TC1'], status: 'passed' },
      { title: 'flaky', tags: ['@QUAR-TC2'], status: flaky, error: flaky === 'failed' ? 'Timeout 5000ms exceeded.' : '' },
    ])
  // The result of case 2 changes 3 times: the case is flaky.
  for (const status of ['failed', 'passed', 'failed', 'passed'] as const) await report(status)

  await page.goto('/p/QUAR/automation')
  const pipelines = page.getByRole('list', { name: 'CI pipelines' })
  await expect(pipelines.getByRole('listitem')).toHaveCount(1)
  await expect(pipelines.getByRole('listitem')).toContainText('No run type')
  await expect(pipelines.getByRole('listitem')).toContainText('main')
  await expect(pipelines.getByRole('listitem')).toContainText('Passing')
  await expect(pipelines.getByRole('listitem')).toContainText('4 runs in 7 days')

  const policy = page.getByRole('region', { name: 'Flaky tests and quarantine' })
  await expect(policy).toContainText('Flaky cases now1')
  await expect(policy).toContainText('In quarantine: 0')

  // A run with the flaky failure does not meet its rule.
  await report('failed')
  await page.goto('/p/QUAR/runs/5')
  await expect(page.getByText('The pass rule is not met.')).toBeVisible()

  // A lead or an admin puts the case in quarantine, from the case.
  await page.goto('/p/QUAR/cases/2')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Put in quarantine' }).click()
  await expect(page.getByText('In quarantine: the case does not count for the pass rule')).toBeVisible()
  await expect(page.getByText('Quarantined', { exact: true })).toBeVisible()
  // The case list shows it, and the search page has a filter for it.
  await page.goto('/p/QUAR/cases')
  await expect(page.getByRole('link', { name: /^QUAR-TC2/ })).toContainText('Quarantined')
  await page.goto('/p/QUAR/search')
  await page.getByRole('group', { name: 'Status' }).getByRole('button', { name: 'Show 3 more' }).click()
  await page.getByRole('group', { name: 'Status' }).getByRole('checkbox', { name: /^Quarantined/ }).click()
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/QUAR-TC2.*Quarantined/])

  // The next run still shows the failure, and meets its rule.
  await report('failed')
  await page.goto('/p/QUAR/runs/6')
  await expect(page.getByText('The pass rule is met.')).toBeVisible()
  await expect(page.getByText('1 case is in quarantine and does not count.')).toBeVisible()
  await expect(page.getByText('1 failed', { exact: true })).toBeVisible()

  // The Automation page lists the case, and takes it out again.
  await page.goto('/p/QUAR/automation')
  const inQuarantine = policy.getByRole('list', { name: 'Cases in quarantine' })
  await expect(inQuarantine.getByRole('listitem')).toContainText('QUAR-TC2 Flaky case')
  await inQuarantine.getByRole('button', { name: 'Take QUAR-TC2 out of quarantine' }).click()
  await expect(page.getByText('QUAR-TC2 counts again')).toBeVisible()
  await expect(policy).toContainText('In quarantine: 0')

  // Automatic: with the switch on, the next run that closes puts the flaky case back.
  const auto = policy.getByRole('switch', { name: 'Put flaky cases in quarantine automatically' })
  await expect(auto).toHaveAttribute('aria-checked', 'false')
  await auto.click()
  await expect(auto).toHaveAttribute('aria-checked', 'true')
  // The switch moves at once; the report waits until the server saved it.
  await expect(policy.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await report('passed')
  await page.reload()
  await expect(inQuarantine.getByRole('listitem')).toContainText('Flaky in its last 10 runs (automatic)')

  for (const t of await api.call<{ id: number; name: string }[]>('GET', '/tokens')) if (t.name === 'quarantine') await api.call('DELETE', `/tokens/${t.id}`)
})
