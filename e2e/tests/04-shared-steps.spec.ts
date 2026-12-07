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
  await expect(page.getByRole('heading', { name: 'No shared steps yet' })).toBeVisible()
  await page.getByRole('link', { name: 'New shared step' }).click()
  // The editor is a page of its own. A new shared step opens in edit mode.
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/new$/)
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
  // After the save, the page shows the shared step. Edit opens the fields again.
  await expect(page.getByRole('heading', { name: 'Sign in', exact: true })).toBeVisible()
  await expect(page.getByText('Version 1', { exact: true })).toBeVisible()
  await expect(page.getByText('Used in 0 cases')).toBeVisible()
  await expect(page.getByLabel('Step 1 action')).toHaveCount(0)
  await page.getByRole('tab', { name: 'Used in · 0' }).click()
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

  // The shared step lists the case that uses it, with its last run.
  await steps.getByRole('link', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/1$/)
  await page.getByRole('tab', { name: 'Used in · 1' }).click()
  const used = page.getByRole('table', { name: 'Cases that use this shared step' })
  await expect(used.getByRole('row', { name: /SHR-TC1 Pay with a saved card/ })).toContainText('Not run')
  // The list page has a row for each shared step.
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Shared steps' }).click()
  const row = page.getByRole('link', { name: /^SHR-S1\b/ })
  await expect(row).toContainText('Sign in')
  await expect(row).toContainText('2 steps')
  await expect(row).toContainText('1 case')
  await expect(row).toContainText('user')
  await row.click()

  // Change the shared step. The screen says how many cases change with it.
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await page.getByLabel('Step 1 action').fill('Open the new sign-in page.')
  await expect(page.getByText(/^Saving updates 1 case\. Runs that are already open keep version 1 until they close\.$/)).toBeVisible()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  // The message of the case save (the same text) can still be on the screen. The history proves this save.
  await expect(page.getByText('Saved as version 2').first()).toBeVisible()
  await expect(page.getByRole('tab', { name: 'History · 2' })).toBeVisible()

  // The case shows the new text, with no edit of the case.
  await page.getByRole('tab', { name: 'Used in · 1' }).click()
  await used.getByRole('link', { name: 'Pay with a saved card' }).click()
  await expect(page.getByText('Open the new sign-in page. → The form shows.')).toBeVisible()
  await expect(page.getByText('SHR-S1 · version 2')).toBeVisible()
  // The history of the case shows the change of the shared step, but it is not a version of the case.
  await page.getByRole('tab', { name: 'History · 2' }).click()
  const line = page.getByRole('listitem').filter({ hasText: 'Shared step SHR-S1 changed, and this case changed with it' })
  await expect(line).toContainText('Shared step · not a version')
  await line.getByRole('button').first().click()
  await expect(line).toContainText('Open the sign-in page.')
  await expect(line).toContainText('Open the new sign-in page.')
  await line.getByRole('link', { name: 'Open the history of SHR-S1' }).click()
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/1\?tab=history$/)
  await expect(page.getByRole('tab', { name: 'History · 2' })).toHaveAttribute('aria-selected', 'true')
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
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Delete', exact: true }).click()
  await expect(page.getByText('The shared step is deleted')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/SHD\/shared$/)
  await expect(page.getByRole('heading', { name: 'No shared steps yet' })).toBeVisible()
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

test('an edit of a shared step stays when another member saves a newer version', async ({ page }) => {
  await api.project('Shared Newer', 'SNV')
  const first = await api.call<T.SharedStep>('POST', '/projects/SNV/shared-steps', {
    folder_id: null,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  // The test moves the clock of the page later on, so it controls the clock from the start.
  await page.clock.install()
  await page.goto('/p/SNV/shared/1')
  await page.getByRole('button', { name: 'Edit' }).click()
  await page.getByLabel('Title').fill('My title')

  // Another member saves version 2. When the person comes back to the browser tab, testgem
  // gets it and offers to load it. It does not replace the text by itself.
  await api.call('PUT', '/projects/SNV/shared-steps/1', { base_version: first.version, title: 'Their title', owner_id: null, steps: first.steps, params: [] })
  await page.clock.fastForward(15_000)
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
  const notice = page.getByRole('alert').filter({ hasText: 'Another member saved version 2 of this shared step.' })
  await expect(notice).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('My title')
  // The notice is below the top bar, as on the page of a case.
  const bar = (await page.getByRole('navigation', { name: 'Breadcrumb' }).boundingBox())!
  expect((await notice.boundingBox())!.y).toBeGreaterThan(bar.y + bar.height)

  // A save on top of version 2 is refused, and the text stays.
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'This shared step has a newer version (v2).' })).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('My title')

  // The person loads the newer version.
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Load version 2' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Their title')
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('the history of a case says when the shared step changes did not load, and when a shared step is gone', async ({ page }) => {
  await api.project('Shared Gone', 'SGN')
  const shared = await api.call<T.SharedStep>('POST', '/projects/SGN/shared-steps', {
    folder_id: null,
    title: 'Accept the cookie banner',
    owner_id: null,
    steps: [{ action: 'Select Accept all.', expected: 'The banner closes.' }],
    params: [],
  })
  await api.newCase('SGN', 'Pay with a saved card', [], {
    steps: [
      { kind: 'shared', shared_number: shared.number },
      { kind: 'inline', action: 'Pay.', expected: 'The order is confirmed.' },
    ],
  })
  await api.call('PUT', '/projects/SGN/shared-steps/1', {
    base_version: shared.version,
    title: shared.title,
    owner_id: null,
    steps: [{ action: 'Select Accept all, then close the banner.', expected: 'The banner closes.' }],
    params: [],
  })
  await api.call('POST', '/projects/SGN/shared-steps/1/inline')

  // The changes of shared steps do not load: the list says it can miss some.
  await page.route('**/api/projects/SGN/cases/1/shared-changes', (route) => route.fulfill({ status: 500, json: { error: 'down' } }))
  await page.goto('/p/SGN/cases/1')
  await page.getByRole('tab', { name: /^History/ }).click()
  const panel = page.getByRole('tabpanel')
  await expect(panel.getByRole('alert')).toContainText('The changes of shared steps did not load, so this list can miss some.')
  await expect(panel.getByText('Shared step SGN-S1 changed')).toHaveCount(0)

  // "Try again" loads them. It only loads the list: it does not submit the form of the case
  // around it, so the case is not saved.
  let saves = 0
  page.on('request', (r) => {
    if (r.method() === 'PUT' && r.url().endsWith('/api/projects/SGN/cases/1')) saves++
  })
  await page.unroute('**/api/projects/SGN/cases/1/shared-changes')
  await panel.getByRole('button', { name: 'Try again' }).click()
  await expect(panel.getByRole('alert')).toHaveCount(0)

  // The shared step was converted back to steps, so its page does not open: the line has no link.
  await panel.getByRole('button', { name: /Shared step SGN-S1 changed/ }).click()
  await expect(panel.getByText('SGN-S1 was deleted or converted back to steps later, so it has no history to open.')).toBeVisible()
  await expect(panel.getByRole('link', { name: 'Open the history of SGN-S1' })).toHaveCount(0)
  expect(saves).toBe(0)
})

test('a failed move of a shared step puts its folder back', async ({ page }) => {
  await api.project('Shared Move', 'SMV')
  await api.call('POST', '/projects/SMV/folders', { name: 'Account', parent_id: null, kind: 'shared' })
  await api.call('POST', '/projects/SMV/shared-steps', {
    folder_id: null,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  await page.goto('/p/SMV/shared/1')
  await page.route('**/api/projects/SMV/shared-steps/1', (route) => (route.request().method() === 'PATCH' ? route.abort() : route.continue()))
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Account' }).click()
  await expect(page.getByText('The server does not answer. Check your connection.')).toBeVisible()
  // The menu and the path show the folder where the shared step still is.
  await expect(page.getByRole('combobox', { name: 'Folder' })).toHaveText('No folder')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Account' })).toHaveCount(0)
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
  const signIn = page.getByRole('link', { name: /^SHM-S1\b/ })
  const cart = page.getByRole('link', { name: /^SHM-S2\b/ })
  await folders.getByRole('button', { name: 'New folder' }).click()
  await page.getByRole('dialog').getByLabel('Folder name').fill('Account')
  await page.getByRole('dialog').getByRole('button', { name: 'Create folder' }).click()
  await signIn.click()
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Account' }).click()
  await expect(page.getByText('Moved')).toBeVisible()
  // The path above the shared step names its folder. The link opens the folder.
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Account' }).click()
  await expect(page).toHaveURL(/\/p\/SHM\/shared\?folder=\d+$/)
  await expect(signIn).toBeVisible()
  // The name and the description of the open folder show above its shared steps. Change them in place.
  const section = page.getByRole('region', { name: 'Account' })
  await section.getByRole('button', { name: 'Add a description' }).click()
  await section.getByLabel('Folder description').fill('Steps for the account pages.')
  await section.getByLabel('Folder description').press('Enter')
  await expect(section.getByRole('status')).toHaveText('Saved')
  await expect(section.getByRole('button', { name: /^Steps for the account pages\./ })).toBeVisible()
  await expect(section.getByRole('heading', { name: 'Account', exact: true })).toBeVisible()
  // The menu of a folder has no "Rename": the heading changes the name.
  await folders.getByRole('button', { name: 'Account', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Account' }).click()
  await expect(page.getByRole('menuitem', { name: 'Delete folder' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Rename' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(cart).toBeHidden()
  await folders.getByRole('button', { name: 'No folder' }).click()
  await expect(cart).toBeVisible()
  await expect(page.getByText('Steps for the account pages.')).toHaveCount(0)
  await expect(signIn).toBeHidden()
  await folders.getByRole('button', { name: 'All shared steps' }).click()
  // The search finds a shared step by its title.
  await page.getByLabel('Search shared steps').fill('cart')
  await expect(cart).toBeVisible()
  await expect(signIn).toBeHidden()
  await expect(page.getByText('1 shared step', { exact: true })).toBeVisible()
  await page.getByLabel('Search shared steps').fill('')

  // ---- A copy ----
  await signIn.click()
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Duplicate' }).click()
  await expect(page.getByText('Made the copy SHM-S3')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/SHM\/shared\/3$/)
  await expect(page.getByRole('heading', { name: 'Copy of Sign in' })).toBeVisible()
  await expect(page.getByText('Used in 0 cases')).toBeVisible()
  // "1 of 2": the copy is in the folder of the original. The arrows go through the folder.
  await expect(page.getByRole('navigation', { name: 'Shared steps of this folder' })).toContainText('2 of 2')
  await page.getByRole('link', { name: 'Previous shared step: SHM-S1' }).click()
  await expect(page).toHaveURL(/\/p\/SHM\/shared\/1$/)

  // ---- Compare and restore ----
  // Wait for the page of this shared step. Text that goes into the form of the copy is lost.
  await expect(page.getByRole('heading', { name: 'Sign in', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await page.getByLabel('Step 2 action').fill('Sign in with the saved password.')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.getByRole('tab', { name: 'History · 2' }).click()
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
  await expect(page.getByRole('list', { name: 'Versions' }).getByRole('listitem').first()).toContainText('Restored version 1')
  await page.getByRole('tab', { name: 'Steps' }).click()
  await expect(page.getByText('Sign in with the saved password.')).toHaveCount(0)
  await expect(page.getByText('Sign in.', { exact: true })).toBeVisible()

  // ---- Back to steps: the case gets the lines, with the default in place of the name ----
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Convert back to steps' }).click()
  await expect(page.getByText('Wrote the steps out in 1 case')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/SHM\/shared$/)
  await expect(page.getByRole('link', { name: /^SHM-S3\b/ })).toBeVisible()
  await expect(signIn).toBeHidden()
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
