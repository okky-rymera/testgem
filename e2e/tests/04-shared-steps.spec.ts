import { expect } from '@playwright/test'

import { Api, pageAs, png, type T, test } from './lib'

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
  // The picker opens with the first shared step highlighted, and shows its steps.
  await expect(picker.getByRole('option', { name: /SHR-S1.*Sign in.*2 steps/ })).toHaveAttribute('aria-selected', 'true')
  await expect(picker.getByRole('region', { name: 'Steps of SHR-S1' })).toContainText('Open the sign-in page.')
  await picker.getByRole('button', { name: 'Insert shared step' }).click()
  await expect(picker).toBeHidden()
  // The new row shows the title, the ID and the count of the lines, closed, with no version.
  const row2 = page.getByRole('group', { name: 'Step 2' })
  const toggle2 = row2.getByRole('button', { name: '2 steps of SHR-S1' })
  await expect(row2.getByRole('link', { name: 'Sign in' })).toBeVisible()
  await expect(row2).toContainText('SHR-S1')
  await expect(row2).not.toContainText('version')
  await expect(toggle2).toHaveAttribute('aria-expanded', 'false')
  await expect(row2.getByText('Open the sign-in page.')).toBeHidden()
  // The toggle opens the lines of the shared step before the save, and closes them again.
  await toggle2.click()
  await expect(toggle2).toHaveAttribute('aria-expanded', 'true')
  await expect(row2).toContainText('Open the sign-in page. → The form shows.')
  await toggle2.click()
  await expect(row2.getByText('Open the sign-in page.')).toBeHidden()
  // The handle of step 2 drags it above step 1.
  await page.getByRole('button', { name: 'Move step 2', exact: true }).dragTo(page.getByRole('group', { name: 'Step 1', exact: true }), { targetPosition: { x: 30, y: 4 } })
  await expect(page.getByRole('group', { name: 'Step 1', exact: true }).getByRole('link', { name: 'Sign in' })).toBeVisible()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  // The case shows the steps of the shared step, written out.
  const steps = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Steps', exact: true }) })
  await expect(steps.getByRole('link', { name: 'Sign in' })).toBeVisible()
  await expect(steps.getByText('Open the sign-in page.')).toBeHidden()
  await steps.getByRole('button', { name: '2 steps of SHR-S1' }).click()
  await expect(steps).toContainText('Open the sign-in page. → The form shows.')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Select Pay now.')

  // The shared step lists the case that uses it, with its last run.
  await steps.getByRole('link', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/p\/SHR\/shared\/1$/)
  await page.getByRole('tab', { name: 'Used in · 1' }).click()
  const used = page.getByRole('table', { name: 'Cases that use this shared step' })
  await expect(used.getByRole('row', { name: /SHR-TC1 Pay with a saved card/ })).toContainText('Not run')
  // A shared step that is not there: its message, and the title of the top bar leads back to the list (no gray bar).
  await page.goto('/p/SHR/shared/99')
  await expect(page.getByText('No such shared step.')).toBeVisible()
  // The list page has a row for each shared step.
  await page.getByRole('main').getByRole('link', { name: 'Shared steps' }).click()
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
  await page.getByRole('button', { name: '2 steps of SHR-S1' }).click()
  await expect(page.getByText('Open the new sign-in page. → The form shows.')).toBeVisible()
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

test('each shared step row opens on its own, also with the same shared step two times', async ({ page }) => {
  await api.project('Shared Rows', 'SRW')
  const shared = await api.call<T.SharedStep>('POST', '/projects/SRW/shared-steps', {
    title: 'Sign in',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  await api.newCase('SRW', 'Sign in two times', [], {
    steps: [
      { kind: 'shared', shared_number: shared.number },
      { kind: 'inline', action: 'Sign out.', expected: 'The sign-in page shows.' },
      { kind: 'shared', shared_number: shared.number },
    ],
  })
  await page.goto('/p/SRW/cases/1')
  const row = (n: number) => page.getByRole('group', { name: `Step ${n}` })
  const toggle = (n: number) => row(n).getByRole('button', { name: '1 step of SRW-S1' })

  // The closed toggle names a list that is in the page, hidden.
  const controls = await toggle(1).getAttribute('aria-controls')
  await expect(page.locator(`[id="${controls}"]`)).toBeHidden()
  await expect(page.locator(`[id="${controls}"]`)).toHaveCount(1)

  // Open the first copy only.
  await toggle(1).click()
  await expect(toggle(1)).toHaveAttribute('aria-expanded', 'true')
  await expect(page.locator(`[id="${controls}"]`)).toBeVisible()
  await expect(toggle(3)).toHaveAttribute('aria-expanded', 'false')

  // A move takes the open state with the step.
  await page.getByRole('button', { name: 'Move step 1', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Move down' }).click()
  await expect(toggle(1)).toHaveCount(0)
  await expect(toggle(2)).toHaveAttribute('aria-expanded', 'true')
  await expect(toggle(3)).toHaveAttribute('aria-expanded', 'false')

  // A delete of the open copy does not open the other copy.
  await page.getByRole('button', { name: 'Delete step 2' }).click()
  await expect(toggle(2)).toHaveAttribute('aria-expanded', 'false')
  await expect(row(2).getByText('Open the sign-in page.')).toBeHidden()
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
  await page.getByRole('button', { name: '1 step of SHT-S1' }).click()
  await expect(page.getByText('Open the sign-in page. → The form shows.')).toBeVisible()
  await page.getByLabel('Title').fill('A title that is not saved yet')

  // A move to a folder is saved at once. It loads the case again, and the typed title must stay.
  const moveTo = async (name: string) => {
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Move to folder' })
    await (name === 'No folder' ? dialog.getByRole('button', { name }) : dialog.getByRole('treeitem', { name })).click()
    await dialog.getByRole('button', { name: 'Move here' }).click()
    await expect(dialog).toHaveCount(0)
  }
  await moveTo('Checkout')
  await expect(page.getByText('Moved SHT-TC1 to Checkout')).toBeVisible()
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
  await moveTo('No folder')
  // The answer of the move holds the case with the new shared step version.
  expect(JSON.stringify(await (await moved).json())).toContain('Open the new sign-in page.')
  await expect(page.getByText('Moved SHT-TC1 out of its folder')).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('A title that is not saved yet')
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeEnabled()

  // The save keeps the typed title, and the case shows the new shared step text after it.
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('A title that is not saved yet')
  await page.getByRole('button', { name: '1 step of SHT-S1' }).click()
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
  const bar = (await page.getByRole('heading', { name: 'Shared steps', level: 1 }).boundingBox())!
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

test('Enter in the title of a shared step saves from each tab, with the checks of the save button', async ({ page }) => {
  await api.project('Shared Enter', 'SEN')
  const first = await api.call<T.SharedStep>('POST', '/projects/SEN/shared-steps', {
    folder_id: null,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  await api.newCase('SEN', 'Pay with a card', [['Pay.', 'The order is paid.']], { steps: [{ kind: 'shared', shared_number: first.number }] })
  let saves = 0
  page.on('request', (r) => {
    if (r.method() === 'PUT' && r.url().endsWith('/shared-steps/1')) saves++
  })
  const title = page.getByLabel('Title')
  const filter = page.getByLabel('Filter cases')

  // Enter in the filter of the cases is not a save: not in the read view, and not with a change in the title.
  await page.goto('/p/SEN/shared/1?tab=used')
  await filter.press('Enter')
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await page.getByRole('button', { name: 'See cases' }).click()
  // The save button is in the tab "Steps". With no change, or with no title, it is off, and Enter saves nothing.
  await title.press('Enter')
  await title.fill('')
  await title.press('Enter')
  await title.fill('Sign in with a password')
  await filter.press('Enter')
  await expect(filter).toBeVisible()
  expect(saves).toBe(0)

  await title.press('Enter')
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in with a password')
  expect(saves).toBe(1)

  // A refused save shows its message, also when it started in another tab.
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await title.fill('My title')
  await page.getByRole('tab', { name: 'History' }).click()
  let refused = 2
  await page.route('**/api/projects/SEN/shared-steps/1', (route) =>
    route.request().method() === 'PUT'
      ? route.fulfill({ status: 409, json: { error: `This shared step has a newer version (v${++refused}).` } })
      : route.fallback(),
  )
  await title.press('Enter')
  await expect(page.getByRole('alert').filter({ hasText: 'This shared step has a newer version (v3).' })).toBeVisible()
  await expect(title).toHaveValue('My title')

  // Enter right after a click on another tab: the router shows that tab a moment later, and the save must still
  // show its message in the tab "Steps". The click (a mouse press: Radix opens a tab on it) and the key are one task.
  await page.getByRole('tab', { name: 'History' }).click()
  await page.evaluate(() => {
    const used = Array.from(document.querySelectorAll('[role="tab"]')).find((t) => t.textContent?.startsWith('Used in'))!
    used.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 }))
    const field = document.querySelector('textarea[aria-label="Title"]')!
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }))
  })
  await expect(page.getByRole('alert').filter({ hasText: 'This shared step has a newer version (v4).' })).toBeVisible()
  await expect(page.getByRole('tab', { name: 'Steps' })).toHaveAttribute('aria-selected', 'true')
})

test('the lines of a shared step take a new order by their handles', async ({ page }) => {
  await api.project('Shared Order', 'SOR')
  await api.call('POST', '/projects/SOR/shared-steps', {
    folder_id: null,
    title: 'Sign in',
    owner_id: null,
    steps: [
      { action: 'Open the sign-in page.', expected: 'The form shows.' },
      { action: 'Type the email.', expected: 'The email shows.' },
      { action: 'Press Sign in.', expected: 'The home page shows.' },
    ],
    params: [],
  })
  await page.goto('/p/SOR/shared/1')
  // No handle before Edit.
  await expect(page.getByRole('button', { name: 'Move step 1', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  const action = (n: number) => page.getByLabel(`Step ${n} action`, { exact: true })

  // A drag of the handle of step 3 above step 1.
  await page.getByRole('button', { name: 'Move step 3', exact: true }).dragTo(page.getByRole('group', { name: 'Step 1', exact: true }), { targetPosition: { x: 30, y: 4 } })
  await expect(action(1)).toHaveValue('Press Sign in.')
  await expect(action(2)).toHaveValue('Open the sign-in page.')
  // The menu of a handle, with the focus on the handle at the new place.
  await page.getByRole('button', { name: 'Move step 2', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Move to bottom' }).click()
  await expect(action(3)).toHaveValue('Open the sign-in page.')
  await expect(page.getByRole('button', { name: 'Move step 3', exact: true })).toBeFocused()

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  const saved = await api.call<T.SharedStep>('GET', '/projects/SOR/shared-steps/1')
  expect(saved.steps.map((s) => s.action)).toEqual(['Press Sign in.', 'Type the email.', 'Open the sign-in page.'])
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

test('after a save, the page shows the saved version while the shared step loads again', async ({ page }) => {
  await api.project('Shared Reload', 'SRV')
  await api.call('POST', '/projects/SRV/shared-steps', { folder_id: null, title: 'Sign in', owner_id: null, steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }], params: [] })
  await page.goto('/p/SRV/shared/1')
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await page.getByLabel('Title').fill('Sign in with a password')
  // The shared step loads again after the save. Here that takes 3 s.
  await page.route('**/api/projects/SRV/shared-steps/1', async (route) => {
    if (route.request().method() === 'GET') await new Promise((r) => setTimeout(r, 3000))
    await route.fallback()
  })
  await page.getByLabel('Title').press('Enter')
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  // In that time the page shows version 2, read-only: not version 1 with the save button on.
  await expect(page.getByRole('tab', { name: /^History/ })).toHaveText('History · 2', { timeout: 1000 })
  await expect(page.getByRole('heading', { name: 'Sign in with a password' })).toBeVisible({ timeout: 1000 })
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible({ timeout: 1000 })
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
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  // The path above the shared step names its folder. The link opens the folder.
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Account' }).click()
  await expect(page).toHaveURL(/\/p\/SHM\/shared\?folder=\d+$/)
  await expect(signIn).toBeVisible()
  // The name and the description of the open folder show above its shared steps. Change them in place.
  const section = page.getByRole('region', { name: 'Account' })
  await section.getByRole('button', { name: 'Add a description' }).click()
  await section.getByLabel('Folder description').fill('**Steps** for the account pages.')
  await section.getByLabel('Folder description').press('Enter')
  await expect(section.getByRole('status')).toHaveText('Saved')
  // The description is Markdown, shown formatted.
  await expect(section.locator('header strong')).toHaveText('Steps')
  await expect(section.getByText('Steps for the account pages.')).toBeVisible()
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

test('the shared step picker searches, shows 25 more, and works inside the setup steps', async ({ page }) => {
  await api.project('Shared Picker', 'SPK')
  const folder = await api.call<T.Folder>('POST', '/projects/SPK/folders', { name: 'Accounts', kind: 'shared' })
  const shared = (title: string, steps: [string, string][], folder_id: number | null = null) =>
    api.call('POST', '/projects/SPK/shared-steps', { title, folder_id, steps: steps.map(([action, expected]) => ({ action, expected })), params: [] })
  await shared('Sign in as returning customer', [['Open the sign-in page.', 'The form shows.'], ['Enter the {password}.', 'The account page shows.']], folder.id)
  await shared('Reset the password', [['Open the reset page.', 'The form shows.']], folder.id)
  for (let i = 3; i <= 30; i++) await shared(`Check invoice ${i}`, [[`Open invoice ${i}.`, 'The lines show.']])
  await api.newCase('SPK', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], {
    preconditions: [{ text: 'The customer is signed in.', steps: [] }],
  })

  await page.goto('/p/SPK/cases/1')
  await page.getByRole('button', { name: '+ Insert shared steps' }).click()
  const picker = page.getByRole('dialog', { name: 'Insert shared steps' })
  const search = picker.getByRole('combobox', { name: 'Search shared steps' })
  await expect(search).toBeFocused()

  // 25 at a time, and "Show 25 more" adds the rest below.
  await expect(picker.getByRole('option', { name: /^SPK-S\d+/ })).toHaveCount(25)
  await picker.getByRole('option', { name: /25 of 30.*Show 25 more/ }).click()
  await expect(picker.getByRole('option', { name: /^SPK-S\d+/ })).toHaveCount(30)
  await expect(picker.getByRole('option', { name: /Show 25 more/ })).toHaveCount(0)

  // The search finds the title first, then the text of a step, with the step that matches.
  await search.fill('password')
  await expect(picker.getByRole('option')).toHaveCount(2)
  await expect(picker.getByRole('option').nth(0)).toContainText('SPK-S2')
  await expect(picker.getByRole('option').nth(1)).toContainText('Step 2: Enter the {password}.')
  // The arrow keys move the highlight while the focus stays in the search field.
  await search.press('ArrowDown')
  await expect(picker.getByRole('option').nth(1)).toHaveAttribute('aria-selected', 'true')
  await expect(picker.getByRole('region', { name: 'Steps of SPK-S1' })).toContainText('Enter the {password}.')
  await expect(search).toBeFocused()

  // A fast Enter does nothing until the new search answers: it never inserts a row of the old list.
  const late = (url: URL) => url.pathname.endsWith('/shared-steps/search') && url.searchParams.get('q') === 'invoice 9'
  await page.route(late, async (r) => {
    await new Promise((ok) => setTimeout(ok, 1500))
    await r.continue()
  })
  await search.fill('invoice 9')
  await search.press('Enter')
  await expect(picker.getByRole('button', { name: 'Insert shared step' })).toBeDisabled()
  await expect(picker.getByRole('option', { name: /SPK-S9.*Check invoice 9/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('group', { name: 'Step 2' })).toHaveCount(0)
  await page.unroute(late)
  // Esc clears the search first, and the picker stays.
  await search.press('Escape')
  await expect(search).toHaveValue('')
  await expect(picker).toBeVisible()
  await expect(search).toBeFocused()

  // No match in a folder: "Look in all folders" keeps the search.
  await picker.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Accounts', exact: true }).click()
  await search.fill('invoice 7')
  await expect(picker.getByText('No shared step in Accounts matches “invoice 7”.')).toBeVisible()
  await expect(picker.getByRole('button', { name: 'Insert shared step' })).toBeDisabled()
  await picker.getByRole('button', { name: 'Look in all folders' }).click()
  await expect(picker.getByRole('option', { name: /SPK-S7.*Check invoice 7/ })).toHaveAttribute('aria-selected', 'true')
  // Enter inserts the highlighted shared step.
  await search.press('Enter')
  await expect(picker).toBeHidden()
  await expect(page.getByRole('group', { name: 'Step 2' }).getByRole('link', { name: 'Check invoice 7' })).toBeVisible()

  // In the setup steps popup, the picker takes the place of the setup steps.
  await page.getByRole('button', { name: 'Add setup steps to “The customer is signed in.”' }).click()
  const setup = page.getByRole('dialog', { name: 'Setup steps' })
  await setup.getByLabel('Step 1 action').fill('Open the shop.')
  await setup.getByRole('button', { name: '+ Add step' }).click()
  // A screenshot of step 1 uploads while the picker shows.
  const held: (() => Promise<void>)[] = []
  await page.route('**/api/projects/SPK/step-images', async (route) => {
    const answer = await route.fetch()
    held.push(() => route.fulfill({ response: answer }))
  })
  const chooser = page.waitForEvent('filechooser')
  await setup.getByRole('button', { name: 'Add a screenshot to step 1' }).click()
  await (await chooser).setFiles({ name: 'shop.png', mimeType: 'image/png', buffer: png })
  await expect.poll(() => held.length).toBe(1)

  await setup.getByRole('button', { name: '+ Insert shared steps' }).click()
  const view = page.getByRole('dialog', { name: 'Insert shared steps' })
  const viewSearch = view.getByRole('combobox', { name: 'Search shared steps' })
  await expect(view).toContainText('Into the setup steps of “The customer is signed in”.')
  // The first Esc clears the search, the second one goes back.
  await viewSearch.fill('nothing like this')
  await page.keyboard.press('Escape')
  await expect(viewSearch).toHaveValue('')
  await expect(viewSearch).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(setup.getByRole('button', { name: '+ Insert shared steps' })).toBeFocused()
  await setup.getByRole('button', { name: '+ Insert shared steps' }).click()
  await viewSearch.fill('S1')
  await view.getByRole('option', { name: /SPK-S1.*Sign in as returning customer/ }).dblclick()
  // The shared step takes the place of the empty last setup step: the upload is for step 1, not for it.
  await expect(setup.getByRole('group', { name: 'Step 2' })).toContainText('SPK-S1')
  await expect(setup.getByRole('group', { name: 'Step 3' })).toHaveCount(0)
  await Promise.all(held.map((go) => go()))
  await page.unroute('**/api/projects/SPK/step-images')
  await expect(setup.getByRole('button', { name: 'Open the screenshot of step 1' })).toBeVisible()
  await setup.getByRole('button', { name: 'Done' }).click()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByRole('button', { name: '2 setup steps for “The customer is signed in.”' })).toBeVisible()
})

test('the shared step picker keeps its list when a reload fails, and marks the words as the server finds them', async ({ page }) => {
  await api.project('Shared Reload', 'SRL')
  await api.call('POST', '/projects/SRL/shared-steps', {
    title: 'Measure the box in m²',
    folder_id: null,
    steps: [{ action: 'Open the box page.', expected: 'The size shows.' }],
    params: [],
  })
  await api.newCase('SRL', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])

  // The test moves the clock of the page, so that the list gets old.
  await page.clock.install()
  await page.goto('/p/SRL/cases/1')
  await page.getByRole('button', { name: '+ Insert shared steps' }).click()
  const picker = page.getByRole('dialog', { name: 'Insert shared steps' })
  const option = picker.getByRole('option', { name: /SRL-S1/ })
  await expect(option).toHaveAttribute('aria-selected', 'true')

  // The server counts the digits 0 to 9 only, so "m²" searches "m". The marks follow the same rule.
  await picker.getByRole('combobox', { name: 'Search shared steps' }).fill('m²')
  await expect(option.locator('mark', { hasText: 'm' }).first()).toBeVisible()
  await expect(option.locator('mark', { hasText: '²' })).toHaveCount(0)

  // The window gets the focus again after the list got old, and each reload fails.
  let tries = 0
  await page.route(
    (url) => url.pathname.endsWith('/shared-steps/search'),
    (route) => {
      tries++
      return route.fulfill({ status: 500, json: { error: 'down' } })
    },
  )
  await page.clock.fastForward('00:30')
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
  await expect.poll(() => tries, { timeout: 10_000 }).toBe(3)
  await page.clock.fastForward('00:05')
  // The list and the steps stay, and the shared step can still be inserted.
  await expect(picker.getByText('The shared steps did not load')).toHaveCount(0)
  await expect(option).toBeVisible()
  await expect(picker.getByRole('region', { name: 'Steps of SRL-S1' })).toContainText('Open the box page.')
  await expect(picker.getByRole('button', { name: 'Insert shared step' })).toBeEnabled()

  // A new search that does not load shows the error: the old list does not stay.
  await picker.getByRole('combobox', { name: 'Search shared steps' }).fill('box')
  await expect(picker.getByText('The shared steps did not load. Check the connection and try again.')).toBeVisible({ timeout: 10_000 })
  await expect(option).toHaveCount(0)
  await expect(picker.getByRole('button', { name: 'Insert shared step' })).toBeDisabled()
})


test('a shared step is a precondition of a folder and of a case, and shows its current title', async ({ page }) => {
  await api.project('Shared Preconditions', 'SPC')
  const folder = await api.call<T.Folder>('POST', '/projects/SPC/folders', { name: 'Checkout', kind: 'case' })
  await api.call('POST', '/projects/SPC/shared-steps', {
    title: 'Sign in as returning customer',
    folder_id: null,
    steps: [
      { action: 'Open the sign-in page.', expected: 'The form shows.' },
      { action: 'Sign in.', expected: 'The account page shows.' },
    ],
    params: [],
  })
  await api.newCase('SPC', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { folder_id: folder.id })

  // A folder with no precondition: the link is in the heading, next to "Add a precondition".
  await page.goto(`/p/SPC/cases?folder=${folder.id}`)
  await page.getByRole('button', { name: 'Add a shared step' }).click()
  const picker = page.getByRole('dialog', { name: 'Add a shared step as a precondition' })
  await expect(picker).toContainText('The shared step becomes a new precondition of Checkout.')
  await picker.getByRole('button', { name: 'Add precondition' }).click()
  await expect(picker).toBeHidden()
  // The line is the shared step: its title is a link, then its ID and "2 steps", which opens its lines.
  const list = page.getByRole('list', { name: 'Preconditions of Checkout' })
  await expect(list.getByRole('link', { name: 'Sign in as returning customer' })).toBeVisible()
  // The link of the heading is gone: the focus goes to the one of the title.
  await expect(page.getByRole('button', { name: 'Add a shared step' })).toBeFocused()
  await expect(list).toContainText('SPC-S1')
  await expect(list.getByText('Open the sign-in page.')).toBeHidden()
  await list.getByRole('button', { name: '2 steps of SPC-S1' }).click()
  await expect(list.getByText('Open the sign-in page.')).toBeVisible()
  // The heading row is gone; the links are on the right of the title Preconditions now.
  await expect(page.getByRole('button', { name: 'Add a shared step' })).toHaveCount(1)

  // A failed add says so below the list, and the list stays as it was.
  await page.route(`**/api/projects/SPC/folders/${folder.id}`, (route) =>
    route.request().method() === 'PATCH' ? route.fulfill({ status: 422, json: { error: 'Use 50 preconditions or less.', field: 'preconditions' } }) : route.fallback(),
  )
  await page.getByRole('button', { name: 'Add a shared step' }).click()
  await picker.getByRole('button', { name: 'Add precondition' }).click()
  await expect(page.getByRole('alert')).toHaveText('The shared step was not added. Use 50 preconditions or less.')
  await expect(list.getByRole('link')).toHaveCount(1)
  await page.unroute(`**/api/projects/SPC/folders/${folder.id}`)

  // A case in the folder gets it in the folder line.
  await page.goto('/p/SPC/cases/1')
  await page.getByRole('button', { name: '1 from the folder Checkout' }).click()
  await expect(page.getByRole('list', { name: 'Preconditions from the folders' }).getByRole('link', { name: 'Sign in as returning customer' })).toBeVisible()
  // The case gets its own, with "Save case".
  await page.getByRole('button', { name: 'Add a shared step' }).click()
  await expect(picker).toContainText('The shared step becomes a new precondition of this case.')
  await picker.getByRole('combobox', { name: 'Search shared steps' }).press('Enter')
  const own = page.getByRole('list', { name: 'Preconditions of this case' })
  await expect(own.getByRole('link', { name: 'Sign in as returning customer' })).toBeVisible()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // A new title of the shared step shows at once, with no new version of the case.
  const x = await api.call<T.SharedStep>('GET', '/projects/SPC/shared-steps/1')
  await api.call('PUT', '/projects/SPC/shared-steps/1', { base_version: x.version, title: 'Sign in as a customer', owner_id: x.owner_id, steps: x.steps, params: x.params })
  await page.reload()
  await expect(own.getByRole('link', { name: 'Sign in as a customer' })).toBeVisible()
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  // The title opens the shared step.
  await own.getByRole('link', { name: 'Sign in as a customer' }).click()
  await expect(page).toHaveURL(/\/p\/SPC\/shared\/1$/)
})

test('two quick adds of shared steps to a folder each show "Saved" on their own line', async ({ page }) => {
  await api.project('Shared Precondition Adds', 'SPA')
  const folder = await api.call<T.Folder>('POST', '/projects/SPA/folders', { name: 'Checkout', kind: 'case' })
  for (const title of ['Accept the cookies', 'Sign in as returning customer'])
    await api.call('POST', '/projects/SPA/shared-steps', { title, folder_id: null, steps: [{ action: 'Open the shop.', expected: '' }], params: [] })
  await page.goto(`/p/SPA/cases?folder=${folder.id}`)
  // The first save waits until the second add is asked for.
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  let first = true
  await page.route(`**/api/projects/SPA/folders/${folder.id}`, async (route) => {
    if (route.request().method() === 'PATCH' && first) {
      first = false
      await held
    }
    await route.fallback()
  })
  const picker = page.getByRole('dialog', { name: 'Add a shared step as a precondition' })
  await page.getByRole('button', { name: 'Add a shared step' }).click()
  await picker.getByRole('option', { name: /SPA-S1/ }).dblclick()
  await page.getByRole('button', { name: 'Add a shared step' }).click()
  await picker.getByRole('option', { name: /SPA-S2/ }).dblclick()
  release()
  const list = page.getByRole('list', { name: 'Preconditions of Checkout' })
  const second = list.getByRole('listitem').filter({ has: page.getByRole('link', { name: 'Sign in as returning customer' }) })
  await expect(second.getByRole('status')).toHaveText('Saved')
  await expect(list.getByRole('link')).toHaveText(['Accept the cookies', 'Sign in as returning customer'])
})
