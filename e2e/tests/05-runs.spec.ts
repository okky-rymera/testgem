import { expect, type Page } from '@playwright/test'

import { Api, mainMenu, pageAs, png, sendReport, type T, test } from './lib'

// Run types and manual runs: results, data rows, close and report, repeat.

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
})
test.afterAll(() => api.dispose())

/** The messages in the corner of the page ("Saved"). */
const toasts = (page: Page) => page.getByRole('region', { name: /^Notifications/ }).getByRole('listitem')

/** The list of cases on the left of a run. */
const runList = (page: Page) => page.getByRole('complementary', { name: 'Cases in this run' })
/** A result button of the open case: Pass, Fail, Blocked or Skip. */
const resultButton = (page: Page, name: 'Pass' | 'Fail' | 'Blocked' | 'Skip') => page.getByRole('button', { name: new RegExp(`^${name} [PFBS]$`) })
/** The heading of the case that is open in the run. */
const openCase = (page: Page) => page.getByRole('region').getByRole('heading', { level: 2 })

/** Starts a run with all given cases through the API. */
function startRun(key: string, numbers: number[], more: Record<string, unknown> = {}) {
  return api.call<T.Run>('POST', `/projects/${key}/runs`, {
    name: 'Run by hand',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: numbers,
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
    ...more,
  })
}

test('a project starts with two run types, and a lead can add, change and delete types', async ({ page }) => {
  await api.project('Run Types', 'RTY')
  await api.newCase('RTY', 'Pay with a saved card', [], { tags: ['smoke'] })
  await api.newCase('RTY', 'Refund an order', [], { tags: ['release'] })

  await page.goto('/p/RTY/settings')
  await expect(page.getByRole('row', { name: /^Smoke/ })).toContainText('Tagged smoke')
  await expect(page.getByRole('row', { name: /^Smoke/ })).toContainText('1 case today')
  await expect(page.getByRole('row', { name: /^Smoke/ })).toContainText('every case passes')
  await expect(page.getByRole('row', { name: /^Regression/ })).toContainText('98% or more of the cases pass, and no High-priority case fails')

  // Add a type.
  await page.getByRole('button', { name: 'Add run type' }).click()
  let dialog = page.getByRole('dialog', { name: 'Add run type' })
  await dialog.getByLabel('Name').fill('Release check')
  // With "tags" and no tag, the server refuses the type.
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('Add one tag or more.')
  await dialog.getByLabel('Which cases').click()
  await page.getByRole('option', { name: 'All test cases' }).click()
  await dialog.getByLabel('Pass rule').click()
  await page.getByRole('option', { name: 'At least a share of the cases pass' }).click()
  await dialog.getByLabel('Share that must pass (%)').fill('80')
  await dialog.getByRole('checkbox', { name: 'Also fails if any High-priority case fails' }).click()
  // The dialog says the rule in plain words before the save.
  await expect(dialog.getByText('A Release check run passes when 80% or more of the cases pass, and no High-priority case fails.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  const row = page.getByRole('row', { name: /^Release check/ })
  await expect(row).toContainText('All test cases')
  await expect(row).toContainText('2 cases today')
  await expect(row).toContainText('80% or more of the cases pass, and no High-priority case fails')

  // Change it. The "Saved" message in the corner can cover the button of the
  // row. While the mouse is on the message, it stays, so the click waits for it
  // to go first.
  await expect(toasts(page)).toHaveCount(0)
  await row.getByRole('button', { name: 'Edit' }).click()
  dialog = page.getByRole('dialog', { name: 'Edit Release check' })
  await dialog.getByLabel('Which cases').click()
  await page.getByRole('option', { name: 'Cases with these tags…' }).click()
  await dialog.getByLabel('Tags', { exact: true }).fill('release, hotfix')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(row).toContainText('Tagged release or hotfix')
  await expect(row).toContainText('1 case today')

  // Delete it.
  await expect(toasts(page)).toHaveCount(0)
  await row.getByRole('button', { name: 'Edit' }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('dialog', { name: 'Edit Release check' }).getByRole('button', { name: 'Delete' }).click()
  await expect(row).toBeHidden()
})

test('a tester runs a Smoke run, closes it, reads the report, and reruns the failed cases', async ({ page }) => {
  await api.project('Manual Run', 'RUN')
  await api.newCase(
    'RUN',
    'Pay with a saved card',
    [
      ['Open the cart and select Checkout.', 'The payment page shows.'],
      ['Select Pay now.', 'The order is confirmed.'],
    ],
    {
      tags: ['smoke'],
      priority: 'high',
      preconditions: [{ text: 'A customer with one saved card.', steps: [{ kind: 'inline', action: 'Add the test card.', expected: 'It shows.' }] }],
    },
  )
  await api.newCase('RUN', 'Pay with a gift card', [['Enter the gift card code.', 'The balance shows.']], { tags: ['smoke'] })
  await api.newCase('RUN', 'Refund an order', [['Select Refund.', 'The refund is made.']], { tags: ['smoke'] })
  await api.newCase('RUN', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    tags: ['smoke'],
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { card: 'Visa' } },
      { row_key: '', values: { card: 'Mastercard' } },
    ],
  })
  await api.newCase('RUN', 'Not a smoke case', [['Do it.', 'It works.']])

  // ---- Start the run ----
  await page.goto('/p/RUN/runs')
  await expect(page.getByRole('heading', { name: 'No active runs' })).toBeVisible()
  await page.getByRole('button', { name: 'Start a run' }).click()
  const dialog = page.getByRole('dialog', { name: 'New run' })
  // The first run type is chosen. It gives the cases with the tag "smoke".
  await expect(dialog.getByRole('radio', { name: /^Smoke/ })).toBeChecked()
  await expect(dialog.getByRole('radio', { name: /^Smoke/ })).toContainText('4 cases today')
  await expect(dialog.getByText('Every case tagged smoke. Pass rule: every case passes.')).toBeVisible()
  await expect(dialog.getByLabel('Run name')).toHaveValue(/^Smoke · /)
  await dialog.getByLabel('Run name').fill('Smoke for release 4.12')
  await dialog.getByLabel('Environment (optional)').fill('staging.acme.dev')
  await dialog.getByLabel('Build (optional)').fill('release/4.12')
  await dialog.getByRole('checkbox', { name: 'Maya Admin' }).click()
  await expect(dialog.getByText('All cases go to this tester.')).toBeVisible()
  await expect(dialog.getByText('4 cases', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Start run' }).click()

  await expect(page.getByText('Started RUN-1')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/RUN\/runs\/1$/)
  await expect(page.getByRole('heading', { name: 'Smoke for release 4.12' })).toBeVisible()
  await expect(page.getByText('In progress')).toBeVisible()
  await expect(page.getByText(/staging\.acme\.dev · release\/4\.12 · started .* by Maya Admin/)).toBeVisible()
  await expect(page.getByText('4 to do')).toBeVisible()
  // The cases are assigned to this member, so the run opens on the cases of this member.
  await expect(runList(page).getByRole('switch', { name: 'Only my cases' })).toBeChecked()
  await expect(page.getByRole('tab', { name: 'All · 4' })).toHaveAttribute('aria-selected', 'true')
  await expect(runList(page).getByRole('button', { name: /Not a smoke case/ })).toBeHidden()

  // ---- Case 1: pass, with a mark on a step ----
  await expect(openCase(page)).toHaveText('Pay with a saved card')
  await expect(page.getByText('RUN-TC1 · version 1 · High priority')).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Cases of this run' })).toContainText('1 of 4')
  // The tester marks each precondition. One that is not met offers "Mark … blocked".
  const pre = page.getByRole('region', { name: 'Preconditions' })
  await expect(pre.getByText('0 of 1 met')).toBeVisible()
  await pre.getByRole('button', { name: 'Show 1 setup step' }).click()
  await expect(pre.getByText('Add the test card.')).toBeVisible()
  await pre.getByRole('button', { name: 'Not met: A customer with one saved card.', exact: true }).click()
  await expect(page.getByText('“A customer with one saved card.” is not met, so this case cannot run as written.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Mark this case blocked' })).toBeVisible()
  await pre.getByRole('button', { name: 'Met: A customer with one saved card.', exact: true }).click()
  await expect(pre.getByText('1 of 1 met')).toBeVisible()
  await expect(pre.getByRole('button', { name: 'Met: A customer with one saved card.', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('Expected: The payment page shows.')).toBeVisible()
  await page.getByRole('button', { name: 'Mark step 1 passed' }).click()
  await expect(page.getByRole('button', { name: 'Mark step 1 passed' })).toHaveAttribute('aria-pressed', 'true')
  await resultButton(page, 'Pass').click()
  // The result is saved and the next case opens.
  await expect(openCase(page)).toHaveText('Pay with a gift card')
  await expect(page.getByText('1 passed')).toBeVisible()
  await expect(page.getByText('3 to do')).toBeVisible()

  // ---- Case 2: fail, with a note ----
  await page.getByLabel('Actual result').fill('The page shows "Code not valid".')
  await resultButton(page, 'Fail').click()
  await expect(openCase(page)).toHaveText('Refund an order')
  await expect(page.getByText('1 failed')).toBeVisible()

  // ---- Case 3: skip, with the keyboard ----
  await page.keyboard.press('s')
  await expect(page.getByText('1 skipped')).toBeVisible()

  // ---- Case 4: one result for each data row ----
  await expect(openCase(page)).toHaveText('Pay with a card')
  const rows = page.getByRole('tablist', { name: 'Data rows' })
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toContainText('Visa')
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toHaveAttribute('aria-selected', 'true')
  // The step shows the value of the row in place of {card}.
  await expect(page.getByText('Pay with Visa.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Result · row 1 of 2' })).toBeVisible()
  await resultButton(page, 'Pass').click()
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('Pay with Mastercard.')).toBeVisible()
  await resultButton(page, 'Fail').click()
  // The result of the case is its worst row.
  await expect(page.getByText('2 failed')).toBeVisible()
  await expect(page.getByText('0 to do')).toBeVisible()
  await expect(page.getByRole('tab', { name: 'Failed · 2' })).toBeVisible()

  // The note of case 2 was saved with its result.
  await runList(page).getByRole('button', { name: /Pay with a gift card/ }).click()
  await expect(page.getByLabel('Actual result')).toHaveValue('The page shows "Code not valid".')
  await expect(resultButton(page, 'Fail')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText(/By Maya Admin,/)).toBeVisible()

  // ---- Close the run ----
  await page.getByRole('button', { name: 'Close run & report' }).click()
  const confirm = page.getByRole('alertdialog', { name: 'Close RUN-1?' })
  await expect(confirm).toContainText('testgem judges the run by its pass rule: every case passes.')
  await confirm.getByRole('button', { name: 'Close run' }).click()

  await expect(page.getByTitle('The pass rule of the run is not met')).toHaveText('Failed')
  // 1 of the 3 cases that count passed. The skipped case does not count.
  await expect(page.getByText('The pass rule is not met. 33.3% passed.')).toBeVisible()
  await expect(page.getByText(/Smoke run passes when every case passes\./)).toBeVisible()
  // A closed run cannot get results.
  await expect(resultButton(page, 'Pass')).toBeHidden()
  await expect(page.getByLabel('Actual result')).toBeDisabled()

  // ---- The report ----
  const report = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Failures, grouped by cause' }) })
  await expect(report).toContainText('No cause yet')
  await expect(report).toContainText('2 failures')
  await expect(report.getByRole('button', { name: /RUN-TC4 Pay with a card · row 2/ })).toBeVisible()

  // A person sets the cause of a failure. "Environment" does not count against the rule.
  await report.getByRole('button', { name: /RUN-TC2 Pay with a gift card/ }).click()
  await expect(openCase(page)).toHaveText('Pay with a gift card')
  await page.getByLabel('Cause of the failure').click()
  await page.getByRole('option', { name: 'Environment' }).click()
  await expect(page.getByText('This failure does not count against the pass rule.')).toBeVisible()
  await expect(report).toContainText('Environment')
  await expect(report).toContainText('does not count against the pass rule')

  // ---- The runs list ----
  await page.goto('/p/RUN/runs')
  await expect(page.getByRole('heading', { name: 'No active runs' })).toBeVisible()
  await page.getByRole('tab', { name: 'Completed' }).click()
  const listed = page.getByRole('link', { name: /Smoke for release 4\.12/ })
  await expect(listed).toContainText('RUN-1 · release/4.12')
  await expect(listed.getByTitle('The pass rule of the run is not met')).toHaveText('Failed')
  await expect(listed).toContainText('33.3% passed · 2 failed')
  await expect(listed).toContainText('staging.acme.dev')
  await expect(listed.getByRole('img', { name: '1 passed, 2 failed, 1 skipped' })).toBeVisible()
  await listed.click()

  // ---- Rerun the failed cases ----
  await page.getByRole('button', { name: 'Rerun 2 failed' }).click()
  await expect(page).toHaveURL(/\/p\/RUN\/runs\/2$/)
  await expect(page.getByRole('heading', { name: 'Smoke for release 4.12 (failed again)' })).toBeVisible()
  await expect(page.getByRole('tab', { name: 'All · 2' })).toBeVisible()
  await expect(openCase(page)).toHaveText('Pay with a gift card')
  // The result of the run before shows next to the case.
  const before = page.locator('div').filter({ has: page.getByRole('heading', { name: 'In previous runs' }) }).last()
  await expect(before.getByRole('link', { name: 'RUN-1' })).toBeVisible()
  await expect(before).toContainText('Failed')
  await resultButton(page, 'Pass').click()
  await expect(openCase(page)).toHaveText('Pay with a card')
  await resultButton(page, 'Pass').click()
  await resultButton(page, 'Pass').click()
  await expect(page.getByText('2 passed')).toBeVisible()
  await page.getByRole('button', { name: 'Close run & report' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  await expect(page.getByText('The pass rule is met. 100% passed.')).toBeVisible()
  await expect(page.getByTitle('The pass rule of the run is met')).toHaveText('Passed')

  // ---- Reopen ----
  await page.getByRole('button', { name: 'Reopen run' }).click()
  await expect(page.getByText('In progress')).toBeVisible()
  await expect(resultButton(page, 'Pass')).toBeVisible()

  // ---- The case list and the overview show the results ----
  await page.goto('/p/RUN/cases')
  await expect(page.getByRole('link', { name: /^RUN-TC2\b/ }).getByRole('img')).toHaveAccessibleName('Last 2 runs, oldest first: Failed, Passed')
  await expect(page.getByRole('link', { name: /^RUN-TC1\b/ }).getByRole('img')).toHaveAccessibleName('Last 1 runs, oldest first: Passed')
  await expect(page.getByRole('link', { name: /^RUN-TC5\b/ })).toContainText('Not run yet')

  await page.goto('/p/RUN')
  await expect(page.getByRole('heading', { name: 'Latest run of each type' })).toBeVisible()
  await expect(page.getByRole('link', { name: /RUN-2/ }).first()).toBeVisible()
  await expect(page.getByRole('heading', { name: /Pass rate, last 1 closed runs/ })).toBeVisible()
})

test('a result can be cleared, and the keyboard moves between cases and rows', async ({ page }) => {
  await api.project('Run Keys', 'KEYS')
  await api.newCase('KEYS', 'First case', [['Do it.', 'It works.']])
  await api.newCase('KEYS', 'Second case', [['Do {thing}.', 'It works.']], {
    params: [{ key: 'thing', type: 'text', options: [] }],
    rows: [
      { row_key: '', values: { thing: 'one' } },
      { row_key: '', values: { thing: 'two' } },
      { row_key: '', values: { thing: 'three' } },
    ],
  })
  await startRun('KEYS', [1, 2])

  await page.goto('/p/KEYS/runs/1')
  await expect(openCase(page)).toHaveText('First case')
  await page.keyboard.press('b')
  await expect(page.getByText('1 blocked')).toBeVisible()
  await expect(openCase(page)).toHaveText('Second case')

  // K goes to the case before, J to the next one.
  await page.keyboard.press('k')
  await expect(openCase(page)).toHaveText('First case')
  await expect(resultButton(page, 'Blocked')).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Clear this result' }).click()
  await expect(page.getByText('0 blocked')).toBeVisible()
  await expect(page.getByText('2 to do')).toBeVisible()
  await page.keyboard.press('j')
  await expect(openCase(page)).toHaveText('Second case')

  // ] and [ move between the data rows.
  const rows = page.getByRole('tablist', { name: 'Data rows' })
  await page.keyboard.press(']')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('[')
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toHaveAttribute('aria-selected', 'true')

  // One row fails, then one button passes all rows that have no result.
  await page.keyboard.press('f')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: 'Pass all remaining rows' }).click()
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toContainText('Failed')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toContainText('Passed')
  await expect(rows.getByRole('tab', { name: /Row 3/ })).toContainText('Passed')
  await expect(page.getByText('1 failed')).toBeVisible()

  // A key that is typed in the note field is text, not a result.
  await page.getByLabel(/Actual result/).fill('pass')
  await expect(page.getByText('1 failed')).toBeVisible()
})

test('an open run keeps the case as it was when the run started', async ({ page }) => {
  await api.project('Run Copy', 'RCP')
  const first = await api.newCase('RCP', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await startRun('RCP', [1])
  await api.call('PUT', '/projects/RCP/cases/1', {
    base_version: first.version,
    title: 'Pay with a saved card (new)',
    preconditions: [],
    priority: 'medium',
    owner_id: null,
    tags: [],
    steps: [{ kind: 'inline', action: 'Select the new Pay button.', expected: 'The order is confirmed.' }],
    params: [],
    rows: [],
  })

  await page.goto('/p/RCP/runs/1')
  await expect(openCase(page)).toHaveText('Pay with a saved card')
  await expect(page.getByText('Select Pay now.')).toBeVisible()
  await expect(page.getByText(/RCP-TC1 · version 1 ·/)).toBeVisible()

  // A new run gets the new version.
  await startRun('RCP', [1])
  await page.goto('/p/RCP/runs/2')
  await expect(openCase(page)).toHaveText('Pay with a saved card (new)')
  await expect(page.getByText('Select the new Pay button.')).toBeVisible()
  await expect(page.getByText(/RCP-TC1 · version 2 ·/)).toBeVisible()
})

test('a run shows a value of a data row as plain step text with its new lines', async ({ page }) => {
  await api.project('Run Lines', 'RLN')
  await api.call('POST', '/projects/RLN/definitions', { name: 'Home', text: 'The home of the tester.' })
  await api.newCase('RLN', 'Ship to an address', [['Enter {address} for {zone}.', 'The address shows.']], {
    params: [
      { key: 'address', type: 'text', options: [] },
      { key: 'zone', type: 'text', options: [] },
    ],
    rows: [
      { row_key: '', values: { address: 'Line one\nLine two [[Home]]', zone: '' } },
      { row_key: '', values: { address: 'Other', zone: 'North' } },
    ],
  })
  await startRun('RLN', [1])

  await page.goto('/p/RLN/runs/1')
  await expect(openCase(page)).toHaveText('Ship to an address')
  const step = page.getByRole('group', { name: 'Step 1' })
  const value = step.getByText('Line one').first()
  await expect(value).toHaveJSProperty('innerText', 'Line one\nLine two Home')
  // A value is plain text like the rest of the step, so that it is not taken for a definition.
  const style = await value.evaluate((el) => {
    const own = getComputedStyle(el)
    const around = getComputedStyle(el.parentElement!)
    return { weight: own.fontWeight, background: own.backgroundColor, color: own.color, aroundColor: around.color }
  })
  expect(style.weight).toBe('400')
  expect(style.background).toBe('rgba(0, 0, 0, 0)')
  expect(style.color).toBe(style.aroundColor)
  // A [[name]] in a value is still a link to its definition, and a {name} with no value keeps its warning.
  await expect(value.getByRole('button', { name: 'Home: open the definition' })).toBeVisible()
  await expect(step.getByTitle('This row has no value for this name.')).toHaveText('{zone}')
  // The row tab keeps the lines of its summary.
  const tab = page.getByRole('tablist', { name: 'Data rows' }).getByRole('tab', { name: /Row 1/ })
  await expect(tab.getByText('Line one')).toHaveJSProperty('innerText', 'Line one\nLine two Home')
})

test('a run with cases picked by hand is split between two testers', async ({ page }) => {
  await api.project('Run Pick', 'PICK')
  for (const title of ['Alpha case', 'Beta case', 'Gamma case', 'Delta case']) await api.newCase('PICK', title, [['Do it.', 'It works.']])
  await api.member('Tom Tester', 'tom@example.test', 'tester', 'tester pass 1')

  await page.goto('/p/PICK/runs')
  await page.getByRole('button', { name: 'New run' }).click()
  const dialog = page.getByRole('dialog', { name: 'New run' })
  await dialog.getByRole('radio', { name: /Choose the cases/ }).click()
  // No case is picked, so the run cannot start.
  await expect(dialog.getByRole('button', { name: 'Start run' })).toBeDisabled()
  await dialog.getByLabel('Search cases').fill('gamma')
  await expect(dialog.getByRole('checkbox', { name: /Alpha case/ })).toBeHidden()
  await dialog.getByRole('checkbox', { name: /PICK-TC3 Gamma case/ }).click()
  await dialog.getByLabel('Search cases').fill('')
  await dialog.getByRole('checkbox', { name: /PICK-TC1 Alpha case/ }).click()
  await dialog.getByRole('checkbox', { name: /PICK-TC2 Beta case/ }).click()
  await expect(dialog.getByText('3 cases', { exact: true })).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Maya Admin' }).click()
  await dialog.getByRole('checkbox', { name: 'Tom Tester' }).click()
  await expect(dialog.getByText('The cases are split between these 2 testers, in turn.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Start run' }).click()

  await expect(page).toHaveURL(/\/p\/PICK\/runs\/1$/)
  // Each tester got a part of the cases. The run opens on the ones of this member.
  const onlyMine = runList(page).getByRole('switch', { name: 'Only my cases' })
  await expect(onlyMine).toBeChecked()
  const mine = Number((await page.getByRole('tab', { name: /^All · / }).innerText()).split('· ')[1])
  expect([1, 2]).toContain(mine)
  await onlyMine.click()
  await expect(page.getByRole('tab', { name: 'All · 3' })).toBeVisible()
  await expect(runList(page).getByRole('button', { name: /Tom Tester/ })).toHaveCount(3 - mine)
  await expect(runList(page).getByRole('button', { name: /Delta case/ })).toBeHidden()

  // A person gives a case to another tester.
  await runList(page).getByRole('button', { name: /Maya Admin/ }).first().click()
  await page.getByLabel('Tester').click()
  await page.getByRole('option', { name: 'Tom Tester' }).click()
  await expect(runList(page).getByRole('button', { name: /Tom Tester/ })).toHaveCount(3 - mine + 1)
  await expect(page.getByRole('combobox', { name: 'Tester' })).toHaveText('Tom Tester')
  await onlyMine.click()
  await expect(page.getByRole('tab', { name: `All · ${mine - 1}` })).toBeVisible()
})

test('a previous run can be repeated with all its cases, and the runs list can be searched', async ({ page }) => {
  await api.project('Run Repeat', 'REP')
  await api.newCase('REP', 'Alpha case', [['Do it.', 'It works.']])
  await api.newCase('REP', 'Beta case', [['Do it.', 'It works.']])
  const run = await startRun('REP', [1, 2], { name: 'First round', environment: 'staging' })
  const ids = run.items.map((i) => i.results[0].id)
  await api.call('PUT', `/projects/REP/runs/1/results/${ids[0]}`, { status: 'passed', actual: '', step_marks: {} })
  await api.call('PUT', `/projects/REP/runs/1/results/${ids[1]}`, { status: 'failed', actual: '', step_marks: {} })
  await api.call('POST', '/projects/REP/runs/1/close')

  await page.goto('/p/REP/runs')
  await page.getByRole('button', { name: 'Start a run' }).click()
  const dialog = page.getByRole('dialog', { name: 'New run' })
  await dialog.getByRole('radio', { name: /Repeat a previous run/ }).click()
  await expect(dialog.getByLabel('Run to repeat')).toHaveText('RUN-1 · First round · 2 cases')
  // "Only failed" is the first choice.
  await expect(dialog.getByRole('radio', { name: /Only failed and blocked cases/ })).toBeChecked()
  await expect(dialog.getByText('1 case', { exact: true })).toBeVisible()
  await dialog.getByRole('radio', { name: /All cases/ }).click()
  // The number of cases next to the "Start run" button.
  await expect(dialog.getByText('2 cases', { exact: true }).last()).toBeVisible()
  await expect(dialog.getByLabel('Run name')).toHaveValue('First round (again)')
  await dialog.getByRole('button', { name: 'Start run' }).click()
  await expect(page).toHaveURL(/\/p\/REP\/runs\/2$/)
  await expect(page.getByRole('tab', { name: 'All · 2' })).toBeVisible()

  // The runs list: tabs and search.
  await page.goto('/p/REP/runs')
  await expect(page.getByRole('link', { name: /First round \(again\)/ })).toContainText('0 of 2 done')
  await expect(page.getByRole('link', { name: /First round RUN-1/ })).toBeHidden()
  await page.getByRole('tab', { name: 'All', exact: true }).click()
  await expect(page.getByRole('link', { name: /RUN-1/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /RUN-2/ })).toBeVisible()
  await page.getByLabel('Search runs').fill('staging')
  await expect(page.getByRole('link', { name: /RUN-1/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /RUN-2/ })).toBeHidden()
  await page.getByLabel('Search runs').fill('no such run')
  await expect(page.getByText('No runs match the search and the filters.')).toBeVisible()
})

test('a run with a share rule passes when enough cases pass, and fails on a High-priority failure', async ({ page }) => {
  await api.project('Run Rules', 'RULE')
  await api.newCase('RULE', 'Alpha case', [], { priority: 'low' })
  await api.newCase('RULE', 'Beta case', [], { priority: 'high' })
  const type = await api.call<T.RunType>('POST', '/projects/RULE/run-types', {
    name: 'Half',
    scope_kind: 'all',
    scope_tags: [],
    scope_folder_ids: [],
    pass_rule: 'min_share',
    pass_share: 50,
    fail_on_high: true,
  })
  const run = await startRun('RULE', [], { run_type_id: type.id, name: 'Half run' })
  const result = (n: number) => run.items.find((i) => i.case_number === n)!.results[0].id
  await api.call('PUT', `/projects/RULE/runs/1/results/${result(1)}`, { status: 'failed', actual: '', step_marks: {} })
  await api.call('PUT', `/projects/RULE/runs/1/results/${result(2)}`, { status: 'passed', actual: '', step_marks: {} })

  await page.goto('/p/RULE/runs/1')
  await page.getByRole('button', { name: 'Close run & report' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  // 1 of 2 passed, and the failed case is not High.
  await expect(page.getByText('The pass rule is met. 50% passed.')).toBeVisible()
  await expect(page.getByText(/Half run passes when 50% or more of the cases pass, and no High-priority case fails\./)).toBeVisible()

  // Now the High case fails and the Low case passes. The share is the same, but the rule is not met.
  await page.getByRole('button', { name: 'Reopen run' }).click()
  await page.getByRole('tab', { name: /^All · / }).click()
  await runList(page).getByRole('button', { name: /Beta case/ }).click()
  await resultButton(page, 'Fail').click()
  await runList(page).getByRole('button', { name: /Alpha case/ }).click()
  await resultButton(page, 'Pass').click()
  await expect(page.getByText('1 passed')).toBeVisible()
  await page.getByRole('button', { name: 'Close run & report' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  await expect(page.getByText('The pass rule is not met. 50% passed.')).toBeVisible()
})

test('a run type for folders with the rule "no new failures" compares a run with the run before', async ({ page }) => {
  await api.project('Run Folders', 'RNF')
  const folder = await api.call<{ id: number }>('POST', '/projects/RNF/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  await api.newCase('RNF', 'Alpha case', [], { folder_id: folder.id })
  await api.newCase('RNF', 'Beta case', [], { folder_id: folder.id })
  await api.newCase('RNF', 'A case in no folder')

  // ---- The run type ----
  await page.goto('/p/RNF/settings')
  await page.getByRole('button', { name: 'Add run type' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add run type' })
  await dialog.getByLabel('Name').fill('Checkout check')
  await dialog.getByLabel('Which cases').click()
  await page.getByRole('option', { name: 'Cases in these folders…' }).click()
  // With no folder chosen, the server refuses the type.
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText('Choose one folder or more.')).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Checkout' }).click()
  await dialog.getByLabel('Pass rule').click()
  await page.getByRole('option', { name: 'No new failures compared with the last run of this type' }).click()
  await dialog.getByRole('button', { name: 'Save' }).click()
  const row = page.getByRole('row', { name: /^Checkout check/ })
  await expect(row).toContainText('In 1 folder')
  await expect(row).toContainText('2 cases today')
  await expect(row).toContainText('no case fails that passed in the last run of this type')

  /** Starts a run of the type in the screen, records the 2 results, closes it. */
  async function run(alpha: 'Pass' | 'Fail', beta: 'Pass' | 'Fail') {
    await page.goto('/p/RNF/runs')
    await page.getByRole('button', { name: /New run|Start a run/ }).first().click()
    const start = page.getByRole('dialog', { name: 'New run' })
    await start.getByRole('radio', { name: /^Checkout check/ }).click()
    await expect(start.getByText('Every case in the folders of this run type.')).toBeVisible()
    await start.getByRole('button', { name: 'Start run' }).click()
    await expect(page.getByRole('tab', { name: 'All · 2' })).toBeVisible()
    await runList(page).getByRole('button', { name: /Alpha case/ }).click()
    await resultButton(page, alpha).click()
    await expect(openCase(page)).toHaveText('Beta case')
    await resultButton(page, beta).click()
    await expect(page.getByText('0 to do')).toBeVisible()
    await page.getByRole('button', { name: 'Close run & report' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  }

  // Run 1: Beta fails. Run 2: Beta fails again. That is no new failure, so the rule is met.
  await run('Pass', 'Fail')
  await expect(page.getByText(/The pass rule is (met|not met)\. 50% passed\./)).toBeVisible()
  await run('Pass', 'Fail')
  await expect(page.getByText('The pass rule is met. 50% passed.')).toBeVisible()
  await expect(page.getByText(/Checkout check run passes when no case fails that passed in the last run of this type\./)).toBeVisible()
  // Run 3: Alpha passed in run 2 and fails now. That is a new failure.
  await run('Fail', 'Pass')
  await expect(page.getByText('The pass rule is not met. 50% passed.')).toBeVisible()
})

test('a run writes the shared steps out, and an open run keeps the shared step as it was', async ({ page }) => {
  await api.project('Run Shared', 'RSH')
  const shared = await api.call<T.SharedStep>('POST', '/projects/RSH/shared-steps', {
    title: 'Sign in',
    owner_id: null,
    folder_id: null,
    steps: [{ action: 'Sign in as {user}.', expected: 'The home page shows.' }],
    params: [{ key: 'user', type: 'text', options: [], default: 'a customer' }],
  })
  await api.newCase('RSH', 'Pay with a saved card', [], {
    steps: [
      { kind: 'shared', shared_number: shared.number },
      { kind: 'inline', action: 'Select Pay now.', expected: 'The order is confirmed.' },
    ],
  })
  await startRun('RSH', [1])

  await page.goto('/p/RSH/runs/1')
  // The steps of the shared step are in the run, with the default value in place of {user}.
  await expect(page.getByText('Shared step: Sign in')).toBeVisible()
  await expect(page.getByText('Sign in as a customer.')).toBeVisible()
  await expect(page.getByText('Select Pay now.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Mark step 2 passed' })).toBeVisible()

  // The shared step changes while the run is open.
  await api.call('PUT', `/projects/RSH/shared-steps/${shared.number}`, {
    base_version: shared.version,
    title: 'Sign in',
    owner_id: null,
    steps: [{ action: 'Sign in with a passkey as {user}.', expected: 'The home page shows.' }],
    params: [{ key: 'user', type: 'text', options: [], default: 'a customer' }],
  })
  await page.reload()
  await expect(page.getByText('Sign in as a customer.')).toBeVisible()
  await expect(page.getByText('Sign in with a passkey as a customer.')).toBeHidden()

  // A new run gets the new steps.
  await startRun('RSH', [1])
  await page.goto('/p/RSH/runs/2')
  await expect(page.getByText('Sign in with a passkey as a customer.')).toBeVisible()
})

test('a tester attaches a screenshot to a result, and a file that a browser can run is refused', async ({ page }) => {
  await api.project('Run Files', 'FILE')
  await api.newCase('FILE', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await startRun('FILE', [1])

  // The smallest PNG image: 1 pixel.
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')

  await page.goto('/p/FILE/runs/1')
  await page.getByLabel('Attach screenshot or video').setInputFiles({ name: 'checkout.png', mimeType: 'image/png', buffer: png })
  await expect(page.getByRole('heading', { name: 'Screenshots and files · 1' })).toBeVisible()
  const image = page.getByRole('img', { name: 'checkout.png' })
  await expect(image).toBeVisible()
  // The image loads from the server.
  await expect.poll(() => image.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(1)

  // An HTML file is refused.
  await page.getByLabel('Attach screenshot or video').setInputFiles({ name: 'page.html', mimeType: 'text/html', buffer: Buffer.from('<script>alert(1)</script>') })
  await expect(page.getByText('testgem takes images (PNG, JPEG, GIF, WebP), videos (MP4, WebM, MOV), text files and ZIP files.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Screenshots and files · 1' })).toBeVisible()

  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Delete the file checkout.png' }).click()
  await expect(image).toBeHidden()
  await expect(page.getByRole('heading', { name: 'Screenshots and files', exact: true })).toBeVisible()
})

test('a tester adds screenshots to a step of a run, next to the expected screenshot of the case', async ({ page }) => {
  await api.project('Run Step Shots', 'RSS')
  const expected = await api.stepImage('RSS', 'confirmed.png', png)
  await api.newCase('RSS', 'Pay with a saved card', [], {
    steps: [
      { kind: 'inline', action: 'Open the cart.', expected: 'The cart shows 2 items.' },
      { kind: 'inline', action: 'Select Pay now.', expected: 'The order is confirmed.', image: expected },
    ],
  })
  await startRun('RSS', [1])

  await page.goto('/p/RSS/runs/1')
  const step1 = page.getByRole('group', { name: 'Step 1' })
  const step2 = page.getByRole('group', { name: 'Step 2' })
  // The expected screenshot of the case shows as an icon on the step that has one.
  await expect(step2.getByRole('button', { name: 'Open the expected screenshot of step 2' })).toBeVisible()
  await expect(step1.getByRole('button', { name: /expected screenshot/ })).toBeHidden()

  // Two screenshots at one time.
  const chooser = page.waitForEvent('filechooser')
  await step2.getByRole('button', { name: 'Add screenshots of what you saw at step 2' }).click()
  await (
    await chooser
  ).setFiles([
    { name: 'paid-1.png', mimeType: 'image/png', buffer: png },
    { name: 'paid-2.png', mimeType: 'image/png', buffer: png },
  ])
  await expect(step2).toContainText('Actual · 2')
  // With screenshots, the add button moves to a box after them.
  await expect(step2.getByRole('button', { name: 'Add screenshots of what you saw at step 2' })).toBeHidden()
  await expect(step2.getByRole('button', { name: 'Add more screenshots to step 2' })).toBeVisible()
  // A step screenshot is not a file of the result.
  await expect(page.getByRole('heading', { name: 'Screenshots and files', exact: true })).toBeVisible()

  // The viewer shows the expected screenshot next to the one of the tester, and pages through them.
  await step2.getByRole('button', { name: 'Open the screenshot 2 of step 2 at full size' }).click()
  const viewer = page.getByRole('dialog', { name: 'Step 2' })
  await expect(viewer.getByRole('img', { name: 'Expected: confirmed.png' })).toBeVisible()
  // The two uploads ran at the same time, so either file can be the second one.
  const actual = viewer.getByRole('img', { name: /^Actual: paid-[12]\.png$/ })
  await expect(actual).toBeVisible()
  await expect(viewer).toContainText('Actual 2 of 2 · Maya Admin')
  const second = (await actual.getAttribute('alt'))!
  await viewer.getByRole('button', { name: 'Previous screenshot' }).click()
  await expect(viewer).toContainText('Actual 1 of 2')
  await expect(actual).not.toHaveAttribute('alt', second)
  await page.keyboard.press('ArrowRight')
  await expect(viewer).toContainText('Actual 2 of 2')
  await expect(actual).toHaveAttribute('alt', second)
  // Remove in the full-size view asks first. A "no" keeps the screenshot.
  page.once('dialog', (d) => {
    expect(d.message()).toBe(`Remove the screenshot ${second.replace('Actual: ', '')}?`)
    void d.dismiss()
  })
  await viewer.getByRole('button', { name: 'Remove this screenshot' }).click()
  await expect(viewer).toContainText('Actual 2 of 2')
  await page.keyboard.press('Escape')

  // A screenshot stays after a reload, and a tester removes one.
  await page.reload()
  await expect(step2).toContainText('Actual · 2')
  page.once('dialog', (d) => d.accept())
  await step2.getByRole('button', { name: 'Remove the screenshot 1 of step 2' }).click()
  await expect(step2).toContainText('Actual · 1')

  // A file that is not a picture is refused on the row of the step.
  const chooser2 = page.waitForEvent('filechooser')
  await step1.getByRole('button', { name: 'Add screenshots of what you saw at step 1' }).click()
  await (await chooser2).setFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('not a picture') })
  await expect(step1.getByRole('alert')).toContainText('PNG, JPEG, GIF or WebP')
})

test('a viewer reads a run but cannot record results', async ({ browser }) => {
  await api.project('Run Viewer', 'RVW')
  await api.newCase('RVW', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await startRun('RVW', [1])
  await api.member('Rita Viewer', 'rita@example.test', 'viewer', 'viewer pass 1')

  const page = await pageAs(browser, 'rita@example.test', 'viewer pass 1')
  await page.goto('/p/RVW/runs/1')
  await expect(openCase(page)).toHaveText('Pay with a saved card')
  await expect(resultButton(page, 'Pass')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Close run & report' })).toBeHidden()
  await expect(page.getByLabel('Actual result')).toBeDisabled()
  // A key does not record a result.
  await page.keyboard.press('p')
  await expect(page.getByText('1 to do')).toBeVisible()
  await page.goto('/p/RVW/runs')
  await expect(page.getByRole('button', { name: 'New run' })).toBeHidden()
  await page.context().close()
})

test('a run takes its environment from the list of the project and its rows from a data set, and steps pass with the number keys', async ({ page }) => {
  await api.project('Run Extras', 'REX')
  await api.newCase('REX', 'Pay with a card', [['Open the cart.', 'The cart shows.'], ['Pay with {card}.', 'The order is confirmed.']], {
    tags: ['smoke'],
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [{ row_key: '', values: { card: 'Own card' } }],
  })
  await api.call('POST', '/projects/REX/data-sets', {
    name: 'Staging cards',
    params: [{ key: 'card', type: 'text', options: [] }],
    rows: [{ row_key: '', values: { card: 'Test Visa' } }, { row_key: '', values: { card: 'Test Amex' } }],
  })

  // A lead or an admin gives the project its environments.
  await page.goto('/p/REX/settings')
  await page.getByLabel('Environments (optional)').fill('staging, production')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByLabel('Environments (optional)')).toHaveValue('staging, production')

  await page.goto('/p/REX/runs')
  await page.getByRole('button', { name: 'Start a run' }).click()
  const dialog = page.getByRole('dialog', { name: 'New run' })
  await dialog.getByLabel('Run name').fill('With staging data')
  await dialog.getByRole('combobox', { name: 'Environment' }).click()
  await page.getByRole('option', { name: 'staging' }).click()
  await dialog.getByLabel('Test data for this run').click()
  await page.getByRole('option', { name: 'Data set: Staging cards (2 rows)' }).click()
  await dialog.getByRole('button', { name: 'Start run' }).click()

  await expect(page).toHaveURL(/\/p\/REX\/runs\/1$/)
  await expect(page.getByText('staging · Data: Staging cards (for this run)')).toBeVisible()
  // The case runs with the two rows of the data set, not with its own row.
  const rows = page.getByRole('tablist', { name: 'Data rows' })
  await expect(rows.getByRole('tab', { name: /Row 1/ })).toContainText('Test Visa')
  await expect(rows.getByRole('tab', { name: /Row 2/ })).toContainText('Test Amex')

  // 2 marks step 2 as passed. 2 again removes the mark.
  const step2 = page.getByRole('button', { name: 'Mark step 2 passed' })
  await expect(step2).toHaveAttribute('aria-pressed', 'false')
  await page.keyboard.press('2')
  await expect(step2).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: 'Mark step 1 passed' })).toHaveAttribute('aria-pressed', 'false')
  await page.keyboard.press('2')
  await expect(step2).toHaveAttribute('aria-pressed', 'false')
  // The case has 2 steps: 9 does nothing.
  await page.keyboard.press('9')
  await expect(page.getByText('previous and next data row')).toBeVisible()

  // The runs list has a filter for the environment. "Other" takes a name that is not in the list.
  await page.goto('/p/REX/runs')
  await page.getByRole('button', { name: 'New run' }).click()
  await dialog.getByLabel('Run name').fill('On a preview')
  await dialog.getByRole('combobox', { name: 'Environment' }).click()
  await page.getByRole('option', { name: 'Other…' }).click()
  await dialog.getByLabel('Other environment').fill('preview-42')
  await dialog.getByRole('button', { name: 'Start run' }).click()
  await expect(page).toHaveURL(/\/p\/REX\/runs\/2$/)
  await expect(page.getByText(/^preview-42 · started/)).toBeVisible()
  await page.goto('/p/REX/runs')
  await page.getByRole('combobox', { name: 'Environment' }).click()
  await page.getByRole('option', { name: 'staging' }).click()
  await expect(page.getByRole('link', { name: /With staging data/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /On a preview/ })).toBeHidden()
})

test('a closed run shows the trend of its run type, and prints as a report', async ({ page }) => {
  await api.project('Run Trend', 'TRD')
  await api.newCase('TRD', 'Alpha case', [['Do it.', 'It works.']])
  await api.newCase('TRD', 'Beta case', [['Do it.', 'It works.']])
  for (const second of ['failed', 'passed']) {
    const run = await startRun('TRD', [1, 2], { name: `Round ${second}` })
    const ids = run.items.map((i) => i.results[0].id)
    await api.call('PUT', `/projects/TRD/runs/${run.number}/results/${ids[0]}`, { status: 'passed', actual: '', step_marks: {} })
    await api.call('PUT', `/projects/TRD/runs/${run.number}/results/${ids[1]}`, { status: second, actual: second === 'failed' ? 'The page stayed empty.' : '', step_marks: {} })
    await api.call('POST', `/projects/TRD/runs/${run.number}/close`)
  }

  await page.goto('/p/TRD/runs/2')
  const trend = page.getByRole('img', { name: 'Pass rate of the last 2 runs with no type, oldest first: 50%, 100%' })
  await expect(trend).toBeVisible()
  await trend.getByRole('link', { name: /RUN-1/ }).click()
  await expect(page).toHaveURL(/\/p\/TRD\/runs\/1$/)
  // The first run has no run before it: one point is not a trend.
  await expect(page.getByText('The pass rule is not met.')).toBeVisible()
  await expect(page.getByRole('img', { name: /^Pass rate of the last/ })).toBeHidden()

  // On paper: no menu and no buttons, and a table with each case and its result.
  await expect(page.getByRole('button', { name: 'Export PDF' })).toBeVisible()
  const all = page.getByRole('region', { name: 'All cases of the run' })
  await expect(all).toBeHidden()
  await page.emulateMedia({ media: 'print' })
  await expect(mainMenu(page)).toBeHidden()
  await expect(page.getByRole('button', { name: 'Export PDF' })).toBeHidden()
  await expect(all.getByRole('row', { name: /TRD-TC1 Alpha case Passed/ })).toBeVisible()
  await expect(all.getByRole('row', { name: /TRD-TC2 Beta case Failed The page stayed empty\./ })).toBeVisible()
  await expect(page.getByText('The pass rule is not met.')).toBeVisible()
  // The browser makes the PDF. It has the report in it.
  const pdf = await page.pdf()
  expect(pdf.subarray(0, 5).toString()).toBe('%PDF-')
  expect(pdf.length).toBeGreaterThan(5000)

  // On the screen the table is not in the page: a run can have more than 1000 cases. A print from the browser menu makes it too.
  const inPage = page.getByRole('region', { name: 'All cases of the run', includeHidden: true })
  await page.emulateMedia({ media: 'screen' })
  await expect(inPage).toHaveCount(0)
  expect(await page.evaluate(() => (window.dispatchEvent(new Event('beforeprint')), document.body.textContent!.includes('All cases · 2')))).toBe(true)
  await page.evaluate(() => window.dispatchEvent(new Event('afterprint')))
  await expect(inPage).toHaveCount(0)
})

test('a run type says how it starts, takes the reports of its branch, and always includes the cases with a tag', async ({ page }) => {
  await api.project('Run Start', 'RST')
  await api.newCase('RST', 'A smoke case', [['Do it.', 'It works.']], { tags: ['smoke'] })
  await api.newCase('RST', 'A payment case', [['Do it.', 'It works.']], { tags: ['payment'] })
  await api.newCase('RST', 'Another case', [['Do it.', 'It works.']], { tags: ['other'] })

  await page.goto('/p/RST/settings')
  await page.getByRole('button', { name: 'Add run type' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add run type' })
  await dialog.getByLabel('Name').fill('Nightly')
  await dialog.getByLabel('Started by').click()
  await page.getByRole('option', { name: 'CI, on a schedule' }).click()
  await dialog.getByLabel('Branch (optional)').fill('main')
  await expect(dialog).toContainText('TESTGEM_RUN_TYPE=nightly')
  await dialog.getByLabel('Tags', { exact: true }).fill('payment')
  await dialog.getByLabel('Always include the cases with these tags (optional)').fill('smoke')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const row = page.getByRole('row', { name: /^Nightly/ })
  await expect(row).toContainText('and always the cases tagged smoke')
  await expect(row).toContainText('CI, on a schedule on main')
  // The payment case and the smoke case: not the third case.
  await expect(row).toContainText('2 cases today')

  // A person can still start a run of the type. It has the two cases.
  await page.goto('/p/RST/runs')
  await page.getByRole('button', { name: 'Start a run' }).click()
  const run = page.getByRole('dialog', { name: 'New run' })
  await run.getByRole('radio', { name: /^Nightly/ }).click()
  await expect(run.getByRole('radio', { name: /^Nightly/ })).toContainText('2 cases today')
  await run.getByRole('button', { name: 'Start run' }).click()
  await expect(page).toHaveURL(/\/p\/RST\/runs\/1$/)
  const list = page.getByRole('complementary', { name: 'Cases in this run' })
  await list.getByRole('tab', { name: /^All/ }).click()
  await expect(list.getByRole('listitem')).toHaveText([/A smoke case/, /A payment case/])

  // A report of CI from the branch "main" names no run type. It gets the run type of the branch.
  const token = await api.token('run-start')
  await sendReport('RST', token, [{ title: 'smoke', tags: ['@RST-TC1'], status: 'passed' }])
  await page.goto('/p/RST/runs')
  await page.getByRole('tab', { name: 'Completed' }).click()
  await expect(page.getByRole('link', { name: /Nightly · main/ })).toBeVisible()
  for (const t of await api.call<{ id: number; name: string }[]>('GET', '/tokens')) if (t.name === 'run-start') await api.call('DELETE', `/tokens/${t.id}`)
})

test('a quick second click does not undo the click before it', async ({ page }) => {
  await api.project('Quick Clicks', 'QCK')
  await api.newCase('QCK', 'Pay fast', [['Pay.', 'Paid.']], {
    preconditions: [
      { text: 'The shop is open.', steps: [] },
      { text: 'The cart has one item.', steps: [] },
    ],
  })
  await api.newCase('QCK', 'Refund fast', [['Refund.', 'Refunded.']])
  await startRun('QCK', [1, 2])
  await page.goto('/p/QCK/runs/1')
  await expect(openCase(page)).toHaveText('Pay fast')
  const pre = page.getByRole('region', { name: 'Preconditions' })

  // The first save of each pair waits on the network, so the second click
  // comes before its answer.
  let hold = true
  await page.route('**/api/projects/QCK/runs/1/results/*', async (route) => {
    if (hold) {
      hold = false
      await new Promise((r) => setTimeout(r, 600))
    }
    await route.continue()
  })
  await pre.getByRole('button', { name: 'Met: The shop is open.', exact: true }).click()
  await pre.getByRole('button', { name: 'Met: The cart has one item.', exact: true }).click()
  await expect(pre.getByText('2 of 2 met')).toBeVisible()

  // "Pass", then a mark on a step before the answer: the case stays passed.
  hold = true
  await resultButton(page, 'Pass').click()
  await page.getByRole('button', { name: 'Mark step 1 passed' }).click()
  await expect
    .poll(async () => {
      const run = await api.call<T.Run>('GET', '/projects/QCK/runs/1')
      const r = run.items.find((i) => i.case_number === 1)!.results[0]
      return { status: r.status, steps: r.step_marks, pre: r.pre_marks }
    })
    .toEqual({ status: 'passed', steps: { '0': 'passed' }, pre: { '0': 'met', '1': 'met' } })
})

test('a long case title in the list of a run shows in full in a tooltip', async ({ page }) => {
  await api.project('Run Long Titles', 'RLT')
  const long =
    'Regular customer and guest view a product with a wholesale price, see the retail price in the cart, ' +
    'and then pay with a saved card and see the order in the list of orders'
  await api.newCase('RLT', 'Login works', [['Sign in.', 'Signed in.']])
  await api.newCase('RLT', long, [['Pay.', 'Paid.']])
  await startRun('RLT', [1, 2])

  await page.goto('/p/RLT/runs/1')
  await runList(page).getByText('Login works', { exact: true }).hover()
  await page.waitForTimeout(800)
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  await runList(page).getByText(long, { exact: true }).hover()
  await expect(page.getByRole('tooltip')).toHaveText(long)
})

test('a side list stays at the left edge of the panel, and a case picked in a closed run comes into view', async ({ page }) => {
  await api.project('Side Lists', 'SIDE')
  await api.call('POST', '/projects/SIDE/folders', { name: 'Checkout', description: null, parent_id: null, kind: 'case' })
  await api.newCase('SIDE', 'Pay with a card', [['Pay.', 'Paid.']])
  // A long case: a person scrolls down its steps, and the top of the case goes above the window.
  await api.newCase(
    'SIDE',
    'Refund an order',
    Array.from({ length: 12 }, (_, i): [string, string] => [`Refund part ${i + 1}.`, `Part ${i + 1} is refunded.`]),
  )
  await startRun('SIDE', [1, 2])
  await api.call('POST', '/projects/SIDE/runs/1/close')

  // A wide window: the list is at the left edge of the panel, and the page bar is to its right.
  await page.setViewportSize({ width: 1920, height: 300 })
  for (const [url, list, title] of [
    ['/p/SIDE/cases', 'Folders', 'Test cases'],
    ['/p/SIDE/runs/1', 'Cases in this run', 'Runs'],
  ]) {
    await page.goto(url)
    const side = page.getByRole('complementary', { name: list })
    await expect(side).toBeVisible()
    const panel = (await page.getByRole('main').boundingBox())!
    const box = (await side.boundingBox())!
    const bar = (await page.getByRole('main').getByText(title, { exact: true }).first().boundingBox())!
    expect(box.x - panel.x, `${list}: the gap between the panel and the list`).toBeLessThanOrEqual(1)
    expect(bar.x, `${list}: the page bar starts after the list`).toBeGreaterThan(box.x + box.width)
    // The Tab key follows the screen: after the main menu, the list on the left, then the page bar.
    await page.getByRole('button', { name: 'Sign out' }).focus()
    await page.keyboard.press('Tab')
    await expect(side.locator(':focus'), `${list}: Tab goes to the list first`).toHaveCount(1)
  }

  // The summary of the closed run pushes the case below this short window. A click in the list shows the case.
  await runList(page).getByRole('tab', { name: /^All/ }).click()
  await runList(page).getByRole('button', { name: /Refund an order/ }).click()
  await expect(openCase(page)).toHaveText('Refund an order')
  await expect(openCase(page)).toBeInViewport()

  // The tester scrolls down the long case, so the top of the case is above the window. K opens the case
  // before it, at the top of the page: the page scrolls up to it.
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await expect(openCase(page)).not.toBeInViewport()
  await page.keyboard.press('k')
  await expect(openCase(page)).toHaveText('Pay with a card')
  await expect(openCase(page)).toBeInViewport()

  // In a narrow window the page bar is above the list, and the Tab key follows that order.
  await page.setViewportSize({ width: 800, height: 600 })
  await page.goto('/p/SIDE/cases')
  await page.getByRole('button', { name: 'Sign out' }).focus()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Draft cases with AI' })).toBeFocused()
})
