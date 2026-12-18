import { expect } from '@playwright/test'

import { Api, pageAs, type T, test } from './lib'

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
  // The folder lists its own definitions only, not the ones of the project.
  await expect(page.getByRole('button', { name: 'Change the definition Wholesale customer' })).toBeVisible()
  await expect(page.getByRole('button', { name: /from the project/ })).toBeHidden()

  // In a case of the folder, "[[" offers the definitions of the folder and of the project.
  await api.call('POST', '/projects/DEF/cases', {
    title: 'The shop shows the price',
    folder_id: folder.id,
    steps: [{ kind: 'inline', action: 'Open the shop.', expected: '' }],
  })
  await page.goto('/p/DEF/cases/1')
  const action = page.getByLabel('Step 1 action')
  await action.click()
  await action.press('ControlOrMeta+End')
  await action.pressSequentially(' Find [[sim')
  const list = page.getByRole('listbox', { name: 'Definitions' })
  await expect(list.getByRole('option')).toHaveText([/Simple product\s*Project/])
  await action.press('Enter')
  await expect(action).toHaveValue('Open the shop. Find [[Simple product]]')
  await expect(list).toBeHidden()
  // The case lists its own definitions only: the "[[" list offers the ones of its folder and of the project.
  await expect(page.getByRole('button', { name: /from the folder/ })).toBeHidden()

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
  // The page lists the definitions of the project only: the one of the folder shows in its folder.
  await expect(page.getByRole('navigation', { name: 'Definitions' }).getByRole('button')).toHaveText(['Simple product'])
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
  // The run has no list of definitions: the card of each mention has the details.
  await expect(page.getByRole('region', { name: 'Definitions' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Guest – DEF-TC1: open the definition' }).click()
  await expect(page.getByRole('dialog')).toContainText('Not signed in.')
  await page.keyboard.press('Escape')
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
  // A mention is a tag with a book and the name. Its brackets keep their room with no colour, so the lines do not move.
  const order = page.getByText('[[Order]]', { exact: true })
  await expect(order.locator('svg')).toBeVisible()
  expect(await order.evaluate((el) => [...el.children].map((c) => getComputedStyle(c).color === 'rgba(0, 0, 0, 0)'))).toEqual([true, false, true])
  const size = async () => {
    const box = await action.boundingBox()
    return { width: box?.width, height: box?.height }
  }
  const rest = await size()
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
  expect(await size()).toEqual(rest)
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

test('Definitions is above Preconditions, a precondition shows the card of a mention, and a viewer sees the mention tags', async ({ page, browser }) => {
  await api.project('Precondition mentions', 'PMT')
  const top = await api.call<T.Folder>('POST', '/projects/PMT/folders', { name: 'Top', parent_id: null, kind: 'case' })
  const inner = await api.call<T.Folder>('POST', '/projects/PMT/folders', { name: 'Inner', parent_id: top.id, kind: 'case' })
  await api.call('POST', '/projects/PMT/definitions', { name: 'Product', text: 'The product of Top.', folder_id: top.id })
  await api.call('POST', '/projects/PMT/definitions', { name: 'Product', text: 'The product of Inner.', folder_id: inner.id })
  await api.call('PATCH', `/projects/PMT/folders/${top.id}`, {
    preconditions: [{ text: 'The shop sells the [[Product]].', steps: [], shared_step: false }],
    preconditions_rev: 0,
  })
  await api.call('POST', '/projects/PMT/cases', {
    title: 'The cart has the product',
    folder_id: inner.id,
    preconditions: [{ text: 'The cart has the [[Product]] and a [[Ghost]].', steps: [], shared_step: false }],
    steps: [{ kind: 'inline', action: 'Open the [[Product]].', expected: '' }],
  })

  // In a case and in a folder, the part Definitions is above the part Preconditions.
  const headingTop = async (name: string) => (await page.getByRole('heading', { name, exact: true }).boundingBox())!.y
  await page.goto('/p/PMT/cases/1')
  expect(await headingTop('Definitions')).toBeLessThan(await headingTop('Preconditions'))
  await page.goto(`/p/PMT/cases?folder=${top.id}`)
  await expect(page.getByRole('list', { name: 'Definitions of Top' })).toBeVisible()
  expect(await headingTop('Definitions')).toBeLessThan(await headingTop('Preconditions'))

  // The pointer on a mention in a precondition opens the card of its definition, as in a step.
  await page.goto('/p/PMT/cases/1')
  const own = page.getByRole('list', { name: 'Preconditions of this case' })
  await own.getByText('Product', { exact: true }).hover()
  await expect(page.getByRole('dialog', { name: 'Definition Product' })).toContainText('The product of Inner.')
  await page.keyboard.press('Escape')
  await own.getByText('Ghost', { exact: true }).hover()
  await expect(page.getByRole('dialog', { name: 'No definition' })).toContainText('There is no definition named “Ghost” here.')
  await page.keyboard.press('Escape')
  await page.mouse.move(0, 0)

  // A precondition of a folder above finds the definition of that folder, not the one of the folder of the case.
  await page.getByRole('button', { name: '1 from the folder Top' }).click()
  await page.getByRole('list', { name: 'Preconditions from the folders' }).getByText('Product', { exact: true }).hover()
  await expect(page.getByRole('dialog', { name: 'Definition Product' })).toContainText('The product of Top.')

  // A viewer sees the mention tags of a step and their cards, with no list of names.
  await api.member('Vera Viewer', 'vera@example.test', 'viewer', 'viewer pass 1')
  const viewer = await pageAs(browser, 'vera@example.test', 'viewer pass 1')
  await viewer.goto('/p/PMT/cases/1')
  await expect(viewer.getByLabel('Step 1 action')).toBeDisabled()
  const tag = viewer.getByText('[[Product]]', { exact: true })
  await expect(tag.locator('svg')).toBeVisible()
  await tag.hover()
  await expect(viewer.getByRole('dialog', { name: 'Definition Product' })).toContainText('The product of Inner.')
  await tag.click()
  await expect(viewer.getByRole('listbox', { name: 'Definitions' })).toBeHidden()
  await viewer.close()
})

test('a click in a card does not edit the precondition, a shared step line finds the project definition, and a tag waits for the definitions', async ({
  page,
}) => {
  await api.project('Mention cards', 'MCD')
  await api.call('POST', '/projects/MCD/definitions', { name: 'Basket', text: JSON.stringify({ items: [{ sku: 'A1' }] }, null, 2) })
  await api.call('POST', '/projects/MCD/definitions', { name: 'Order', text: 'The order of the project.' })
  await api.call('POST', '/projects/MCD/shared-steps', {
    title: 'Open the order',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Open the [[Order]].', expected: '' }],
    params: [],
  })
  await api.call('POST', '/projects/MCD/cases', {
    title: 'The basket is shown',
    preconditions: [{ text: 'The shop has a [[Basket]].', steps: [], shared_step: false }],
    steps: [
      { kind: 'shared', shared_number: 1 },
      { kind: 'inline', action: 'Open [[The very long name of the simple product with a wholesale price that wraps in the field]].', expected: '' },
    ],
    definitions: [
      { name: 'Order', text: 'The order of this case.' },
      { name: 'The very long name of the simple product with a wholesale price that wraps in the field', text: 'A product.' },
    ],
  })

  // A click in the card of a mention in a precondition stays in the card: the precondition does not open for edit.
  await page.goto('/p/MCD/cases/1')
  await page.getByRole('list', { name: 'Preconditions of this case' }).getByText('Basket', { exact: true }).hover()
  const card = page.getByRole('dialog', { name: 'Definition Basket' })
  await card.getByRole('button', { name: /items/ }).click()
  await expect(card.getByRole('button', { name: /items/ })).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByLabel('Precondition 1')).toBeHidden()
  await page.keyboard.press('Escape')
  await page.mouse.move(0, 0)

  // A line of a shared step finds the definition of the project, also when the case has its own one with that name.
  await page.getByRole('button', { name: '1 step of MCD-S1' }).click()
  await page.getByRole('listitem').filter({ hasText: 'Open the' }).getByText('Order', { exact: true }).hover()
  await expect(page.getByRole('dialog', { name: 'Definition Order' })).toContainText('The order of the project.')
  await page.keyboard.press('Escape')
  await page.mouse.move(0, 0)

  // A name that wraps in a step field does not move: its next line starts at the left edge of the text.
  const long = page.getByText('[[The very long name of the simple product with a wholesale price that wraps in the field]]', { exact: true })
  const [lines, next, edge] = await long.evaluate((el) => {
    const rects = el.querySelector('[data-name]')!.getClientRects()
    const field = el.parentElement!.previousElementSibling!
    const cs = getComputedStyle(field)
    return [rects.length, rects[1]?.left ?? 0, field.getBoundingClientRect().left + parseFloat(cs.paddingLeft) + parseFloat(cs.borderLeftWidth)]
  })
  expect(lines).toBeGreaterThan(1)
  expect(Math.abs(next - edge)).toBeLessThan(1)

  // While the definitions do not load, a mention shows no card that says "no definition".
  await page.route('**/api/projects/MCD/definitions**', (route) => route.abort())
  await page.reload()
  const basket = page.getByRole('list', { name: 'Preconditions of this case' }).getByText('Basket', { exact: true })
  await basket.hover()
  await page.waitForTimeout(700)
  await expect(page.getByRole('dialog', { name: 'No definition' })).toBeHidden()
  await page.unroute('**/api/projects/MCD/definitions**')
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

  // A run shows "name › key", and its popup shows the value, then "Show the whole definition" opens the whole of it.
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
  await expect(popup.getByText('total')).toBeHidden()
  await popup.getByText('Show the whole definition').click()
  await expect(popup.getByText('total')).toBeVisible()
  await expect(popup.getByText('Hide the whole definition')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Order › nope: open the definition' }).click()
  await expect(page.getByRole('dialog').filter({ hasText: 'Order › nope' })).toContainText('“Order” has no key “nope”.')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('region', { name: 'Definitions' })).toHaveCount(0)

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

test('a category groups the definitions, shows in each step that mentions one, and each step follows a change of it', async ({ page }) => {
  await api.project('Definition categories', 'DCT')
  const create = (name: string, text: string, category?: string) => api.call<T.DefinitionDetail>('POST', '/projects/DCT/definitions', { name, text, category })
  await create('Simple – wholesale', 'A simple product.')
  await create('save10', 'A coupon of 10%.', 'Coupon')
  await api.call('POST', '/projects/DCT/cases', {
    title: 'A customer buys a product',
    steps: [{ kind: 'inline', action: 'Add the [[Simple – wholesale]] to the cart.', expected: '' }],
  })

  // With no category, the step stays as it is. The page has a group for each category, "No category" last.
  await page.goto('/p/DCT/definitions')
  const nav = page.getByRole('navigation', { name: 'Definitions' })
  await expect(nav.getByRole('heading')).toHaveText([/^Coupon/, /^No category/])
  await expect(nav.getByRole('group', { name: 'No category' }).getByRole('button')).toHaveText([/Simple – wholesale/])

  // A new category of the team. The step changes with it.
  await nav.getByRole('button', { name: /Simple – wholesale/ }).click()
  await page.getByRole('button', { name: 'Change definition' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change definition' })
  const category = dialog.getByLabel('Category (optional)')
  await expect(category).toHaveText('No category')
  // A click opens the categories of the project. "Add a new category" asks for the name, and a colon is refused at once.
  await category.click()
  const options = page.getByRole('listbox', { name: 'Categories' }).getByRole('option')
  await expect(options).toHaveText(['No category', 'Coupon', 'Add a new category'])
  await options.last().click()
  const field = page.getByRole('combobox', { name: 'Name of the new category' })
  await expect(field).toBeFocused()
  await field.fill('Pro:duct')
  await expect(page.getByRole('alert')).toHaveText('Use a category with no [, ] or colon.')
  await expect(options).toHaveCount(0)
  await field.fill('Product')
  await expect(options).toHaveText(['Add “Product”'])
  await field.press('Enter')
  await expect(category).toHaveText('Product')
  await expect(category).toBeFocused()
  // Esc closes the list only: the dialog and the category stay.
  await category.press('ArrowDown')
  await expect(options).toHaveText(['No category', 'Coupon', 'Product', 'Add a new category'])
  await page.keyboard.press('Escape')
  await expect(options).toHaveCount(0)
  await expect(category).toHaveText('Product')
  await expect(dialog.getByText('A step mentions it as [[Product: Simple – wholesale]].')).toBeVisible()
  await dialog.getByRole('button', { name: 'Save definition' }).click()
  await expect(dialog).toBeHidden()
  await expect(nav.getByRole('heading')).toHaveText([/^Coupon/, /^Product/])
  await expect(page.getByText('Added the category “Product”')).toBeVisible()

  // The case shows the category in the step. "[[" finds a definition by its name alone, and a pick puts in the category.
  await page.goto('/p/DCT/cases/1')
  const action = page.getByLabel('Step 1 action')
  await expect(action).toHaveValue('Add the [[Product: Simple – wholesale]] to the cart.')
  // The middle of the field is the tag of the mention, which takes a click itself.
  await action.focus()
  await action.press('ControlOrMeta+End')
  await action.pressSequentially(' Apply the [[save')
  await expect(page.getByRole('listbox', { name: 'Definitions' }).getByRole('option')).toHaveText([/Coupon: save10\s*Project/])
  await action.press('Enter')
  await expect(action).toHaveValue('Add the [[Product: Simple – wholesale]] to the cart. Apply the [[Coupon: save10]]')

  // A definition of the case: a word in other letters is the category that the project has. Its mentions follow in the draft.
  await action.pressSequentially(' and the [[Mug]]')
  await page.getByRole('button', { name: '[[Mug]] · Create definition' }).click()
  const add = page.getByRole('dialog', { name: 'New definition' })
  // A letter on the closed box opens it and filters. "product" is the category that is there, so there is nothing to add.
  await add.getByLabel('Category (optional)').press('p')
  const filter = page.getByRole('combobox', { name: 'Filter categories' })
  await expect(filter).toHaveValue('p')
  await expect(options).toHaveText(['Product', 'Coupon', 'Add “p”'])
  await filter.fill('product')
  await expect(options).toHaveText(['Product'])
  await filter.press('Enter')
  await add.getByRole('button', { name: 'Add definition' }).click()
  await page.getByRole('button', { name: 'Change the definition Product: Mug' }).click()
  const change = page.getByRole('dialog', { name: 'Change definition' })
  await change.getByLabel('Category (optional)').click()
  await filter.fill('Gift')
  await options.getByText('Add “Gift”').click()
  await change.getByRole('button', { name: 'Change definition' }).click()
  await expect(action).toHaveValue(/and the \[\[Gift: Mug\]\]$/)
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // "[[" alone lists the nearest definitions first, also before one of the project with no category.
  await create('A plain one', '')
  await page.reload()
  await action.focus()
  await action.press('Control+End')
  await action.pressSequentially(' [[')
  await expect(page.getByRole('listbox', { name: 'Definitions' }).getByRole('option')).toHaveText([/^Gift: Mug/, /^A plain one/, /^Coupon: save10/, /^Product: Simple/])
  await page.keyboard.press('Escape')

  // The run shows the category in the step too.
  const run = await api.call<T.Run>('POST', '/projects/DCT/runs', {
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
  await page.goto(`/p/DCT/runs/${run.number}`)
  await page.getByRole('button', { name: 'Coupon: save10: open the definition' }).click()
  await expect(page.getByRole('dialog')).toContainText('A coupon of 10%.')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'Gift: Mug – DCT-TC1: open the definition' })).toBeVisible()
})

test('a new category is the typed word, and a list that loads late keeps the marked category', async ({ page }) => {
  await api.project('Category select', 'CSL')
  const create = (name: string, category: string) => api.call<T.DefinitionDetail>('POST', '/projects/CSL/definitions', { name, text: '', category })
  await create('Start', 'Homepage')
  await create('save10', 'Coupon')
  await api.call('POST', '/projects/CSL/cases', {
    title: 'The shop opens',
    definitions: [{ id: 0, name: 'Mug', category: 'Product', text: '' }],
    steps: [{ kind: 'inline', action: 'Find [[Mug]].', expected: '' }],
  })

  // The categories of the project wait until the list is open: Enter then still picks the category that is set.
  let go = () => {}
  const wait = new Promise<void>((done) => (go = done))
  await page.route('**/definitions?all=true', async (route) => {
    await wait
    await route.continue()
  })
  await page.goto('/p/CSL/cases/1')
  await page.getByRole('button', { name: 'Change the definition Product: Mug' }).click()
  const category = page.getByLabel('Category (optional)')
  await category.click()
  const options = page.getByRole('listbox', { name: 'Categories' }).getByRole('option')
  await expect(options).toHaveText(['No category', 'Product', 'Add a new category'])
  go()
  await expect(options).toHaveText(['No category', 'Coupon', 'Homepage', 'Product', 'Add a new category'])
  await page.keyboard.press('Enter')
  await expect(category).toHaveText('Product')

  // "Page" is in "Homepage". After "Add a new category", Enter adds "Page".
  await category.click()
  await options.getByText('Add a new category').click()
  await page.keyboard.type('Page')
  await expect(options).toHaveText(['Add “Page”'])
  await page.keyboard.press('Enter')
  await expect(category).toHaveText('Page')
})

test('the dialog of a folder definition lists each place that mentions it and its history', async ({ page, browser }) => {
  await api.project('Folder definition usage', 'FUS')
  const folder = await api.call<T.Folder>('POST', '/projects/FUS/folders', { name: 'Shop page', parent_id: null, kind: 'case' })
  await api.call('POST', '/projects/FUS/definitions', { name: 'Shop', text: 'The test shop.', folder_id: folder.id })
  for (const n of [1, 2, 3, 4]) {
    await api.call('POST', '/projects/FUS/cases', {
      title: `Shop case ${n}`,
      folder_id: folder.id,
      steps: [{ kind: 'inline', action: 'Open the [[Shop]].', expected: '' }],
    })
  }

  await page.goto(`/p/FUS/cases?folder=${folder.id}`)
  await page.getByRole('button', { name: 'Change the definition Shop' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change definition' })
  // Both parts are closed, with their counts.
  await expect(dialog.getByText(/^Used in\s*4$/)).toBeVisible()
  await expect(dialog.getByRole('link', { name: /FUS-TC1/ })).toBeHidden()

  // The message of a refused delete names 3 places: "Used in" opens with each one.
  page.once('dialog', (d) => void d.accept())
  await dialog.getByRole('button', { name: 'Delete definition' }).click()
  await expect(dialog.getByRole('alert')).toContainText('FUS-TC1, FUS-TC2, FUS-TC3 and 1 more')
  for (const n of [1, 2, 3, 4]) await expect(dialog.getByRole('link', { name: `FUS-TC${n} Shop case ${n}` })).toBeVisible()

  await dialog.getByText(/^History\s*1$/).click()
  await expect(dialog.getByText('Created', { exact: true })).toBeVisible()

  // A link leaves the dialog for the case.
  await dialog.getByRole('link', { name: /FUS-TC4/ }).click()
  await expect(page).toHaveURL(/\/p\/FUS\/cases\/4$/)

  // A viewer reads the definition, with the same two parts.
  await api.member('Fay Viewer', 'fay@example.test', 'viewer', 'viewer pass 2')
  const viewer = await pageAs(browser, 'fay@example.test', 'viewer pass 2')
  await viewer.goto(`/p/FUS/cases?folder=${folder.id}`)
  await viewer.getByRole('button', { name: 'Open the definition Shop' }).click()
  const view = viewer.getByRole('dialog', { name: 'Shop' })
  await view.getByText(/^Used in\s*4$/).click()
  await expect(view.getByRole('link', { name: /FUS-TC4/ })).toBeVisible()
  await viewer.context().close()
})
