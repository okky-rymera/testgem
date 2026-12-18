import { expect, type Locator, type Page } from '@playwright/test'

import { Api, mainMenu, pageAs, png, type T, test } from './lib'

// Test cases: the editor, versions, test data, folders, search and filters.
// Each test makes its own project, so the tests do not depend on each other.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

/** The row of a case in the case list. */
const caseRow = (page: Page, id: string) => page.getByRole('link', { name: new RegExp(`^${id}\\b`) })

test('a member writes a case with steps, and the case list shows it', async ({ page }) => {
  await api.project('Write Cases', 'WRT')

  await page.goto('/p/WRT/cases')
  await page.getByRole('link', { name: 'Write the first case' }).click()

  // A case needs a title.
  await expect(page.getByRole('button', { name: 'Create case' })).toBeDisabled()
  await page.getByLabel('Title').fill('Pay with a saved card')

  await page.getByLabel('Priority').click()
  await page.getByRole('option', { name: 'High' }).click()
  await page.getByLabel('Owner').click()
  await page.getByRole('option', { name: 'Maya Admin' }).click()
  await page.getByLabel('Tags').fill('Smoke')
  await page.getByLabel('Tags').press('Enter')
  await page.getByLabel('Tags').fill('checkout,')
  await page.getByLabel('Tags').press('Enter')
  // A precondition is one line. Enter keeps it; its setup steps open in a popup.
  await page.getByRole('button', { name: 'Add a precondition' }).click()
  await page.getByLabel('New precondition').fill('The customer is signed in with one saved card.')
  await page.getByLabel('New precondition').press('Enter')
  await page.getByRole('button', { name: 'Add setup steps to “The customer is signed in with one saved card.”' }).click()
  const setup = page.getByRole('dialog', { name: 'Setup steps' })
  await setup.getByLabel('Step 1 action').fill('Sign in and add the test card.')
  await setup.getByRole('button', { name: 'Done' }).click()
  await expect(setup).toBeHidden()

  await page.getByLabel('Step 1 action').fill('Open the cart and select Checkout.')
  await page.getByLabel('Step 1 expected result').fill('The payment page shows.')
  await page.getByRole('button', { name: '+ Add step' }).click()
  await page.getByLabel('Step 2 action').fill('Select Pay now.')
  await page.getByLabel('Step 2 expected result').fill('The order is confirmed.')

  await page.getByRole('button', { name: 'Create case' }).click()
  await expect(page.getByText('Created WRT-TC1')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/WRT\/cases\/1$/)
  await expect(page.getByText(/Version 1 · saved/)).toBeVisible()
  // A saved case has no changes, so there is nothing to save.
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeDisabled()

  // The values are still there after a reload.
  await page.reload()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card')
  await expect(page.getByLabel('Priority')).toHaveText('High')
  await expect(page.getByLabel('Owner')).toHaveText('Maya Admin')
  const preconditions = page.getByRole('list', { name: 'Preconditions of this case' })
  await expect(preconditions.getByRole('listitem')).toHaveCount(1)
  await expect(preconditions).toContainText('The customer is signed in with one saved card.')
  await preconditions.getByRole('button', { name: '1 setup step for “The customer is signed in with one saved card.”' }).click()
  await expect(page.getByRole('dialog', { name: 'Setup steps' }).getByLabel('Step 1 action')).toHaveValue('Sign in and add the test card.')
  await page.keyboard.press('Escape')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Select Pay now.')
  await expect(page.getByRole('button', { name: 'Remove tag smoke' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove tag checkout' })).toBeVisible()

  await mainMenu(page).getByRole('link', { name: /Test cases/ }).click()
  const row = caseRow(page, 'WRT-TC1')
  await expect(row).toContainText('Pay with a saved card')
  await expect(row).toContainText('Manual')
  await expect(row).toContainText('High')
  await expect(row).toContainText('smoke')
  await expect(row).toContainText('Not run yet')
  await expect(row).toContainText('Maya Admin')
  await expect(mainMenu(page).getByRole('link', { name: /Test cases/ })).toContainText('1')
})

test('steps can be moved and deleted', async ({ page }) => {
  await api.project('Step Order', 'STP')
  await api.newCase('STP', 'Three steps', [
    ['First', 'One'],
    ['Second', 'Two'],
    ['Third', 'Three'],
  ])

  await page.goto('/p/STP/cases/1')
  const handle = (n: number) => page.getByRole('button', { name: `Move step ${n}`, exact: true })
  // A drag of the handle of step 3 to the top half of step 1 puts it first.
  await handle(3).dragTo(page.getByRole('group', { name: 'Step 1', exact: true }), { targetPosition: { x: 30, y: 4 } })
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Third')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('First')
  // A click on a handle opens its menu: the way with no drag. The first step cannot go up.
  await handle(1).click()
  await expect(page.getByRole('menuitem', { name: 'Move up' })).toBeDisabled()
  await expect(page.getByRole('menuitem', { name: 'Move to top' })).toBeDisabled()
  await page.getByRole('menuitem', { name: 'Move down' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('First')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Third')
  // The focus stays on the handle of the moved step, at its new place.
  await expect(handle(2)).toBeFocused()
  await page.getByRole('button', { name: 'Delete step 1' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Third')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Second')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  await page.reload()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Third')
  await expect(page.getByLabel('Step 2 expected result')).toHaveValue('Two')
  await expect(page.getByLabel('Step 3 action')).toBeHidden()
  // One step has nothing to move: no handle.
  await page.getByRole('button', { name: 'Delete step 2' }).click()
  await expect(handle(1)).toHaveCount(0)
})

test('each save makes a version, and a restore adds a new version', async ({ page }) => {
  await api.project('Versions', 'VER')
  await api.newCase('VER', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])

  await page.goto('/p/VER/cases/1')
  await page.getByLabel('Title').fill('Pay with a saved Visa card')
  await page.getByLabel('Step 1 expected result').fill('The order is confirmed and an email is sent.')

  // "Discard changes" goes back to the saved content.
  await page.getByRole('button', { name: 'Discard changes' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card')
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeDisabled()

  await page.getByLabel('Title').fill('Pay with a saved Visa card')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()

  await page.getByRole('tab', { name: 'History · 2' }).click()
  const v2 = page.getByRole('button', { name: /^v2/ })
  const v1 = page.getByRole('button', { name: /^v1/ })
  await expect(v2).toContainText('Current')
  await expect(v2).toContainText('Maya Admin')

  // A version shows what changed.
  await v2.click()
  const history = page.getByRole('tabpanel')
  await expect(history).toContainText('Pay with a saved card')
  await expect(history).toContainText('Pay with a saved Visa card')
  // The current version has no restore button.
  await expect(page.getByRole('button', { name: 'Restore this version' })).toBeHidden()

  await v1.click()
  await expect(history).toContainText('The first version of the case.')
  // The History tab is inside the form of the case: its buttons must not also submit the form
  // (a submit saves the changes that the person did not save yet). Count the saves of the case.
  let saves = 0
  page.on('request', (r) => {
    if (r.method() === 'PUT' && r.url().endsWith('/api/projects/VER/cases/1')) saves++
  })
  await page.getByRole('button', { name: 'Restore this version' }).click()
  const confirm = page.getByRole('alertdialog', { name: 'Restore v1?' })
  await expect(confirm).toContainText('This adds v3 with the content of v1.')
  await confirm.getByRole('button', { name: 'Restore as v3' }).click()
  await expect(page.getByText('Restored as v3')).toBeVisible()
  expect(saves).toBe(0)

  await expect(page.getByRole('tab', { name: 'History · 3' })).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card')
  await expect(page.getByText(/Version 3 · saved/)).toBeVisible()
  // The versions between them stay in the history.
  await page.getByRole('tab', { name: 'History · 3' }).click()
  await expect(page.getByRole('button', { name: /^v3/ })).toContainText('Current')
  await expect(page.getByRole('button', { name: /^v2/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /^v1/ })).toBeVisible()
})

test('a step gets a screenshot of the expected screen, and the history shows it', async ({ page }) => {
  await api.project('Step Shots', 'SHOT')
  await api.newCase('SHOT', 'Pay with a saved card', [
    ['Open the cart.', 'The cart shows 2 items.'],
    ['Select Pay now.', 'The order is confirmed.'],
  ])

  await page.goto('/p/SHOT/cases/1')
  const save = page.getByRole('button', { name: 'Save as version 2' })
  // Each step without a screenshot has the add button.
  await expect(page.getByRole('button', { name: 'Add a screenshot to step 2' })).toBeVisible()

  // A file that is not a picture is refused on the row of the step.
  let chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Add a screenshot to step 2' }).click()
  await (await chooser).setFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('not a picture') })
  await expect(page.getByRole('group', { name: 'Step 2' })).toContainText('Step 2: use a PNG, JPEG, GIF or WebP picture.')
  await expect(save).toBeDisabled()

  chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Add a screenshot to step 1' }).click()
  await (await chooser).setFiles({ name: 'cart.png', mimeType: 'image/png', buffer: png })
  const open = page.getByRole('button', { name: 'Open the screenshot of step 1' })
  await expect(open).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add a screenshot to step 1' })).toBeHidden()
  await save.click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // The screenshot stays after a reload, and opens at full size from the server.
  await page.reload()
  await open.click()
  const dialog = page.getByRole('dialog', { name: 'Step 1 · screenshot' })
  await expect(dialog).toContainText('Open the cart.')
  const picture = dialog.getByRole('img', { name: 'Screenshot cart.png' })
  await expect.poll(() => picture.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(1)

  // Remove offers Undo. After the Undo the case has no change to save.
  await dialog.getByRole('button', { name: 'Remove' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Add a screenshot to step 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save as version 3' })).toBeEnabled()
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(open).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save as version 3' })).toBeDisabled()

  // The history names the screenshot, and opens it.
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await page.getByRole('button', { name: /^v2/ }).click()
  const history = page.getByRole('tabpanel')
  await expect(history).toContainText('Step 1 · screenshot')
  await expect(history).toContainText('Added')
  await expect(history).toContainText('cart.png')
  await history.getByRole('button', { name: 'Open the screenshot of Step 1 · screenshot' }).click()
  await expect(page.getByRole('dialog').getByRole('img', { name: 'After: cart.png' })).toBeVisible()
})

test('two screenshots that finish their upload at the same time both stay, and Discard waits for an upload', async ({ page }) => {
  await api.project('Step Shots Race', 'SHRC')
  await api.newCase('SHRC', 'Pay with a saved card', [
    ['Open the cart.', 'The cart shows 2 items.'],
    ['Select Pay now.', 'The order is confirmed.'],
  ])
  await page.goto('/p/SHRC/cases/1')
  await page.getByLabel('Title').fill('Pay with a saved Visa card')

  // Hold each upload, then give both answers in the same moment.
  const held: (() => Promise<void>)[] = []
  await page.route('**/api/projects/SHRC/step-images', async (route) => {
    const answer = await route.fetch()
    held.push(() => route.fulfill({ response: answer }))
  })
  for (const n of [1, 2]) {
    const chooser = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: `Add a screenshot to step ${n}` }).click()
    await (await chooser).setFiles({ name: `step-${n}.png`, mimeType: 'image/png', buffer: png })
  }
  await expect.poll(() => held.length).toBe(2)
  // While a picture uploads, Discard and Save wait: the picture goes to the step with its number.
  await expect(page.getByRole('button', { name: 'Discard changes' })).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeDisabled()
  await Promise.all(held.map((go) => go()))

  await expect(page.getByRole('button', { name: 'Open the screenshot of step 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Open the screenshot of step 2' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Discard changes' })).toBeEnabled()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Open the screenshot of step 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Open the screenshot of step 2' })).toBeVisible()
})

test('a save on top of a newer version of another member is refused', async ({ page }) => {
  await api.project('Conflict', 'CNF')
  const first = await api.newCase('CNF', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])

  // The test moves the clock of the page later on, so it controls the clock from the start.
  await page.clock.install()
  await page.goto('/p/CNF/cases/1')
  await page.getByLabel('Title').fill('My title')

  // Another member saves version 2 in the meantime.
  await api.call('PUT', '/projects/CNF/cases/1', {
    base_version: first.version,
    title: 'Their title',
    preconditions: [],
    priority: 'medium',
    owner_id: null,
    tags: [],
    steps: [{ kind: 'inline', action: 'Select Pay now.', expected: 'The order is confirmed.' }],
    params: [],
    rows: [],
  })

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByRole('alert')).toHaveText('This case has a newer version (v2). Reload the case, then make your change again.')
  // The text of the person is still in the editor. Nothing is lost.
  await expect(page.getByLabel('Title')).toHaveValue('My title')

  // When the person comes back to the browser tab some seconds later, testgem
  // gets the newer version and offers to load it. It does not replace the text by itself.
  await page.clock.fastForward(15_000)
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
  const notice = page.getByRole('alert').filter({ hasText: 'Another member saved version 2 of this case.' })
  await expect(notice).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('My title')
  // The notice is below the top bar, as on the page of a shared step.
  const bar = (await page.getByRole('heading', { name: 'Test cases', level: 1 }).boundingBox())!
  expect((await notice.boundingBox())!.y).toBeGreaterThan(bar.y + bar.height)

  // The person loads the newer version.
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Load version 2' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('Their title')
})

test('testgem asks before a person leaves with changes that are not saved', async ({ page }) => {
  await api.project('Leave Guard', 'LEAV')
  await api.newCase('LEAV', 'Pay with a saved card')

  await page.goto('/p/LEAV/cases/1')
  await page.getByLabel('Title').fill('Changed title')

  // "Cancel" keeps the person on the page, with the changes.
  let question = ''
  page.once('dialog', (d) => {
    question = d.message()
    void d.dismiss()
  })
  await mainMenu(page).getByRole('link', { name: 'Runs' }).click()
  await expect.poll(() => question).toContain('You have changes that are not saved.')
  await expect(page).toHaveURL(/\/cases\/1$/)
  await expect(page.getByLabel('Title')).toHaveValue('Changed title')

  // "OK" leaves the page.
  page.once('dialog', (d) => d.accept())
  await mainMenu(page).getByRole('link', { name: 'Runs' }).click()
  await expect(page).toHaveURL(/\/p\/LEAV\/runs$/)
})

test('test data: parameters, rows, and a secret value that a viewer cannot read', async ({ page, browser }) => {
  await api.project('Test Data', 'DATA')
  await api.newCase('DATA', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']])
  await api.member('Dana Viewer', 'dana@example.test', 'viewer', 'viewer pass 1')

  await page.goto('/p/DATA/cases/1')
  await expect(page.getByText('No test data. The case runs one time.')).toBeVisible()

  // The step uses {card}, and no column has that name. testgem offers to make it.
  await page.getByRole('button', { name: '{card} · Create parameter' }).click()
  let dialog = page.getByRole('dialog', { name: 'Add parameter' })
  await expect(dialog.getByLabel('Parameter name')).toHaveValue('card')
  await dialog.getByLabel('Type').click()
  await page.getByRole('option', { name: 'List' }).click()
  // A list needs one option or more.
  await expect(dialog.getByRole('button', { name: 'Add parameter' })).toBeDisabled()
  await dialog.getByLabel('Options').fill('Visa, Mastercard')
  await dialog.getByRole('button', { name: 'Add parameter' }).click()

  // A second parameter with the same name is refused.
  await page.getByRole('button', { name: 'Add parameter' }).click()
  dialog = page.getByRole('dialog', { name: 'Add parameter' })
  await dialog.getByLabel('Parameter name').fill('Card')
  await expect(dialog.getByRole('alert')).toHaveText('The parameter "card" exists already.')
  // A name with a space becomes a key with "_".
  await dialog.getByLabel('Parameter name').fill('Card PIN')
  await expect(dialog.getByText('{card_pin}')).toBeVisible()
  await dialog.getByLabel('Type').click()
  await page.getByRole('option', { name: 'Secret' }).click()
  await dialog.getByRole('button', { name: 'Add parameter' }).click()

  // No step uses {card_pin}, and the screen says so.
  const pinHeader = page.getByRole('columnheader', { name: /card_pin/ })
  await expect(pinHeader).toContainText('secret')
  await expect(pinHeader).toContainText('not used')
  await expect(page.getByRole('columnheader', { name: /\bcard\b/ }).first()).not.toContainText('not used')

  await page.getByRole('button', { name: '+ Add row' }).click()
  await page.getByRole('button', { name: '+ Add row' }).click()
  await page.getByRole('combobox', { name: 'Row 1 card', exact: true }).click()
  await page.getByRole('option', { name: 'Visa' }).click()
  await page.getByLabel('Row 1 card_pin').fill('1111')
  await page.getByRole('combobox', { name: 'Row 2 card', exact: true }).click()
  await page.getByRole('option', { name: 'Mastercard' }).click()
  await page.getByLabel('Row 2 card_pin').fill('2222')
  // A secret value is typed in a password field.
  await expect(page.getByLabel('Row 1 card_pin')).toHaveAttribute('type', 'password')
  await expect(page.getByText('2 parameters · 2 rows · the case runs once per row')).toBeVisible()

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByText('Data-driven · 2 rows')).toBeVisible()

  // A member who can write gets the real value back.
  await page.reload()
  await expect(page.getByLabel('Row 2 card_pin')).toHaveValue('2222')
  await expect(page.getByRole('combobox', { name: 'Row 2 card', exact: true })).toHaveText('Mastercard')

  // The history never shows the secret value.
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await page.getByRole('button', { name: /^v2/ }).click()
  await expect(page.getByRole('tabpanel')).toContainText('card_pin')
  await expect(page.getByRole('tabpanel')).not.toContainText('1111')
  await expect(page.getByRole('tabpanel')).not.toContainText('2222')

  // A viewer gets a mask in place of the secret value, also in the data from the server.
  const viewer = await pageAs(browser, 'dana@example.test', 'viewer pass 1')
  const answer = viewer.waitForResponse((r) => r.url().endsWith('/api/projects/DATA/cases/1'))
  await viewer.goto('/p/DATA/cases/1')
  const body = await (await answer).text()
  expect(body).not.toContain('1111')
  expect(body).not.toContain('2222')
  await expect(viewer.getByLabel('Row 1 card_pin')).toHaveValue('•••')
  await expect(viewer.getByLabel('Row 1 card_pin')).toBeDisabled()
  await expect(viewer.getByRole('combobox', { name: 'Row 1 card', exact: true })).toHaveText('Visa')
  await viewer.context().close()

  // Delete a row and a parameter.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await page.getByRole('button', { name: 'Delete row 1' }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Options for card_pin' }).click()
  await page.getByRole('menuitem', { name: 'Delete parameter' }).click()
  await expect(page.getByText('1 parameter · 1 row · the case runs once per row')).toBeVisible()
  await page.getByRole('button', { name: 'Save as version 3' }).click()
  await expect(page.getByText('Saved as version 3')).toBeVisible()
  await expect(page.getByText('Data-driven · 1 row')).toBeVisible()
})

test('the test data opens in a large view, and an edit there stays in the case', async ({ page, browser }) => {
  await api.project('Wide Data', 'WIDE')
  const keys = ['card_number', 'card_holder', 'expiry_month', 'expiry_year', 'billing_street', 'billing_city', 'billing_country', 'delivery_note']
  await api.newCase('WIDE', 'Pay with a card', [['Pay with {card_number}.', 'The order is confirmed.']], {
    params: keys.map((key) => ({ key, type: 'text', options: [] })),
    rows: Array.from({ length: 30 }, (_, i) => i + 1).map((n) => ({ row_key: '', values: Object.fromEntries(keys.map((k) => [k, `${k} ${n}`])) })),
  })
  await api.member('Wade Viewer', 'wide-viewer@example.test', 'viewer', 'viewer pass 1')

  await page.goto('/p/WIDE/cases/1')
  const expand = page.getByRole('button', { name: 'Expand the test data' })
  await expand.click()
  const view = page.getByRole('dialog', { name: 'Test data' })
  await expect(view).toBeVisible()
  await expect(page.getByText('The test data is open in a large view.')).toBeVisible()

  // The long table scrolls down inside the popup, and the header row stays at the top.
  const box = view.locator('table').locator('..')
  expect(await box.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
  await box.evaluate((el) => el.scrollTo({ top: el.scrollHeight }))
  await expect(view.getByLabel('Row 30 card_number')).toBeInViewport()
  await expect(view.getByRole('columnheader', { name: /card_number/ })).toBeInViewport()
  await expect(view.getByRole('columnheader', { name: 'ID', exact: true })).toBeInViewport()
  // The wide table scrolls right inside the popup, and the "ID" column stays in view, with the ID of each row.
  await expect(view.getByRole('button', { name: 'Copy ID WIDE-TC1-30' })).toBeInViewport()
  expect(await box.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  await box.evaluate((el) => el.scrollTo({ left: el.scrollWidth }))
  await expect(view.getByRole('columnheader', { name: /delivery_note/ })).toBeInViewport()
  await expect(view.getByRole('columnheader', { name: 'ID', exact: true })).toBeInViewport()
  await expect(view.getByRole('button', { name: 'Copy ID WIDE-TC1-30' })).toBeInViewport()

  // An edit in the popup changes the case draft.
  await view.getByLabel('Row 1 delivery_note').fill('Leave at the door')
  await view.getByRole('button', { name: '+ Add row' }).click()
  await expect(view.getByText('8 parameters · 31 rows · the case runs once per row')).toBeVisible()
  await expect(view).toContainText('Changes stay in the case when you close this view.')
  await page.keyboard.press('Escape')
  await expect(view).toBeHidden()
  await expect(expand).toBeFocused()
  await expect(page.getByLabel('Row 1 delivery_note')).toHaveValue('Leave at the door')
  await expect(page.getByText('8 parameters · 31 rows · the case runs once per row')).toBeVisible()

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Row 1 delivery_note')).toHaveValue('Leave at the door')

  // "Done" closes the popup too.
  await expand.click()
  await view.getByRole('button', { name: 'Done' }).click()
  await expect(view).toBeHidden()

  // A viewer reads the table in the popup and cannot change it.
  const viewer = await pageAs(browser, 'wide-viewer@example.test', 'viewer pass 1')
  await viewer.goto('/p/WIDE/cases/1')
  await viewer.getByRole('button', { name: 'Expand the test data' }).click()
  const read = viewer.getByRole('dialog', { name: 'Test data' })
  await expect(read).toContainText('Read only.')
  await expect(read.getByLabel('Row 1 delivery_note')).toBeDisabled()
  await expect(read.getByRole('button', { name: 'Add parameter' })).toBeHidden()
  await viewer.context().close()
})

test('a move keeps the changes that are not saved, and the current folder shows open and cannot be chosen', async ({ page }) => {
  await api.project('Folder moves', 'FMOV')
  const top = await api.call<T.Folder>('POST', '/projects/FMOV/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const inner = await api.call<T.Folder>('POST', '/projects/FMOV/folders', { name: 'Cards', parent_id: top.id, kind: 'case' })
  const account = await api.call<T.Folder>('POST', '/projects/FMOV/folders', { name: 'Account', parent_id: null, kind: 'case' })
  await api.call('POST', '/projects/FMOV/folders', { name: 'Billing', parent_id: account.id, kind: 'case' })
  const one = await api.newCase('FMOV', 'Pay with a saved card')
  await api.call('PATCH', `/projects/FMOV/cases/${one.number}`, { folder_id: inner.id })

  await page.goto(`/p/FMOV/cases/${one.number}`)
  await page.getByLabel('Title').fill('Pay with a saved card, edited')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Move to folder' })
  const move = dialog.getByRole('button', { name: 'Move here' })
  await expect(dialog.getByText('Your unsaved changes stay in the editor.')).toBeVisible()
  // The folders above the current folder start open, so it shows. The other folders start closed.
  const checkout = dialog.getByRole('treeitem', { name: 'Checkout', exact: true })
  await expect(checkout).toHaveAttribute('aria-expanded', 'true')
  await expect(dialog.getByRole('treeitem', { name: 'Account', exact: true })).toHaveAttribute('aria-expanded', 'false')
  await expect(dialog.getByRole('treeitem', { name: 'Billing', exact: true })).toHaveCount(0)
  // The current folder is marked, and a click on it selects nothing.
  const current = dialog.getByRole('treeitem', { name: 'Cards', exact: true })
  await expect(current).toContainText('Current')
  await expect(current).toHaveAttribute('aria-disabled', 'true')
  await current.click({ force: true })
  await current.press('Enter')
  await expect(current).toHaveAttribute('aria-selected', 'false')
  await expect(move).toBeDisabled()

  await checkout.click()
  await move.click()
  await expect(page.getByText(`Moved FMOV-TC${one.number} to Checkout`)).toBeVisible()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card, edited')
  await expect(page.getByRole('button', { name: 'Save as version 2' })).toBeEnabled()
  expect((await api.call<T.Case>('GET', `/projects/FMOV/cases/${one.number}`)).folder_id).toBe(top.id)
})

test('a folder moves into another folder and back to the top level, with its folders and cases', async ({ page }) => {
  await api.project('Folder tree moves', 'FTMV')
  const payment = await api.call<T.Folder>('POST', '/projects/FTMV/folders', { name: 'Payment', parent_id: null, kind: 'case' })
  const cards = await api.call<T.Folder>('POST', '/projects/FTMV/folders', { name: 'Cards', parent_id: payment.id, kind: 'case' })
  const shop = await api.call<T.Folder>('POST', '/projects/FTMV/folders', { name: 'Shop', parent_id: null, kind: 'case' })
  const checkout = await api.call<T.Folder>('POST', '/projects/FTMV/folders', { name: 'Checkout', parent_id: shop.id, kind: 'case' })
  await api.call('POST', '/projects/FTMV/folders', { name: 'Account', parent_id: null, kind: 'case' })
  const one = await api.newCase('FTMV', 'Pay with a saved card')
  await api.call('PATCH', `/projects/FTMV/cases/${one.number}`, { folder_id: cards.id })
  const parentOf = async (id: number) => (await api.call<T.Folder>('GET', `/projects/FTMV/folders/${id}`)).parent_id

  await page.goto(`/p/FTMV/cases?folder=${payment.id}`)
  const folders = page.getByRole('complementary', { name: 'Folders' })
  await folders.getByRole('treeitem', { name: 'Payment', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Payment' }).click()
  await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Move to folder' })
  const move = dialog.getByRole('button', { name: 'Move here' })
  // It is at the top level now. The folder itself is gray and has no folders inside it: it cannot go into them.
  await expect(dialog.getByRole('button', { name: 'Top level' })).toContainText('Current')
  const self = dialog.getByRole('treeitem', { name: 'Payment', exact: true })
  await expect(self).toHaveAttribute('aria-disabled', 'true')
  await expect(self).not.toHaveAttribute('aria-expanded')
  await self.click({ force: true })
  await expect(self).toHaveAttribute('aria-selected', 'false')
  await expect(move).toBeDisabled()
  await dialog.getByLabel('Filter folders').fill('cards')
  await expect(dialog.getByText('No folders match “cards”.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Clear filter' }).click()

  // Into a folder inside another folder.
  await dialog.getByRole('treeitem', { name: 'Shop', exact: true }).press('ArrowRight')
  await dialog.getByRole('treeitem', { name: 'Checkout', exact: true }).click()
  await move.click()
  await expect(page.getByText('Moved “Payment” into “Shop › Checkout”')).toBeVisible()
  await expect(dialog).toHaveCount(0)
  expect(await parentOf(payment.id)).toBe(checkout.id)
  expect(await parentOf(cards.id)).toBe(payment.id)
  // The tree opens the new place, so the open folder stays in view, with its path above its name.
  await expect(folders.getByRole('treeitem', { name: 'Checkout', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await expect(folders.getByRole('treeitem', { name: 'Payment', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('Checkout')
  // The tree opens the new place one time: a folder that the person closes stays closed at the next click.
  const shopRow = folders.getByRole('treeitem', { name: 'Shop', exact: true })
  await shopRow.focus()
  await shopRow.press('ArrowLeft')
  await expect(shopRow).toHaveAttribute('aria-expanded', 'false')
  await folders.getByRole('treeitem', { name: 'Account', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Account', exact: true })).toBeVisible()
  await expect(shopRow).toHaveAttribute('aria-expanded', 'false')

  // Undo moves it back.
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText('Moved “Payment” back to the top level')).toBeVisible()
  expect(await parentOf(payment.id)).toBeNull()

  // A move to the top level from the same menu.
  await api.call('PATCH', `/projects/FTMV/folders/${payment.id}`, { parent_id: shop.id })
  // The open folder opens the folders above it.
  await page.goto(`/p/FTMV/cases?folder=${payment.id}`)
  await folders.getByRole('treeitem', { name: 'Payment', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Payment' }).click()
  await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
  await expect(dialog.getByRole('treeitem', { name: 'Shop', exact: true })).toContainText('Current')
  await dialog.getByRole('button', { name: 'Top level' }).click()
  await move.click()
  await expect(page.getByText('Moved “Payment” to the top level')).toBeVisible()
  expect(await parentOf(payment.id)).toBeNull()
  // The case went with its folders.
  expect((await api.call<T.Case>('GET', `/projects/FTMV/cases/${one.number}`)).folder_id).toBe(cards.id)
})

test('folders hold cases, and a deleted folder does not delete its cases', async ({ page }) => {
  await api.project('Folders', 'FOLD')
  await api.newCase('FOLD', 'Case with no folder')

  await page.goto('/p/FOLD/cases')
  const folders = page.getByRole('complementary', { name: 'Folders' })
  await expect(folders.getByText('No folders yet.')).toBeVisible()
  await folders.getByRole('button', { name: 'New folder' }).click()
  let dialog = page.getByRole('dialog', { name: 'New folder' })
  await dialog.getByLabel('Folder name').fill('Checkout')
  await dialog.getByRole('button', { name: 'Create folder' }).click()

  // A folder inside the folder.
  await folders.getByRole('treeitem', { name: 'Checkout', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Checkout' }).click()
  await page.getByRole('menuitem', { name: 'New folder inside' }).click()
  dialog = page.getByRole('dialog', { name: 'New folder' })
  await dialog.getByLabel('Folder name').fill('Cards')
  await dialog.getByRole('button', { name: 'Create folder' }).click()
  // The new folder opens, and the tree opens the folder above it.
  await expect(folders.getByRole('treeitem', { name: 'Checkout', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await expect(folders.getByRole('treeitem', { name: 'Cards', exact: true })).toHaveAttribute('aria-selected', 'true')

  // A new case from inside a folder starts in that folder.
  await folders.getByRole('treeitem', { name: 'Cards', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Cards', exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'New case' }).click()
  await page.getByLabel('Title').fill('Pay with a saved card')
  await page.getByRole('button', { name: 'Create case' }).click()
  await expect(page.getByText('Created FOLD-TC2')).toBeVisible()
  const all = await api.call<T.Folder[]>('GET', '/projects/FOLD/folders?kind=case')
  const checkout = all.find((f) => f.name === 'Checkout')!
  const cards = all.find((f) => f.name === 'Cards')!
  expect((await api.call<T.Case>('GET', '/projects/FOLD/cases/2')).folder_id).toBe(cards.id)

  // Move the other case to the top folder with ⋯ › "Move to folder…". The popup starts with all folders closed.
  await page.goto('/p/FOLD/cases/1')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
  dialog = page.getByRole('dialog', { name: 'Move to folder' })
  const move = dialog.getByRole('button', { name: 'Move here' })
  await expect(dialog.getByRole('treeitem', { name: 'Checkout', exact: true })).toHaveAttribute('aria-expanded', 'false')
  await expect(dialog.getByRole('treeitem', { name: 'Cards', exact: true })).toHaveCount(0)
  await expect(move).toBeDisabled()
  // The filter shows the folders with the text, under their open folders.
  await dialog.getByLabel('Filter folders').fill('car')
  await expect(dialog.getByRole('treeitem', { name: 'Cards', exact: true })).toBeVisible()
  await expect(dialog.getByRole('treeitem', { name: 'Checkout', exact: true })).toHaveAttribute('aria-expanded', 'true')
  await dialog.getByLabel('Filter folders').fill('zzz')
  await expect(dialog.getByText('No folders match “zzz”.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Clear filter' }).click()
  await dialog.getByRole('treeitem', { name: 'Checkout', exact: true }).click()
  // A move is saved at once, with no new version.
  await move.click()
  await expect(page.getByText('Moved FOLD-TC1 to Checkout')).toBeVisible()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText(/Version 1 · saved/)).toBeVisible()
  expect((await api.call<T.Case>('GET', '/projects/FOLD/cases/1')).folder_id).toBe(checkout.id)

  // A new case can take another folder before it is created: the popup sends nothing.
  await page.goto('/p/FOLD/cases/new')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
  await expect(dialog.getByRole('button', { name: 'No folder' })).toContainText('Current')
  await dialog.getByRole('treeitem', { name: 'Checkout', exact: true }).click()
  await move.click()
  await expect(dialog).toHaveCount(0)
  await page.getByLabel('Title').fill('Pay with a gift card')
  await page.getByRole('button', { name: 'Create case' }).click()
  await expect(page.getByText('Created FOLD-TC3')).toBeVisible()
  expect((await api.call<T.Case>('GET', '/projects/FOLD/cases/3')).folder_id).toBe(checkout.id)
  // The rest of the test counts the cases 1 and 2.
  await api.call('PATCH', '/projects/FOLD/cases/3', { archived: true })

  await page.goto('/p/FOLD/cases')
  // A folder shows its own cases, and the folder inside it as a row, not the cases of that folder.
  await folders.getByRole('treeitem', { name: 'Checkout', exact: true }).click()
  await expect(caseRow(page, 'FOLD-TC1')).toBeVisible()
  // Add a description in place, below the name of the folder. It is Markdown: the field says so. Enter saves
  // it, and "Saved" shows.
  const section = page.getByRole('region', { name: 'Checkout' })
  const head = section.locator('header')
  const field = section.getByLabel('Folder description')
  const markdown = '# Scope\n\n- Pay with a card\n\nSee the [Help](/help).\n\n<div>raw html</div>'
  await section.getByRole('button', { name: 'Add a description' }).click()
  await expect(section.getByText(/^Markdown: \*\*bold\*\*/)).toBeVisible()
  await field.fill(markdown)
  await field.press('Enter')
  await expect(section.getByRole('status')).toHaveText('Saved')
  await expect(field).toHaveCount(0)
  await expect(section.getByRole('status')).toHaveCount(0)
  // The description shows formatted: a heading one level below the folder name, a list and a link. HTML is not shown.
  await expect(head.getByRole('heading', { name: 'Scope', level: 2 })).toBeVisible()
  await expect(head.getByRole('listitem')).toHaveText('Pay with a card')
  const link = head.getByRole('link', { name: 'Help' })
  await expect(link).toHaveAttribute('href', '/help')
  await expect(link).toHaveAttribute('target', '_blank')
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(section.getByText('raw html')).toHaveCount(0)
  // A click on a link follows the link in a new tab, and does not open the field.
  const [tab] = await Promise.all([page.context().waitForEvent('page'), link.click()])
  await tab.close()
  await expect(field).toHaveCount(0)
  // A click on the text opens the field with the Markdown. Esc closes it.
  await head.getByRole('listitem').click()
  await expect(field).toHaveValue(markdown)
  await field.press('Escape')
  await expect(field).toHaveCount(0)
  // The pencil opens it too. Shift+Enter makes a new line. Esc puts the saved text back.
  await section.getByRole('button', { name: 'Edit the description' }).click()
  await expect(field).toBeFocused()
  await field.press('Shift+Enter')
  await field.pressSequentially('Second line')
  await expect(field).toHaveValue(markdown + '\nSecond line')
  await field.press('Escape')
  await expect(field).toHaveCount(0)
  await expect(section.getByText('Second line')).toHaveCount(0)
  // The list shows the own cases of the folder. The tree counts the cases of the folders inside it too.
  await expect(section.getByText('1 case', { exact: true })).toBeVisible()
  await expect(caseRow(page, 'FOLD-TC2')).toHaveCount(0)
  await expect(folders.getByRole('treeitem', { name: 'Checkout', exact: true })).toContainText('2')
  // The owner removed "Include subfolders" (2026-12-17): no switch, and an old address with sub=1 shows the own cases.
  await expect(section.getByRole('switch', { name: 'Include subfolders' })).toHaveCount(0)
  await page.goto(`/p/FOLD/cases?folder=${checkout.id}&sub=1`)
  await expect(section.getByText('1 case', { exact: true })).toBeVisible()
  await expect(caseRow(page, 'FOLD-TC1')).toBeVisible()
  await expect(caseRow(page, 'FOLD-TC2')).toHaveCount(0)
  // A folder with cases only in the folders inside it says so, and points to the folder list.
  await api.call('PATCH', '/projects/FOLD/cases/1', { folder_id: cards.id })
  await page.reload()
  await expect(section.getByRole('heading', { name: 'No cases directly in this folder' })).toBeVisible()
  await expect(section.getByText('The folders inside it have 2 cases. Open one in the folder list.')).toBeVisible()
  await expect(section.getByRole('link', { name: 'Write the first case' })).toBeVisible()
  await expect(section.getByRole('button', { name: 'Include subfolders' })).toHaveCount(0)
  await api.call('PATCH', '/projects/FOLD/cases/1', { folder_id: checkout.id })
  await page.reload()
  await expect(section.getByText('1 case', { exact: true })).toBeVisible()
  // The tree opens a folder inside.
  await folders.getByRole('treeitem', { name: 'Cards', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Cards', exact: true })).toBeVisible()
  await expect(page.getByText('Pay with a card')).toHaveCount(0)
  await expect(caseRow(page, 'FOLD-TC2')).toBeVisible()
  await expect(caseRow(page, 'FOLD-TC1')).toHaveCount(0)
  await folders.getByRole('button', { name: 'No folder' }).click()
  await expect(page.getByRole('heading', { name: 'No test cases here yet' })).toBeVisible()

  // Click the name to change it in place. Esc keeps the old name.
  await folders.getByRole('treeitem', { name: 'Checkout', exact: true }).click()
  const heading = page.getByRole('heading', { level: 1 })
  await heading.getByRole('button', { name: 'Checkout' }).click()
  await page.getByLabel('Folder name').fill('Something else')
  await page.getByLabel('Folder name').press('Escape')
  await expect(heading).toHaveText('Checkout')
  // An empty name keeps the old name, with no save.
  await heading.getByRole('button', { name: 'Checkout' }).click()
  await page.getByLabel('Folder name').fill('  ')
  await page.getByLabel('Folder name').press('Enter')
  await expect(heading).toHaveText('Checkout')
  // A click outside the field saves the name. The description stays.
  await heading.getByRole('button', { name: 'Checkout' }).click()
  await page.getByLabel('Folder name').fill('Payments')
  await page.getByRole('region', { name: 'Checkout' }).getByText('1 case', { exact: true }).click()
  await expect(heading.getByRole('status')).toHaveText('Saved')
  await expect(heading).toHaveText(/^Payments/)
  await expect(folders.getByRole('treeitem', { name: 'Payments', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Scope', level: 2 })).toBeVisible()
  // The name changes in the heading only. The menu of the folder has no "Rename".
  await folders.getByRole('treeitem', { name: 'Payments', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Payments' }).click()
  await expect(page.getByRole('menuitem', { name: 'New folder inside' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Rename' })).toHaveCount(0)
  await page.keyboard.press('Escape')

  // Delete the folder. The folder inside it goes too. The cases stay, with no folder.
  await folders.getByRole('treeitem', { name: 'Payments', exact: true }).hover()
  await folders.getByRole('button', { name: 'Actions for folder Payments' }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('menuitem', { name: 'Delete folder' }).click()
  await expect(folders.getByText('No folders yet.')).toBeVisible()
  await folders.getByRole('button', { name: 'No folder' }).click()
  await expect(caseRow(page, 'FOLD-TC1')).toBeVisible()
  await expect(caseRow(page, 'FOLD-TC2')).toBeVisible()
})

test('the path above a case names its folders, folds a deep tree, and follows a move', async ({ page }) => {
  await api.project('Folder Path', 'FPTH')
  const long = 'Coupons that apply to the whole cart, to each line, to the shipping, and to the gift wrap of the order in one go'
  const names = ['Checkout', 'Cart', 'Items', 'Prices', 'Taxes', 'Rounding', long, 'Line totals']
  const chain: T.Folder[] = []
  for (const name of names)
    chain.push(await api.call<T.Folder>('POST', '/projects/FPTH/folders', { name, parent_id: chain.at(-1)?.id ?? null, kind: 'case' }))
  const payments = await api.call<T.Folder>('POST', '/projects/FPTH/folders', { name: 'Payments', parent_id: null, kind: 'case' })
  await api.newCase('FPTH', 'Deep case', [], { folder_id: chain.at(-1)!.id })
  await api.newCase('FPTH', 'Case with no folder')
  // A name longer than the old caps (12 rem for a parent, 16 rem for the folder of the page) and shorter than the free
  // room of the row: it shows whole, as a parent and as the folder of the page.
  const wide = 'Disable coupons for whole cart when a gift card is in it'
  const coupons = await api.call<T.Folder>('POST', '/projects/FPTH/folders', { name: 'Coupons', parent_id: null, kind: 'case' })
  const disable = await api.call<T.Folder>('POST', '/projects/FPTH/folders', { name: wide, parent_id: coupons.id, kind: 'case' })
  const cart = await api.call<T.Folder>('POST', '/projects/FPTH/folders', { name: 'Cart', parent_id: disable.id, kind: 'case' })
  await api.newCase('FPTH', 'Case in Cart', [], { folder_id: cart.id })
  await api.newCase('FPTH', 'Case in the long folder', [], { folder_id: disable.id })

  // 8 folders: the row above the title shows the last folders that fit, the folder of the case first, and "…" at the
  // start for the folders above them. The case ID is at the end.
  await page.setViewportSize({ width: 1280, height: 800 })
  const nav = page.getByRole('navigation', { name: 'Breadcrumb' })
  for (const [n, path, last] of [
    [3, ['Coupons', wide, 'Cart'], 192],
    [4, ['Coupons', wide], 256],
  ] as const) {
    await page.goto(`/p/FPTH/cases/${n}`)
    await expect(nav.getByRole('link')).toHaveText([...path])
    const link = nav.getByRole('link', { name: wide, exact: true })
    await expect.poll(() => link.evaluate((a) => a.scrollWidth <= a.clientWidth), { message: `the long name of case ${n} is whole` }).toBe(true)
    expect((await link.boundingBox())!.width).toBeGreaterThan(last)
    for (const name of path) expect(await nav.getByRole('link', { name, exact: true }).evaluate((a) => a.scrollWidth <= a.clientWidth), name).toBe(true)
  }
  await page.goto('/p/FPTH/cases/1')
  await expect(nav.getByRole('link').last()).toHaveText('Line totals')
  await expect(nav).toHaveText(/FPTH-TC1$/)
  // The form of the row: "…" (with the number of folders it holds) and the names, in the order of the page; and
  // whether each name shows whole or keeps 8 rem (128 px), with no overflow of the path. It folds after the row
  // has its new width (a frame later), so the checks wait.
  const form = () =>
    nav.evaluate((el) => {
      // Not the button that copies the ID. Before the folders come, a gray bar is in their place.
      const folders = [...el.querySelectorAll('a, button:not([aria-label^="Copy"])')]
      if (folders.length === 0) return { parts: [] as (string | null)[], fit: 'loading' }
      const parts = folders.map((x) => (x.tagName === 'A' ? x.textContent : `…${/\d+/.exec(x.getAttribute('aria-label') ?? '')?.[0]}`))
      const short = folders.filter((a) => a.tagName === 'A' && a.clientWidth < Math.min(a.scrollWidth, 127)).map((a) => a.textContent)
      const fit = el.scrollWidth > el.clientWidth ? 'the path overflows' : short.length > 0 ? `cut short: ${short.join(', ')}` : 'ok'
      return { parts, fit }
    })
  const suffix = (n: number) => (n === names.length ? names : [`…${names.length - n}`, ...names.slice(names.length - n)])
  const shown: number[] = []
  for (const width of [1280, 1150, 1050, 900, 800, 520]) {
    await page.setViewportSize({ width, height: 800 })
    await expect.poll(async () => (await form()).fit, { message: `the names at ${width} px` }).toBe('ok')
    // The names are the end of the path, never its first folder alone; "…" is first and holds the others.
    const { parts } = await form()
    const n = parts.filter((x) => !x!.startsWith('…') || names.includes(x!)).length
    expect(parts, `the row at ${width} px`).toEqual(suffix(n))
    shown.push(n)
  }
  // Folders that come after the case show in the same room: the gray bar in their place does not count any more.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.route('**/api/projects/FPTH/folders*', async (route) => {
    await new Promise((done) => setTimeout(done, 800))
    await route.continue()
  })
  await page.reload()
  await expect(page.getByLabel('Title')).toHaveValue('Deep case')
  expect((await form()).fit, 'the case shows before its folders').toBe('loading')
  await expect.poll(async () => (await form()).parts, { message: 'the path after a slow load' }).toEqual(suffix(shown[0]))
  await page.unroute('**/api/projects/FPTH/folders*')
  // A long name is cut, with the full name in its title. A shorter row shows fewer folders, down to the last one.
  expect(shown[0]).toBeGreaterThanOrEqual(3)
  // From 1024 px up the folder tree takes room at the left; below it the case has no tree. So each of the two
  // groups of widths shows fewer folders as the row gets shorter.
  for (const group of [shown.slice(0, 3), shown.slice(3)]) expect(group).toEqual([...group].sort((x, y) => y - x))
  expect(shown.at(-1)).toBe(1)
  await page.setViewportSize({ width: 1150, height: 800 })
  await expect.poll(async () => (await form()).parts.at(-shown[1] - 1)).toBe(`…${names.length - shown[1]}`)
  const cut = nav.getByRole('link', { name: long })
  await expect(cut).toHaveAttribute('title', long)
  expect(await cut.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  // The path stays on one line, below the top bar and above the title.
  const row = (await nav.boundingBox())!
  const save = (await page.getByRole('button', { name: 'Save as version 2' }).boundingBox())!
  expect(row.height).toBeLessThan(40)
  expect(row.y).toBeGreaterThan(save.y + save.height)
  expect(row.y + row.height).toBeLessThanOrEqual((await page.getByLabel('Title').boundingBox())!.y)

  // "…" opens the whole path as one breadcrumb in running text: the long name goes on in the line of the folders
  // before it and wraps between its words (not on lines of its own).
  await nav.getByRole('button', { name: /^Show \d+ more folders?$/ }).click()
  const whole = page.getByRole('dialog', { name: 'Folder path' })
  await expect(whole.getByRole('link')).toHaveText(names)
  const lines = (name: string) => whole.getByRole('link', { name, exact: true }).evaluate((a) => [...a.getClientRects()].map((r) => Math.round(r.top)))
  const longLines = await lines(long)
  expect(longLines.length, 'the lines of the long name').toBeGreaterThan(1)
  expect(longLines[0], 'the first line of the long name').toBe((await lines(names[0]))[0])
  // Each folder opens the case list at it.
  await whole.getByRole('link', { name: 'Prices' }).click()
  await expect(page).toHaveURL(new RegExp(`/p/FPTH/cases\\?folder=${chain[3].id}$`))
  await expect(whole).toBeHidden()

  // A narrow window: the same rule; Escape closes the whole path.
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto('/p/FPTH/cases/1')
  await expect.poll(async () => (await form()).fit).toBe('ok')
  const narrow = (await form()).parts
  expect(narrow).toEqual(suffix(narrow.length - 1))
  expect(narrow.length).toBeGreaterThan(1)
  await nav.getByRole('button', { name: /^Show \d+ more folders?$/ }).click()
  await expect(whole.getByRole('link')).toHaveText(names)
  await page.keyboard.press('Escape')
  await expect(whole).toBeHidden()
  // At any width of the popover, no line of the path starts with a chevron: it stays after the name before it.
  for (let width = 320; width <= 480; width += 8) {
    await page.setViewportSize({ width, height: 800 })
    await nav.getByRole('button', { name: /^Show \d+ more folders?$/ }).click()
    const starts = await whole.locator('p').evaluate((p) => {
      const left = p.getBoundingClientRect().left
      return [...p.querySelectorAll('[aria-hidden="true"]')].filter((c) => c.getBoundingClientRect().left - left < 6).length
    })
    expect(starts, `the chevrons at the start of a line, at ${width} px`).toBe(0)
    await page.keyboard.press('Escape')
    await expect(whole).toBeHidden()
  }
  await page.setViewportSize({ width: 1280, height: 800 })

  // The page of a folder shows the folders that it is in, and its ID.
  await page.goto(`/p/FPTH/cases?folder=${cart.id}`)
  await expect(nav.getByRole('link')).toHaveText(['Coupons', wide])
  await expect(nav).toHaveText(new RegExp(`FPTH-F${cart.id}$`))
  await page.goto(`/p/FPTH/cases?folder=${coupons.id}`)
  await expect(page.getByRole('button', { name: `Copy ID FPTH-F${coupons.id}` })).toBeVisible()
  await expect(nav).toHaveCount(0)

  // A case in no folder: its ID alone, with no path.
  await page.goto('/p/FPTH/cases/2')
  await expect(page.getByRole('button', { name: 'Copy ID FPTH-TC2' })).toBeVisible()
  await expect(nav).toHaveCount(0)
  // A move with ⋯ › "Move to folder…" shows the new path at once; a failed move keeps the old path.
  const moveTo = async (name: string) => {
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Move to folder…' }).click()
    const dialog = page.getByRole('dialog', { name: 'Move to folder' })
    await dialog.getByRole('treeitem', { name, exact: true }).click()
    await dialog.getByRole('button', { name: 'Move here' }).click()
    return dialog
  }
  await expect(await moveTo('Payments')).toHaveCount(0)
  await expect(nav.getByRole('link')).toHaveText(['Payments'])
  await page.route('**/api/projects/FPTH/cases/2', (route) => (route.request().method() === 'PATCH' ? route.abort() : route.continue()))
  const failed = await moveTo('Checkout')
  await expect(failed.getByText('The server does not answer. Check your connection.')).toBeVisible()
  // The popup stays open with the message (it hides the page from the accessibility tree); the path is the old one.
  await failed.getByRole('button', { name: 'Cancel' }).click()
  await expect(nav.getByRole('link')).toHaveText(['Payments'])

  // A new case from a folder shows the path of that folder.
  await page.goto(`/p/FPTH/cases/new?folder=${payments.id}`)
  await expect(nav.getByRole('link')).toHaveText(['Payments'])
  await expect(nav.getByRole('link')).toHaveText(['Payments'])
})

test('the folder heading saves each field on its own, a click does not move the page, and a failed save opens the field again', async ({ page }) => {
  await api.project('Folder Heading', 'FHD')
  const folder = await api.call<T.Folder>('POST', '/projects/FHD/folders', { name: 'Checkout', description: null, parent_id: null, kind: 'case' })
  // With a precondition and a definition, "Add a description" is alone in its row. (With none, "Add a definition" and
  // "Add a precondition" share the row and go to the next line when the field opens: see the test of folder preconditions.)
  await api.call('PATCH', `/projects/FHD/folders/${folder.id}`, { preconditions: [{ text: 'The shop is open.', steps: [] }], preconditions_rev: 0 })
  await api.call('POST', '/projects/FHD/definitions', { name: 'Shop', text: 'The test shop.', folder_id: folder.id })
  await page.goto(`/p/FHD/cases?folder=${folder.id}`)
  const heading = page.getByRole('heading', { level: 1 })
  // The block above the search row. Its h1 is gone while the name field is open.
  const header = page.locator('section > header')
  const height = async () => (await header.boundingBox())?.height
  const description = page.getByLabel('Folder description')
  // The text of the description at rest, and its pencil.
  const text = (start: RegExp) => header.locator('p').filter({ hasText: start })
  const pencil = page.getByRole('button', { name: 'Edit the description' })
  // The description field keeps room at its bottom for the Markdown hint.
  const hint = 20
  await expect(heading).toHaveText('Checkout')

  // The text and the field have the same box: a click does not change the height of the heading, apart from
  // the room of the hint below the description. This is true for the name, for an empty description, for one
  // line and for more lines.
  const closed = await height()
  // At rest the name hugs its text. The field takes the full width of the column.
  const width = async (box: ReturnType<typeof page.locator>) => (await box.boundingBox())?.width ?? 0
  const column = await width(header)
  expect(await width(heading.getByRole('button'))).toBeLessThan(column / 2)
  await heading.getByRole('button').click()
  await expect(page.getByLabel('Folder name')).toBeFocused()
  expect(await height()).toBe(closed)
  expect(await width(page.getByLabel('Folder name'))).toBeGreaterThan(column - 40)
  await page.getByLabel('Folder name').press('Escape')
  await page.getByRole('button', { name: 'Add a description' }).click()
  expect(await height()).toBe(closed! + hint)
  await description.fill('The cases of the checkout pages.')
  await description.press('Enter')
  await expect(header.getByRole('status')).toHaveText('Saved')
  await expect(header.getByRole('status')).toHaveCount(0)
  for (const lines of [1, 3]) {
    if (lines === 3) {
      await text(/^The cases of the checkout pages\./).click()
      await description.press('Shift+Enter')
      await description.pressSequentially('Cards, wallets and gift cards.')
      await description.press('Shift+Enter')
      await description.pressSequentially('Each case starts on the cart page.')
      await description.press('Enter')
      await expect(header.getByRole('status')).toHaveCount(0)
    }
    const shown = await height()
    await text(/^The cases of the checkout pages\./).click()
    expect(await height()).toBe(shown! + hint)
    await description.press('Escape')
  }

  // The name and the description work the same way: the pencil is inside the box of the text (the hover
  // background), at its right end, with the same space to the edge.
  const insets: number[] = []
  for (const [boxOf, penOf] of [
    [heading.getByRole('button').locator(':scope > span'), heading.getByRole('button').locator(':scope > span > svg')],
    [pencil.locator('..'), pencil.locator('svg')],
  ]) {
    const box = (await boxOf.boundingBox())!
    const pen = (await penOf.boundingBox())!
    expect(pen.x).toBeGreaterThan(box.x)
    insets.push(box.x + box.width - (pen.x + pen.width))
  }
  expect(insets[0]).toBeGreaterThan(0)
  expect(Math.abs(insets[0] - insets[1])).toBeLessThan(1)

  // A slow save of the name: the new name shows while it saves, also when the person opens the description.
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/api/projects/FHD/folders/*', async (route) => {
    await held
    await route.continue()
  })
  await heading.getByRole('button').click()
  await page.getByLabel('Folder name').fill('Payments')
  await page.getByLabel('Folder name').press('Enter')
  await expect(heading.getByRole('status')).toHaveText('Saving…')
  await text(/^The cases of the checkout pages\./).click()
  await expect(heading).toHaveText(/^Payments/)
  await expect(heading.getByRole('status')).toHaveText('Saving…')
  await description.press('Escape')
  release()
  await expect(heading.getByRole('status')).toHaveText('Saved')
  await page.unroute('**/api/projects/FHD/folders/*')
  // The save of the name kept the description.
  await expect(text(/^The cases of the checkout pages\.\s*Cards, wallets/)).toBeVisible()
  const saved = await api.call<T.Folder[]>('GET', '/projects/FHD/folders?kind=case')
  expect(saved.find((f) => f.id === folder.id)).toMatchObject({ name: 'Payments', description: expect.stringContaining('Each case starts on the cart page.') })

  // A failed save shows a message and opens the field again with the text, with a red border.
  await page.route('**/api/projects/FHD/folders/*', (route) => route.abort())
  await heading.getByRole('button').click()
  await page.getByLabel('Folder name').fill('Card payments')
  await page.getByLabel('Folder name').press('Enter')
  await expect(page.getByText('The server does not answer. Check your connection.')).toBeVisible()
  await expect(page.getByLabel('Folder name')).toHaveValue('Card payments')
  await expect(page.getByLabel('Folder name')).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByLabel('Folder name')).toBeFocused()
  await page.unroute('**/api/projects/FHD/folders/*')
  await page.getByLabel('Folder name').press('Enter')
  await expect(heading.getByRole('status')).toHaveText('Saved')
  await expect(heading).toHaveText(/^Card payments/)

  // A long description wraps at the same words at rest and in the field, so a click does not change the height.
  await text(/^The cases of the checkout pages\./).click()
  await description.fill(
    'Card, wallet and gift card payments at checkout, with 3-D Secure, declined cards, refunds and partial refunds. ' +
      'Each case names the payment provider in its tags, so that a run type can pick the cases of one provider. ' +
      'The cases start on the cart page with one product in the cart, and they end on the page that confirms the order.',
  )
  await description.press('Enter')
  await expect(header.getByRole('status')).toHaveCount(0)
  // The room for the lines (the width inside the padding) is the same at rest and in the field.
  const room = (box: ReturnType<typeof page.locator>) =>
    box.evaluate((el) => el.clientWidth - parseFloat(getComputedStyle(el).paddingLeft) - parseFloat(getComputedStyle(el).paddingRight))
  const wrapped = await height()
  const atRest = await room(text(/^Card, wallet and gift card/))
  await text(/^Card, wallet and gift card/).click()
  expect(await height()).toBe(wrapped! + hint)
  expect(Math.abs((await room(description)) - atRest)).toBeLessThan(1)
  await description.press('Escape')
})

test('the folder heading opens with text selected elsewhere, waits for an input method, counts characters as the server does, and keeps a newer name', async ({ page }) => {
  await api.project('Folder Edge', 'FHE')
  const folder = await api.call<T.Folder>('POST', '/projects/FHE/folders', { name: 'Checkout', description: null, parent_id: null, kind: 'case' })
  await page.goto(`/p/FHE/cases?folder=${folder.id}`)
  const heading = page.getByRole('heading', { level: 1 })
  const name = page.getByLabel('Folder name')
  const description = page.getByLabel('Folder description')
  await expect(heading).toHaveText('Checkout')

  // Text that is still selected in another part of the page (here the title in the top bar) does not
  // stop the name from opening. A mouse click clears the selection first; Enter on the focused
  // name does not.
  await page.getByRole('main').getByText('Test cases', { exact: true }).first().evaluate((el) => {
    const range = document.createRange()
    range.selectNodeContents(el)
    window.getSelection()!.removeAllRanges()
    window.getSelection()!.addRange(range)
  })
  await heading.getByRole('button').focus()
  await page.keyboard.press('Enter')
  await expect(name).toBeFocused()

  // Enter and Esc that pick a word in an input method (Chinese, Japanese, Korean) neither save nor cancel.
  await name.fill('Kasse')
  await name.dispatchEvent('keydown', { key: 'Enter', isComposing: true })
  await name.dispatchEvent('keydown', { key: 'Escape', isComposing: true })
  await expect(name).toHaveValue('Kasse')
  await name.press('Escape')
  await expect(heading).toHaveText('Checkout')

  // An emoji is one character, as the server counts it: 9,900 emoji fit, and a longer paste is cut at 10,000.
  await page.getByRole('button', { name: 'Add a description' }).click()
  await description.fill('🛒'.repeat(9900))
  await expect(page.getByText('9,900 / 10,000')).toBeVisible()
  await description.fill('🛒'.repeat(10100))
  await expect(page.getByText('10,000 / 10,000')).toBeVisible()
  await description.fill('🛒'.repeat(9900))

  // Another member renames the folder while this page shows the old name. A save of the description
  // sends no name, so the new name stays.
  await api.call('PATCH', `/projects/FHE/folders/${folder.id}`, { name: 'Payments' })
  await description.press('Enter')
  await expect(page.locator('section > header').getByRole('status')).toHaveText('Saved')
  const saved = await api.call<T.Folder[]>('GET', '/projects/FHE/folders?kind=case')
  expect(saved.find((f) => f.id === folder.id)).toMatchObject({ name: 'Payments', description: '🛒'.repeat(9900) })
})

test('a long folder description shows its first lines, and "Show more" shows all of it', async ({ page }) => {
  await api.project('Folder Long', 'FHL')
  const lines = Array.from({ length: 40 }, (_, i) => `- Rule ${i + 1} of the checkout.`).join('\n')
  const folder = await api.call<T.Folder>('POST', '/projects/FHL/folders', {
    name: 'Checkout',
    description: `The checkout pages.\n\n${lines}\n\n[The last link](https://example.com/rules)`,
    parent_id: null,
    kind: 'case',
  })
  const short = await api.call<T.Folder>('POST', '/projects/FHL/folders', { name: 'Cart', description: 'The cart page.', parent_id: null, kind: 'case' })
  await page.goto(`/p/FHL/cases?folder=${folder.id}`)
  const header = page.locator('section > header')
  const more = header.getByRole('button', { name: 'Show more' })
  const less = header.getByRole('button', { name: 'Show less' })
  const height = async () => (await header.boundingBox())!.height

  // The first lines show, and the list of cases is on the screen.
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  expect(await height()).toBeLessThan(400)
  await more.click()
  await expect(less).toHaveAttribute('aria-expanded', 'true')
  expect(await height()).toBeGreaterThan(800)
  // After "Show less" at the end of the text, the button is still on the screen.
  await less.click()
  await expect(more).toBeInViewport()
  expect(await height()).toBeLessThan(400)
  // "Show more" does not open the field, and a click on the text opens the field with all of the text.
  await expect(page.getByLabel('Folder description')).toHaveCount(0)
  await header.getByText('The checkout pages.').click()
  const field = page.getByLabel('Folder description')
  await expect(field).toHaveValue(/Rule 40 of the checkout\./)
  // The field opens at the place of the click, not at the end of the text.
  await expect(page.getByRole('heading', { level: 1 })).toBeInViewport()
  await field.press('Escape')
  await expect(more).toBeVisible()

  // The focus on a link in the hidden part shows the whole text.
  await header.getByRole('link', { name: 'The last link' }).focus()
  await expect(less).toBeVisible()
  await expect(header.getByRole('link', { name: 'The last link' })).toBeInViewport()

  // Paper has the whole text, and no button.
  await page.reload()
  await expect(more).toBeVisible()
  await page.emulateMedia({ media: 'print' })
  await expect(more).toBeHidden()
  expect(await height()).toBeGreaterThan(800)
  await page.emulateMedia({ media: null })

  // A short description has no button.
  await page.goto(`/p/FHL/cases?folder=${short.id}`)
  await expect(header.getByText('The cart page.')).toBeVisible()
  await expect(more).toHaveCount(0)

  // The search shows the part of the description that has the words.
  await page.goto('/p/FHL/search?q=Rule 30')
  const found = page.getByRole('listitem').filter({ hasText: 'Rule 30' })
  await expect(found).toContainText('…')
  await expect(found).not.toContainText('Rule 1 of')
})

test('the history of a folder shows each change, and puts an old description and an old name back', async ({ page }) => {
  await api.project('Folder History', 'FHI')
  for (const kind of ['case', 'shared'] as const) {
    const lines = Array.from({ length: 12 }, (_, i) => `Rule ${i + 1}.`)
    const folder = await api.call<T.Folder>('POST', '/projects/FHI/folders', { name: 'Checkout', description: lines.join('\n'), parent_id: null, kind })
    await page.goto(`/p/FHI/${kind === 'case' ? 'cases' : 'shared'}?folder=${folder.id}`)
    const header = page.locator('section > header')
    const openHistory = async () => {
      await page.getByRole('button', { name: /^Actions for folder/ }).click()
      await page.getByRole('menuitem', { name: 'History' }).click()
    }
    const dialog = page.getByRole('dialog', { name: /^History of/ })
    await openHistory()
    await expect(dialog.getByText('No changes yet.')).toBeVisible()
    await dialog.getByRole('button', { name: 'Close' }).click()

    // A person removes most of the text by accident.
    await header.getByText('Rule 1.').click()
    await page.getByLabel('Folder description').fill('Rule 1.\nRule 7 is new.')
    await page.keyboard.press('Enter')
    await expect(header.getByText('Saved')).toBeVisible()
    await page.getByRole('button', { name: 'Checkout', exact: true }).and(page.getByTitle('Edit the name')).click()
    await page.getByLabel('Folder name').fill('Pay')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { level: 1, name: /^Pay/ })).toBeVisible()

    await openHistory()
    const text = dialog.getByRole('button', { name: 'Changed the description: 1 line added, 11 lines removed' })
    await text.click()
    await expect(text).toHaveAttribute('aria-expanded', 'true')
    const changed = dialog.getByRole('list', { name: 'Changed lines' }).getByRole('listitem')
    await expect(changed.filter({ hasText: 'Removed:' })).toHaveCount(11)
    await expect(changed.filter({ hasText: 'Added:' })).toHaveText('+Added:Rule 7 is new.')
    await dialog.getByRole('button', { name: 'Restore the old description' }).click()
    await expect(page.getByText('Description restored')).toBeVisible()
    await expect(dialog.getByText('The old description is the current one.')).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Restored an old description' })).toBeVisible()

    await dialog.getByRole('button', { name: 'Changed the name' }).click()
    await dialog.getByRole('button', { name: 'Restore the old name' }).click()
    await expect(page.getByText('Name restored')).toBeVisible()
    await expect(page.getByRole('dialog', { name: 'History of Checkout' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(header.getByText('Rule 12.')).toBeVisible()
    await expect(page.getByRole('heading', { level: 1, name: /^Checkout/ })).toBeVisible()
  }
})

test('a key press in a long folder description does not move the page', async ({ page }) => {
  await api.project('Folder Jump', 'FJMP')
  const description = Array.from({ length: 110 }, (_, i) => `- Rule ${i} of the checkout page, with a long line of text.`).join('\n')
  const folder = await api.call<T.Folder>('POST', '/projects/FJMP/folders', { name: 'Checkout', description, parent_id: null, kind: 'case' })
  await page.goto(`/p/FJMP/cases?folder=${folder.id}`)
  await page.getByText('Rule 0 of').click()
  const field = page.getByLabel('Folder description')
  await expect(field).toBeFocused()
  const box = async () => (await field.boundingBox())!

  // Go near the end of the field, and click a line in the middle of the screen.
  const middle = { x: (await box()).x + 200, y: page.viewportSize()!.height / 2 }
  await page.mouse.move(middle.x, middle.y)
  await page.mouse.wheel(0, 1600)
  await expect.poll(async () => (await box()).y).toBeLessThan(-1000)
  await page.mouse.click(middle.x, middle.y)
  const before = await box()
  for (const key of ['a', 'b', 'Backspace']) {
    await page.keyboard.press(key)
    expect(await box()).toEqual(before)
  }
  await field.press('Escape')
})

test('a folder has preconditions for each case in it, and in the folders inside it', async ({ page }) => {
  await api.project('Folder preconditions', 'FPRE')
  const top = await api.call<{ id: number }>('POST', '/projects/FPRE/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const inner = await api.call<{ id: number }>('POST', '/projects/FPRE/folders', { name: 'Cards', parent_id: top.id, kind: 'case' })
  await api.newCase('FPRE', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { folder_id: inner.id })

  // A folder with no description and no precondition shows the two links in one row.
  await page.goto(`/p/FPRE/cases?folder=${top.id}`)
  const addDesc = page.getByRole('button', { name: 'Add a description' })
  const addPre = page.getByRole('button', { name: 'Add a precondition' })
  const top1 = (await addDesc.boundingBox())!.y
  expect((await addPre.boundingBox())!.y).toBe(top1)
  // "Add a description" opens its field at the place of the row. "Add a precondition" goes to the next line.
  await addDesc.click()
  expect((await page.getByLabel('Folder description').boundingBox())!.y).toBeLessThanOrEqual(top1)
  expect((await addPre.boundingBox())!.y).toBeGreaterThan(top1 + 20)
  await page.getByLabel('Folder description').press('Escape')
  expect((await addPre.boundingBox())!.y).toBe(top1)
  // Esc on the new line closes it, and the focus goes back to the link.
  await addPre.click()
  await expect(page.getByRole('heading', { name: 'Preconditions', exact: true })).toBeVisible()
  await page.getByLabel('New precondition').press('Escape')
  await expect(addPre).toBeFocused()
  await expect(page.getByRole('heading', { name: 'Preconditions', exact: true })).toBeHidden()

  // Each line saves on its own, as the name of the folder does.
  await addPre.click()
  await page.getByLabel('New precondition').fill('The shop has one product in stock.')
  await page.getByLabel('New precondition').press('Enter')
  const own = page.getByRole('list', { name: 'Preconditions of Checkout' })
  await expect(own).toContainText('Saved')
  await expect(own).toContainText('The shop has one product in stock.')
  // The folder has a precondition now: "Add a precondition" is on the right of the title Preconditions, not next to "Add a description".
  const preHead = page.getByRole('heading', { name: 'Preconditions', exact: true })
  await expect(preHead).toBeVisible()
  await expect(addPre).toHaveCount(1)
  const headBox = (await preHead.boundingBox())!
  const addBox = (await addPre.boundingBox())!
  expect(addBox.y).toBeGreaterThan(top1 + 40)
  expect(Math.abs(addBox.y + addBox.height / 2 - (headBox.y + headBox.height / 2))).toBeLessThan(4)
  expect(addBox.x).toBeGreaterThan(headBox.x + headBox.width)

  // The folder inside it and its case show the line closed, with the name of the folder.
  await page.goto(`/p/FPRE/cases?folder=${inner.id}`)
  // The folder inside it has no own precondition, but shows the title for the line of Checkout: the add links are on the right of the title, not in the heading.
  await expectAddLinksByTitle(page, page.getByRole('button', { name: '1 from the folder Checkout' }))
  await page.getByRole('button', { name: '1 from the folder Checkout' }).click()
  await expect(page.getByRole('list', { name: 'Preconditions from the folders' })).toContainText('The shop has one product in stock.')
  await page.goto('/p/FPRE/cases/1')
  await expect(page.getByRole('button', { name: '1 from the folder Checkout' })).toHaveAttribute('aria-expanded', 'false')
  // The change is not a version of the case. Its History tab shows it as a line of the folder.
  await page.getByRole('tab', { name: /^History/ }).click()
  await expect(page.getByText('The preconditions of the folder Checkout changed, and this case changed with it')).toBeVisible()
  await expect(page.getByText('Folder · not a version')).toBeVisible()

  // In the case, the line of the folders comes before the own preconditions, and the add links are in the header of the part.
  await page.getByRole('tab', { name: /^Steps/ }).click()
  const pres = page.getByRole('region', { name: 'Preconditions' })
  await pres.getByRole('button', { name: 'Add a precondition' }).click()
  await page.getByLabel('New precondition').fill('A card is saved.')
  await page.getByLabel('New precondition').press('Enter')
  const caseOwn = pres.getByRole('list', { name: 'Preconditions of this case' })
  await expect(caseOwn).toContainText('A card is saved.')
  const folderLine = pres.getByRole('button', { name: '1 from the folder Checkout' })
  expect((await folderLine.boundingBox())!.y).toBeLessThan((await caseOwn.boundingBox())!.y)
  expect((await pres.getByRole('button', { name: 'Add a precondition' }).boundingBox())!.y).toBeLessThan((await folderLine.boundingBox())!.y)
  // After a keyboard end on a line that is gone, the focus goes back to the link of the header.
  const preAdd = pres.getByRole('button', { name: 'Add a precondition' })
  await preAdd.click()
  await page.getByLabel('New precondition').press('Escape')
  await expect(preAdd).toBeFocused()
  await caseOwn.getByRole('button', { name: 'A card is saved.', exact: true }).click()
  await page.getByLabel('Precondition 1').fill('')
  await page.getByLabel('Precondition 1').press('Enter')
  await expect(caseOwn).toBeHidden()
  await expect(preAdd).toBeFocused()
  await preAdd.click()
  await page.getByLabel('New precondition').fill('A card is saved.')
  await page.getByLabel('New precondition').press('Enter')
  await expect(caseOwn).toContainText('A card is saved.')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // A delete offers Undo, which puts the line back.
  await page.goto(`/p/FPRE/cases?folder=${top.id}`)
  await own.getByRole('button', { name: 'Delete the precondition “The shop has one product in stock.”' }).click()
  await expect(own).toBeHidden()
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(own).toContainText('The shop has one product in stock.')
  await page.reload()
  await expect(own).toContainText('The shop has one product in stock.')

  // In the folder inside it, the link of the title opens a new line below the line of Checkout. Esc puts the focus back on that link.
  await page.goto(`/p/FPRE/cases?folder=${inner.id}`)
  const inherited = page.getByRole('button', { name: '1 from the folder Checkout' })
  await expectAddLinksByTitle(page, inherited)
  await addPre.click()
  const field = page.getByLabel('New precondition')
  expect((await field.boundingBox())!.y).toBeGreaterThan((await inherited.boundingBox())!.y)
  await field.press('Escape')
  await expect(addPre).toBeFocused()
  await addPre.click()
  await field.fill('A card can be saved.')
  await field.press('Enter')
  const cards = page.getByRole('list', { name: 'Preconditions of Cards' })
  await expect(cards).toContainText('Saved')
  await expect(cards).toContainText('A card can be saved.')
  await expectAddLinksByTitle(page, inherited)
})

/** "Add a precondition" and "Add a shared step" show once, on the line of the title Preconditions and to its right, above the line of the folders above. */
async function expectAddLinksByTitle(page: Page, inherited: Locator) {
  const head = page.getByRole('heading', { name: 'Preconditions', exact: true })
  await expect(head).toBeVisible()
  const headBox = (await head.boundingBox())!
  for (const name of ['Add a precondition', 'Add a shared step']) {
    const link = page.getByRole('button', { name })
    await expect(link).toHaveCount(1)
    const box = (await link.boundingBox())!
    expect(Math.abs(box.y + box.height / 2 - (headBox.y + headBox.height / 2))).toBeLessThan(4)
    expect(box.x).toBeGreaterThan(headBox.x + headBox.width)
    expect(box.y).toBeLessThan((await inherited.boundingBox())!.y)
  }
}

/** The opened lines of a shared step precondition are indented: their numbers start under its title. */
async function expectStepsUnderTitle(page: Page, list: Locator) {
  await list.getByRole('button', { name: '1 step of PORD-S1' }).click()
  const step = list.getByRole('listitem').filter({ hasText: 'Open the sign-in page.' }).last()
  await expect(step).toBeVisible()
  const title = (await list.getByRole('link', { name: 'Sign in' }).boundingBox())!
  expect((await step.boundingBox())!.x).toBeGreaterThanOrEqual(title.x)
  await list.getByRole('button', { name: '1 step of PORD-S1' }).click()
}

test('the preconditions of a folder and of a case take a new order by their handles', async ({ page, browser }) => {
  await api.project('Precondition Order', 'PORD')
  const folder = await api.call<{ id: number }>('POST', '/projects/PORD/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const shared = await api.call<T.SharedStep>('POST', '/projects/PORD/shared-steps', {
    title: 'Sign in',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Open the sign-in page.', expected: 'The form shows.' }],
    params: [],
  })
  const line = (text: string) => ({ text, steps: [], shared_step: false })
  await api.call('PATCH', `/projects/PORD/folders/${folder.id}`, {
    preconditions: [line('The shop is open.'), line('The cart is empty.'), { text: '', shared_step: true, steps: [{ kind: 'shared', shared_number: shared.number }] }],
    preconditions_rev: 0,
  })
  await api.newCase('PORD', 'Pay with a saved card', [['Pay.', 'Paid.']], {
    folder_id: folder.id,
    preconditions: [line('A card is saved.'), line('The customer is signed in.')],
  })
  const handle = (text: string) => page.getByRole('button', { name: `Move the precondition “${text}”` })

  // In a folder, a drop saves the new order at once.
  await page.goto(`/p/PORD/cases?folder=${folder.id}`)
  const own = page.getByRole('list', { name: 'Preconditions of Checkout' })
  const lines = own.getByRole('listitem')
  // The line starts the drag, not the button of its handle (Firefox starts no drag from a button): a press makes it draggable.
  await expect(handle('The cart is empty.')).not.toHaveAttribute('draggable')
  await expect(lines.nth(1)).not.toHaveAttribute('draggable', 'true')
  await handle('The cart is empty.').hover()
  await page.mouse.down()
  await expect(lines.nth(1)).toHaveAttribute('draggable', 'true')
  // The press ends with no drag: it is a click, and the menu of the handle opens.
  await page.mouse.up()
  await expect(page.getByRole('menuitem', { name: 'Move up' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(lines.nth(1)).not.toHaveAttribute('draggable', 'true')
  await handle('The cart is empty.').dragTo(lines.nth(0), { targetPosition: { x: 30, y: 4 } })
  await expect(lines.nth(0)).toContainText('The cart is empty.')
  await expect(lines.nth(0).getByRole('status')).toHaveText('Saved')
  await expect(lines.nth(1)).toContainText('The shop is open.')
  // The drop ends the press: after the save, no line can start a drag from its text.
  await expect(own.locator('li[draggable="true"]')).toHaveCount(0)
  // The menu of the handle moves the shared step line to the top.
  await handle('Sign in').click()
  await page.getByRole('menuitem', { name: 'Move to top' }).click()
  await expect(lines.nth(0).getByRole('link', { name: 'Sign in' })).toBeVisible()
  await expect(lines.nth(0).getByRole('status')).toHaveText('Saved')
  await page.reload()
  await expect(lines.nth(0)).toContainText('Sign in')
  await expect(lines.nth(1)).toContainText('The cart is empty.')
  await expect(lines.nth(2)).toContainText('The shop is open.')
  await expectStepsUnderTitle(page, own)

  // The case gets the folder lines in the new order. Its own lines move in the draft, and "Save case" makes a version.
  await page.goto('/p/PORD/cases/1')
  await page.getByRole('button', { name: '3 from the folder Checkout' }).click()
  await expect(page.getByRole('list', { name: 'Preconditions from the folders' }).getByRole('listitem').nth(0)).toContainText('Sign in')
  const mine = page.getByRole('list', { name: 'Preconditions of this case' }).getByRole('listitem')
  await handle('The customer is signed in.').click()
  await page.getByRole('menuitem', { name: 'Move up' }).click()
  await expect(mine.nth(0)).toContainText('The customer is signed in.')
  await expect(handle('The customer is signed in.')).toBeFocused()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(mine.nth(0)).toContainText('The customer is signed in.')
  await expect(mine.nth(1)).toContainText('A card is saved.')
  // The History tab says that a folder line moved, from its old place to its new place.
  await page.getByRole('tab', { name: /^History/ }).click()
  await page.getByRole('button', { name: /The preconditions of the folder Checkout changed/ }).first().click()
  await expect(page.getByText('Precondition 3 → 1')).toBeVisible()
  await expect(page.getByText('Moved', { exact: true })).toBeVisible()

  // A viewer has no handles.
  await api.member('Vic Order', 'vic.order@example.test', 'viewer', 'viewer pass 123')
  const viewer = await pageAs(browser, 'vic.order@example.test', 'viewer pass 123')
  await viewer.goto(`/p/PORD/cases?folder=${folder.id}`)
  await expect(viewer.getByRole('list', { name: 'Preconditions of Checkout' })).toContainText('The cart is empty.')
  await expect(viewer.getByRole('button', { name: /^Move the precondition/ })).toHaveCount(0)
  await expectStepsUnderTitle(viewer, viewer.getByRole('list', { name: 'Preconditions of Checkout' }))
  await viewer.goto('/p/PORD/cases/1')
  await expect(viewer.getByRole('list', { name: 'Preconditions of this case' })).toContainText('A card is saved.')
  await expect(viewer.getByRole('button', { name: /^Move / })).toHaveCount(0)
  await viewer.context().close()
})

test('an opened shared step precondition stays open when it moves', async ({ page }) => {
  await api.project('Open Line Order', 'OLO')
  const folder = await api.call<{ id: number }>('POST', '/projects/OLO/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const shared = async (title: string) =>
    api.call<T.SharedStep>('POST', '/projects/OLO/shared-steps', {
      title,
      owner_id: null,
      folder_id: null,
      steps: [{ action: `${title}: open the page.`, expected: 'It shows.' }],
      params: [],
    })
  const one = await shared('Sign in')
  const two = await shared('Fill the cart')
  const line = (n: number) => ({ text: '', shared_step: true, steps: [{ kind: 'shared', shared_number: n }] })
  await api.call('PATCH', `/projects/OLO/folders/${folder.id}`, { preconditions: [line(one.number), line(two.number)], preconditions_rev: 0 })

  await page.goto(`/p/OLO/cases?folder=${folder.id}`)
  const lines = page.getByRole('list', { name: 'Preconditions of Checkout' })
  await lines.getByRole('button', { name: '1 step of OLO-S1' }).click()
  await page.getByRole('button', { name: 'Move the precondition “Sign in”' }).click()
  await page.getByRole('menuitem', { name: 'Move down' }).click()
  await expect(lines.getByRole('listitem').nth(0)).toContainText('Fill the cart')
  // The open lines go with their shared step, not with the place.
  await expect(lines.getByRole('button', { name: '1 step of OLO-S1' })).toHaveAttribute('aria-expanded', 'true')
  await expect(lines.getByRole('button', { name: '1 step of OLO-S2' })).toHaveAttribute('aria-expanded', 'false')
  await expect(lines.getByText('Sign in: open the page.')).toBeVisible()
  await expect(lines.getByText('Fill the cart: open the page.')).toBeHidden()
})

test('a folder has tags that each case in it and in its subfolders gets', async ({ page, browser }) => {
  await api.project('Folder tags', 'FTAG')
  const top = await api.call<{ id: number }>('POST', '/projects/FTAG/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const inner = await api.call<{ id: number }>('POST', '/projects/FTAG/folders', { name: 'Cards', parent_id: top.id, kind: 'case' })
  await api.newCase('FTAG', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { folder_id: inner.id })
  await api.newCase('FTAG', 'Search the shop', [['Search.', '']], { tags: ['regression'] })

  // With no tag and no precondition, "Add a tag" is in the row of "Add a precondition".
  await page.goto(`/p/FTAG/cases?folder=${top.id}`)
  const addTag = page.getByRole('button', { name: 'Add a tag' })
  const addPre = page.getByRole('button', { name: 'Add a precondition' })
  expect((await addTag.boundingBox())!.y).toBe((await addPre.boundingBox())!.y)

  // Enter saves each tag at once, cleaned as the tags of a case are, and keeps the field open.
  await addTag.click()
  const field = page.getByRole('combobox', { name: 'Add a tag' }).or(page.getByRole('textbox', { name: 'Add a tag' }))
  await field.fill('Smoke Test')
  await field.press('Enter')
  const tags = page.getByRole('group', { name: 'Folder tags' })
  await expect(tags).toContainText('smoke-test')
  await expect(tags.getByRole('status')).toHaveText('Saved')
  await field.fill('regression')
  await field.press('Enter')
  await expect(tags.getByRole('button', { name: 'Remove tag regression' })).toBeVisible()
  // A failed save takes the chip away again and puts the tag back in the field.
  await page.route(`**/api/projects/FTAG/folders/${top.id}`, (route) => route.abort())
  await field.fill('payments')
  await field.press('Enter')
  await expect(page.getByText('The server does not answer. Check your connection.')).toBeVisible()
  await expect(tags.getByRole('button', { name: 'Remove tag payments' })).toHaveCount(0)
  await expect(field).toHaveValue('payments')
  await page.unroute(`**/api/projects/FTAG/folders/${top.id}`)
  await field.fill('')
  await field.press('Escape')
  await expect(page.getByText('Each case in this folder and its subfolders has these tags.')).toBeVisible()

  // A remove saves at once too, and stays after a reload.
  await tags.getByRole('button', { name: 'Remove tag smoke-test' }).click()
  await expect(tags).not.toContainText('smoke-test')
  await page.reload()
  await expect(tags).toContainText('regression')
  await expect(tags).not.toContainText('smoke-test')

  // A case in the folder inside shows the tag of the folder, with no remove button.
  await page.goto('/p/FTAG/cases/1')
  const chip = page.getByLabel('regression, from the folder Checkout')
  await expect(chip).toBeVisible()
  await chip.hover()
  await expect(page.getByRole('tooltip')).toHaveText('From the folder Checkout')
  await expect(page.getByRole('button', { name: 'Remove tag regression' })).toHaveCount(0)

  // The search page finds the cases of the folder by its tag, with the cases that have the tag themselves.
  await page.goto('/p/FTAG/search?tag=regression')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/FTAG-TC1/, /FTAG-TC2/])
  await expect(page.getByRole('group', { name: 'Tag' }).locator('label', { hasText: 'regression' })).toContainText('2')

  // A viewer sees the tags, and cannot change them.
  await api.member('Vito Tags', 'vito.tags@example.test', 'viewer', 'viewer pass 123')
  const viewer = await pageAs(browser, 'vito.tags@example.test', 'viewer pass 123')
  await viewer.goto(`/p/FTAG/cases?folder=${top.id}`)
  await expect(viewer.getByRole('group', { name: 'Folder tags' })).toContainText('regression')
  await expect(viewer.getByRole('button', { name: 'Add a tag' })).toHaveCount(0)
  await expect(viewer.getByRole('button', { name: 'Remove tag regression' })).toHaveCount(0)
  await viewer.context().close()
})

test('two quick deletes in the preconditions of a folder delete the two lines that the person clicked', async ({ page }) => {
  await api.project('Folder quick delete', 'FQD')
  const folder = await api.call<{ id: number }>('POST', '/projects/FQD/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const lines = ['The shop is open.', 'The cart has one item.', 'The customer is signed in.'].map((text) => ({ text, steps: [] }))
  await api.call('PATCH', `/projects/FQD/folders/${folder.id}`, { preconditions: lines, preconditions_rev: 0 })
  // The first save is slow, so the second click comes while the screen still shows the three lines.
  let slow = true
  await page.route(`**/api/projects/FQD/folders/${folder.id}`, async (route) => {
    if (route.request().method() === 'PATCH' && slow) {
      slow = false
      await new Promise((done) => setTimeout(done, 800))
    }
    await route.continue()
  })
  await page.goto(`/p/FQD/cases?folder=${folder.id}`)
  const own = page.getByRole('list', { name: 'Preconditions of Checkout' })
  await own.getByRole('button', { name: 'Delete the precondition “The shop is open.”' }).click()
  await own.getByRole('button', { name: 'Delete the precondition “The cart has one item.”' }).click()
  await expect(own.getByRole('listitem')).toHaveCount(1)
  await page.reload()
  await expect(own.getByRole('listitem')).toHaveCount(1)
  await expect(own).toContainText('The customer is signed in.')
})

test('the history of a case puts a shared step change and a case version in the order of their times', async ({ page }) => {
  await api.project('History Order', 'HOR')
  await api.newCase('HOR', 'Pay with a saved card', [['Pay.', 'The order is confirmed.']])
  // The server writes no zeros at the end of the fraction of a second. Here the shared step change
  // (.123) is later than the case version (.12), but as text ".12Z" sorts after ".123Z".
  await page.route('**/api/projects/HOR/cases/1/versions*', async (route) => {
    const versions = (await (await route.fetch()).json()) as T.Version[]
    await route.fulfill({ json: versions.map((v) => ({ ...v, created_at: '2026-01-01T10:00:00.12Z' })) })
  })
  await page.route('**/api/projects/HOR/cases/1/shared-changes', (route) =>
    route.fulfill({
      json: [{ shared_number: 1, title: 'Sign in', version: 2, author: null, by_ai: false, summary: '', created_at: '2026-01-01T10:00:00.123Z', changes: [] }],
    }),
  )
  await page.goto('/p/HOR/cases/1')
  await page.getByRole('tab', { name: /^History/ }).click()
  const lines = page.getByRole('tabpanel').locator('ol > li')
  await expect(lines).toHaveCount(2)
  await expect(lines.first()).toContainText('Shared step HOR-S1 changed')
  await expect(lines.nth(1)).toContainText('v1')
})

test('the search page finds folders and cases, and its filters choose the cases', async ({ page }) => {
  await api.project('Search', 'FIND')
  const pay = await api.call<T.Folder>('POST', '/projects/FIND/folders', { name: 'Payments', description: null, parent_id: null, kind: 'case' })
  const cards = await api.call<T.Folder>('POST', '/projects/FIND/folders', { name: 'Saved cards', description: null, parent_id: pay.id, kind: 'case' })
  await api.call('PATCH', `/projects/FIND/folders/${pay.id}`, { description: 'Card and gift card payments.' })
  await api.newCase('FIND', 'Pay with a saved card', [], { priority: 'high', tags: ['smoke'], folder_id: cards.id })
  await api.newCase('FIND', 'Pay with a gift card', [], { priority: 'low', tags: ['regression'], folder_id: pay.id })
  await api.newCase('FIND', 'Refund an order', [], { priority: 'medium', tags: ['smoke', 'refund'] })

  // The case list has no search box and no filters. The sidebar box opens the search.
  await page.goto('/p/FIND/cases')
  await expect(page.getByText('3 cases')).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Priority' })).toHaveCount(0)
  // "Advanced search" is below the box. It shows on focus, in a row of its own.
  const advanced = page.getByRole('link', { name: 'Advanced search' })
  await expect(advanced).toHaveCSS('opacity', '0')
  await page.getByRole('button', { name: /^Search or jump to/ }).focus()
  await page.keyboard.press('Tab')
  await expect(advanced).toBeFocused()
  await expect(advanced).toHaveCSS('opacity', '1')
  await advanced.click()
  await expect(page).toHaveURL(/\/p\/FIND\/search$/)
  await expect(page.getByText('Type words, or pick a filter on the left')).toBeVisible()

  const results = page.getByRole('list', { name: 'Results' })
  const result = (text: string) => results.getByRole('listitem').filter({ hasText: text })
  const folderResult = (text: string) => result(text).filter({ has: page.getByRole('img', { name: 'Folder' }) })
  const field = page.getByLabel('Search folders and cases')
  // Fast typing keeps each letter, although each key changes the address.
  await field.pressSequentially('saved card')
  await expect(field).toHaveValue('saved card')
  await expect(result('FIND-TC1')).toBeVisible()
  // Words find folders by name and description, and cases by title, ID and folder.
  await field.fill('card')
  await expect(page.getByRole('status').filter({ hasText: 'results for' })).toHaveText('4 results for “card”')
  await expect(folderResult('Saved cards')).toContainText('Payments')
  await expect(folderResult('Saved cards')).toContainText('1 case')
  await expect(result('Card and gift card payments.')).toBeVisible()
  await expect(result('FIND-TC1')).toContainText('Pay with a saved card')
  await expect(result('FIND-TC2')).toBeVisible()
  await expect(result('FIND-TC3')).toHaveCount(0)
  // The kind of result.
  await page.getByRole('radio', { name: /^Folders/ }).click()
  await expect(results.getByRole('listitem')).toHaveCount(2)
  // A filter of cases hides the folders, so "Folders" shows as "All" while the filter is on.
  await page.getByRole('group', { name: 'Priority' }).getByRole('checkbox', { name: /^High/ }).click()
  await expect(page.getByRole('radio', { name: /^All/ })).toHaveAttribute('aria-checked', 'true')
  await expect(page.getByRole('radio', { name: /^Folders/ })).toBeDisabled()
  await expect(result('FIND-TC1')).toBeVisible()
  await page.getByRole('button', { name: 'Remove the filter Priority: High' }).click()
  await expect(page.getByRole('radio', { name: /^Folders/ })).toHaveAttribute('aria-checked', 'true')
  await page.getByRole('radio', { name: /^All/ }).click()
  // Two changes before the page draws again keep both: here a click on "Cases", then on the priority "High".
  await page.evaluate(() => {
    ;[...document.querySelectorAll<HTMLElement>('[role="radio"]')].find((e) => e.textContent?.startsWith('Cases'))!.click()
    const priority = [...document.querySelectorAll('fieldset')].find((f) => f.querySelector('legend')?.textContent === 'Priority')!
    ;[...priority.querySelectorAll('label')].find((l) => l.textContent?.startsWith('High'))!.querySelector<HTMLElement>('[role="checkbox"]')!.click()
  })
  await expect(page).toHaveURL(/kind=cases/)
  await expect(page).toHaveURL(/priority=high/)
  await page.getByRole('button', { name: 'Remove the filter Priority: High' }).click()
  await page.getByRole('radio', { name: /^All/ }).click()
  // By ID.
  await field.fill('FIND-TC3')
  await expect(result('FIND-TC3')).toContainText('Refund an order')
  await expect(results.getByRole('listitem')).toHaveCount(1)
  // No match.
  await field.fill('no such words')
  await expect(page.getByText('No results for “no such words”')).toBeVisible()
  // Filters in the words still work.
  await field.fill('priority:low pay')
  await expect(result('FIND-TC2')).toBeVisible()
  await expect(results.getByRole('listitem')).toHaveCount(1)
  await field.fill('')

  // A filter of the column, with no words: the counts are of the other filters, and a chip can remove it.
  const priority = page.getByRole('group', { name: 'Priority' })
  await priority.getByRole('checkbox', { name: /^High/ }).click()
  await expect(result('FIND-TC1')).toBeVisible()
  await expect(results.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('radio', { name: /^Folders/ })).toBeDisabled()
  await priority.getByRole('checkbox', { name: /^Low/ }).click()
  await expect(results.getByRole('listitem')).toHaveCount(2)
  // The filters are in the address, so a reload keeps them.
  await page.reload()
  await expect(results.getByRole('listitem')).toHaveCount(2)
  await page.getByRole('button', { name: 'Remove the filter Priority: Low' }).click()
  await expect(results.getByRole('listitem')).toHaveCount(1)
  // A tag with no case for the other filters is not in the list. The address can still name it.
  await expect(page.getByRole('group', { name: 'Tag' }).getByRole('checkbox', { name: /^refund/ })).toHaveCount(0)
  await page.goto('/p/FIND/search?priority=high&tag=refund')
  await expect(page.getByText('No results with 2 filters')).toBeVisible()
  await page.getByRole('button', { name: 'Clear filters' }).click()
  await expect(page.getByText('Type words, or pick a filter on the left')).toBeVisible()

  // The folder filter looks in the folders inside it too.
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Payments', exact: true }).click()
  await expect(result('FIND-TC1')).toBeVisible()
  await expect(result('FIND-TC2')).toBeVisible()
  await expect(results.getByRole('listitem')).toHaveCount(2)
  // A click on a folder opens it in the case list.
  await page.getByRole('combobox', { name: 'Folder' }).click()
  await page.getByRole('option', { name: 'Any folder' }).click()
  await field.fill('saved cards')
  await folderResult('Saved cards').getByRole('link', { name: 'Saved cards' }).click()
  await expect(page.getByRole('heading', { name: 'Saved cards', level: 1 })).toBeVisible()
  await expect(page.getByRole('complementary', { name: 'Folders' }).getByRole('treeitem', { name: 'Saved cards' })).toHaveAttribute('aria-selected', 'true')

  // An old address of the case list with a filter opens the search page with the filter.
  await page.goto(`/p/FIND/cases?folder=${pay.id}&priority=low`)
  await expect(page).toHaveURL(new RegExp(`/p/FIND/search\\?.*priority=low`))
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/FIND-TC2/])

  // The bulk actions work on the search page too.
  await page.goto('/p/FIND/search?tag=smoke')
  await page.getByRole('checkbox', { name: 'Select FIND-TC3' }).click()
  const bar = page.getByRole('toolbar', { name: 'Actions for the selected cases' })
  await bar.getByRole('button', { name: 'Set priority' }).click()
  await page.getByRole('menuitem', { name: 'Low' }).click()
  await expect(page.getByText('Changed 1 case')).toBeVisible()
  await expect(result('FIND-TC3')).toContainText('Low')
  await expect(bar).toBeHidden()
})

test('the quick search jumps to a folder or a case, and opens all results', async ({ page }) => {
  await api.project('Quick Search', 'QUICK')
  const pay = await api.call<T.Folder>('POST', '/projects/QUICK/folders', { name: 'Payments', description: null, parent_id: null, kind: 'case' })
  await api.newCase('QUICK', 'Pay with a saved card', [], { folder_id: pay.id })
  await api.newCase('QUICK', 'Refund an order')

  await page.goto('/p/QUICK/cases')
  const dialog = page.getByRole('dialog', { name: 'Search or jump to' })
  // Not on top of another dialog.
  await page.getByRole('complementary', { name: 'Folders' }).getByRole('button', { name: 'New folder' }).click()
  await expect(page.getByRole('dialog', { name: 'New folder' })).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await expect(dialog).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'New folder' })).toHaveCount(0)
  await page.keyboard.press('ControlOrMeta+k')
  const box = dialog.getByRole('combobox', { name: 'Search or jump to' })
  await expect(box).toBeFocused()
  await expect(dialog).toContainText('Type a case ID, words of a title, or a folder name.')
  // Folders first, then cases. Enter opens the first result.
  await box.fill('pay')
  await expect(dialog.getByRole('group', { name: 'Folders' }).getByRole('option')).toHaveText([/Payments/])
  await expect(dialog.getByRole('group', { name: 'Cases' }).getByRole('option')).toHaveText([/QUICK-TC1/])
  await box.press('Enter')
  await expect(page.getByRole('heading', { name: 'Payments', level: 1 })).toBeVisible()
  // The arrow keys move to a case.
  await page.getByRole('button', { name: /^Search or jump to/ }).click()
  await box.fill('pay')
  await expect(dialog.getByRole('group', { name: 'Cases' }).getByRole('option')).toHaveCount(1)
  await box.press('ArrowDown')
  await expect(dialog.getByRole('option', { name: /QUICK-TC1/ })).toHaveAttribute('aria-selected', 'true')
  await box.press('Enter')
  await expect(page).toHaveURL(/\/p\/QUICK\/cases\/1$/)
  // No match.
  await page.keyboard.press('ControlOrMeta+k')
  await box.fill('nothing like it')
  await expect(dialog).toContainText('No folders or cases match “nothing like it”')
  // While the list is for older words, Enter shows all results of the typed words, not an old result.
  await box.fill('pay')
  await expect(dialog.getByRole('option', { name: /QUICK-TC1/ })).toBeVisible()
  await page.route(
    (u) => u.pathname === '/api/projects/QUICK/search' && u.searchParams.has('folder_limit'),
    () => {},
  )
  await box.fill('refund')
  await box.press('Enter')
  await expect(page).toHaveURL(/\/p\/QUICK\/search\?q=refund$/)
  await page.unrouteAll({ behavior: 'ignoreErrors' })
  // Ctrl+Enter (⌘Enter on a Mac) opens the search page with the words.
  await page.keyboard.press('ControlOrMeta+k')
  await box.fill('refund')
  await expect(dialog.getByRole('option', { name: /QUICK-TC2/ })).toBeVisible()
  await box.press('ControlOrMeta+Enter')
  await expect(page).toHaveURL(/\/p\/QUICK\/search\?q=refund$/)
  await expect(page.getByLabel('Search folders and cases')).toHaveValue('refund')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveCount(1)
})

test('the folder tree opens and closes with the mouse and the keyboard', async ({ page }) => {
  await api.project('Tree', 'TREE')
  const top = await api.call<T.Folder>('POST', '/projects/TREE/folders', { name: 'Checkout', description: null, parent_id: null, kind: 'case' })
  const mid = await api.call<T.Folder>('POST', '/projects/TREE/folders', { name: 'Cards', description: null, parent_id: top.id, kind: 'case' })
  await api.call('POST', '/projects/TREE/folders', { name: 'Saved cards', description: null, parent_id: mid.id, kind: 'case' })
  await api.call('POST', '/projects/TREE/folders', { name: 'Shipping', description: null, parent_id: null, kind: 'case' })
  await api.newCase('TREE', 'Pay with a saved card', [], { folder_id: mid.id })

  await page.goto('/p/TREE/cases')
  const tree = page.getByRole('tree', { name: 'Folders' })
  const item = (name: string) => tree.getByRole('treeitem', { name, exact: true })
  // The folders start closed. The count of a folder includes the folders inside it.
  await expect(item('Cards')).toHaveCount(0)
  await expect(item('Checkout')).toHaveAttribute('aria-expanded', 'false')
  await expect(item('Checkout')).toContainText('1')
  await expect(item('Shipping')).not.toHaveAttribute('aria-expanded')
  // The arrow opens a folder, and does not select it.
  await item('Checkout').locator('[aria-hidden="true"]').first().click()
  await expect(item('Cards')).toBeVisible()
  await expect(item('Checkout')).toHaveAttribute('aria-selected', 'false')

  // The keyboard: Down moves, Right opens, Left closes, Enter selects.
  await item('Checkout').focus()
  await page.keyboard.press('ArrowDown')
  await expect(item('Cards')).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(item('Saved cards')).toBeVisible()
  await page.keyboard.press('ArrowLeft')
  await expect(item('Saved cards')).toHaveCount(0)
  await page.keyboard.press('ArrowLeft')
  await expect(item('Checkout')).toBeFocused()
  await page.keyboard.press('End')
  await expect(item('Shipping')).toBeFocused()
  await page.keyboard.press('Home')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Cards', level: 1 })).toBeVisible()
  await expect(item('Cards')).toHaveAttribute('aria-selected', 'true')

  // The open folders stay open after a reload.
  await page.reload()
  await expect(item('Cards')).toBeVisible()
  // "Collapse all folders" keeps the folders above the selected one open.
  await item('Cards').locator('[aria-hidden="true"]').first().click()
  await expect(item('Saved cards')).toBeVisible()
  await page.getByRole('button', { name: 'Collapse all folders' }).click()
  await expect(item('Saved cards')).toHaveCount(0)
  await expect(item('Cards')).toBeVisible()
  await page.getByRole('button', { name: 'Expand all folders' }).click()
  await expect(item('Saved cards')).toBeVisible()
})

test('the case editor keeps the folder tree at the left, with the folder of the case open', async ({ page }) => {
  await api.project('Editor Tree', 'EDTR')
  const top = await api.call<T.Folder>('POST', '/projects/EDTR/folders', { name: 'Checkout', description: null, parent_id: null, kind: 'case' })
  const mid = await api.call<T.Folder>('POST', '/projects/EDTR/folders', { name: 'Cards', description: null, parent_id: top.id, kind: 'case' })
  await api.newCase('EDTR', 'Pay with a saved card', [], { folder_id: mid.id })

  // The tree is at the left of the case, with its folder selected and the folders above it open.
  await page.goto('/p/EDTR/cases/1')
  const tree = page.getByRole('tree', { name: 'Folders' })
  const item = (name: string) => tree.getByRole('treeitem', { name, exact: true })
  await expect(item('Cards')).toHaveAttribute('aria-selected', 'true')
  await expect(item('Checkout')).toHaveAttribute('aria-expanded', 'true')
  // The tree only moves around: no folder menu and no "New folder".
  await expect(page.getByRole('button', { name: 'New folder' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Actions for folder Cards' })).toHaveCount(0)

  // With changes that are not saved, a click on a folder asks first. Cancel keeps the text.
  await page.getByLabel('Title').fill('Changed title')
  let question = ''
  page.once('dialog', (d) => {
    question = d.message()
    void d.dismiss()
  })
  await item('Checkout').click()
  await expect.poll(() => question).toContain('You have changes that are not saved.')
  await expect(page).toHaveURL(/\/cases\/1$/)
  await expect(page.getByLabel('Title')).toHaveValue('Changed title')
  // OK opens the case list at the folder.
  page.once('dialog', (d) => d.accept())
  await item('Checkout').click()
  await expect(page).toHaveURL(new RegExp(`/p/EDTR/cases\\?folder=${top.id}$`))
  await expect(page.getByRole('heading', { name: 'Checkout', level: 1 })).toBeVisible()

  // A new case from a folder has that folder selected.
  await page.getByRole('link', { name: 'New case' }).click()
  await expect(page).toHaveURL(/\/cases\/new/)
  await expect(item('Checkout')).toHaveAttribute('aria-selected', 'true')
  // With no changes, "All test cases" opens the whole list with no question.
  await page.getByRole('button', { name: 'All test cases' }).click()
  await expect(page).toHaveURL(/\/p\/EDTR\/cases$/)

  // "Hide folders" keeps the tree hidden in this browser, and "Show folders" brings it back.
  await page.goto('/p/EDTR/cases/1')
  await page.getByRole('button', { name: 'Hide folders' }).click()
  await expect(tree).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Show folders' })).toBeFocused()
  await page.reload()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card')
  await expect(tree).toHaveCount(0)
  await page.getByRole('button', { name: 'Show folders' }).click()
  await expect(item('Cards')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Hide folders' })).toBeFocused()

  // A narrow screen has no tree in the case, and the case list still has it.
  await page.setViewportSize({ width: 800, height: 900 })
  await expect(page.getByLabel('Title')).toBeVisible()
  await expect(tree).toBeHidden()
  await page.goto(`/p/EDTR/cases?folder=${mid.id}`)
  await expect(item('Cards')).toBeVisible()
})

test('a member changes many cases at one time from the case list', async ({ page }) => {
  await api.project('Bulk Work', 'BULK')
  await api.newCase('BULK', 'Pay with a saved card', [], { tags: ['smoke'] })
  await api.newCase('BULK', 'Pay with a gift card', [], { tags: ['smoke'] })
  await api.newCase('BULK', 'Refund an order')
  await api.call('POST', '/projects/BULK/folders', { name: 'Payment', parent_id: null, kind: 'case' })

  await page.goto('/p/BULK/cases')
  const bar = page.getByRole('toolbar', { name: 'Actions for the selected cases' })
  await expect(bar).toBeHidden()
  await page.getByRole('checkbox', { name: 'Select BULK-TC1' }).click()
  await page.getByRole('checkbox', { name: 'Select BULK-TC2' }).click()
  await expect(bar).toContainText('2 selected')

  // Priority: the two cases change, the third does not.
  await bar.getByRole('button', { name: 'Set priority' }).click()
  await page.getByRole('menuitem', { name: 'High' }).click()
  await expect(page.getByText('Changed 2 cases')).toBeVisible()
  await expect(caseRow(page, 'BULK-TC1')).toContainText('High')
  await expect(caseRow(page, 'BULK-TC2')).toContainText('High')
  await expect(caseRow(page, 'BULK-TC3')).toContainText('Medium')
  // The selection is empty after a change.
  await expect(bar).toBeHidden()

  // Owner and tags, for all cases of the page.
  await page.getByRole('checkbox', { name: 'Select all cases' }).click()
  await expect(bar).toContainText('3 selected')
  await bar.getByRole('button', { name: 'Set owner' }).click()
  await page.getByRole('menuitem', { name: 'Maya Admin' }).click()
  await expect(caseRow(page, 'BULK-TC3')).toContainText('Maya Admin')
  await page.getByRole('checkbox', { name: 'Select all cases' }).click()
  await bar.getByRole('button', { name: 'Add tag' }).click()
  await page.getByRole('dialog').getByLabel('Tag').fill('Regression')
  await page.getByRole('dialog').getByRole('button', { name: 'Add tag' }).click()
  await expect(caseRow(page, 'BULK-TC3')).toContainText('regression')
  await page.getByRole('checkbox', { name: 'Select BULK-TC1' }).click()
  await bar.getByRole('button', { name: 'Remove tag' }).click()
  await page.getByRole('menuitem', { name: 'smoke' }).click()
  await expect(caseRow(page, 'BULK-TC1')).not.toContainText('smoke')
  await expect(caseRow(page, 'BULK-TC2')).toContainText('smoke')

  // The change is a version of the case, with the member as its author.
  const one = await api.call<T.Case>('GET', '/projects/BULK/cases/1')
  expect(one.version).toBe(5)

  // Move to a folder.
  await page.getByRole('checkbox', { name: 'Select BULK-TC1' }).click()
  await page.getByRole('checkbox', { name: 'Select BULK-TC3' }).click()
  await bar.getByRole('button', { name: 'Move to folder' }).click()
  await page.getByRole('menuitem', { name: 'Payment' }).click()
  await expect(page.getByText('Moved 2 cases')).toBeVisible()
  const folders = page.getByRole('complementary', { name: 'Folders' })
  await folders.getByRole('treeitem', { name: 'Payment', exact: true }).click()
  await expect(page.getByText('2 cases', { exact: true })).toBeVisible()
  await expect(caseRow(page, 'BULK-TC2')).toBeHidden()

  // Archive: the cases leave the list.
  await page.getByRole('checkbox', { name: 'Select all cases' }).click()
  page.once('dialog', (d) => d.accept())
  await bar.getByRole('button', { name: 'Archive' }).click()
  await expect(page.getByText('Archived 2 cases')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'No test cases here yet' })).toBeVisible()

  // The owner filter of the search page.
  await page.goto('/p/BULK/search?owner=none')
  await expect(page.getByText('No results with 1 filter')).toBeVisible()
  await page.getByRole('group', { name: 'Owner' }).getByRole('checkbox', { name: /^Maya Admin/ }).click()
  await page.getByRole('button', { name: 'Remove the filter Owner: No owner' }).click()
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem').filter({ hasText: 'BULK-TC2' })).toBeVisible()
  // With words that match none of the cases of the owner, the owner keeps the name.
  await page.getByLabel('Search folders and cases').fill('nothing like it')
  await expect(page.getByText('No results for “nothing like it” with 1 filter')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove the filter Owner: Maya Admin' })).toBeVisible()
  await expect(page.getByRole('group', { name: 'Owner' }).locator('label', { hasText: 'Maya Admin' })).toContainText('0')
})

test('a viewer has no checkboxes in the case list', async ({ browser }) => {
  await api.project('Bulk View', 'BVIEW')
  await api.newCase('BVIEW', 'Pay with a saved card')
  await api.member('Vera Bulk', 'vera.bulk@example.test', 'viewer', 'viewer pass 123')
  const page = await pageAs(browser, 'vera.bulk@example.test', 'viewer pass 123')
  await page.goto('/p/BVIEW/cases')
  await expect(caseRow(page, 'BVIEW-TC1')).toBeVisible()
  await expect(page.getByRole('checkbox')).toHaveCount(0)
  await page.context().close()
})

test('a case has links to the previous and the next case, and tabs for its code and its results', async ({ page }) => {
  await api.project('Case Tabs', 'TABS')
  await api.newCase('TABS', 'First case', [['Do it.', 'It works.']])
  await api.newCase('TABS', 'Pay with {card}', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [{ row_key: '', values: { card: 'Visa' } }, { row_key: '', values: { card: 'Amex' } }],
  })
  await api.newCase('TABS', 'Third case', [['Do it.', 'It works.']])
  const run = await api.call<T.Run>('POST', '/projects/TABS/runs', { name: 'First round', environment: 'staging', case_numbers: [2] })
  const results = run.items[0].results
  await api.call('PUT', `/projects/TABS/runs/1/results/${results[0].id}`, { status: 'passed', actual: '', step_marks: {} })
  await api.call('PUT', `/projects/TABS/runs/1/results/${results[1].id}`, { status: 'failed', actual: '', step_marks: {} })

  await page.goto('/p/TABS/cases/2')
  const nav = page.getByRole('navigation', { name: 'Cases of this list' })
  await expect(nav).toContainText('2 of 3')
  // The arrows are in the row with the case ID: below the top bar, above the title.
  const navBox = (await nav.boundingBox())!
  const idBox = (await page.getByRole('button', { name: 'Copy ID TABS-TC2', exact: true }).boundingBox())!
  const titleBox = (await page.getByLabel('Title').boundingBox())!
  expect(Math.abs(navBox.y + navBox.height / 2 - (idBox.y + idBox.height / 2))).toBeLessThan(2)
  expect(navBox.y + navBox.height).toBeLessThanOrEqual(titleBox.y)
  // With a change that is not saved, the arrows ask first.
  await page.getByLabel('Title').fill('Pay with {card} now')
  let ask = page.waitForEvent('dialog')
  await nav.getByRole('link', { name: 'Next case: TABS-TC3' }).click()
  await (await ask).dismiss()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with {card} now')
  ask = page.waitForEvent('dialog')
  await nav.getByRole('link', { name: 'Next case: TABS-TC3' }).click()
  await (await ask).accept()
  await expect(page.getByLabel('Title')).toHaveValue('Third case')
  await expect(nav).toContainText('3 of 3')
  await nav.getByRole('link', { name: 'Previous case: TABS-TC2' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with {card}')
  await nav.getByRole('link', { name: 'Previous case: TABS-TC1' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('First case')
  await expect(nav).toContainText('1 of 3')
  // The first case has no previous case.
  await expect(nav.getByRole('button', { name: 'Previous case: none' })).toBeDisabled()
  await nav.getByRole('link', { name: 'Next case: TABS-TC2' }).click()
  await nav.getByRole('link', { name: 'Next case: TABS-TC3' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('Third case')
  await expect(nav.getByRole('button', { name: 'Next case: none' })).toBeDisabled()
  // A new case is in no list yet.
  await page.goto('/p/TABS/cases/new')
  await expect(page.getByLabel('Title')).toBeVisible()
  await expect(nav).toHaveCount(0)
  // The row with the case ID has the height of the arrows also with no arrows, so the title does not move when they load.
  expect((await page.getByLabel('Title').boundingBox())!.y).toBeCloseTo(titleBox.y, 0)
  await page.goto('/p/TABS/cases/3')
  await expect(page.getByLabel('Title')).toHaveValue('Third case')

  // A manual case: the Automation tab says how a test gets linked.
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByText('No automated test is linked to this case.')).toBeVisible()
  await expect(page.getByLabel('Example of a Playwright test with the tag')).toContainText("tag: '@TABS-TC3'")
  await expect(page.getByLabel('Example of a Gherkin scenario with the tag')).toContainText('@TABS-TC3')
  // A case that no run has.
  await page.getByRole('tab', { name: 'Results' }).click()
  await expect(page.getByText('No run has this case yet.')).toBeVisible()

  // The results of case 2, with one mark for each data row.
  await page.goto('/p/TABS/cases/2')
  // Each data row shows its last result.
  await expect(page.getByRole('link', { name: 'Row 1 last run: Passed in RUN-1' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Row 2 last run: Failed in RUN-1' })).toBeVisible()
  await page.getByRole('tab', { name: 'Results · 1' }).click()
  const row = page.getByRole('row', { name: /RUN-1 First round/ })
  await expect(row).toContainText('Failed')
  await expect(row).toContainText('staging')
  await expect(row).toContainText('v1')
  await expect(row.getByRole('img', { name: 'Row 1 (TABS-TC2-1): passed, Row 2 (TABS-TC2-2): failed' })).toBeVisible()
  await row.getByRole('link', { name: /RUN-1 First round/ }).click()
  await expect(page).toHaveURL(/\/p\/TABS\/runs\/1$/)
})

test('a fast column drag moves the column, and the handle of a column at the edge of a wide table stays in the table', async ({ page }) => {
  await api.project('Wide Data', 'WID')
  const keys = Array.from({ length: 12 }, (_, i) => `column_number_${i}`)
  await api.newCase('WID', 'Many columns', [[keys.map((k) => `{${k}}`).join(' '), 'All shows.']], {
    params: keys.map((key) => ({ key, type: 'text', options: [] })),
    rows: [{ row_key: '', values: Object.fromEntries(keys.map((k) => [k, 'a value of some length'])) }],
  })
  await page.goto('/p/WID/cases/1')
  const header = (i: number) => page.getByRole('columnheader').nth(i + 1)

  // The pointer jumps from column 0 to the left half of column 3, with no stop on the columns between: column 0 goes
  // just before column 3. A drop there keeps it.
  await page.getByRole('button', { name: 'Move the column column_number_0' }).hover()
  const target = (await header(3).boundingBox())!
  await page.mouse.down()
  const start = (await page.getByRole('button', { name: 'Move the column column_number_0' }).boundingBox())!
  await page.mouse.move(start.x + 10, start.y + 20)
  await page.mouse.move(target.x + 6, target.y + 12)
  await page.mouse.move(target.x + 8, target.y + 14)
  await expect(header(2)).toContainText('column_number_0')
  await page.mouse.up()
  await expect(header(0)).toContainText('column_number_1')
  await expect(header(1)).toContainText('column_number_2')
  await expect(header(2)).toContainText('column_number_0')
  await expect(header(3)).toContainText('column_number_3')

  // A column that the right edge of the table box cuts: its handle sits over the part that shows, inside the box.
  const box = (await page.getByRole('table').locator('..').boundingBox())!
  let checked = 0
  for (let i = 0; i < keys.length; i++) {
    const cell = (await header(i).boundingBox())!
    if (!(cell.x < box.x + box.width && cell.x + cell.width > box.x + box.width)) continue
    await page.mouse.move(box.x + box.width - 10, cell.y + cell.height / 2)
    const grip = (await header(i).getByRole('button', { name: /^Move the column/ }).boundingBox())!
    expect(grip.x).toBeGreaterThanOrEqual(cell.x)
    expect(grip.x + grip.width).toBeLessThanOrEqual(box.x + box.width)
    checked++
  }
  expect(checked).toBe(1)
})

test('a parameter can get another name, place and type, and a CSV file adds rows', async ({ page }) => {
  await api.project('Param Edit', 'PRM')
  await api.newCase('PRM', 'Pay with a card', [['Pay with {card} and {pin}.', 'The {card} order is confirmed.']], {
    params: [
      { key: 'card', type: 'text', options: [] },
      { key: 'pin', type: 'secret', options: [] },
    ],
    rows: [{ row_key: '', values: { card: 'Visa', pin: '1111' } }],
  })

  await page.goto('/p/PRM/cases/1')
  // Rename: the column and the steps change together.
  await page.getByRole('button', { name: 'Options for card' }).click()
  await page.getByRole('menuitem', { name: 'Rename or change type' }).click()
  let dialog = page.getByRole('dialog', { name: 'Change the parameter card' })
  await dialog.getByLabel('Parameter name').fill('pin')
  await expect(dialog.getByRole('alert')).toHaveText('The parameter "pin" exists already.')
  await dialog.getByLabel('Parameter name').fill('Card brand')
  await dialog.getByRole('button', { name: 'Change parameter' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Pay with {card_brand} and {pin}.')
  await expect(page.getByLabel('Step 1 expected result')).toHaveValue('The {card_brand} order is confirmed.')
  await expect(page.getByLabel('Row 1 card_brand')).toHaveValue('Visa')

  // Move: the handle of a column is a tab on the top edge of the table, half above it.
  const pinGrip = page.getByRole('button', { name: 'Move the column pin' })
  const dataTable = page.getByRole('table').filter({ has: page.getByRole('columnheader', { name: /pin/ }) })
  await page.getByRole('columnheader', { name: /pin/ }).hover()
  const grip = (await pinGrip.boundingBox())!
  const table = (await dataTable.boundingBox())!
  expect(grip.y).toBeLessThan(table.y)
  expect(grip.y + grip.height).toBeGreaterThan(table.y)
  // A drag shows the column at its new place at once, before the drop. A drop outside the table puts it back.
  const first = (await page.getByRole('columnheader').nth(1).boundingBox())!
  const dragPin = async (dropY: number) => {
    await pinGrip.hover()
    await page.mouse.down()
    await page.mouse.move(first.x + 4, first.y + 10, { steps: 5 })
    await expect(page.getByRole('columnheader').nth(1)).toContainText('pin')
    await page.mouse.move(first.x + 4, dropY, { steps: 5 })
    await page.mouse.up()
  }
  await dragPin(table.y - 40)
  await expect(page.getByRole('columnheader').nth(1)).toContainText('card_brand')
  // A drop in the table keeps it. The handle hides when the pointer leaves the column: the focus after a drag does not keep it.
  await dragPin(first.y + 10)
  await expect(page.getByRole('columnheader').nth(1)).toContainText('pin')
  await page.mouse.move(0, 0)
  await expect(pinGrip.locator('..')).toHaveCSS('opacity', '0')
  // The menu of the handle moves it back, and the options menu has no move.
  await pinGrip.click()
  await expect(page.getByRole('menuitem', { name: 'Move left' })).toBeDisabled()
  await page.getByRole('menuitem', { name: 'Move right' }).click()
  await expect(page.getByRole('columnheader').nth(1)).toContainText('card_brand')
  // By the keyboard: the handle keeps the focus at the new place, and it shows.
  await pinGrip.focus()
  await page.keyboard.press('Enter')
  await page.getByRole('menuitem', { name: 'Move to start' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('columnheader').nth(1)).toContainText('pin')
  await expect(pinGrip).toBeFocused()
  await page.mouse.move(0, 0)
  await expect(pinGrip.locator('..')).toHaveCSS('opacity', '1')
  await page.getByRole('button', { name: 'Options for pin' }).click()
  await expect(page.getByRole('menuitem', { name: 'Move left' })).toHaveCount(0)
  await page.keyboard.press('Escape')

  // A secret that becomes a text loses its values.
  await page.getByRole('button', { name: 'Options for pin' }).click()
  await page.getByRole('menuitem', { name: 'Rename or change type' }).click()
  dialog = page.getByRole('dialog', { name: 'Change the parameter pin' })
  await dialog.getByLabel('Type').click()
  await page.getByRole('option', { name: 'Text' }).click()
  await expect(dialog.getByRole('status')).toContainText('The secret values of this parameter are removed.')
  await dialog.getByRole('button', { name: 'Change parameter' }).click()
  await expect(page.getByLabel('Row 1 pin')).toHaveValue('')
  await expect(page.getByLabel('Row 1 pin')).toHaveJSProperty('type', 'textarea')

  // A CSV file: the first line holds the names. A name that is new becomes a parameter.
  await page.getByLabel('CSV file with data rows').setInputFiles({
    name: 'cards.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('Card brand,Country,pin\nMastercard,"Germany, EU",2222\n"Amex ""Gold""",US,\n\n'),
  })
  await expect(page.getByText('Added 2 rows and 1 parameter.')).toBeVisible()
  await expect(page.getByLabel('Row 2 card_brand')).toHaveValue('Mastercard')
  await expect(page.getByLabel('Row 2 country')).toHaveValue('Germany, EU')
  await expect(page.getByLabel('Row 2 pin')).toHaveValue('2222')
  await expect(page.getByLabel('Row 3 card_brand')).toHaveValue('Amex "Gold"')
  await expect(page.getByText('3 parameters · 3 rows · the case runs once per row')).toBeVisible()
  // A row moves by its handle: the Amex row goes to the top.
  await page.getByRole('button', { name: 'Move row 3' }).dragTo(page.getByRole('row').nth(1), { targetPosition: { x: 10, y: 4 } })
  await expect(page.getByLabel('Row 1 card_brand')).toHaveValue('Amex "Gold"')
  await expect(page.getByLabel('Row 2 card_brand')).toHaveValue('Visa')

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Row 1 country')).toHaveValue('US')
  await expect(page.getByLabel('Row 3 country')).toHaveValue('Germany, EU')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Pay with {card_brand} and {pin}.')
  // The old secret value is not in the saved case.
  const saved = await api.call<T.Case>('GET', '/projects/PRM/cases/1')
  expect(saved.rows[1].values).toEqual({ card_brand: 'Visa' })

  // A file with no values is refused.
  await page.getByLabel('CSV file with data rows').setInputFiles({ name: 'empty.csv', mimeType: 'text/csv', buffer: Buffer.from('card_brand,country\n') })
  await expect(page.getByText('The file needs one line with the parameter names')).toBeVisible()
})

test('a text value of a data row can have more than one line, from the keyboard and from a CSV file', async ({ page }) => {
  await api.project('Multi Line', 'MLT')
  await api.newCase('MLT', 'Ship to an address', [['Enter {address}.', 'The address shows.']], {
    params: [
      { key: 'address', type: 'text', options: [] },
      { key: 'code', type: 'secret', options: [] },
    ],
    rows: [
      { row_key: '', values: {} },
      { row_key: '', values: { address: 'One line' } },
    ],
  })

  await page.goto('/p/MLT/cases/1')
  const cell = page.getByLabel('Row 1 address')
  await cell.click()
  await page.keyboard.type('Line one')
  await page.keyboard.press('Enter')
  await page.keyboard.type('Line two')
  await expect(cell).toHaveValue('Line one\nLine two')
  // The cell grows with its lines.
  const tall = (await cell.boundingBox())!.height
  const short = (await page.getByLabel('Row 2 address').boundingBox())!.height
  expect(tall).toBeGreaterThan(short + 10)
  // A one-line row is as tall as its cell and the padding: no gap below the text area.
  const row = (await page.getByRole('row').filter({ has: page.getByLabel('Row 2 address') }).boundingBox())!.height
  expect(row).toBeLessThanOrEqual(short + 14)
  // Tab goes to the next field, and adds no tab to the value. A secret stays a one-line masked field.
  await page.keyboard.press('Tab')
  await expect(page.getByLabel('Row 1 code')).toBeFocused()
  await expect(page.getByLabel('Row 1 code')).toHaveAttribute('type', 'password')

  // A quoted value of a CSV file keeps its new lines, also with the line ends of Windows.
  await page.getByLabel('CSV file with data rows').setInputFiles({
    name: 'addresses.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('address,code\r\n"12 Main St\r\nFlat 3","12\r\n34"\r\n'),
  })
  await expect(page.getByText('Added 1 row.')).toBeVisible()
  await expect(page.getByLabel('Row 3 address')).toHaveValue('12 Main St\nFlat 3')
  await expect(page.getByLabel('Row 3 code')).toHaveValue('12 34')

  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Row 1 address')).toHaveValue('Line one\nLine two')
  await expect(page.getByLabel('Row 3 address')).toHaveValue('12 Main St\nFlat 3')
  // A text area shows \r\n as \n, so the saved value tells if the import kept a \r.
  const saved = await api.call<T.Case>('GET', '/projects/MLT/cases/1')
  expect(saved.rows.map((r) => r.values.address)).toEqual(['Line one\nLine two', 'One line', '12 Main St\nFlat 3'])
})

test('test data becomes a data set that a second case uses, and a change shows in the two cases', async ({ page }) => {
  await api.project('Data Sets', 'DSET')
  await api.newCase('DSET', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [{ row_key: '', values: { card: 'Visa' } }, { row_key: '', values: { card: 'Amex' } }],
  })
  await api.newCase('DSET', 'Refund to a card', [['Refund to {card}.', 'The money is back.']])

  // Case 1 makes its rows reusable.
  await page.goto('/p/DSET/cases/1')
  await page.getByRole('button', { name: 'Make reusable' }).click()
  await page.getByRole('dialog').getByLabel('Name of the data set').fill('Saved cards')
  await page.getByRole('dialog').getByRole('button', { name: 'Make data set' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'This case uses the data set Saved cards' })).toBeVisible()
  // The rows belong to the data set now: the case cannot change them.
  await expect(page.getByLabel('Row 1 card')).toBeDisabled()
  await expect(page.getByRole('button', { name: '+ Add row' })).toBeHidden()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // Case 2 uses the same data set.
  await page.goto('/p/DSET/cases/2')
  await page.getByRole('button', { name: 'Use a data set' }).click()
  const sets = page.getByRole('list', { name: 'Data sets' })
  await expect(sets).toContainText('card · 2 rows · used in 1 case')
  await page.getByRole('button', { name: 'Use the data set Saved cards' }).click()
  await expect(page.getByLabel('Row 2 card')).toHaveValue('Amex')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await expect(page.getByText('Data-driven · 2 rows')).toBeVisible()

  // A change to the data set, from case 2. It is saved at once, and the case has no changes to save.
  await page.getByRole('button', { name: 'Edit data set' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit data set' })
  await expect(edit).toContainText('1 other case uses this data set.')
  // "Expand" makes the window nearly as wide as the screen; the edit works there as well.
  await edit.getByRole('button', { name: 'Expand the test data' }).click()
  await expect.poll(async () => (await edit.boundingBox())?.width ?? 0).toBeGreaterThan(1000)
  await expect(edit.getByRole('button', { name: 'Shrink the test data' })).toBeVisible()
  await edit.getByRole('button', { name: '+ Add row' }).click()
  await edit.getByLabel('Row 3 card').fill('JCB')
  await edit.getByRole('button', { name: 'Save data set' }).click()
  await expect(page.getByText('Saved the data set Saved cards')).toBeVisible()
  await expect(page.getByLabel('Row 3 card')).toHaveValue('JCB')
  await expect(page.getByRole('button', { name: 'Save as version 3' })).toBeDisabled()

  // Case 1 has the new row too, and no new version.
  await page.goto('/p/DSET/cases/1')
  await expect(page.getByLabel('Row 3 card')).toHaveValue('JCB')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await page.getByRole('button', { name: /^v2/ }).click()
  await expect(page.getByRole('tabpanel')).toContainText('Data set Saved cards')

  // Case 1 goes back to its own rows. The data set and case 2 stay as they are.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await page.getByRole('button', { name: 'Use own rows' }).click()
  await expect(page.getByLabel('Row 1 card')).toBeEnabled()
  await page.getByLabel('Row 1 card').fill('Visa Debit')
  await page.getByRole('button', { name: 'Save as version 3' }).click()
  await expect(page.getByText('Saved as version 3')).toBeVisible()
  const two = await api.call<T.Case>('GET', '/projects/DSET/cases/2')
  expect(two.rows.map((r) => r.values.card)).toEqual(['Visa', 'Amex', 'JCB'])
  expect(two.data_set_name).toBe('Saved cards')

  // A data set that a case uses has no delete. When no case uses it, a lead or an admin can delete it.
  await page.getByRole('button', { name: 'Use a data set' }).click()
  await expect(page.getByRole('button', { name: 'Delete the data set Saved cards' })).toBeHidden()
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
  await page.goto('/p/DSET/cases/2')
  await page.getByRole('button', { name: 'Use own rows' }).click()
  await page.getByRole('button', { name: 'Save as version 3' }).click()
  await expect(page.getByText('Saved as version 3')).toBeVisible()
  await page.getByRole('button', { name: 'Use a data set' }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Delete the data set Saved cards' }).click()
  await expect(page.getByText('This project has no data sets yet.')).toBeVisible()
})

test('rows from a data set that is only in the draft get their IDs when the case is saved', async ({ page }) => {
  await api.project('Data Set IDs', 'DSID')
  await api.newCase('DSID', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { card: 'Visa' } },
      { row_key: '', values: { card: 'Amex' } },
    ],
  })
  await api.call('POST', '/projects/DSID/data-sets', {
    name: 'Gift cards',
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', number: 0, values: { card: 'Gift 10' } },
      { row_key: '', number: 0, values: { card: 'Gift 25' } },
    ],
  })

  await page.goto('/p/DSID/cases/1')
  await page.getByRole('button', { name: 'Use a data set' }).click()
  await page.getByRole('button', { name: 'Use the data set Gift cards' }).click()
  await expect(page.getByLabel('Row 2 card')).toHaveValue('Gift 25')
  // Back to own rows before a save: the case never used the data set, so its row IDs are not the ones of the case.
  await page.getByRole('button', { name: 'Use own rows' }).click()
  await expect(page.getByLabel('Row 1 card')).toBeEnabled()
  const table = page.getByRole('table').filter({ hasText: 'card' })
  await expect(table.getByRole('button', { name: /^Copy ID/ })).toHaveCount(0)
  await expect(table.getByText('New', { exact: true })).toHaveCount(2)
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  // The save gives them new IDs: 1 and 2 were the rows Visa and Amex.
  await expect(table.getByRole('button', { name: 'Copy ID DSID-TC1-3' })).toBeVisible()
  await expect(table.getByRole('button', { name: 'Copy ID DSID-TC1-4' })).toBeVisible()
})

test('a long case list shows 50 cases for each page', async ({ page }) => {
  await api.project('Many Cases', 'MANY')
  for (let i = 1; i <= 53; i++) await api.newCase('MANY', `Case number ${i}`)

  await page.goto('/p/MANY/cases')
  const pages = page.getByRole('navigation', { name: 'Pagination' })
  await expect(pages).toContainText('1–50 of 53')
  await expect(pages.getByRole('button', { name: 'Previous' })).toBeDisabled()
  await pages.getByRole('button', { name: 'Next' }).click()
  await expect(pages).toContainText('51–53 of 53')
  await expect(page.getByRole('link', { name: /^MANY-/ })).toHaveCount(3)
  await expect(pages.getByRole('button', { name: 'Next' })).toBeDisabled()
})

test('the case list sorts by a column heading, and the address keeps the sort', async ({ page }) => {
  await api.project('Sort Cases', 'SORT')
  const users = await api.call<T.User[]>('GET', '/users')
  const maya = users.find((u) => u.name === 'Maya Admin')!.id
  const folder = await api.call<T.Folder>('POST', '/projects/SORT/folders', { name: 'Checkout', kind: 'case', description: null, parent_id: null })
  await api.newCase('SORT', 'beta', [], { priority: 'high', owner_id: maya, folder_id: folder.id })
  await api.newCase('SORT', 'Alpha', [], { priority: 'low', folder_id: folder.id })
  await api.newCase('SORT', 'gamma', [], { priority: 'medium', owner_id: maya, folder_id: folder.id })

  await page.goto('/p/SORT/cases')
  // The numbers of the rows, from top to bottom.
  const order = () => page.getByRole('link', { name: /^SORT-TC/ }).evaluateAll((links) => links.map((l) => l.getAttribute('href')!.split('?')[0].split('/').pop()))
  const heading = (name: string) => page.getByRole('columnheader', { name })
  // The default: by title, A to Z, in any letter case.
  await expect(heading('Title')).toHaveAttribute('aria-sort', 'ascending')
  await expect(heading('ID')).not.toHaveAttribute('aria-sort')
  await expect.poll(order).toEqual(['2', '1', '3'])
  await heading('Title').getByRole('button').click()
  await expect(heading('Title')).toHaveAttribute('aria-sort', 'descending')
  await expect(page).toHaveURL(/sort=title&dir=desc/)
  await expect.poll(order).toEqual(['3', '1', '2'])

  await heading('ID').getByRole('button').click()
  await expect(heading('ID')).toHaveAttribute('aria-sort', 'ascending')
  await expect(heading('Title')).not.toHaveAttribute('aria-sort')
  await expect(page).toHaveURL(/sort=id/)
  await expect.poll(order).toEqual(['1', '2', '3'])

  // Priority by rank, not by name.
  await heading('Priority').getByRole('button').click()
  await expect.poll(order).toEqual(['1', '3', '2'])

  // The case with no owner stays last in both directions.
  await heading('Owner').getByRole('button').click()
  await expect.poll(order).toEqual(['1', '3', '2'])
  await heading('Owner').getByRole('button').click()
  await expect(heading('Owner')).toHaveAttribute('aria-sort', 'descending')
  await expect.poll(order).toEqual(['1', '3', '2'])

  // The sort stays after a reload and in another folder.
  await heading('ID').getByRole('button').click()
  await expect.poll(order).toEqual(['1', '2', '3'])
  await heading('ID').getByRole('button').click()
  await expect.poll(order).toEqual(['3', '2', '1'])
  await page.reload()
  await expect(heading('ID')).toHaveAttribute('aria-sort', 'descending')
  await expect.poll(order).toEqual(['3', '2', '1'])
  await page.getByRole('tree', { name: 'Folders' }).getByText('Checkout').click()
  await expect(page).toHaveURL(/folder=.*sort=id|sort=id.*folder=/)
  await expect(heading('ID')).toHaveAttribute('aria-sort', 'descending')
  await expect.poll(order).toEqual(['3', '2', '1'])

  // Back to title A to Z: a clean address.
  await heading('Title').getByRole('button').click()
  await expect(heading('Title')).toHaveAttribute('aria-sort', 'ascending')
  await expect(page).not.toHaveURL(/sort=/)
  await expect.poll(order).toEqual(['2', '1', '3'])

  // A case opened from the list: "1 of 3" and the arrows follow the order of the list, by title.
  const nav = page.getByRole('navigation', { name: 'Cases of this list' })
  await caseRow(page, 'SORT-TC2').click()
  await expect(page.getByLabel('Title')).toHaveValue('Alpha')
  await expect(nav).toContainText('1 of 3')
  await expect(nav.getByRole('button', { name: 'Previous case: none' })).toBeDisabled()
  await nav.getByRole('link', { name: 'Next case: SORT-TC1' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('beta')
  await expect(nav).toContainText('2 of 3')
  // A sort of the list goes with the case, and the arrows keep it.
  await page.goBack()
  await page.goBack()
  await heading('ID').getByRole('button').click()
  await heading('ID').getByRole('button').click()
  await expect.poll(order).toEqual(['3', '2', '1'])
  await caseRow(page, 'SORT-TC3').click()
  await expect(page.getByLabel('Title')).toHaveValue('gamma')
  await expect(nav).toContainText('1 of 3')
  await nav.getByRole('link', { name: 'Next case: SORT-TC2' }).click()
  await expect(nav).toContainText('2 of 3')
  await nav.getByRole('link', { name: 'Next case: SORT-TC1' }).click()
  await expect(page.getByLabel('Title')).toHaveValue('beta')
  await expect(nav).toContainText('3 of 3')
  await expect(page).toHaveURL(/sort=id&dir=desc/)
  await page.reload()
  await expect(nav).toContainText('3 of 3')
  // A case opened from a link with no list: its folder, by title.
  await page.goto('/p/SORT/cases/3')
  await expect(nav).toContainText('3 of 3')
  await expect(nav.getByRole('link', { name: 'Previous case: SORT-TC1' })).toBeVisible()
})

test('a long case title shows on two lines, with the full title in a tooltip only when it is cut', async ({ page }) => {
  await api.project('Long Titles', 'LONG')
  const long =
    'Regular customer and guest view a product with a wholesale price, see the retail price in the cart, ' +
    'apply a coupon that is only for wholesale customers, get a clear message that the coupon does not apply, ' +
    'and then pay with a saved card and see the order in the list of orders'
  await api.newCase('LONG', 'Login works')
  await api.newCase('LONG', long)

  await page.goto('/p/LONG/cases')
  // A short title has no tooltip.
  await page.getByText('Login works', { exact: true }).hover()
  await page.waitForTimeout(800)
  await expect(page.getByRole('tooltip')).toHaveCount(0)

  // A title that does not fit in two lines shows in full in a tooltip, on hover of the title. The hover of the short
  // title before it does not skip the delay.
  await page.getByText(long, { exact: true }).hover()
  await page.waitForTimeout(200)
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  await expect(page.getByRole('tooltip')).toHaveText(long)
  await page.mouse.move(0, 0, { steps: 5 })
  await expect(page.getByRole('tooltip')).toHaveCount(0)

  // And on keyboard focus of the row. Escape closes it.
  await page.getByRole('link', { name: /^LONG-TC1 / }).focus()
  await page.keyboard.press('Tab') // the copy button of the ID
  await expect(page.getByRole('button', { name: 'Copy ID LONG-TC1' })).toBeFocused()
  await page.keyboard.press('Tab') // the checkbox of the next row
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: /^LONG-TC2 / })).toBeFocused()
  await expect(page.getByRole('tooltip').filter({ hasText: 'Copy ID' })).toHaveCount(0)
  await expect(page.getByRole('tooltip')).toHaveText(long)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('tooltip')).toHaveCount(0)
})

test('a case can be duplicated and archived', async ({ page }) => {
  await api.project('Copy Archive', 'COPY')
  await api.newCase('COPY', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { tags: ['smoke'] })

  await page.goto('/p/COPY/cases/1')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Duplicate' }).click()
  await expect(page.getByText('Made the copy COPY-TC2')).toBeVisible()
  await expect(page).toHaveURL(/\/cases\/2$/)
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now.')
  await expect(page.getByRole('button', { name: 'Remove tag smoke' })).toBeVisible()

  // An archived case cannot be changed, and the case list does not show it.
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Archive' }).click()
  await expect(page.getByText('Archived', { exact: true }).first()).toBeVisible()
  await expect(page.getByLabel('Title')).toBeDisabled()
  await expect(page.getByRole('button', { name: /Save as version/ })).toBeHidden()

  await page.goto('/p/COPY/cases')
  await expect(caseRow(page, 'COPY-TC1')).toBeVisible()
  await expect(caseRow(page, 'COPY-TC2')).toBeHidden()

  // Out of the archive, the case can be changed again.
  await page.goto('/p/COPY/cases/2')
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Take out of the archive' }).click()
  await expect(page.getByLabel('Title')).toBeEnabled()
  await page.goto('/p/COPY/cases')
  await expect(caseRow(page, 'COPY-TC2')).toBeVisible()
})

test('an address of a case that does not exist shows a clear message', async ({ page }) => {
  await api.project('Missing', 'MISS')
  await page.goto('/p/MISS/cases/99')
  await expect(page.getByText('No such test case.')).toBeVisible()
  await page.getByRole('link', { name: 'Back to the test cases' }).click()
  await expect(page).toHaveURL(/\/p\/MISS\/cases$/)
})

test('a click on a case ID or a folder ID copies it, and the row link still opens the case', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  const clipboard = () => page.evaluate(() => navigator.clipboard.readText())
  await api.project('Copy IDs', 'CPY')
  const folder = await api.call<T.Folder>('POST', '/projects/CPY/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  const one = await api.newCase('CPY', 'Pay with a card', [['Pay.', 'It works.']])
  await api.call('PATCH', `/projects/CPY/cases/${one.number}`, { folder_id: folder.id })

  // The case editor: the ID chip is a button.
  await page.goto('/p/CPY/cases/1')
  await page.getByRole('button', { name: 'Copy ID CPY-TC1' }).click()
  await expect(page.getByText('Copied CPY-TC1')).toBeVisible()
  expect(await clipboard()).toBe('CPY-TC1')

  // A new case has no ID to copy.
  await page.goto('/p/CPY/cases/new')
  await expect(page.getByLabel('Title')).toHaveValue('')
  await expect(page.getByRole('button', { name: /^Copy ID/ })).toHaveCount(0)

  // The folder heading.
  await page.goto(`/p/CPY/cases?folder=${folder.id}`)
  await page.getByRole('button', { name: `Copy ID CPY-F${folder.id}` }).click()
  await expect(page.getByText(`Copied CPY-F${folder.id}`)).toBeVisible()
  expect(await clipboard()).toBe(`CPY-F${folder.id}`)

  // A row of the case list: the copy button copies and the page stays; the row link still opens the case.
  await page.evaluate(() => navigator.clipboard.writeText(''))
  await caseRow(page, 'CPY-TC1').hover()
  await page.getByRole('button', { name: 'Copy ID CPY-TC1' }).click()
  await expect(page.getByText('Copied CPY-TC1')).toBeVisible()
  expect(await clipboard()).toBe('CPY-TC1')
  await expect(page).toHaveURL(/\/p\/CPY\/cases\?folder=/)
  await caseRow(page, 'CPY-TC1').click()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a card')

  // The run page: the ID link opens the case, the icon next to it copies.
  await api.call<T.Run>('POST', '/projects/CPY/runs', { name: 'First round', environment: 'staging', case_numbers: [1] })
  await page.goto('/p/CPY/runs/1')
  await page.evaluate(() => navigator.clipboard.writeText(''))
  await page.getByRole('button', { name: 'Copy ID CPY-TC1' }).click()
  await expect(page.getByText('Copied CPY-TC1')).toBeVisible()
  expect(await clipboard()).toBe('CPY-TC1')
  await expect(page).toHaveURL(/\/p\/CPY\/runs\/1/)
  await page.getByRole('link', { name: 'CPY-TC1', exact: true }).click()
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a card')
})

test('a copy that the browser blocks shows a message', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: () => Promise.reject(new Error('denied')) }, configurable: true })
  })
  await api.project('Copy blocked', 'CPB')
  await api.newCase('CPB', 'Pay with a card', [['Pay.', 'It works.']])
  await page.goto('/p/CPB/cases/1')
  await page.getByRole('button', { name: 'Copy ID CPB-TC1' }).click()
  await expect(page.getByText('Cannot copy CPB-TC1. The browser blocked the clipboard.', { exact: false })).toBeVisible()
  await expect(page.getByText('Copied CPB-TC1')).toHaveCount(0)
})
