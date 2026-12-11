import { expect } from '@playwright/test'

import { Api, type T, test } from './lib'

// The code map: a map tool sends which parts of the code each case covers
// (POST …/code-map). The Overview shows the share of the code with a case and
// the case gap; the tab "Code" of a case shows its parts. The marks of the sync
// (files changed on GitHub) are in the API tests of internal/server.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

const commit = 'a'.repeat(40)
const files: T.CodeMapFileIn[] = [
  { path: 'src/pay.ts', sha: 'b'.repeat(40) },
  { path: 'src/boot.ts', sha: 'c'.repeat(40) },
]

test('a sent map shows on the Overview and in the Code tab of a case', async ({ page }) => {
  await api.project('Code Map', 'CMP', { repo_url: 'https://github.com/acme/shop' })
  await api.newCase('CMP', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.newCase('CMP', 'Refund an order', [['Select Refund.', 'The refund is made.']])
  await api.newCase('CMP', 'Change the address', [['Open the address.', 'The form shows.']])

  // Before a map, the Overview says how to make one, and the tab says so too.
  await page.goto('/p/CMP')
  await expect(page.getByText('No code map yet.')).toBeVisible()
  await page.goto('/p/CMP/cases/1')
  await page.getByRole('tab', { name: 'Code' }).click()
  await expect(page.getByRole('heading', { name: 'This project has no code map yet' })).toBeVisible()
  await page.getByRole('link', { name: 'How to make a code map' }).click()
  await expect(page.getByRole('heading', { name: 'Code map: which code each case covers' })).toBeVisible()

  // The tool sends the list of files, then the parts of the files.
  const save = (body: Partial<T.CodeMapSave>) => api.call<T.CodeMapSaved>('POST', '/projects/CMP/code-map', { commit, tool: 'code-map 0.3', units: [], ...body })
  await save({ replace: 'list', files })
  await save({
    replace: 'files',
    files,
    units: [
      { file: 0, hash: 'h-pay', symbol: 'pay()', range: '10-29', cases: ['CMP-TC1'], decision: '', note: '' },
      { file: 0, hash: 'h-refund', symbol: 'refund()', range: '31-40', cases: ['@CMP-TC2'], decision: '', note: '' },
      { file: 0, hash: 'h-gift', symbol: 'giftCard()', range: '50-149', decision: '', note: 'Takes a gift card at checkout.' },
      { file: 1, hash: 'h-boot', symbol: 'boot()', range: '1-10', decision: 'library', note: '' },
    ],
  })

  // The Overview: 30 of the 130 lines of feature code have a case (the library code does not count).
  await page.goto('/p/CMP')
  const coverage = page.getByRole('region', { name: 'Code with a case' })
  await expect(coverage).toContainText('23%')
  await expect(coverage).toContainText('30 of 130 lines of the code map')
  await expect(coverage.getByRole('link', { name: '1 part of the code has no case' })).toBeVisible()

  const gap = page.getByRole('region', { name: 'Case gap' })
  const row = gap.getByRole('row', { name: /giftCard\(\)/ })
  await expect(row).toContainText('src/pay.ts')
  await expect(row).toContainText('Takes a gift card at checkout.')
  await expect(row.getByRole('link', { name: 'Lines 50–149 of src/pay.ts on GitHub' })).toHaveAttribute('href', `https://github.com/acme/shop/blob/${commit}/src/pay.ts#L50-L149`)
  await expect(gap).toContainText('Map of commit aaaaaaa')
  await expect(gap).toContainText('code-map 0.3')

  // "Cases with no code" opens in place, and its case opens the case.
  await gap.getByRole('button', { name: '1 case with no code' }).click()
  await gap.getByRole('link', { name: /CMP-TC3 Change the address/ }).click()
  await expect(page).toHaveURL(/\/p\/CMP\/cases\/3$/)
  await page.getByRole('tab', { name: 'Code' }).click()
  await expect(page.getByRole('heading', { name: 'No code is mapped to this case' })).toBeVisible()
  // Its link opens the Overview at the case gap.
  await page.getByRole('link', { name: 'Case gap of the project' }).click()
  await expect(page).toHaveURL(/\/p\/CMP#case-gap$/)
  await expect(page.getByRole('heading', { name: 'Case gap' })).toBeInViewport()

  // The tab of case 1 lists its part, with the lines on GitHub.
  await page.goto('/p/CMP/cases/1')
  await page.getByRole('tab', { name: 'Code' }).click()
  const tab = page.getByRole('tabpanel', { name: 'Code' })
  await expect(tab).toContainText('1 part · 20 lines')
  await expect(tab.getByRole('row', { name: /pay\(\)/ })).toBeVisible()
  await expect(tab.getByRole('link', { name: 'Lines 10–29 of src/pay.ts on GitHub' })).toBeVisible()
  await expect(tab.getByRole('row', { name: /refund\(\)/ })).toHaveCount(0)

  // A new version of the case marks its part: the tool must check the link again.
  const c = await api.call<T.Case>('GET', '/projects/CMP/cases/1')
  await api.call('PUT', '/projects/CMP/cases/1', {
    base_version: c.version,
    title: 'Pay with a saved card and 3-D Secure',
    preconditions: [],
    priority: 'medium',
    owner_id: null,
    tags: [],
    steps: [{ kind: 'inline', action: 'Select Pay now.', expected: 'The order is confirmed.' }],
    params: [],
    rows: [],
  })
  await page.reload()
  await page.getByRole('tab', { name: 'Code' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'The case changed after the map tool linked 1 part.' })).toBeVisible()
  await expect(page.getByRole('tabpanel', { name: 'Code' }).getByRole('row', { name: /pay\(\)/ })).toContainText('Case changed')
})
