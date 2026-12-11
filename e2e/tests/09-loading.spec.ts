import { expect, type Page } from '@playwright/test'

import { Api, test, type T } from './lib'

// The signs of a wait (owner, 2026-12-10): each click that sends a request shows feedback at once, on the
// control that the person clicked, and each page that waits for data shows gray bars, never a blank area or
// a wrong "0". The tests hold the answers of the server, look at the screen, then let the answers go.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

/**
 * Holds the answers of the server to the requests with this method and a path that matches, until release().
 * The requests go to the server only after release(), so the screen stays in its wait.
 */
async function hold(page: Page, method: string, path: RegExp) {
  let release!: () => void
  const open = new Promise<void>((resolve) => (release = resolve))
  await page.route(
    (url) => path.test(url.pathname),
    async (route) => {
      if (route.request().method() !== method) return route.fallback()
      await open
      await route.fallback()
    },
  )
  return release
}

/** Refuses the requests with this method and a path that matches, with this message. */
async function refuse(page: Page, method: string, path: RegExp, message: string) {
  await page.route(
    (url) => path.test(url.pathname),
    (route) => (route.request().method() === method ? route.fulfill({ status: 400, json: { error: message } }) : route.fallback()),
  )
}

/**
 * Refuses the requests with this method and a path that matches, with this message, after release().
 * `only` limits it to the requests that it gives true for; the other requests go to the server.
 * The promise `done` ends when the first refusal is sent.
 */
async function refuseLater(page: Page, method: string, path: RegExp, message: string, only: (body: unknown) => boolean = () => true) {
  let release!: () => void
  const open = new Promise<void>((resolve) => (release = resolve))
  let sent!: () => void
  const done = new Promise<void>((resolve) => (sent = resolve))
  await page.route(
    (url) => path.test(url.pathname),
    async (route) => {
      const req = route.request()
      if (req.method() !== method || !only(req.postDataJSON())) return route.fallback()
      await open
      await route.fulfill({ status: 400, json: { error: message } })
      sent()
    },
  )
  return { release, done }
}

/** The messages in the corner of the page. */
const toasts = (page: Page) => page.getByRole('region', { name: /^Notifications/ }).getByRole('listitem')

test('a select that saves at once shows the new value with "Saving…", then "Saved", and goes back when the save fails', async ({ page }) => {
  const member = await api.member('Wanda Wait', 'wanda@example.test', 'tester', 'wanda pass 123')
  await page.goto('/admin/members')
  const row = page.getByRole('row', { name: /Wanda Wait/ })
  const role = row.getByRole('combobox', { name: 'Role of Wanda Wait' })
  await expect(role).toHaveText('Tester')

  const release = await hold(page, 'PATCH', new RegExp(`/api/users/${member.id}$`))
  await role.click()
  await page.getByRole('option', { name: 'Lead' }).click()
  // The new value shows at once, while the server has not answered.
  await expect(role).toHaveText('Lead')
  await expect(row.getByRole('status')).toHaveText('Saving…')
  // The top of the page shows the line of a wait.
  await expect(page.getByRole('progressbar', { name: 'Loading the page' })).toBeVisible()
  release()
  await expect(row.getByRole('status')).toHaveText('Saved')
  await expect(role).toHaveText('Lead')
  await expect(page.getByRole('progressbar', { name: 'Loading the page' })).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })

  // A failed save puts the old value back, with the message next to the select.
  await refuse(page, 'PATCH', new RegExp(`/api/users/${member.id}$`), 'The role did not change. Try again.')
  await role.click()
  await page.getByRole('option', { name: 'Viewer' }).click()
  await expect(row.getByText('The role did not change. Try again.')).toBeVisible()
  await expect(role).toHaveText('Lead')
  await page.unrouteAll({ behavior: 'wait' })

  // "Disable" shows a spinner in the button, keeps its name, and cannot send twice.
  const release2 = await hold(page, 'PATCH', new RegExp(`/api/users/${member.id}$`))
  const disable = row.getByRole('button', { name: 'Disable' })
  await disable.click()
  await expect(disable).toHaveAttribute('aria-busy', 'true')
  await expect(disable).toBeEnabled()
  release2()
  await expect(row.getByRole('button', { name: 'Enable' })).toBeVisible()
  await expect(row.getByRole('button', { name: 'Enable' })).not.toHaveAttribute('aria-busy')
})

test('an action that fails with no place for a message shows a message that stays until it is closed', async ({ page }) => {
  await page.goto('/admin/members')
  await refuse(page, 'POST', /\/api\/logout$/, 'The server did not sign you out. Try again.')
  await page.getByRole('button', { name: 'Sign out' }).click()
  const message = toasts(page).filter({ hasText: 'The server did not sign you out. Try again.' })
  await expect(message).toBeVisible()
  // A message that closes by itself is gone after 4 seconds; this one stays.
  await page.waitForTimeout(4500)
  await expect(message).toBeVisible()
  await message.getByRole('button', { name: /close/i }).click()
  await expect(message).toHaveCount(0)
})

test('a list page shows gray bars while it loads, never "0 cases", and keeps its rows while a search loads', async ({ page }) => {
  await api.project('Loading', 'LDG')
  await api.newCase('LDG', 'Pay with a saved card')
  await api.newCase('LDG', 'Refund an order')

  const releaseFolders = await hold(page, 'GET', /\/api\/projects\/LDG\/folders$/)
  const releaseCases = await hold(page, 'GET', /\/api\/projects\/LDG\/cases$/)
  await page.goto('/p/LDG/cases')
  await expect(page.getByLabel('Loading the folders')).toBeVisible()
  await expect(page.getByLabel('Loading the cases')).toBeVisible()
  await expect(page.getByRole('progressbar', { name: 'Loading the page' })).toBeVisible()
  // No text of an empty project while the data loads.
  await expect(page.getByText('No folders yet.')).toHaveCount(0)
  await expect(page.getByText('0 cases')).toHaveCount(0)
  releaseFolders()
  releaseCases()
  await expect(page.getByText('No folders yet.')).toBeVisible()
  await expect(page.getByText('2 cases')).toBeVisible()
  await expect(page.getByLabel('Loading the cases')).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })

  // A new search keeps the old results, lighter, under a moving line, until the new results come.
  await page.goto('/p/LDG/search?q=pay')
  await expect(page.getByRole('link', { name: /Pay with a saved card/ })).toBeVisible()
  const releaseSearch = await hold(page, 'GET', /\/api\/projects\/LDG\/search$/)
  await page.getByLabel('Search folders and cases').fill('refund')
  await expect(page.getByRole('progressbar', { name: 'Loading the list' })).toBeVisible()
  await expect(page.getByRole('link', { name: /Pay with a saved card/ })).toBeVisible()
  releaseSearch()
  await expect(page.getByRole('link', { name: /Pay with a saved card/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /Refund an order/ })).toBeVisible()
  await expect(page.getByRole('progressbar', { name: 'Loading the list' })).toHaveCount(0)
})

test('a run result shows pressed at once with a turning circle, and "Close run" keeps its dialog open until the run is closed', async ({ page }) => {
  await api.project('Loading runs', 'LDR')
  const one = await api.newCase('LDR', 'Pay with a saved card')
  const run = await api.call<{ number: number }>('POST', '/projects/LDR/runs', {
    name: 'Run by hand',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [one.number],
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
  })
  await page.goto(`/p/LDR/runs/${run.number}`)
  const fail = page.getByRole('button', { name: /^Fail F$/ })
  await expect(fail).toHaveAttribute('aria-pressed', 'false')

  // A failed save puts the result back, with the message under the buttons.
  await refuse(page, 'PUT', new RegExp(`/api/projects/LDR/runs/${run.number}/results/\\d+$`), 'The run is closed.')
  await fail.click()
  await expect(page.getByText('The result is not saved. The run is closed.')).toBeVisible()
  await expect(fail).toHaveAttribute('aria-pressed', 'false')
  await page.unrouteAll({ behavior: 'wait' })

  const releaseResult = await hold(page, 'PUT', new RegExp(`/api/projects/LDR/runs/${run.number}/results/\\d+$`))
  await page.keyboard.press('f')
  await expect(fail).toHaveAttribute('aria-pressed', 'true')
  await expect(fail).toHaveAttribute('aria-busy', 'true')
  releaseResult()
  await expect(fail).not.toHaveAttribute('aria-busy')
  await expect(fail).toHaveAttribute('aria-pressed', 'true')
  await page.unrouteAll({ behavior: 'wait' })

  const releaseClose = await hold(page, 'POST', new RegExp(`/api/projects/LDR/runs/${run.number}/close$`))
  await page.getByRole('button', { name: 'Close run & report' }).click()
  const confirm = page.getByRole('alertdialog', { name: `Close RUN-${run.number}?` })
  await confirm.getByRole('button', { name: 'Close run' }).click()
  await expect(confirm.getByRole('button', { name: 'Close run' })).toHaveAttribute('aria-busy', 'true')
  await expect(confirm).toBeVisible()
  releaseClose()
  await expect(confirm).toHaveCount(0)
  await expect(page.getByTitle('The pass rule of the run is not met')).toHaveText('Failed')
})

test('a "Close run" or a run type delete that fails after Cancel shows its message in the corner', async ({ page }) => {
  await api.project('Loading cancel', 'LDC')
  const one = await api.newCase('LDC', 'Pay with a saved card')
  const run = await api.call<{ number: number }>('POST', '/projects/LDC/runs', {
    name: 'Run by hand',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [one.number],
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
  })
  await page.goto(`/p/LDC/runs/${run.number}`)
  const close = await refuseLater(page, 'POST', new RegExp(`/api/projects/LDC/runs/${run.number}/close$`), 'The run did not close. Try again.')
  await page.getByRole('button', { name: 'Close run & report' }).click()
  const confirm = page.getByRole('alertdialog', { name: `Close RUN-${run.number}?` })
  await confirm.getByRole('button', { name: 'Close run' }).click()
  await expect(confirm.getByRole('button', { name: 'Close run' })).toHaveAttribute('aria-busy', 'true')
  // Cancel hides the dialog while the close waits. Its error must still show.
  await confirm.getByRole('button', { name: 'Cancel' }).click()
  await expect(confirm).toHaveCount(0)
  close.release()
  await expect(toasts(page).filter({ hasText: 'The run did not close. Try again.' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Close run & report' })).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })

  // The same for the delete of a run type.
  await page.goto('/p/LDC/settings')
  const remove = await refuseLater(page, 'DELETE', /\/api\/projects\/LDC\/run-types\/\d+$/, 'The run type is not deleted. Try again.')
  await page.getByRole('row', { name: /^Smoke/ }).getByRole('button', { name: 'Edit' }).click()
  const dialog = page.getByRole('dialog', { name: 'Edit Smoke' })
  page.once('dialog', (d) => void d.accept())
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('button', { name: 'Delete' })).toHaveAttribute('aria-busy', 'true')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  remove.release()
  await expect(toasts(page).filter({ hasText: 'The run type is not deleted. Try again.' })).toBeVisible()
  await expect(page.getByRole('row', { name: /^Smoke/ })).toBeVisible()
})

test('a folder delete that ends after the person opened another folder keeps that folder open', async ({ page }) => {
  await api.project('Loading shared', 'LDS')
  const billing = await api.call<T.Folder>('POST', '/projects/LDS/folders', { name: 'Billing', parent_id: null, kind: 'shared' })
  const account = await api.call<T.Folder>('POST', '/projects/LDS/folders', { name: 'Account', parent_id: null, kind: 'shared' })
  await page.goto(`/p/LDS/shared?folder=${billing.id}`)
  const folders = page.getByRole('complementary', { name: 'Folders of shared steps' })
  await expect(folders.getByRole('button', { name: 'Actions for folder Billing' })).toBeVisible()

  const release = await hold(page, 'DELETE', new RegExp(`/api/projects/LDS/folders/${billing.id}$`))
  page.once('dialog', (d) => void d.accept())
  await folders.getByRole('button', { name: 'Actions for folder Billing' }).click()
  await page.getByRole('menuitem', { name: 'Delete folder' }).click()
  // While the delete waits, the person opens another folder.
  await folders.getByRole('button', { name: /^Account/ }).click()
  await expect(page).toHaveURL(new RegExp(`/p/LDS/shared\\?folder=${account.id}$`))
  release()
  await expect(folders.getByRole('button', { name: 'Actions for folder Billing' })).toHaveCount(0)
  // The folder that is open now stays open.
  await expect(page).toHaveURL(new RegExp(`/p/LDS/shared\\?folder=${account.id}$`))
})

test('the Folder field of a case shows the newest move, also when an older move fails later', async ({ page }) => {
  await api.project('Loading folders', 'LDF')
  const alpha = await api.call<T.Folder>('POST', '/projects/LDF/folders', { name: 'Alpha', parent_id: null, kind: 'case' })
  const beta = await api.call<T.Folder>('POST', '/projects/LDF/folders', { name: 'Beta', parent_id: null, kind: 'case' })
  const one = await api.newCase('LDF', 'Pay with a saved card')
  await page.goto(`/p/LDF/cases/${one.number}`)
  const field = page.getByRole('combobox', { name: 'Folder' })
  await expect(field).toHaveText('No folder')

  // The move to Alpha waits, and fails after the move to Beta is saved.
  const alphaMove = await refuseLater(page, 'PATCH', new RegExp(`/api/projects/LDF/cases/${one.number}$`), 'The case did not move.', (b) => (b as { folder_id?: number }).folder_id === alpha.id)
  await field.click()
  await page.getByRole('option', { name: 'Alpha', exact: true }).click()
  await field.click()
  await page.getByRole('option', { name: 'Beta', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  alphaMove.release()
  await alphaMove.done
  // The screen had time to handle the failure.
  await page.waitForTimeout(300)
  await expect(field).toHaveText('Beta')
  expect((await api.call<T.Case>('GET', `/projects/LDF/cases/${one.number}`)).folder_id).toBe(beta.id)
})

test('a new folder loads the list of folders one time', async ({ page }) => {
  await api.project('Loading reload', 'LDL')
  await page.goto('/p/LDL/cases')
  const folders = page.getByRole('complementary', { name: 'Folders' })
  await expect(folders.getByText('No folders yet.')).toBeVisible()
  await folders.getByRole('button', { name: 'New folder' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Folder name').fill('Checkout')
  let reads = 0
  page.on('request', (r) => {
    if (r.method() === 'GET' && /\/api\/projects\/LDL\/folders$/.test(new URL(r.url()).pathname)) reads++
  })
  await dialog.getByRole('button', { name: 'Create folder' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(folders.getByRole('treeitem', { name: 'Checkout' })).toBeVisible()
  // A second read would start at once after the first one.
  await page.waitForTimeout(1000)
  expect(reads).toBe(1)
})

test('the result keys send nothing while "Pass all remaining rows" saves its rows', async ({ page }) => {
  await api.project('Loading pass all', 'LDP')
  const one = await api.newCase('LDP', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { card: 'Visa' } },
      { row_key: '', values: { card: 'Mastercard' } },
      { row_key: '', values: { card: 'Amex' } },
    ],
  })
  const run = await api.call<T.Run>('POST', '/projects/LDP/runs', {
    name: 'Run by hand',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [one.number],
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
  })
  await page.goto(`/p/LDP/runs/${run.number}`)
  const sent: string[] = []
  page.on('request', (r) => {
    if (r.method() === 'PUT' && /\/results\/\d+$/.test(new URL(r.url()).pathname)) sent.push((r.postDataJSON() as { status: string }).status)
  })
  const release = await hold(page, 'PUT', new RegExp(`/api/projects/LDP/runs/${run.number}/results/\\d+$`))
  const passAll = page.getByRole('button', { name: 'Pass all remaining rows' })
  await passAll.click()
  await expect(passAll).toHaveAttribute('aria-busy', 'true')
  // F would save "failed" for this row, and the loop would then save "passed" over it.
  await page.keyboard.press('f')
  release()
  await expect(passAll).toHaveCount(0)
  expect(sent).toEqual(['passed', 'passed', 'passed'])
  const saved = await api.call<T.Run>('GET', `/projects/LDP/runs/${run.number}`)
  expect(saved.items[0].results.map((r) => r.status)).toEqual(['passed', 'passed', 'passed'])
})
