import { expect, type Locator } from '@playwright/test'

import { Api, type T, test } from './lib'

// "Preview run" of the case editor: the draft as a tester sees it in a run, one page for each data row.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

test('Preview run steps through the rows of a draft', async ({ page }) => {
  await api.project('Run preview', 'PRV')
  await api.call('POST', '/projects/PRV/definitions', { name: 'Blue mug', text: 'Price: $20.00', folder_id: null })
  const shared = await api.call<T.SharedStep>('POST', '/projects/PRV/shared-steps', {
    title: 'Sign in',
    folder_id: null,
    steps: [
      { action: 'Open the sign-in page.', expected: '' },
      { action: 'Sign in as a shopper.', expected: 'The account page shows.' },
    ],
    params: [],
  })
  await api.newCase('PRV', 'Buy a product', [], {
    preconditions: [{ text: 'The shop is open.', steps: [] }],
    steps: [
      { kind: 'shared', shared_number: shared.number },
      { kind: 'inline', action: 'Add {product} to the cart.', expected: 'The cart shows [[Blue mug]].' },
    ],
    params: [{ key: 'product', type: 'text', options: [] }],
    rows: [{ values: { product: 'Hat' } }, { values: { product: 'Cap' } }, { values: { product: 'Bag' } }],
  })

  await page.goto('/p/PRV/cases/1')
  // A change that is not saved shows in the preview.
  await page.getByLabel('Step 2 action').fill('Put {product} in the cart.')
  await page.getByRole('button', { name: 'Preview run' }).click()

  const dialog = page.getByRole('dialog', { name: /Preview run/ })
  await expect(dialog.getByText('Unsaved changes').first()).toBeVisible()
  await expect(dialog.getByText('The shop is open.')).toBeVisible()
  await expect(dialog.getByText('Shared step: Sign in')).toBeVisible()
  await expect(dialog.getByText('Sign in as a shopper.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Blue mug: open the definition' }).first()).toBeVisible()
  const step3 = dialog.getByRole('group', { name: 'Step 3' })
  await expect(step3).toContainText('Put Hat in the cart.')
  await expect(dialog.getByText('Row 1 of 3')).toBeVisible()
  // As in a run: no list of definitions, and the heading "Test steps" between the preconditions and the steps.
  const top = async (scope: Locator, name: string) => (await scope.getByRole('heading', { name, exact: true }).boundingBox())!.y
  await expect(dialog.getByRole('heading', { name: 'Definitions', exact: true })).toHaveCount(0)
  expect(await top(dialog, 'Preconditions')).toBeLessThan(await top(dialog, 'Test steps'))
  expect(await top(dialog, 'Test steps')).toBeLessThan((await dialog.getByRole('group', { name: 'Step 1' }).boundingBox())!.y)
  // Read-only: no marks.
  await expect(dialog.getByRole('button', { name: /Mark step/ })).toHaveCount(0)

  await dialog.getByRole('button', { name: 'Next row' }).click()
  await expect(dialog.getByText('Row 2 of 3')).toBeVisible()
  await expect(step3).toContainText('Put Cap in the cart.')
  await page.keyboard.press('ArrowRight')
  await expect(dialog.getByText('Row 3 of 3')).toBeVisible()
  await expect(step3).toContainText('Put Bag in the cart.')
  await expect(dialog.getByRole('button', { name: 'Next row' })).toBeDisabled()
  await page.keyboard.press('ArrowLeft')
  await expect(dialog.getByText('Row 2 of 3')).toBeVisible()

  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  // Nothing is saved: the editor keeps the change, and the case has one version.
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Put {product} in the cart.')
  const c = await api.call<T.Case>('GET', '/projects/PRV/cases/1')
  expect(c.version).toBe(1)

  // A run of the case has the same order.
  const run = await api.call<T.Run>('POST', '/projects/PRV/runs', { name: 'Order', case_numbers: [1] })
  page.once('dialog', (d) => d.accept()) // the editor asks before it drops the change
  await page.goto(`/p/PRV/runs/${run.number}`)
  const main = page.getByRole('main')
  await expect(main.getByRole('heading', { name: 'Preconditions', exact: true })).toBeVisible()
  await expect(main.getByRole('heading', { name: 'Definitions', exact: true })).toHaveCount(0)
  expect(await top(main, 'Preconditions')).toBeLessThan(await top(main, 'Test steps'))
  expect(await top(main, 'Test steps')).toBeLessThan((await main.getByRole('group', { name: 'Step 1' }).boundingBox())!.y)
})

test('a case with no data rows shows one page', async ({ page }) => {
  await api.project('Run preview one', 'PRO')
  await api.newCase('PRO', 'Open the shop', [['Open the shop for {country}.', 'The shop shows.']])
  await page.goto('/p/PRO/cases/1')
  await page.getByRole('button', { name: 'Preview run' }).click()
  const dialog = page.getByRole('dialog', { name: /Preview run/ })
  await expect(dialog.getByRole('group', { name: 'Step 1' })).toContainText('Open the shop for {country}.')
  // With no preconditions, the heading "Test steps" still shows.
  await expect(dialog.getByRole('heading', { name: 'Preconditions', exact: true })).toHaveCount(0)
  await expect(dialog.getByRole('heading', { name: 'Test steps', exact: true })).toBeVisible()
  await expect(dialog.getByText(/Row 1 of/)).toHaveCount(0)
  await expect(dialog.getByRole('button', { name: 'Next row' })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect(dialog).toBeHidden()
})
