import { expect, test } from '@playwright/test'

import { Api, pageAs, type T } from './lib'

// Shared steps: steps that many cases use.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

test('a shared step is written one time, used in a case, and a change reaches the case', async ({ page }) => {
  await api.project('Shared Steps', 'SHR')
  await api.newCase('SHR', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])

  await page.goto('/p/SHR/shared')
  await expect(page.getByText('No shared steps yet.')).toBeVisible()
  await page.getByRole('link', { name: 'New shared step' }).click()
  await page.getByLabel('Title').fill('Sign in')
  await page.getByLabel('Step 1 action').fill('Open the sign-in page.')
  await page.getByLabel('Step 1 expected result').fill('The form shows.')
  await page.getByRole('button', { name: '+ Add step' }).click()
  await page.getByLabel('Step 2 action').fill('Sign in as {user}.')
  await page.getByLabel('Step 2 expected result').fill('The home page shows.')
  // A {name} in a step becomes a parameter, with a default value.
  await page.getByLabel('Default for user').fill('a customer')
  await page.getByRole('button', { name: 'Create shared step' }).click()
  await expect(page.getByText('Created SHR-S1')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/1$/)
  await expect(page.getByText(/Version 1 · saved .* used in 0 cases/)).toBeVisible()
  await expect(page.getByText('No test case uses this shared step yet.')).toBeVisible()

  // Put the shared step in the case.
  await page.goto('/p/SHR/cases/1')
  await page.getByRole('button', { name: '+ Insert shared steps' }).click()
  const picker = page.getByRole('dialog', { name: 'Insert shared steps' })
  await picker.getByRole('button', { name: /SHR-S1.*Sign in.*2 steps/ }).click()
  await page.getByRole('button', { name: 'Move step 2 up' }).click()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  // The case shows the steps of the shared step, written out.
  const steps = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Steps', exact: true }) })
  await expect(steps.getByRole('link', { name: 'Sign in' })).toBeVisible()
  await expect(steps).toContainText('SHR-S1 · version 1')
  await expect(steps).toContainText('Open the sign-in page. → The form shows.')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Select Pay now.')

  // The shared step lists the case that uses it.
  await steps.getByRole('link', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/1$/)
  await expect(page.getByRole('heading', { name: 'Used in · 1' })).toBeVisible()
  await expect(page.getByRole('link', { name: /SHR-1.*Pay with a saved card/ })).toBeVisible()
  await expect(page.getByRole('complementary', { name: 'Shared steps' }).getByRole('link', { name: /Sign in/ })).toContainText('SHR-S1 · 2 steps · used in 1 case')

  // Change the shared step. The screen says how many cases change with it.
  await page.getByLabel('Step 1 action').fill('Open the new sign-in page.')
  await expect(page.getByText('Saving updates 1 case.')).toBeVisible()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  // The message of the case save (the same text) can still be on the screen. The history proves this save.
  await expect(page.getByText('Saved as version 2').first()).toBeVisible()
  await expect(page.getByRole('heading', { name: 'History · 2' })).toBeVisible()

  // The case shows the new text, with no edit of the case.
  await page.getByRole('link', { name: /SHR-1.*Pay with a saved card/ }).click()
  await expect(page.getByText('Open the new sign-in page. → The form shows.')).toBeVisible()
  await expect(page.getByText('SHR-S1 · version 2')).toBeVisible()
})

test('a shared step needs a title and one step, and can be deleted', async ({ page }) => {
  await api.project('Shared Delete', 'SHD')

  await page.goto('/p/SHD/shared/new')
  await expect(page.getByRole('button', { name: 'Create shared step' })).toBeDisabled()
  // The only step cannot be deleted.
  await expect(page.getByRole('button', { name: 'Delete step 1' })).toBeDisabled()
  await page.getByLabel('Title').fill('Open the cart')
  await page.getByLabel('Step 1 action').fill('Select the cart icon.')
  await page.getByRole('button', { name: 'Create shared step' }).click()
  await expect(page.getByText('Created SHD-S1')).toBeVisible()

  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByText('The shared step is deleted')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/SHD\/shared$/)
  await expect(page.getByText('No shared steps yet.')).toBeVisible()
})

test('a change to a shared step does not erase the text that a person types in a case', async ({ page }) => {
  await api.project('Shared Typing', 'SHT')
  const shared = await api.call<T.SharedStep>('POST', '/projects/SHT/shared-steps', {
    title: 'Sign in',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  await api.newCase('SHT', 'Pay with a saved card', [], {
    steps: [
      { kind: 'shared', shared_number: shared.number },
      { kind: 'inline', action: 'Select Pay now.', expected: 'The order is confirmed.' },
    ],
  })
  await api.call('POST', '/projects/SHT/folders', { name: 'Checkout', parent_id: null, kind: 'case' })

  await page.goto('/p/SHT/cases/1')
  await expect(page.getByText('Open the sign-in page. → The form shows.')).toBeVisible()
  await page.getByLabel('Title').fill('A title that is not saved yet')

  // A move to a folder is saved at once. It loads the case again, and the typed title must stay.
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Checkout' }).click()
  await expect(page.getByText('Moved')).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('A title that is not saved yet')

  // Another member changes the shared step. Then the case loads again (a second move).
  await api.call('PUT', `/projects/SHT/shared-steps/${shared.number}`, {
    base_version: shared.version,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Open the new sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  const moved = page.waitForResponse((r) => r.url().endsWith('/api/projects/SHT/cases/1') && r.request().method() === 'PATCH')
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'No folder' }).click()
  // The answer of the move holds the case with the new shared step version.
  expect(JSON.stringify(await (await moved).json())).toContain('Open the new sign-in page.')
  await expect(page.getByRole('combobox', { name: 'Folder' })).toHaveText('No folder')
  await expect(page.getByLabel('Title')).toHaveValue('A title that is not saved yet')
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeEnabled()

  // The save keeps the typed title, and the case shows the new shared step text after it.
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('A title that is not saved yet')
  await expect(page.getByText('Open the new sign-in page. → The form shows.')).toBeVisible()
})

test('shared steps have folders, copies and old versions, and a lead converts one back to steps', async ({ page }) => {
  await api.project('Shared More', 'SHM')
  await api.call('POST', '/projects/SHM/shared-steps', {
    folder_id: null,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Open {base_url}/login.', expected: 'The form shows.' }, { action: 'Sign in.', expected: 'The home page shows.' }],
    params: [{ key: 'base_url', type: 'text', options: [], default: 'https://staging.acme.dev' }],
  })
  await api.call('POST', '/projects/SHM/shared-steps', { folder_id: null, title: 'Empty the cart', owner_id: null, steps: [{ action: 'Remove all items.', expected: '' }], params: [] })
  await api.call('POST', '/projects/SHM/cases', {
    title: 'Pay after sign-in',
    steps: [
      { kind: 'shared', shared_number: 1, action: '', expected: '' },
      { kind: 'inline', action: 'Pay.', expected: 'The order is confirmed.' },
    ],
  })

  // ---- Folders ----
  await page.goto('/p/SHM/shared')
  const folders = page.getByRole('complementary', { name: 'Folders of shared steps' })
  const list = page.getByRole('complementary', { name: 'Shared steps', exact: true })
  await folders.getByRole('button', { name: 'New folder' }).click()
  await page.getByRole('dialog').getByLabel('Folder name').fill('Account')
  await page.getByRole('dialog').getByRole('button', { name: 'Create folder' }).click()
  await list.getByRole('link', { name: /Sign in/ }).click()
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Account' }).click()
  await expect(page.getByText('Moved')).toBeVisible()
  await folders.getByRole('button', { name: 'Account', exact: true }).click()
  await expect(list.getByRole('link', { name: /Sign in/ })).toBeVisible()
  await expect(list.getByRole('link', { name: /Empty the cart/ })).toBeHidden()
  await folders.getByRole('button', { name: 'No folder' }).click()
  await expect(list.getByRole('link', { name: /Empty the cart/ })).toBeVisible()
  await expect(list.getByRole('link', { name: /Sign in/ })).toBeHidden()
  await folders.getByRole('button', { name: 'All shared steps' }).click()
  // The search finds a shared step by its title.
  await list.getByLabel('Search shared steps').fill('cart')
  await expect(list.getByRole('link', { name: /Empty the cart/ })).toBeVisible()
  await expect(list.getByRole('link', { name: /Sign in/ })).toBeHidden()
  await list.getByLabel('Search shared steps').fill('')

  // ---- A copy ----
  await list.getByRole('link', { name: /Sign in/ }).click()
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Duplicate' }).click()
  await expect(page.getByText('Made the copy SHM-S3')).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('Copy of Sign in')
  await expect(page.getByText(/used in 0 cases/).first()).toBeVisible()

  // ---- Compare and restore ----
  await list.getByRole('link', { name: /^Sign in/ }).click()
  // Wait for the form of this shared step. Text that goes into the form of the copy is lost.
  await expect(page.getByLabel('Title')).toHaveValue('Sign in')
  await page.getByLabel('Step 2 action').fill('Sign in with the saved password.')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.getByRole('button', { name: 'Compare version 1 with the current version' }).click()
  const compare = page.getByRole('dialog', { name: 'Version 1 and version 2' })
  await expect(compare.getByRole('row', { name: 'Step 1, the same' })).toContainText('Open {base_url}/login.')
  const changed = compare.getByRole('row', { name: 'Step 2, changed' })
  await expect(changed).toContainText('Sign in.')
  await expect(changed).toContainText('Sign in with the saved password.')
  await compare.getByRole('button', { name: 'Close' }).first().click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Restore version 1' }).click()
  await expect(page.getByText('Restored as version 3')).toBeVisible()
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Sign in.')
  await expect(page.getByRole('list', { name: 'Versions' }).getByRole('listitem').first()).toContainText('Restored version 1')

  // ---- Back to steps: the case gets the lines, with the default in place of the name ----
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Convert back to steps' }).click()
  await expect(page.getByText('Wrote the steps out in 1 case')).toBeVisible()
  await expect(list.getByRole('link', { name: /^Sign in/ })).toBeHidden()
  await page.goto('/p/SHM/cases/1')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Open https://staging.acme.dev/login.')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Sign in.')
  await expect(page.getByLabel('Step 3 action')).toHaveValue('Pay.')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
})

test('a tester cannot convert a shared step back to steps', async ({ browser }) => {
  await api.project('Shared Roles', 'SHROL')
  await api.call('POST', '/projects/SHROL/shared-steps', { folder_id: null, title: 'Sign in', owner_id: null, steps: [{ action: 'Sign in.', expected: '' }], params: [] })
  await api.member('Tia Shared', 'tia.shared@example.test', 'tester', 'tester pass 123')
  const page = await pageAs(browser, 'tia.shared@example.test', 'tester pass 123')
  await page.goto('/p/SHROL/shared/1')
  await page.getByRole('button', { name: 'More actions' }).click()
  await expect(page.getByRole('menuitem', { name: 'Duplicate' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Convert back to steps' })).toBeHidden()
  await page.context().close()
})
