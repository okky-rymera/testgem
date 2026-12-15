import { expect } from '@playwright/test'

import { hasColorParts, textParts } from '../../web/src/lib/textParts'
import { Api, pageAs, type T, test } from './lib'

// The {name} placeholders of test data in a step field at rest: green or amber, with a card of the parameter.

// The split of a text into parts has no page: the web app has no unit test runner, so its tests are here.
test.describe('textParts', () => {
  test('splits a text into text, placeholders and mentions, with where each starts', () => {
    const text = 'Add {product} to [[Cart]]'
    const parts = textParts(text)
    expect(parts).toEqual([
      { kind: 'text', text: 'Add ', start: 0 },
      { kind: 'param', text: '{product}', start: 4 },
      { kind: 'text', text: ' to ', start: 13 },
      { kind: 'mention', text: '[[Cart]]', start: 17 },
    ])
    expect(parts.map((p) => p.text).join('')).toBe(text)
    for (const p of parts) expect(text.slice(p.start, p.start + p.text.length)).toBe(p.text)
  })

  test('a name that is not a placeholder stays text', () => {
    for (const text of ['{Product}', '{1a}', '{a-b}', '{}', '{ a }']) expect(textParts(`x ${text} y`).map((p) => p.kind)).toEqual(['text'])
    expect(textParts('{a_1}{b}').map((p) => [p.kind, p.text])).toEqual([
      ['param', '{a_1}'],
      ['param', '{b}'],
    ])
    expect(textParts('')).toEqual([])
  })

  test('a {name} inside a mention is part of the mention', () => {
    expect(textParts('[[a {x} b]]')).toEqual([{ kind: 'mention', text: '[[a {x} b]]', start: 0 }])
  })

  test('hasColorParts looks for the kinds that it is asked for', () => {
    expect(hasColorParts('Add {product}', false, true)).toBe(true)
    expect(hasColorParts('Add {product}', true, false)).toBe(false)
    expect(hasColorParts('Open [[Cart]]', true, false)).toBe(true)
    expect(hasColorParts('Open [[Cart]]', false, true)).toBe(false)
    expect(hasColorParts('Open the shop', true, true)).toBe(false)
  })
})

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

test('a placeholder of a step is green or amber at rest, with a card, a link to the test data and "Add parameter"', async ({ page, browser }) => {
  await api.project('Placeholders', 'PLH')
  await api.newCase('PLH', 'Buy a product', [['Add {product} and {colour} to the cart.', 'Paid with {pin}.']], {
    params: [
      { key: 'product', type: 'text', options: [] },
      { key: 'pin', type: 'secret', options: [] },
    ],
    rows: [
      { row_key: '', values: { product: 'Laptop', pin: '1111' } },
      { row_key: '', values: { product: 'Phone', pin: '2222' } },
    ],
  })
  await page.goto('/p/PLH/cases/1')
  const action = page.getByLabel('Step 1 action')

  // At rest the copy lies over the field: the known name is green, the unknown one amber.
  await expect(action).toHaveCSS('color', 'rgba(0, 0, 0, 0)')
  const step = page.getByRole('group', { name: 'Step 1' })
  const product = step.getByText('{product}', { exact: true })
  const colour = step.getByText('{colour}', { exact: true })
  await expect(product).toHaveClass(/bg-green-soft/)
  await expect(colour).toHaveClass(/bg-amber-soft/)
  const size = async () => {
    const box = await action.boundingBox()
    return { width: box?.width, height: box?.height }
  }
  const rest = await size()

  // The pointer on it opens the card of the parameter, with its type and its values; the field keeps no focus.
  await product.hover()
  const card = page.getByRole('dialog', { name: 'Parameter product' })
  await expect(card).toContainText('Text')
  await expect(card.getByRole('list', { name: 'Values of product' }).getByRole('listitem')).toHaveText([/Row 1\s*Laptop/, /Row 2\s*Phone/])
  await expect(action).not.toBeFocused()
  await page.keyboard.press('Escape')
  await expect(card).toBeHidden()

  // "Edit in Test data" moves the focus to the menu of the column.
  await page.mouse.move(0, 0)
  await product.hover()
  await card.getByRole('button', { name: 'Edit in Test data' }).click()
  await expect(page.getByRole('button', { name: 'Options for product' })).toBeFocused()

  // A click on a placeholder puts the caret in it, with no list of definitions; nothing moves.
  await page.keyboard.press('Escape')
  await product.click()
  await expect(action).toBeFocused()
  const caret = await action.evaluate((el: HTMLTextAreaElement) => el.selectionStart)
  expect(caret).toBeGreaterThan(4)
  expect(caret).toBeLessThan(13)
  await expect(page.getByRole('listbox')).toBeHidden()
  expect(await size()).toEqual(rest)
  await action.blur()

  // A name with no parameter: "Add parameter" opens the dialog with the name; after it the name is green.
  await page.mouse.move(0, 0)
  await colour.hover()
  const none = page.getByRole('dialog', { name: 'No parameter' })
  await expect(none).toContainText('No parameter named {colour}.')
  await none.getByRole('button', { name: 'Add parameter' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add parameter' })
  await expect(dialog.getByLabel('Parameter name')).toHaveValue('colour')
  await dialog.getByRole('button', { name: 'Add parameter' }).click()
  await expect(dialog).toBeHidden()
  await expect(colour).toHaveClass(/bg-green-soft/)

  // A secret shows no value in the card.
  await page.mouse.move(0, 0)
  await step.getByText('{pin}', { exact: true }).hover()
  const secret = page.getByRole('dialog', { name: 'Parameter pin' })
  await expect(secret).toContainText('Secret')
  await expect(secret.getByRole('listitem')).toHaveText([/Row 1\s*•••/, /Row 2\s*•••/])
  await expect(secret).not.toContainText('1111')

  // In the setup steps of a precondition the card shows the values, with no link to the test data behind the dialog.
  await page.mouse.move(0, 0)
  await page.getByRole('button', { name: 'Add a precondition' }).click()
  await page.getByLabel('New precondition').fill('The cart is empty.')
  await page.getByLabel('New precondition').press('Enter')
  await page.getByRole('button', { name: 'Add setup steps to “The cart is empty.”' }).click()
  const setup = page.getByRole('dialog', { name: 'Setup steps' })
  await setup.getByLabel('Step 1 action').fill('Remove {product}.')
  await setup.getByLabel('Step 1 action').press('Tab')
  await setup.getByRole('group', { name: 'Step 1' }).getByText('{product}', { exact: true }).hover()
  const inSetup = page.getByRole('dialog', { name: 'Parameter product' })
  await expect(inSetup.getByRole('listitem')).toHaveText([/Row 1\s*Laptop/, /Row 2\s*Phone/])
  await expect(inSetup.getByRole('button')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(inSetup).toBeHidden()
  await setup.getByRole('button', { name: 'Done' }).click()

  // A viewer sees the colours and the card, with no "Add parameter".
  await api.member('Pia Viewer', 'pia@example.test', 'viewer', 'viewer pass 1')
  const viewer = await pageAs(browser, 'pia@example.test', 'viewer pass 1')
  await viewer.goto('/p/PLH/cases/1')
  await expect(viewer.getByLabel('Step 1 action')).toBeDisabled()
  const pin = viewer.getByRole('group', { name: 'Step 1' }).getByText('{pin}', { exact: true })
  await expect(pin).toHaveClass(/bg-green-soft/)
  await pin.hover()
  const seen = viewer.getByRole('dialog', { name: 'Parameter pin' })
  await expect(seen.getByRole('button', { name: 'Show in Test data' })).toBeVisible()
  await expect(seen.getByRole('button', { name: 'Add parameter' })).toBeHidden()
  await viewer.close()
})

test('in the shared step editor each placeholder is green, and its card shows the default', async ({ page }) => {
  await api.project('Placeholder Shared', 'PLS')
  const shared = await api.call<T.SharedStep>('POST', '/projects/PLS/shared-steps', {
    title: 'Find a product',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Search {sku}.', expected: 'The product shows.' }],
    params: [],
  })
  await page.goto(`/p/PLS/shared/${shared.number}`)
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  const sku = page.getByRole('group', { name: 'Step 1' }).getByText('{sku}', { exact: true })
  await expect(sku).toHaveClass(/bg-green-soft/)
  await sku.hover()
  const card = page.getByRole('dialog', { name: 'Parameter sku' })
  await expect(card).toContainText('No default')
  await card.getByRole('button', { name: 'Edit in Parameters' }).click()
  await expect(page.getByLabel('Default for sku')).toBeFocused()
})
