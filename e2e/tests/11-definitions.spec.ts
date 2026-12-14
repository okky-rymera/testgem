import { expect } from '@playwright/test'

import { Api, type T, test } from './lib'

// Definitions: named objects that a step mentions as [[name]], at the project, a folder or a case.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

test('a definition is made, mentioned with [[, renamed everywhere, and shown in a run', async ({ page }) => {
  await api.project('Definitions', 'DEF')
  const folder = await api.call<T.Folder>('POST', '/projects/DEF/folders', { name: 'Shop page', parent_id: null, kind: 'case' })

  // The page of the project starts empty, with one action.
  await page.goto('/p/DEF/definitions')
  await expect(page.getByRole('heading', { name: 'No definitions yet' })).toBeVisible()
  await page.getByRole('button', { name: 'New definition' }).first().click()
  let dialog = page.getByRole('dialog', { name: 'New definition' })
  // A name with brackets is refused at its field.
  await dialog.getByLabel('Name').fill('Simple [product]')
  await dialog.getByRole('button', { name: 'Create definition' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('Use a name with no [ or ].')
  await dialog.getByLabel('Name').fill('Simple product')
  await dialog.getByLabel('Details').fill('Title: Blue mug\nPrice: $20.00')
  await dialog.getByRole('button', { name: 'Create definition' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { name: 'Simple product' })).toBeVisible()
  await expect(page.getByText('No text mentions it yet.')).toBeVisible()

  // A folder shows its ID, and gets its own definition from the heading.
  await page.goto(`/p/DEF/cases?folder=${folder.id}`)
  await expect(page.getByText(`DEF-F${folder.id}`, { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Add a definition' }).click()
  dialog = page.getByRole('dialog', { name: 'New definition' })
  await dialog.getByLabel('Name').fill('Wholesale customer')
  await dialog.getByLabel('Details').fill('A customer with the wholesale role.')
  await dialog.getByRole('button', { name: 'Create definition' }).click()
  await expect(page.getByRole('list', { name: 'Definitions of Shop page' })).toContainText('Wholesale customer')
  await expect(page.getByRole('button', { name: '1 more from the project' })).toBeVisible()

  // In a case of the folder, "[[" offers the definitions of the folder and of the project.
  await api.call('POST', '/projects/DEF/cases', {
    title: 'The shop shows the price',
    folder_id: folder.id,
    steps: [{ kind: 'inline', action: 'Open the shop.', expected: '' }],
  })
  await page.goto('/p/DEF/cases/1')
  const action = page.getByLabel('Step 1 action')
  await action.click()
  await action.press('End')
  await action.pressSequentially(' Find [[sim')
  const list = page.getByRole('listbox', { name: 'Definitions' })
  await expect(list.getByRole('option')).toHaveText([/Simple product\s*Project/])
  await action.press('Enter')
  await expect(action).toHaveValue('Open the shop. Find [[Simple product]]')
  await expect(list).toBeHidden()

  // A case can have its own definition. A mention with no definition gets a note that makes one.
  await action.pressSequentially(' as a [[Guest]].')
  await page.getByRole('button', { name: '[[Guest]] · Create definition' }).click()
  dialog = page.getByRole('dialog', { name: 'New definition' })
  await expect(dialog.getByLabel('Name')).toHaveValue('Guest')
  await dialog.getByLabel('Details').fill('Not signed in.')
  await dialog.getByRole('button', { name: 'Add definition' }).click()
  await expect(page.getByRole('list', { name: 'Definitions of this case' })).toContainText('Guest')
  await expect(page.getByText('with no definition')).toBeHidden()
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // A definition that a text mentions cannot be deleted. A new name changes each mention.
  await page.goto('/p/DEF/definitions')
  await page.getByRole('button', { name: /Simple product/ }).click()
  await expect(page.getByRole('link', { name: /DEF-TC1 The shop shows the price/ })).toBeVisible()
  await page.getByRole('button', { name: 'Change definition' }).click()
  dialog = page.getByRole('dialog', { name: 'Change definition' })
  page.once('dialog', (d) => void d.accept())
  await dialog.getByRole('button', { name: 'Delete definition' }).click()
  await expect(dialog.getByRole('alert')).toContainText('mentions this definition')
  await dialog.getByLabel('Name').fill('Blue mug')
  await dialog.getByRole('button', { name: 'Save definition' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Renamed from “Simple product”')).toBeVisible()
  const c = await api.call<T.Case>('GET', '/projects/DEF/cases/1')
  expect(c.steps[0].action).toBe('Open the shop. Find [[Blue mug]] as a [[Guest]].')

  // A run copies the definitions. A mention opens its text; the list above the steps names each one.
  const run = await api.call<T.Run>('POST', '/projects/DEF/runs', {
    name: 'Check',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [1],
    repeat_run: null,
    data_set_id: null,
    pick_id: null,
    repeat_only_failed: false,
  })
  await page.goto(`/p/DEF/runs/${run.number}`)
  await page.getByRole('button', { name: 'Blue mug: open the definition' }).click()
  const popup = page.getByRole('dialog')
  await expect(popup).toContainText('Title: Blue mug')
  await expect(popup).toContainText('Project')
  await page.keyboard.press('Escape')
  await expect(popup).toBeHidden()
  // A definition of a case has the case ID after its name.
  await expect(page.getByRole('button', { name: 'Guest – DEF-TC1: open the definition' })).toBeVisible()
  const defs = page.getByRole('region', { name: 'Definitions' })
  await expect(defs).toContainText('Blue mug')
  await expect(defs).toContainText('Not signed in.')
})

test('a JSON definition shows as a tree, and a step field shows its mentions in colour when it is not in use', async ({ page }) => {
  await api.project('JSON definitions', 'JSD')
  await api.call('POST', '/projects/JSD/definitions', { name: 'Order', text: JSON.stringify({ total: 12, items: [{ sku: 'A1' }], notes: [] }, null, 2) })
  await api.call('POST', '/projects/JSD/definitions', { name: 'Invoice', text: 'A paid invoice.' })
  await api.call('POST', '/projects/JSD/cases', {
    title: 'The order is sent',
    steps: [{ kind: 'inline', action: 'Send the [[Order]] with [[No such thing]].', expected: '' }],
  })

  // The tree shows the keys of the top level. An object or list inside opens on its own, or with "Open all".
  await page.goto('/p/JSD/definitions')
  await page.getByRole('button', { name: /^Order/ }).click()
  const items = page.getByRole('button', { name: /items \[1 item\]/ })
  await expect(items).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByText('total')).toBeVisible()
  await expect(page.getByText('sku')).toBeHidden()
  // An empty list is a value, with no toggle.
  await expect(page.getByRole('button', { name: /notes/ })).toHaveCount(0)
  await page.getByRole('button', { name: 'Open all' }).click()
  await expect(items).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByText('“A1”')).toBeVisible()
  await page.getByRole('button', { name: 'Close all' }).click()
  await expect(page.getByText('sku')).toBeHidden()

  // A text that starts as JSON and does not parse gets a note when the field is left.
  await page.getByRole('button', { name: 'Change definition' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change definition' })
  await expect(dialog.getByText('JSON: the tester sees it as a tree that opens and closes.')).toBeVisible()
  await dialog.getByLabel('Details').fill('{ "total": 12,')
  await expect(dialog.getByText(/not valid JSON/)).toBeHidden()
  await dialog.getByLabel('Name').click()
  await expect(dialog.getByText('This text starts as JSON but is not valid JSON. The tester sees it as plain text.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // At rest, a copy with the mentions in colour lies over the text of the field; with the focus the field shows its own text.
  await page.goto('/p/JSD/cases/1')
  const action = page.getByLabel('Step 1 action')
  await expect(action).toHaveCSS('color', 'rgba(0, 0, 0, 0)')
  // The pointer on a name shows its definition, and the field keeps no focus.
  await page.getByText('[[Order]]', { exact: true }).hover()
  const card = page.getByRole('dialog', { name: 'Definition Order' })
  await expect(card.getByRole('button', { name: /items/ })).toBeVisible()
  await expect(action).not.toBeFocused()
  await page.keyboard.press('Escape')
  await expect(card).toBeHidden()
  await page.getByText('[[No such thing]]', { exact: true }).hover()
  await expect(page.getByRole('dialog', { name: 'No definition' })).toContainText('There is no definition named “No such thing” here.')
  await page.mouse.move(0, 0)

  // A click on the plain text starts the edit, with no list.
  const list = page.getByRole('listbox', { name: 'Definitions' })
  await action.click({ position: { x: 14, y: 12 } })
  await expect(action).toBeFocused()
  await expect(action).not.toHaveCSS('color', 'rgba(0, 0, 0, 0)')
  await expect(list).toBeHidden()
  await action.blur()

  // A click on a name starts the edit and opens the list with that definition first. A pick takes the place of the whole mention.
  await page.getByText('[[Order]]', { exact: true }).click()
  await expect(action).toBeFocused()
  await expect(list.getByRole('option')).toHaveText([/^Order/, /^Invoice/])
  await list.getByRole('option', { name: /^Invoice/ }).click()
  await expect(action).toHaveValue('Send the [[Invoice]] with [[No such thing]].')
  await expect(list).toBeHidden()
})

test('a mention of a key of a JSON definition lists the keys after a dot, and shows the value in the field and in a run', async ({ page }) => {
  await api.project('JSON keys', 'JKY')
  await api.call('POST', '/projects/JKY/definitions', { name: 'Order', text: JSON.stringify({ total: 12, items: [{ sku: 'A1', price: 4.5 }] }, null, 2) })
  await api.call('POST', '/projects/JKY/cases', {
    title: 'The order is paid',
    steps: [{ kind: 'inline', action: 'Pay [[Order.total]] for [[Order.items.0.sku]] and [[Order.nope]].', expected: '' }],
  })

  // At rest, the pointer on a mention of a key shows its value.
  await page.goto('/p/JKY/cases/1')
  const total = page.getByText('[[Order.total]]', { exact: true })
  await total.hover()
  await expect(page.getByRole('dialog', { name: 'Definition Order › total' })).toContainText('12')
  await page.keyboard.press('Escape')
  // A key that the JSON does not have shows in amber, with a note and the whole definition.
  const nope = page.getByText('[[Order.nope]]', { exact: true })
  await nope.hover()
  const card = page.getByRole('dialog', { name: 'Definition Order › nope' })
  await expect(card).toContainText('“Order” has no key “nope”.')
  await expect(card.getByRole('button', { name: /items/ })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.mouse.move(0, 0)
  const bg = (l: typeof total) => l.evaluate((el) => getComputedStyle(el).backgroundColor)
  expect(await bg(nope)).not.toBe(await bg(total))

  // A dot after the name of a JSON definition lists its keys; the next letters filter them.
  const expected = page.getByLabel('Step 1 expected result')
  await expected.click()
  await expected.pressSequentially('Check [[Order.')
  let keys = page.getByRole('listbox', { name: 'Keys of Order' })
  await expect(keys.getByRole('option')).toHaveText([/^total\s*12/, /^items\s*\[1 item\]/])
  await expected.pressSequentially('it')
  await expect(keys.getByRole('option')).toHaveText([/^items/])
  await expected.pressSequentially('ems.0.')
  keys = page.getByRole('listbox', { name: 'Keys of Order › items › 0' })
  await expect(keys.getByRole('option')).toHaveText([/^sku\s*A1/, /^price\s*4\.5/])
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await expect(expected).toHaveValue('Check [[Order.items.0.price]]')
  await expected.blur()

  // A click on a mention of a key lists the keys with that key first.
  await total.click()
  await expect(page.getByRole('listbox', { name: 'Keys of Order' }).getByRole('option')).toHaveText([/^total/, /^items/])
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // A run shows "name › key", and its popup shows the value. The list above the steps has the definition one time.
  const run = await api.call<T.Run>('POST', '/projects/JKY/runs', {
    name: 'Pay',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [1],
    repeat_run: null,
    data_set_id: null,
    pick_id: null,
    repeat_only_failed: false,
  })
  await page.goto(`/p/JKY/runs/${run.number}`)
  await page.getByRole('button', { name: 'Order › items › 0 › price: open the definition' }).click()
  const popup = page.getByRole('dialog')
  await expect(popup).toContainText('Order › items › 0 › price')
  await expect(popup).toContainText('4.5')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Order › nope: open the definition' }).click()
  await expect(page.getByRole('dialog').filter({ hasText: 'Order › nope' })).toContainText('“Order” has no key “nope”.')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('region', { name: 'Definitions' }).getByRole('listitem')).toHaveCount(1)

  // A new name of a definition of the case keeps the keys of its mentions. "Buyer.note" is another definition: its mentions stay.
  await api.call('POST', '/projects/JKY/cases', {
    title: 'The buyer signs in',
    definitions: [
      { id: 0, name: 'Buyer', text: '{ "role": "admin" }' },
      { id: 0, name: 'Buyer.note', text: '{ "x": 1 }' },
    ],
    steps: [{ kind: 'inline', action: 'Sign in as [[Buyer.role]], read [[Buyer.note]] and [[Buyer.note.x]].', expected: '' }],
  })
  await page.goto('/p/JKY/cases/2')
  await page.getByRole('button', { name: 'Change the definition Buyer', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Change definition' })
  await dialog.getByLabel('Name').fill('Customer')
  await dialog.getByRole('button', { name: 'Change definition' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Sign in as [[Customer.role]], read [[Buyer.note]] and [[Buyer.note.x]].')

  // A dot after a value that is not an object or a list: the list says that it has no keys.
  const second = page.getByLabel('Step 1 expected result')
  await second.click()
  await second.pressSequentially('[[Customer.role.')
  await expect(page.getByRole('status').filter({ hasText: 'has no keys' })).toHaveText('“Customer › role” has no keys: only JSON objects and lists have keys.')
})

test('test data that mentions a definition of the case cannot become a data set', async ({ page }) => {
  await api.project('Reusable data', 'DRU')
  await api.call('POST', '/projects/DRU/definitions', { name: 'Shop admin', text: 'Can change prices' })
  await api.call('POST', '/projects/DRU/cases', {
    title: 'Sign in',
    definitions: [{ id: 0, name: 'Guest account', text: 'Not signed in' }],
    steps: [{ kind: 'inline', action: 'Sign in as {user}.', expected: '' }],
    params: [{ key: 'user', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { user: '[[Guest account]]' } },
      { row_key: '', values: { user: '[[Shop admin]]' } },
    ],
  })

  // A data set links to project definitions only: the mention of "Guest account" would lose its definition.
  await page.goto('/p/DRU/cases/1')
  await page.getByRole('button', { name: 'Make reusable' }).click()
  const dialog = page.getByRole('dialog', { name: 'Make this test data reusable' })
  await dialog.getByLabel('Name of the data set').fill('Users')
  await dialog.getByRole('button', { name: 'Make data set' }).click()
  await expect(dialog).toContainText('A data set can mention only project definitions. The rows mention “Guest account” (this case).')
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // With a mention of a project definition only, the data set is made.
  await page.getByLabel('Row 1 user').fill('Visitor')
  await page.getByRole('button', { name: 'Make reusable' }).click()
  await dialog.getByLabel('Name of the data set').fill('Users')
  await dialog.getByRole('button', { name: 'Make data set' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'This case uses the data set Users' })).toBeVisible()
  // The dialog does not save the case: its form is inside the form of the case.
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  const saved = await api.call<T.Case>('GET', '/projects/DRU/cases/1')
  expect(saved.data_set_name).toBe('Users')
})
