import fs from 'node:fs'

import { expect, test } from '@playwright/test'

// The project key comes from the e2e test that starts this process.
const KEY = process.env.TESTGEM_PROJECT

test('pays with a saved card', { tag: `@${KEY}-TC1` }, async () => {
  expect(1 + 1).toBe(2)
})

test('pays with a gift card', { tag: `@${KEY}-TC2` }, async ({}, testInfo) => {
  // A file for the failed test. The reporter must send it to testgem.
  const file = testInfo.outputPath('evidence.txt')
  fs.writeFileSync(file, 'The balance field is empty.')
  await testInfo.attach('evidence', { path: file, contentType: 'text/plain' })
  expect('balance: empty', 'the gift card balance must show').toBe('balance: 25.00')
})

test.describe('pays with a card', () => {
  // One test for each data row of the case: the tag holds the ID of the row.
  test('Visa', { tag: `@${KEY}-TC3-1` }, async () => {
    expect(true).toBe(true)
  })
  test('Mastercard', { tag: `@${KEY}-TC3-2` }, async () => {
    throw new Error('connect ECONNREFUSED 10.0.0.5:443')
  })
})

test('refunds an order', { tag: `@${KEY.toLowerCase()}-tc4` }, async ({}, testInfo) => {
  // Fails the first time and passes on the retry: a flaky test.
  expect(testInfo.retry).toBe(1)
})

test('shows the order history', async () => {
  // No tag: testgem lists it under "In code, no case".
  expect(true).toBe(true)
})
