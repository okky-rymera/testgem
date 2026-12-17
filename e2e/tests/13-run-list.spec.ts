import { expect, type Page } from '@playwright/test'

import { foldersAbove, isToDo, matchesSearch, NO_FOLDER, runRows } from '../../web/src/lib/runList'
import { Api, type T, test } from './lib'

// The list of the cases of a run: the folders, the tabs, the search, "Only my cases", the previous and next buttons,
// and a run with many cases.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

const runList = (page: Page) => page.getByRole('complementary', { name: 'Cases in this run' })
const openCase = (page: Page) => page.getByRole('region').getByRole('heading', { level: 2 })
const pager = (page: Page) => page.getByRole('navigation', { name: 'Cases of this run' })
const tab = (page: Page, name: string) => runList(page).getByRole('tab', { name, exact: true })
/** The text of each row of the list, from top to bottom: the name of a folder, or the title of a case. */
const rowsOf = (page: Page) => runList(page).getByRole('listitem')

const startRun = (key: string, more: Record<string, unknown> = {}) => api.call<T.RunChange>('POST', `/projects/${key}/runs?answer=short`, { name: 'Round', case_numbers: [], ...more })
const folder = (key: string, name: string, parent: number | null = null) =>
  api.call<T.Folder>('POST', `/projects/${key}/folders`, { name, parent_id: parent, kind: 'case' }).then((f) => f.id)

// These functions have no page: the web app has no unit test runner, so their tests are here.
test.describe('runList', () => {
  const item = (case_number: number, folder_id: number | null, ...statuses: string[]) =>
    ({ id: case_number, case_number, title: `Case ${case_number}`, folder_id, status: statuses[0], results: statuses.map((status) => ({ status })) }) as T.RunListItem
  const folders: T.RunFolder[] = [
    { id: 1, parent_id: null, name: 'Checkout' },
    { id: 2, parent_id: 1, name: 'Cards' },
  ]
  const items = [item(1, 1, 'passed'), item(2, 2, 'untested'), item(3, 2, 'failed', 'untested'), item(4, null, 'passed')]
  const text = (rows: ReturnType<typeof runRows>) => rows.map((r) => (r.kind === 'folder' ? `${r.name} ${r.done}/${r.total}` : `${'-'.repeat(r.depth)}${r.item.case_number}`))

  test('a folder counts the cases below it, and a closed folder hides them', () => {
    expect(text(runRows(folders, items, items, new Set()))).toEqual(['Checkout 1/3', '-1', 'Cards 0/2', '--2', '--3', 'No folder 1/1', '-4'])
    expect(text(runRows(folders, items, items, new Set([2])))).toEqual(['Checkout 1/3', '-1', 'Cards 0/2', 'No folder 1/1', '-4'])
    expect(text(runRows(folders, items, items, new Set([1, NO_FOLDER])))).toEqual(['Checkout 1/3', 'No folder 1/1'])
  })

  test('a folder with no case to show is not in the list, and its count does not follow the search', () => {
    expect(text(runRows(folders, items, [items[1]], new Set()))).toEqual(['Checkout 1/3', 'Cards 0/2', '--2'])
    expect(text(runRows([], items, items, new Set()))).toEqual(['1', '2', '3', '4'])
  })

  test('a case with one row to do is to do, also when another row failed', () => {
    expect(items.map(isToDo)).toEqual([false, true, true, false])
  })

  test('the search finds a part of the title, or the exact ID', () => {
    const c = item(12, 1, 'untested')
    for (const w of ['', ' case 1', 'CHK-TC12', 'chk-tc12', '@CHK-TC12', 'tc12', '12', 'CHK-12']) expect(matchesSearch('CHK', c, w), w).toBe(true)
    for (const w of ['CHK-TC1', 'tc1', 'OTH-TC12', 'card']) expect(matchesSearch('CHK', c, w), w).toBe(false)
  })

  test('a case needs its folder and the ones above it open', () => {
    expect(foldersAbove(folders, items[1])).toEqual([2, 1])
    expect(foldersAbove(folders, items[3])).toEqual([NO_FOLDER])
  })
})

test('the cases of a run are in their folders, and the buttons go through them in that order', async ({ page }) => {
  await api.project('Run Folders', 'RFO')
  // The folders show by name, not in the order they were made.
  const account = await folder('RFO', 'Profile')
  const checkout = await folder('RFO', 'Checkout')
  const cards = await folder('RFO', 'Cards', checkout)
  for (const [title, id] of [
    ['Sign out', account],
    ['Pay with Visa', cards],
    ['Open the cart', checkout],
    ['Read the terms', null],
  ] as const)
    await api.newCase('RFO', title, [['Do it.', 'It works.']], { folder_id: id })
  await startRun('RFO')

  await page.goto('/p/RFO/runs/1')
  await expect(rowsOf(page)).toHaveText([/^Checkout0 of 2/, /^Open the cart/, /^Cards0 of 1/, /^Profile0 of 1/, /^No folder0 of 1/])
  await expect(openCase(page)).toHaveText('Open the cart')
  await expect(pager(page)).toContainText('1 of 4')
  await expect(pager(page).getByRole('button', { name: 'Previous case: none' })).toBeDisabled()

  // Only the folder of the open case is open. The next button opens the next case, in its folder, and keeps the focus,
  // so Enter goes on.
  await pager(page).getByRole('button', { name: 'Next case: RFO-TC2' }).focus()
  await page.keyboard.press('Enter')
  await expect(openCase(page)).toHaveText('Pay with Visa')
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Open the cart/, /^Cards/, /^Pay with Visa/, /^Profile/, /^No folder/])
  await expect(pager(page).getByRole('button', { name: 'Next case: RFO-TC1' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(openCase(page)).toHaveText('Sign out')
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Profile/, /^Sign out/, /^No folder/])
  await pager(page).getByRole('button', { name: 'Previous case: RFO-TC2' }).click()
  await expect(openCase(page)).toHaveText('Pay with Visa')

  // A closed folder hides its cases. The next case opens its folder again.
  await runList(page).getByRole('button', { name: 'Collapse all folders' }).click()
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Profile/, /^No folder/])
  await pager(page).getByRole('button', { name: 'Next case: RFO-TC1' }).click()
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Profile/, /^Sign out/, /^No folder/])
  await runList(page).getByRole('button', { name: 'Checkout: 0 of 2 cases done' }).click()
  // A folder that is opened by hand stays open next to the one of the open case.
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Open the cart/, /^Cards/, /^Profile/, /^Sign out/, /^No folder/])

  // A result goes to the next case in the order of the list, and the folder counts it.
  await page.keyboard.press('p')
  await expect(openCase(page)).toHaveText('Read the terms')
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Profile/, /^No folder/, /^Read the terms/])
  await expect(runList(page).getByRole('button', { name: 'Profile: 1 of 1 cases done' })).toBeVisible()
  await expect(pager(page).getByRole('button', { name: 'Next case: none' })).toBeDisabled()
})

test('the tabs, the search and "Only my cases" choose the cases of the list', async ({ page }) => {
  await api.project('Run Filter', 'RFI')
  const me = (await api.call<T.Session>('GET', '/session')).user!.id
  for (const title of ['Pay with Visa', 'Pay with a gift card', 'Refund an order', 'Sign out']) await api.newCase('RFI', title, [['Do it.', 'It works.']])
  const { run } = await startRun('RFI')
  const items = (await api.call<T.RunList>('GET', `/projects/RFI/runs/${run.number}/items`)).items
  for (const i of items.slice(0, 3)) await api.call('PUT', `/projects/RFI/runs/1/items/${i.id}/assignee`, { assignee_id: me })
  await api.call('PUT', `/projects/RFI/runs/1/results/${items[0].results[0].id}`, { status: 'failed', actual: '', step_marks: {} })

  // The run opens on the cases of this member, at the first one with no result.
  await page.goto('/p/RFI/runs/1')
  await expect(tab(page, 'All · 3')).toHaveAttribute('aria-selected', 'true')
  await expect(openCase(page)).toHaveText('Pay with a gift card')

  // "To do": a result takes the case out of the list, and the next case opens. The last one stays until the person leaves it.
  await tab(page, 'To do · 2').click()
  await expect(rowsOf(page)).toHaveText([/Pay with a gift card/, /Refund an order/])
  await page.keyboard.press('p')
  await expect(openCase(page)).toHaveText('Refund an order')
  await expect(rowsOf(page)).toHaveText([/Refund an order/])
  await page.keyboard.press('p')
  await expect(tab(page, 'To do · 0')).toBeVisible()
  await expect(openCase(page)).toHaveText('Refund an order')
  await expect(rowsOf(page)).toHaveText([/Refund an order/])

  // "Failed" opens its first case.
  await tab(page, 'Failed · 1').click()
  await expect(openCase(page)).toHaveText('Pay with Visa')
  await tab(page, 'To do · 0').click()
  await expect(runList(page)).toContainText('All your cases have a result.')
  await runList(page).getByRole('button', { name: 'Show the cases of all testers' }).click()
  await expect(openCase(page)).toHaveText('Sign out')

  // The search changes the list and the counts, not the open case. A key in the field is text, not a result.
  await tab(page, 'All · 4').click()
  const find = runList(page).getByRole('searchbox', { name: 'Find a case in this run' })
  await find.pressSequentially('pay')
  await expect(rowsOf(page)).toHaveText([/Pay with Visa/, /Pay with a gift card/])
  await expect(tab(page, 'Failed · 1')).toBeVisible()
  await expect(openCase(page)).toHaveText('Sign out')
  await expect(pager(page)).toContainText('– of 2')
  await expect(page.getByText('2 passed')).toBeVisible()
  await find.fill('RFI-TC3')
  await expect(rowsOf(page)).toHaveText([/Refund an order/])
  await find.fill('nothing like this')
  await expect(runList(page)).toContainText('No case here matches “nothing like this”.')
  await runList(page).getByRole('button', { name: 'Clear the search', exact: true }).last().click()
  await expect(rowsOf(page)).toHaveCount(4)
})

test('a run with many cases draws only the rows on the screen, and loads the steps of the open case only', async ({ page }) => {
  await api.project('Run Many', 'RMA')
  for (let n = 1; n <= 300; n++) await api.newCase('RMA', `Case number ${n}`, [[`Only step ${n}.`, 'It works.']])
  await startRun('RMA')

  const bodies: string[] = []
  page.on('response', async (r) => {
    if (r.url().includes('/runs/1')) bodies.push(await r.text().catch(() => ''))
  })
  await page.goto('/p/RMA/runs/1')
  await expect(page.getByText('Only step 1.')).toBeVisible()
  await expect(tab(page, 'All · 300')).toBeVisible()
  expect(await rowsOf(page).count()).toBeLessThan(40)

  // A case far down the list: the list scrolls on its own, and the top of the open case stays in view.
  await runList(page).getByRole('searchbox').fill('RMA-TC250')
  await runList(page).getByRole('button', { name: /Case number 250/ }).click()
  await expect(page.getByText('Only step 250.')).toBeVisible()
  await runList(page).getByRole('button', { name: 'Clear the search' }).click()
  await expect(runList(page).getByRole('button', { name: /Case number 250/ })).toBeInViewport()
  await expect(openCase(page)).toBeInViewport()
  await page.keyboard.press('p')
  await expect(page.getByText('Only step 251.')).toBeVisible()
  await expect(runList(page).getByRole('button', { name: /Case number 251/ })).toHaveAttribute('aria-current', 'true')

  // No answer had the steps of all cases.
  expect(bodies.length).toBeGreaterThan(3)
  expect(bodies.filter((b) => b.includes('Only step 100.'))).toEqual([])
})

test('a case of a run that loads slowly shows its title and takes no result, and a failed load can be tried again', async ({ page }) => {
  await api.project('Run Slow', 'RSL')
  for (const title of ['First case', 'Second case', 'Third case', 'Fourth case']) await api.newCase('RSL', title, [[`${title} step.`, 'It works.']])
  await startRun('RSL')
  const items = (await api.call<T.RunList>('GET', '/projects/RSL/runs/1/items')).items
  await page.goto('/p/RSL/runs/1')
  await expect(page.getByText('First case step.')).toBeVisible()

  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route(`**/api/projects/RSL/runs/1/items/${items[3].id}`, async (route) => {
    await held
    await route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: 'This case is not in the run.' }) })
  })
  await runList(page).getByRole('button', { name: /Fourth case/ }).click()
  await expect(page.getByRole('heading', { level: 2, name: 'Fourth case' })).toBeVisible()
  await expect(page.getByLabel('Loading the case')).toBeVisible()
  await page.keyboard.press('p')
  release()
  await expect(page.getByRole('alert')).toContainText('The case did not load. This case is not in the run.')
  await expect(page.getByText('0 passed')).toBeVisible()
  await page.unroute(`**/api/projects/RSL/runs/1/items/${items[3].id}`)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('Fourth case step.')).toBeVisible()
})

test('an open run asks for its list every 10 seconds: nothing new sends no list, and the result of another tester shows', async ({ page }) => {
  await api.project('Run Refresh', 'RRE')
  for (const title of ['First case', 'Second case']) await api.newCase('RRE', title, [['Do it.', 'It works.']])
  await startRun('RRE')
  const items = (await api.call<T.RunList>('GET', '/projects/RRE/runs/1/items')).items
  await page.clock.install()
  await page.goto('/p/RRE/runs/1')
  await expect(rowsOf(page)).toHaveCount(2)
  await expect(page.getByText('Do it.')).toBeVisible()

  const refresh = async () => {
    const answer = page.waitForResponse((r) => r.url().endsWith('/runs/1/items'))
    await page.clock.fastForward(10_000)
    return (await answer).status()
  }
  expect(await refresh()).toBe(304)
  await expect(rowsOf(page)).toHaveText([/First case/, /Second case/])

  await api.call('PUT', `/projects/RRE/runs/1/results/${items[1].results[0].id}`, { status: 'failed', actual: '', step_marks: {} })
  expect(await refresh()).toBe(200)
  await expect(tab(page, 'Failed · 1')).toBeVisible()
  await expect(runList(page).getByTitle('Failed', { exact: true })).toBeVisible()

  // After that the new list is the one to compare with.
  expect(await refresh()).toBe(304)
  await expect(tab(page, 'Failed · 1')).toBeVisible()
})

test('when all folders are closed by hand, the button expands them', async ({ page }) => {
  await api.project('Run Expand', 'RXP')
  await api.newCase('RXP', 'Only case', [['Do it.', 'It works.']], { folder_id: await folder('RXP', 'Checkout') })
  await startRun('RXP')
  await page.goto('/p/RXP/runs/1')
  await runList(page).getByRole('button', { name: /^Checkout/ }).click()
  await runList(page).getByRole('button', { name: 'Expand all folders' }).click()
  await expect(rowsOf(page)).toHaveText([/^Checkout/, /^Only case/])
})

test('a click on a case in another folder closes the folder before it, and a search keeps the folders with a match open', async ({ page }) => {
  await api.project('Run One Folder', 'ROF')
  const first = await folder('ROF', 'First')
  const second = await folder('ROF', 'Second')
  for (let n = 1; n <= 30; n++) await api.newCase('ROF', `Alpha ${n}`, [['Do it.', 'It works.']], { folder_id: first })
  for (let n = 1; n <= 30; n++) await api.newCase('ROF', `Beta ${n}`, [['Do it.', 'It works.']], { folder_id: second })
  await startRun('ROF')
  await page.goto('/p/ROF/runs/1')
  await expect(openCase(page)).toHaveText('Alpha 1')

  // The second folder is opened by hand. A click on a case in it closes the first one, and the clicked row stays under the mouse.
  const list = runList(page)
  await list.getByRole('button', { name: /Alpha 1\b/ }).hover()
  await page.mouse.wheel(0, 5000)
  await list.getByRole('button', { name: /^Second/ }).click()
  await list.getByRole('button', { name: /Alpha 30/ }).hover()
  await page.mouse.wheel(0, 1000)
  const row = list.getByRole('button', { name: /Beta 15\b/ })
  await row.scrollIntoViewIfNeeded()
  const before = (await row.boundingBox())!.y
  await row.click()
  await expect(openCase(page)).toHaveText('Beta 15')
  await expect(list.getByRole('button', { name: /^Second/ })).toHaveAttribute('aria-expanded', 'true')
  await expect.poll(async () => Math.abs((await row.boundingBox())!.y - before)).toBeLessThan(3)
  await list.getByRole('button', { name: /Beta 15\b/ }).hover()
  await page.mouse.wheel(0, -9000)
  await expect(list.getByRole('button', { name: /^First/ })).toHaveAttribute('aria-expanded', 'false')

  // A search shows the matches of all folders, also after one of them opens.
  await list.getByRole('searchbox').fill(' 30')
  await expect(rowsOf(page)).toHaveText([/^First/, /^Alpha 30/, /^Second/, /^Beta 30/])
  await list.getByRole('button', { name: /Alpha 30/ }).click()
  await expect(openCase(page)).toHaveText('Alpha 30')
  await expect(rowsOf(page)).toHaveText([/^First/, /^Alpha 30/, /^Second/, /^Beta 30/])
  await list.getByRole('button', { name: 'Clear the search' }).click()
  await expect(list.getByRole('button', { name: /Alpha 30/ })).toBeInViewport()
  await expect(list.getByRole('button', { name: /^Second/ })).toHaveAttribute('aria-expanded', 'false')
})

// Two testers work on the same cases. The other one works through the API.
async function twoTesters(key: string) {
  await api.project('Two Testers', key)
  for (const title of ['First case', 'Second case'])
    await api.newCase(key, title, [['Open the cart.', 'It opens.'], ['Pay.', 'Paid.']], { preconditions: [{ text: 'The shop is open.', steps: [] }, { text: 'The card is saved.', steps: [] }] })
  await startRun(key)
  const items = (await api.call<T.RunList>('GET', `/projects/${key}/runs/1/items`)).items
  return {
    items,
    other: (n: number, body: Record<string, unknown>) => api.call('PUT', `/projects/${key}/runs/1/results/${items[n].results[0].id}`, body),
    stored: async (n: number) => {
      const r = (await api.call<T.RunItem>('GET', `/projects/${key}/runs/1/items/${items[n].id}`)).results[0]
      return { status: r.status, actual: r.actual, steps: r.step_marks, pres: r.pre_marks }
    },
  }
}

test('a result and a mark on a case with an old copy keep the note and the marks of another tester', async ({ page }) => {
  const { items, other, stored } = await twoTesters('TWA')
  // The second case loads ahead. Each later load of it waits, so the screen keeps the old copy.
  let loads = 0
  await page.route(`**/runs/1/items/${items[1].id}`, async (route) => {
    if (++loads === 1) await route.continue()
  })
  const ahead = page.waitForResponse((r) => r.url().endsWith(`/items/${items[1].id}`))
  await page.goto('/p/TWA/runs/1')
  await ahead
  await other(1, { status: 'failed', actual: 'Card declined.', step_marks: { '0': 'passed' }, pre_marks: { '0': 'met' } })

  await page.keyboard.press('j')
  await expect(openCase(page)).toHaveText('Second case')
  await expect(page.getByLabel('Actual result')).toHaveValue('')
  await page.keyboard.press('p')
  await expect.poll(() => stored(1)).toEqual({ status: 'passed', actual: 'Card declined.', steps: { '0': 'passed' }, pres: { '0': 'met' } })
  // The answer of the save has the newest note.
  await expect(page.getByLabel('Actual result')).toHaveValue('Card declined.')

  // A mark changes that mark only.
  await other(1, { actual: 'It fails with Visa.', step_marks: {}, pre_marks: {} })
  await page.getByRole('button', { name: 'Mark step 2 failed' }).click()
  await expect.poll(() => stored(1)).toEqual({ status: 'passed', actual: 'It fails with Visa.', steps: { '1': 'failed' }, pres: {} })
  await other(1, { actual: 'It fails with each card.', step_marks: {}, pre_marks: { '0': 'met' } })
  await page.getByRole('button', { name: 'Not met: The card is saved.', exact: true }).click()
  await expect.poll(() => stored(1)).toEqual({ status: 'passed', actual: 'It fails with each card.', steps: {}, pres: { '0': 'met', '1': 'not_met' } })
})

test('the "Actual result" box shows the note of another tester until the person types, and saves only typed text', async ({ page }) => {
  const { items, other, stored } = await twoTesters('TWB')
  const saves: string[] = []
  page.on('request', (r) => r.method() === 'PUT' && saves.push(r.postData() ?? ''))
  await page.clock.install()
  await page.goto('/p/TWB/runs/1')
  const note = page.getByLabel('Actual result')
  await expect(note).toHaveValue('')
  const refresh = async (n: number) => {
    const answer = page.waitForResponse((r) => r.url().endsWith(`/items/${items[n].id}`))
    await page.clock.fastForward(10_000)
    await answer
  }

  // The note comes with the refresh. A click in the box and out of it saves nothing.
  await other(0, { status: 'failed', actual: 'Card declined.' })
  await refresh(0)
  await expect(note).toHaveValue('Card declined.')
  await note.click()
  await note.blur()
  // Text that is typed and taken away again is no change.
  await note.fill('Card declined. And')
  await note.fill('Card declined.')
  await note.blur()

  // Typed text stays when the case refreshes, and it saves when the person leaves the box.
  await note.fill('Card declined with Visa.')
  expect(saves).toEqual([])
  await other(0, { actual: 'Other text.' })
  await refresh(0)
  await expect(note).toHaveValue('Card declined with Visa.')
  await note.blur()
  await expect.poll(() => stored(0)).toMatchObject({ status: 'failed', actual: 'Card declined with Visa.' })
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()
  expect(saves).toEqual([JSON.stringify({ actual: 'Card declined with Visa.' })])

  // After the save the box follows the stored note again, and a result does not send the old text.
  await other(0, { actual: 'Fixed in build 12.' })
  await refresh(0)
  await expect(note).toHaveValue('Fixed in build 12.')
  await page.keyboard.press('p')
  await expect(openCase(page)).toHaveText('Second case')
  expect(await stored(0)).toMatchObject({ status: 'passed', actual: 'Fixed in build 12.' })

  // The case that is loaded ahead stays fresh too: it opens with the newest result.
  await page.keyboard.press('k')
  await expect(openCase(page)).toHaveText('First case')
  await other(1, { status: 'failed', actual: 'The total is wrong.' })
  await refresh(1)
  await page.route('**/runs/1/items/*', () => {})
  await page.keyboard.press('j')
  await expect(openCase(page)).toHaveText('Second case')
  await expect(note).toHaveValue('The total is wrong.')
})
