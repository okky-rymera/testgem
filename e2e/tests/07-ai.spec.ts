import { expect, type Page } from '@playwright/test'

import { Api, fakeAI, fakeEmbeddings, goodAIKey, pageAs, png, sendReport, sql, test } from './lib'

// The AI: the key, drafts, the AI inbox, failure labels, auto-accept rules,
// and what happens when the provider refuses the key or is busy.
//
// The model is the stand-in in standins/server.mjs. The AI key is one setting
// for the whole install, so these tests run in order, and the last one removes
// the key again.

test.describe.configure({ mode: 'serial' })

const story = 'Klarna must show for orders of $35 or more, and stay hidden below $35.'

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
  await fakeAI.mode('')
  await fakeAI.clear()
})
test.afterAll(async () => {
  // Leave the install as the other test files expect it: the AI off, the rules as new.
  await fakeAI.mode('')
  await api.embedSettings({ provider: '' })
  await api.aiSettings({ api_key: '', monthly_limit_usd: 0, send_screenshots: false, rules: { label: { mode: 'auto', min_confidence: 90, locked: false } } })
  await api.dispose()
})

/** Waits until the AI inbox of the project has this number of waiting proposals. */
async function waiting(key: string, count: number, timeout = 20_000) {
  await expect
    .poll(async () => Object.values((await api.inbox(key)).counts).reduce((a, b) => a + b, 0), { timeout, message: `waiting proposals in ${key}` })
    .toBe(count)
}

/** One proposal in the AI inbox, found by its title. */
const proposal = (page: Page, title: string | RegExp) => page.getByRole('listitem').filter({ has: page.getByRole('heading', { name: title }) })

/** The request that the stand-in got for a task. The task shows in the fields that the answer must have. */
async function modelRequests(field: string) {
  return (await fakeAI.requests()).filter((r) => r.required.includes(field))
}

test('with no AI key the AI is off, and the screens say what to do', async ({ page }) => {
  await api.project('AI Off', 'AIO')

  await page.goto('/admin/ai')
  await expect(page.getByText('Not connected')).toBeVisible()
  await expect(page.getByText('Paste the key from the Anthropic Console.')).toBeVisible()

  await page.goto('/p/AIO')
  await expect(page.getByText('An admin must add an AI key first.')).toBeVisible()

  await page.goto('/p/AIO/inbox')
  await expect(page.getByRole('heading', { name: 'Nothing waiting here.' })).toBeVisible()
  await expect(page.getByText('The AI is off.')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Add an AI key' })).toBeVisible()

  await page.goto('/p/AIO/cases')
  await page.getByRole('button', { name: 'Draft cases with AI' }).click()
  const dialog = page.getByRole('dialog', { name: 'Draft cases with AI' })
  await dialog.getByLabel('Story or feature description').fill(story)
  await dialog.getByRole('button', { name: 'Draft cases' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('The AI is off. An admin must add an AI key in Admin › AI.')
})

test('an admin saves the AI key, and testgem tests it and never shows it again', async ({ page }) => {
  await page.goto('/admin/ai')

  // A key that the provider refuses. testgem shows the words of the provider.
  await page.getByLabel('API key').fill('sk-ant-wrong-key-0000')
  await page.getByRole('button', { name: 'Save key' }).click()
  // The message shows next to the "Test key" button, and the AI is paused with the same reason.
  await expect(page.getByText('401 · invalid x-api-key').last()).toBeVisible()
  await expect(page.getByText('Paused', { exact: true })).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: /AI is paused since/ })).toContainText('401 · invalid x-api-key')

  await page.getByLabel('API key').fill(goodAIKey)
  await page.getByRole('button', { name: 'Save key' }).click()
  await expect(page.getByText(/The key works with claude-/)).toBeVisible()
  await expect(page.getByText('Connected', { exact: true })).toBeVisible()
  await expect(page.getByText('A key is saved (it ends with 1234). Paste a new key to replace it.')).toBeVisible()
  // The field is empty again.
  await expect(page.getByLabel('API key')).toHaveValue('')

  // The server never gives the key back.
  const answer = page.waitForResponse((r) => r.url().endsWith('/api/admin/ai') && r.request().method() === 'GET')
  await page.reload()
  expect(await (await answer).text()).not.toContain(goodAIKey)
  // The database holds the key encrypted.
  expect(sql(`select value::text from settings where key = 'ai'`, `select value from settings where key = 'ai'`)).not.toContain(goodAIKey)
  // The stand-in got the real key, so testgem can read what it stored.
  expect((await fakeAI.requests()).at(-1)!.key).toBe(goodAIKey)

  await page.getByRole('button', { name: 'Test key' }).click()
  await expect(page.getByText(/The key works with claude-/)).toBeVisible()
})

test('the AI drafts cases from a text, and a member accepts one and rejects one', async ({ page }) => {
  await api.project('AI Drafts', 'AID')

  await page.goto('/p/AID/cases')
  await page.getByRole('button', { name: 'Draft cases with AI' }).click()
  const dialog = page.getByRole('dialog', { name: 'Draft cases with AI' })
  // A very short text is refused.
  await dialog.getByLabel('Story or feature description').fill('Too short')
  await dialog.getByRole('button', { name: 'Draft cases' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('Paste a story or a feature description of 20 characters or more.')
  await dialog.getByLabel('Story or feature description').fill(story)
  await dialog.getByRole('button', { name: 'Draft cases' }).click()
  await expect(page.getByText('The AI drafts the cases now. They come to the AI inbox in about a minute.')).toBeVisible()

  await waiting('AID', 2)
  // The model got the text, on the default model.
  const sent = (await modelRequests('cases')).at(-1)!
  expect(sent.user).toContain(story)
  expect(sent.model).toBe('claude-sonnet-5-5')

  // ---- The AI inbox ----
  await page.goto('/p/AID/inbox')
  await expect(page.getByText(/^2 waiting/)).toBeVisible()
  await expect(page.getByRole('tab', { name: /^Case drafts\s*2$/ })).toBeVisible()
  const first = proposal(page, 'Klarna shows for orders of $35 or more')
  const second = proposal(page, 'Klarna is hidden below $35')
  await expect(first).toContainText('Case draft')
  await expect(first).toContainText('It covers the text.')
  await expect(first).toContainText('New case AID-TC1 · medium priority · ai')
  await expect(first).toContainText('Do the thing.')
  await expect(first).toContainText('Adds the case as Manual. You can automate it later.')
  // The menu shows the number of waiting proposals.
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /AI inbox/ })).toContainText('2')

  // ---- A draft is a real case, but it is not in runs until someone accepts it ----
  await page.goto('/p/AID/cases')
  await expect(page.getByRole('link', { name: /^AID-TC1\b/ })).toContainText('AI draft')
  // The search page has a filter for the drafts, with their count.
  await page.goto('/p/AID/search?status=draft')
  await expect(page.getByRole('group', { name: 'Status' }).locator('label', { hasText: 'AI draft' })).toContainText('2')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveCount(2)
  await page.goto('/p/AID/cases')
  await page.getByRole('link', { name: /^AID-TC1\b/ }).click()
  await expect(page.getByText('The AI wrote this case.')).toBeVisible()
  await page.goto('/p/AID/runs')
  await page.getByRole('button', { name: 'Start a run' }).click()
  await page.getByRole('dialog').getByRole('radio', { name: /Choose the cases/ }).click()
  await expect(page.getByRole('dialog').getByText('This project has no test cases yet.')).toBeVisible()
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()

  // ---- Accept one, reject one ----
  await page.goto('/p/AID/inbox')
  await first.getByRole('button', { name: 'Accept case' }).click()
  await expect(page.getByText('Accepted: Klarna shows for orders of $35 or more')).toBeVisible()
  await second.getByRole('button', { name: 'Reject' }).click()
  await expect(page.getByText('Rejected: Klarna is hidden below $35')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Nothing waiting here.' })).toBeVisible()

  await page.getByRole('radio', { name: 'Decided, last 7 days' }).click()
  await expect(first).toContainText('Accepted by Maya Admin')
  await expect(second).toContainText('Rejected by Maya Admin')

  // The accepted case is a normal case now. The rejected draft is gone from the list.
  await page.goto('/p/AID/cases')
  await expect(page.getByRole('link', { name: /^AID-TC1\b/ })).toContainText('Manual')
  await expect(page.getByRole('link', { name: /^AID-TC2\b/ })).toBeHidden()
  // The history of the case says who wrote it and who accepted it.
  await page.getByRole('link', { name: /^AID-TC1\b/ }).click()
  await page.getByRole('tab', { name: /History/ }).click()
  await expect(page.getByRole('button', { name: /^v1/ })).toContainText('AI suggestion · accepted by Maya Admin')

  // ---- Undo the accept ----
  await page.goto('/p/AID/inbox')
  await page.getByRole('radio', { name: 'Decided, last 7 days' }).click()
  await first.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText('Undone: Klarna shows for orders of $35 or more')).toBeVisible()
  await expect(first).toContainText('Undone')
  await page.goto('/p/AID/cases')
  await expect(page.getByRole('link', { name: /^AID-TC1\b/ })).toBeHidden()
})

test('the AI panel of a case shows its waiting proposal, and a member accepts it there', async ({ page }) => {
  await api.project('AI Panel', 'AIPAN')
  await api.newCase('AIPAN', 'A case with no proposal', [['Do it.', 'It works.']])
  await api.draft('AIPAN')
  await waiting('AIPAN', 2)

  // A case with no proposal has no panel.
  await page.goto('/p/AIPAN/cases/1')
  await expect(page.getByLabel('Title')).toHaveValue('A case with no proposal')
  await expect(page.getByRole('region', { name: 'AI suggestions for this case' })).toBeHidden()
  await expect(page.getByRole('link', { name: /AI suggestion/ })).toBeHidden()

  // The draft case shows its own proposal, not the proposal of the other draft.
  await page.goto('/p/AIPAN/cases/2')
  const panel = page.getByRole('region', { name: 'AI suggestions for this case' })
  await expect(panel.getByRole('listitem')).toHaveCount(1)
  // The panel is at the end of the page, below the tabs, so that the case stays at the top.
  // A chip at the top says that a suggestion waits, and goes to the panel.
  const tabs = await page.getByRole('tablist').boundingBox()
  const box = await panel.boundingBox()
  expect(box!.y).toBeGreaterThan(tabs!.y)
  const jump = page.getByRole('link', { name: '1 AI suggestion' })
  await jump.click()
  await expect(panel).toBeFocused()
  await expect(panel).toBeInViewport()
  await expect(panel).toContainText('Klarna shows for orders of $35 or more')
  await expect(panel).toContainText('Nothing changes until you accept.')
  await expect(panel).toContainText('Adds the case as Manual.')
  await panel.getByRole('button', { name: 'Accept case' }).click()
  await expect(page.getByText('Accepted: Klarna shows for orders of $35 or more')).toBeVisible()
  await expect(panel).toBeHidden()
  await expect(jump).toBeHidden()
  // The case is a normal case now.
  await expect(page.getByText('The AI wrote this case.')).toBeHidden()
  await waiting('AIPAN', 1)

  // A reject in the panel of the other draft archives it, as in the inbox.
  await page.goto('/p/AIPAN/cases/3')
  await panel.getByRole('button', { name: 'Reject' }).click()
  await expect(page.getByText('Rejected: Klarna is hidden below $35')).toBeVisible()
  await waiting('AIPAN', 0)
  await expect(page.getByText('Archived', { exact: true })).toBeVisible()
})

test('a tester decides case drafts, and sees no link to the rules', async ({ browser }) => {
  await api.project('AI Tester', 'AIE')
  await api.member('Tess Tester', 'tess@example.test', 'tester', 'tester pass 1')
  await api.draft('AIE')
  await waiting('AIE', 2)

  const page = await pageAs(browser, 'tess@example.test', 'tester pass 1')
  await page.goto('/p/AIE/inbox')
  await expect(page.getByRole('link', { name: 'Auto-accept rules' })).toBeHidden()
  await proposal(page, 'Klarna is hidden below $35').getByRole('button', { name: 'Accept case' }).click()
  await expect(page.getByText('Accepted: Klarna is hidden below $35')).toBeVisible()
  await expect(page.getByText(/^1 waiting/)).toBeVisible()
  await page.context().close()
})

test('the AI sorts the failures of a closed CI run, and a person applies a label', async ({ page }) => {
  // On a new install, a rule accepts the labels that the AI is sure of. This
  // test wants a person to decide, so the admin changes the rule first.
  await page.goto('/admin/ai')
  await expect(page.getByRole('combobox', { name: 'Rule for Failure labels' })).toHaveText('Accept automatically')
  await expect(page.getByRole('combobox', { name: 'Confidence limit' })).toHaveText('when AI is at least 90% sure')
  await page.getByRole('combobox', { name: 'Rule for Failure labels' }).click()
  await page.getByRole('option', { name: 'Ask me first' }).click()
  await expect(page.getByRole('combobox', { name: 'Confidence limit' })).toBeHidden()

  await api.project('AI Triage', 'AIT')
  await api.newCase('AIT', 'Pay with a saved card')
  await api.newCase('AIT', 'Pay with a gift card')
  await api.newCase('AIT', 'Refund an order')
  const token = await api.token('triage')
  await fakeAI.clear()
  await sendReport('AIT', token, [
    { title: 'checkout.spec.ts › pays with a saved card', tags: ['@AIT-TC1'], status: 'failed', error: 'connect ECONNREFUSED 10.0.0.5:443' },
    { title: 'checkout.spec.ts › pays with a gift card', tags: ['@AIT-TC2'], status: 'failed', error: 'expected "25.00", received ""' },
    { title: 'checkout.spec.ts › refunds an order', tags: ['@AIT-TC3'], status: 'failed', error: 'unclear: the page did not answer' },
  ])
  // One proposal for each group of failures with the same cause.
  await waiting('AIT', 3)

  // The failure text went to the model. Failure sorting runs on the small model.
  const sent = (await modelRequests('groups')).at(-1)!
  expect(sent.user).toContain('connect ECONNREFUSED 10.0.0.5:443')
  expect(sent.model).toBe('claude-haiku-5-5')

  // The run report has the summary of the AI.
  await page.goto('/p/AIT/runs/1')
  await expect(page.getByText('AI summary. The stand-in sorted the failures.')).toBeVisible()
  // No label is applied yet, because the rule is "ask first".
  await expect(page.getByText('No cause yet')).toBeVisible()

  await page.goto('/p/AIT/inbox')
  await expect(page.getByRole('tab', { name: /^Failure labels\s*3$/ })).toBeVisible()
  const env = page.getByRole('listitem').filter({ hasText: 'Pay with a saved card → Environment' })
  await expect(env).toContainText('Failure label')
  await expect(env).toContainText('95% sure')
  await expect(env).toContainText('The error says so.')
  await expect(env).toContainText('Labels the results. They do not count against the pass rule of the run.')
  await expect(env.getByRole('link', { name: 'Open run' })).toHaveAttribute('href', '/p/AIT/runs/1')
  await expect(page.getByRole('listitem').filter({ hasText: 'Refund an order → Product bug' })).toContainText('40% sure')

  await env.getByRole('button', { name: 'Apply labels' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()
  await expect(page.getByText(/^2 waiting/)).toBeVisible()

  // The run shows the label on the result.
  await page.goto('/p/AIT/runs/1')
  const report = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Failures, grouped by cause' }) })
  await expect(report.getByRole('listitem').filter({ hasText: 'does not count against the pass rule' })).toContainText('AIT-TC1 Pay with a saved card')
  await report.getByRole('button', { name: /AIT-TC1 Pay with a saved card/ }).click()
  await expect(page.getByRole('combobox', { name: 'Cause of the failure' })).toHaveText('Environment')
})

test('auto-accept rules: "accept and notify" keeps a notice, "accept automatically" only logs', async ({ page }) => {
  // ---- Accept and notify, for labels that the AI is sure of ----
  await page.goto('/admin/ai')
  // The kind that can change many cases has no rule: a person always decides.
  await expect(page.getByRole('listitem').filter({ hasText: 'Shared steps and duplicates' })).toContainText('Always ask first')
  await page.getByRole('combobox', { name: 'Rule for Failure labels' }).click()
  await page.getByRole('option', { name: 'Accept and notify in the inbox' }).click()
  await page.getByRole('combobox', { name: 'Confidence limit' }).click()
  await page.getByRole('option', { name: 'when AI is at least 95% sure' }).click()
  await expect(page.getByRole('combobox', { name: 'Confidence limit' })).toHaveText('when AI is at least 95% sure')

  await api.project('AI Rules', 'AIR')
  await api.newCase('AIR', 'Pay with a saved card')
  await api.newCase('AIR', 'Refund an order')
  const token = await api.token('rules')
  const failures = (key: string) =>
    sendReport(key, token, [
      { title: 'checkout.spec.ts › pays with a saved card', tags: [`@${key}-TC1`], status: 'failed', error: 'connect ECONNREFUSED 10.0.0.5:443' },
      { title: 'checkout.spec.ts › refunds an order', tags: [`@${key}-TC2`], status: 'failed', error: 'unclear: the page did not answer' },
    ])
  await failures('AIR')
  // The label with 95% is applied and stays as a notice. The label with 40% waits for a person.
  await expect.poll(async () => (await api.inbox('AIR')).items.length, { timeout: 20_000 }).toBe(2)

  await page.goto('/p/AIR/inbox')
  const sure = page.getByRole('listitem').filter({ hasText: 'Pay with a saved card → Environment' })
  const unsure = page.getByRole('listitem').filter({ hasText: 'Refund an order → Product bug' })
  await expect(sure).toContainText(/A rule accepted this change .*It is done\. You can undo it for 7 days\./)
  await expect(sure).toContainText('Accepted automatically')
  await expect(unsure.getByRole('button', { name: 'Apply labels' })).toBeVisible()
  await expect(page.getByText(/1 accepted automatically today/)).toBeVisible()
  // The label is on the result already.
  await page.goto('/p/AIR/runs/1')
  await expect(page.getByText('· does not count against the pass rule')).toBeVisible()

  // "Mark as seen" takes the notice out of the inbox. The change stays.
  await page.goto('/p/AIR/inbox')
  await sure.getByRole('button', { name: 'Mark as seen' }).click()
  await expect(sure).toBeHidden()
  await expect(page.getByText(/^1 waiting/)).toBeVisible()
  await page.getByRole('radio', { name: 'Decided, last 7 days' }).click()
  await expect(sure).toContainText('Accepted automatically by a rule')

  // A person can undo what the rule did.
  await sure.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText(/^Undone: /)).toBeVisible()
  await page.goto('/p/AIR/runs/1')
  await expect(page.getByText('· does not count against the pass rule')).toBeHidden()
  await expect(page.getByText('No cause yet')).toBeVisible()

  // ---- Accept automatically, at any confidence ----
  await page.goto('/admin/ai')
  await page.getByRole('combobox', { name: 'Rule for Failure labels' }).click()
  await page.getByRole('option', { name: 'Accept automatically' }).click()
  await page.getByRole('combobox', { name: 'Confidence limit' }).click()
  await page.getByRole('option', { name: 'at any confidence' }).click()
  await expect(page.getByRole('combobox', { name: 'Confidence limit' })).toHaveText('at any confidence')

  await api.project('AI Rules Auto', 'AIS')
  await api.newCase('AIS', 'Pay with a saved card')
  await api.newCase('AIS', 'Refund an order')
  await failures('AIS')
  await expect.poll(async () => (await api.inbox('AIS', 'done')).items.length, { timeout: 20_000 }).toBe(2)

  // Nothing waits and there is no notice. The inbox only counts what the rule did.
  await page.goto('/p/AIS/inbox')
  await expect(page.getByRole('heading', { name: 'Nothing waiting here.' })).toBeVisible()
  await expect(page.getByText(/^0 waiting · 2 accepted automatically today/)).toBeVisible()
  await page.goto('/p/AIS/runs/1')
  await expect(page.getByText('No cause yet')).toBeHidden()
  // Each change of a rule is in the log of the admin.
  await page.goto('/admin/ai')
  const activity = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Recent activity' }) })
  await expect(activity.getByRole('listitem').filter({ hasText: /An auto-accept rule accepted the AI proposal: .* · AIS ·/ })).toHaveCount(2)
  // The undo of a person is in the log too, with the name.
  await expect(activity.getByRole('listitem').filter({ hasText: /Maya Admin: Undid the AI proposal: .* · AIR ·/ })).toHaveCount(1)

  // Back to the rule of a new install.
  await page.getByRole('combobox', { name: 'Confidence limit' }).click()
  await page.getByRole('option', { name: 'when AI is at least 90% sure' }).click()
  await expect(page.getByRole('combobox', { name: 'Confidence limit' })).toHaveText('when AI is at least 90% sure')
})

test('the AI drafts a case for a CI test that has no case', async ({ page }) => {
  await api.project('AI Untagged', 'AIU')
  const token = await api.token('untagged')
  await sendReport('AIU', token, [{ title: 'gift.spec.ts › checks a gift card balance', status: 'passed', file: 'tests/gift.spec.ts', line: 3 }])
  await waiting('AIU', 1)

  await page.goto('/p/AIU/inbox')
  const draft = proposal(page, 'Create a case for the test "checks a gift card balance"')
  await expect(draft).toContainText('tests/gift.spec.ts:3 · a Playwright test with no case')
  // The case is automated from the start. The person must add its tag to the test.
  await expect(draft).toContainText('Adds the case as Automated. Add the tag @AIU-TC1 to the test, so that its results go to this case.')
  await draft.getByRole('button', { name: 'Accept case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()

  await page.goto('/p/AIU/cases')
  const row = page.getByRole('link', { name: /^AIU-TC1\b/ })
  await expect(row).toContainText('Check a gift card balance')
  await expect(row).toContainText('Automated')
  // The same test in the next report makes no second draft.
  await sendReport('AIU', token, [{ title: 'gift.spec.ts › checks a gift card balance', status: 'passed', file: 'tests/gift.spec.ts', line: 3 }])
  await page.waitForTimeout(1500)
  await waiting('AIU', 0)
})

/**
 * Holds the next request to the address (here: the POST of an add or an
 * upload) until the test lets it go. held ends when the request is held, and
 * gives the function that sends it. It fails after 5 seconds with no request.
 */
async function holdPost(page: Page, url: string) {
  let hold!: (send: () => Promise<void>) => void
  const held = new Promise<() => Promise<void>>((done, fail) => {
    const timer = setTimeout(() => fail(new Error(`No request to ${url} came within 5 seconds.`)), 5000)
    hold = (send) => {
      clearTimeout(timer)
      done(send)
    }
  })
  await page.route(url, (route) => hold(() => route.continue()), { times: 1 })
  return { held }
}

test('"Fill with AI" suggests data rows, and a member adds one to the case', async ({ page }) => {
  await api.project('AI Rows', 'AIROW')
  await api.newCase('AIROW', 'Pay with a card', [['Pay with {card} and {cvc}.', 'The order is confirmed.']], {
    params: [
      { key: 'card', type: 'text', options: [] },
      { key: 'cvc', type: 'secret', options: [] },
    ],
    rows: [{ row_key: '', values: { card: 'Visa', cvc: '7421' } }],
  })
  await fakeAI.clear()

  await page.goto('/p/AIROW/cases/1')
  // The AI reads the saved case. With changes that are not saved, the button is off.
  await page.getByLabel('Row 1 card').fill('Visa Debit')
  await expect(page.getByRole('button', { name: 'Fill with AI' })).toBeDisabled()
  await page.getByRole('button', { name: 'Discard changes' }).click()
  await page.getByRole('button', { name: 'Fill with AI' }).click()
  await expect(page.getByText('The AI looks for rows now.')).toBeVisible()

  const suggested = page.getByRole('region', { name: 'Rows that the AI suggests' })
  await expect(suggested.getByRole('listitem')).toHaveCount(2, { timeout: 20_000 })
  await expect(suggested).toContainText('Nothing is saved until you add a row and save the case.')
  const expired = suggested.getByRole('listitem').filter({ hasText: 'card: Visa expired' })
  await expect(expired).toContainText('An expired card must be refused.')
  // The model got the row of the case, without the secret value. Its value for the secret is not used.
  const [request] = await modelRequests('rows')
  expect(request.user).toContain('card = "Visa"')
  expect(request.user).not.toContain('7421')
  await expect(suggested).not.toContainText('999')

  await suggested.getByRole('button', { name: 'Dismiss the row card: Mastercard 3-D Secure' }).click()
  await expect(suggested.getByRole('listitem')).toHaveCount(1)
  // Text that the person types while the add waits for the server stays.
  const rowAdd = await holdPost(page, '**/api/projects/AIROW/cases/1/row-suggestions/*')
  await expired.getByRole('button', { name: /^Add the row/ }).click()
  await page.getByLabel('Row 1 card').fill('Visa Debit')
  await (await rowAdd.held)()
  await expect(suggested).toBeHidden()
  // The row is in the test data now, with an empty secret. It is saved with the case.
  await expect(page.getByLabel('Row 2 card')).toHaveValue('Visa expired')
  await expect(page.getByLabel('Row 1 card')).toHaveValue('Visa Debit')
  await expect(page.getByLabel('Row 2 cvc')).toHaveValue('')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Row 2 card')).toHaveValue('Visa expired')
  await expect(page.getByRole('region', { name: 'Rows that the AI suggests' })).toBeHidden()
})

test('"/" in an empty step asks the AI for steps, and a member adds them to the case', async ({ page }) => {
  await api.project('AI Steps', 'AISTP')
  await api.newCase('AISTP', 'Pay with a card', [['Open {base_url}/cart and select Checkout.', 'The payment page shows.']], {
    params: [{ key: 'base_url', type: 'text', options: [] }],
    rows: [{ row_key: '', values: { base_url: 'https://shop.example.test' } }],
  })
  await fakeAI.clear()

  await page.goto('/p/AISTP/cases/1')
  // A "/" inside a text is text: it does not open the dialog.
  await page.getByLabel('Step 1 action').press('ControlOrMeta+End')
  await page.getByLabel('Step 1 action').pressSequentially('/x')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Open {base_url}/cart and select Checkout./x')
  await expect(page.getByRole('dialog', { name: 'Ask AI for steps' })).toBeHidden()
  await page.getByRole('button', { name: 'Discard changes' }).click()

  // "/" as the first character of an empty action opens the dialog.
  await page.getByRole('button', { name: '+ Add step' }).click()
  await page.getByLabel('Step 2 action').press('/')
  const dialog = page.getByRole('dialog', { name: 'Ask AI for steps' })
  await expect(dialog).toBeVisible()
  await expect(page.getByLabel('Step 2 action')).toHaveValue('')
  await expect(dialog.getByRole('button', { name: 'Ask the AI' })).toBeDisabled()
  await dialog.getByLabel('What the steps must do').fill('the customer pays with an expired card')
  await dialog.getByRole('button', { name: 'Ask the AI' }).click()
  await expect(page.getByText('The AI writes the steps now.')).toBeVisible()

  const suggested = page.getByRole('region', { name: 'Steps that the AI suggests' })
  const group = suggested.getByRole('group', { name: 'Steps for: the customer pays with an expired card' })
  await expect(group.getByRole('listitem')).toHaveCount(2, { timeout: 20_000 })
  await expect(group).toContainText('Enter an expired card and select Pay now. → The page says that the card is expired.')
  // The model got the request, the saved step and the name of the parameter. It got no value of a data row.
  const [request] = await modelRequests('new_steps')
  expect(request.user).toContain('the customer pays with an expired card')
  expect(request.user).toContain('{base_url}')
  expect(request.user).not.toContain('shop.example.test')

  // The steps go into the case, in the place of the empty step. They are saved with the case.
  // Text that the person types while the add waits for the server stays.
  const stepAdd = await holdPost(page, '**/api/projects/AISTP/cases/1/step-suggestions/*')
  await group.getByRole('button', { name: 'Add 2 steps' }).click()
  await page.getByLabel('Step 1 expected result').fill('The payment page shows the total.')
  await (await stepAdd.held)()
  await expect(suggested).toBeHidden()
  await expect(page.getByLabel('Step 1 expected result')).toHaveValue('The payment page shows the total.')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Enter an expired card and select Pay now.')
  await expect(page.getByLabel('Step 3 expected result')).toHaveValue('The order is confirmed.')
  await page.getByRole('button', { name: 'Save as version 2' }).click()
  await expect(page.getByText('Saved as version 2')).toBeVisible()

  // The button does the same as "/". A member can dismiss what the AI wrote.
  await page.getByRole('button', { name: 'Ask AI for steps' }).click()
  await dialog.getByLabel('What the steps must do').fill('the customer cancels the payment')
  await dialog.getByRole('button', { name: 'Ask the AI' }).click()
  const second = suggested.getByRole('group', { name: 'Steps for: the customer cancels the payment' })
  await expect(second).toBeVisible({ timeout: 20_000 })
  await second.getByRole('button', { name: 'Dismiss' }).click()
  await expect(suggested).toBeHidden()
  await page.reload()
  await expect(page.getByLabel('Step 3 action')).toHaveValue('Select another card.')
  await expect(page.getByRole('region', { name: 'Steps that the AI suggests' })).toBeHidden()
})

test('an AI row that is added during a change of the test data follows the newest test data', async ({ page }) => {
  await api.project('AI Rows Later', 'AIRWL')
  await api.newCase('AIRWL', 'Pay with a card', [['Pay with {card} and {cvc}.', 'The order is confirmed.']], {
    params: [
      { key: 'card', type: 'text', options: [] },
      { key: 'cvc', type: 'secret', options: [] },
    ],
    rows: [{ row_key: '', values: { card: 'Visa', cvc: '7421' } }],
  })
  await api.call('POST', '/projects/AIRWL/data-sets', { name: 'Saved cards', params: [{ key: 'card', type: 'text', options: [] }], rows: [{ row_key: '', values: { card: 'Amex' } }] })

  await page.goto('/p/AIRWL/cases/1')
  await page.getByRole('button', { name: 'Fill with AI' }).click()
  const suggested = page.getByRole('region', { name: 'Rows that the AI suggests' })
  await expect(suggested.getByRole('listitem')).toHaveCount(2, { timeout: 20_000 })

  // A parameter becomes a secret while the add waits: the value of the AI does not go into the secret.
  let add = await holdPost(page, '**/api/projects/AIRWL/cases/1/row-suggestions/*')
  await suggested.getByRole('button', { name: 'Add the row card: Mastercard 3-D Secure' }).click()
  await page.getByRole('button', { name: 'Options for card' }).click()
  await page.getByRole('menuitem', { name: 'Rename or change type' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change the parameter card' })
  await dialog.getByLabel('Type').click()
  await page.getByRole('option', { name: 'Secret' }).click()
  await dialog.getByRole('button', { name: 'Change parameter' }).click()
  await (await add.held)()
  await expect(suggested.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByLabel('Row 2 card')).toHaveAttribute('type', 'password')
  await expect(page.getByLabel('Row 2 card')).toHaveValue('')

  // The case starts to use a data set while the add waits: the data set rows stay as they are.
  add = await holdPost(page, '**/api/projects/AIRWL/cases/1/row-suggestions/*')
  await suggested.getByRole('button', { name: /^Add the row/ }).click()
  await page.getByRole('button', { name: 'Use a data set' }).click()
  await page.getByRole('button', { name: 'Use the data set Saved cards' }).click()
  await expect(page.getByLabel('Row 1 card')).toHaveValue('Amex')
  await (await add.held)()
  await page.waitForTimeout(300)
  await expect(page.getByLabel('Row 1 card')).toHaveValue('Amex')
  await expect(page.getByLabel('Row 2 card')).toBeHidden()
})

test('AI steps that come while a screenshot uploads keep the empty step of the screenshot', async ({ page }) => {
  await api.project('AI Steps Shots', 'AISSH')
  await api.newCase('AISSH', 'Pay with a card', [['Open the cart and select Checkout.', 'The payment page shows.']])
  await page.goto('/p/AISSH/cases/1')
  await page.getByRole('button', { name: '+ Add step' }).click()
  await page.getByRole('button', { name: 'Ask AI for steps' }).click()
  const dialog = page.getByRole('dialog', { name: 'Ask AI for steps' })
  await dialog.getByLabel('What the steps must do').fill('the customer pays with an expired card')
  await dialog.getByRole('button', { name: 'Ask the AI' }).click()
  const group = page.getByRole('group', { name: 'Steps for: the customer pays with an expired card' })
  await expect(group.getByRole('listitem')).toHaveCount(2, { timeout: 20_000 })

  // The add waits for the server. The person adds a screenshot to the empty step 2. Both answers come at the same time.
  const add = await holdPost(page, '**/api/projects/AISSH/cases/1/step-suggestions/*')
  await group.getByRole('button', { name: 'Add 2 steps' }).click()
  const upload = await holdPost(page, '**/api/projects/AISSH/step-images')
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Add a screenshot to step 2' }).click()
  await (await chooser).setFiles({ name: 'checkout.png', mimeType: 'image/png', buffer: png })
  const [sendAdd, sendUpload] = await Promise.all([add.held, upload.held])
  await Promise.all([sendAdd(), sendUpload()])

  // Step 2 stays, with its screenshot. The AI steps come after it.
  await expect(page.getByRole('button', { name: 'Open the screenshot of step 2' })).toBeVisible()
  await expect(page.getByLabel('Step 2 action')).toHaveValue('')
  await expect(page.getByLabel('Step 3 action')).toHaveValue('Enter an expired card and select Pay now.')
  await expect(page.getByLabel('Step 4 expected result')).toHaveValue('The order is confirmed.')
  await expect(page.getByRole('button', { name: 'Add a screenshot to step 3' })).toBeVisible()
})

test('the AI sorts the failures of a run that a tester closes by hand', async ({ page }) => {
  await api.project('AI Manual Run', 'AIN')
  await api.newCase('AIN', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  const run = await api.call<{ items: { results: { id: number }[] }[] }>('POST', '/projects/AIN/runs', {
    name: 'Manual round',
    run_type_id: null,
    environment: '',
    build: '',
    case_numbers: [1],
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
  })
  await api.call('PUT', `/projects/AIN/runs/1/results/${run.items[0].results[0].id}`, { status: 'failed', actual: 'The total shows in EUR.', step_marks: {} })
  await fakeAI.clear()

  await page.goto('/p/AIN/runs/1')
  await page.getByRole('button', { name: 'Close run & report' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  await expect(page.getByText('The pass rule is not met.')).toBeVisible()

  // The model gets the note of the tester. The rule of a new install applies the label (95% sure).
  await expect.poll(async () => (await modelRequests('groups')).length, { timeout: 20_000 }).toBe(1)
  expect((await modelRequests('groups'))[0].user).toContain('What the tester saw: The total shows in EUR.')
  await expect.poll(async () => (await api.inbox('AIN', 'done')).items.length, { timeout: 20_000 }).toBe(1)
  await page.reload()
  await expect(page.getByText('AI summary. The stand-in sorted the failures.')).toBeVisible()
  const report = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Failures, grouped by cause' }) })
  await expect(report).toContainText('Product bug')
  await expect(report).not.toContainText('No cause yet')
})

test('an admin lets the AI see the screenshots of failures, and the switch is off before that', async ({ page }) => {
  await api.project('AI Screenshots', 'AISH')
  await api.newCase('AISH', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.newCase('AISH', 'Refund an order', [['Select Refund.', 'The money is back.']])
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')

  /** A run with one failed case that has a screenshot. The tester closes it, and the AI looks at the failure. */
  async function failWithScreenshot(caseNumber: number, runNumber: number) {
    const run = await api.call<{ items: { results: { id: number }[] }[] }>('POST', '/projects/AISH/runs', { name: `Round ${runNumber}`, case_numbers: [caseNumber] })
    await api.call('PUT', `/projects/AISH/runs/${runNumber}/results/${run.items[0].results[0].id}`, { status: 'failed', actual: 'The page stayed empty.', step_marks: {} })
    await page.goto(`/p/AISH/runs/${runNumber}`)
    await page.getByLabel('Attach screenshot or video').setInputFiles({ name: 'empty-page.png', mimeType: 'image/png', buffer: png })
    await expect(page.getByRole('heading', { name: 'Screenshots and files · 1' })).toBeVisible()
    await fakeAI.clear()
    await page.getByRole('button', { name: 'Close run & report' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
    await expect.poll(async () => (await modelRequests('groups')).length, { timeout: 20_000 }).toBe(1)
    return (await modelRequests('groups'))[0]
  }

  // A new install sends no picture.
  await page.goto('/admin/ai')
  const rails = page.getByRole('list', { name: 'Guardrails' })
  await expect(rails.getByRole('listitem').filter({ hasText: 'Mask secrets before sending' })).toContainText('Always on')
  const shots = rails.getByRole('switch', { name: 'Send screenshots to the model' })
  await expect(shots).toHaveAttribute('aria-checked', 'false')
  await expect(rails).toContainText('testgem cannot find a secret inside a picture.')
  const off = await failWithScreenshot(1, 1)
  expect(off.images).toBe(0)
  expect(off.user).toContain('The page stayed empty.')

  // The admin turns the switch on. The next failure goes to the model with its picture.
  await page.goto('/admin/ai')
  await shots.click()
  await expect(page.getByText('Screenshots of failures go to the model now')).toBeVisible()
  await expect(shots).toHaveAttribute('aria-checked', 'true')
  await page.reload()
  await expect(shots).toHaveAttribute('aria-checked', 'true')
  const on = await failWithScreenshot(2, 2)
  expect(on.images).toBe(1)
  expect(on.system).toContain('Some failures have a screenshot')

  // Off again, for the other tests.
  await page.goto('/admin/ai')
  await shots.click()
  await expect(shots).toHaveAttribute('aria-checked', 'false')
})

test('a lead asks for the weekly summary of a project, and the overview shows it', async ({ page, browser }) => {
  await api.project('AI Summary', 'AISUM')
  await api.newCase('AISUM', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.member('Tina Summary', 'tina.sum@example.test', 'tester', 'tester pass 123')
  const run = await api.call<{ items: { results: { id: number }[] }[] }>('POST', '/projects/AISUM/runs', { name: 'Weekly regression' })
  await api.call('PUT', `/projects/AISUM/runs/1/results/${run.items[0].results[0].id}`, { status: 'failed', actual: 'A note that the summary must not get.', step_marks: {} })
  await api.call('PUT', `/projects/AISUM/runs/1/results/${run.items[0].results[0].id}/label`, { label: 'product_bug' })
  await api.call('POST', '/projects/AISUM/runs/1/close')
  await fakeAI.clear()

  await page.goto('/p/AISUM')
  const summary = page.getByRole('region', { name: 'AI summary', exact: true })
  await expect(summary).toContainText('The AI can sum up the runs of the last 7 days')
  await summary.getByRole('button', { name: 'Write the summary' }).click()
  await expect(page.getByText('The AI writes the summary now.')).toBeVisible()
  await expect(summary).toContainText('One run of this week did not meet its pass rule.', { timeout: 20_000 })
  await expect(summary).toContainText('The last 7 days · written just now')
  await expect(summary.getByRole('button', { name: 'Write again' })).toBeEnabled()
  // The model got the name of the run and the counts, and no note of a tester.
  const [request] = await modelRequests('week_summary')
  expect(request.user).toContain('RUN-1 "Weekly regression"')
  expect(request.user).toContain('product bug: 1 (cases: Pay with a saved card)')
  expect(request.user).not.toContain('A note that the summary must not get.')

  // A tester reads the summary, and has no button to write one.
  const tina = await pageAs(browser, 'tina.sum@example.test', 'tester pass 123')
  await tina.goto('/p/AISUM')
  await expect(tina.getByRole('region', { name: 'AI summary', exact: true })).toContainText('One run of this week did not meet its pass rule.')
  await expect(tina.getByRole('button', { name: 'Write again' })).toBeHidden()
  await tina.context().close()
})

test('a lead asks the AI which manual cases are ready to automate', async ({ page }) => {
  await api.project('AI Rating', 'AIRAT')
  await api.newCase('AIRAT', 'Apply a discount code', [['Enter the code SPRING10 and select Apply.', 'The total is 10% lower.']])
  await api.newCase('AIRAT', 'Check the look of the cart', [['Open the cart.', 'The cart looks good.']])

  await page.goto('/p/AIRAT/automation')
  const ready = page.getByRole('region', { name: 'Manual cases ready to automate' })
  await expect(ready).toContainText('0 ready · 0 not ready · 2 with no rating')
  await ready.getByRole('button', { name: 'Rate 2 manual cases' }).click()
  await expect(page.getByText('The AI rates 2 manual cases now.')).toBeVisible()
  await expect(ready).toContainText('1 ready · 1 not ready · 0 with no rating', { timeout: 20_000 })
  const list = ready.getByRole('list', { name: 'Cases that are ready to automate' })
  await expect(list.getByRole('listitem')).toHaveText([/AIRAT-TC1 Apply a discount code.*Each step is exact/])
  await expect(ready.getByRole('button', { name: 'All manual cases have a rating' })).toBeDisabled()

  // The overview counts the ready cases, and the search page has a filter for them.
  await page.goto('/p/AIRAT')
  await page.getByRole('link', { name: '1 manual case is ready to automate' }).click()
  await expect(page).toHaveURL(/\/p\/AIRAT\/automation#ready$/)
  await page.goto('/p/AIRAT/search')
  await page.getByRole('group', { name: 'Status' }).getByRole('button', { name: 'Show 3 more' }).click()
  await page.getByRole('group', { name: 'Status' }).getByRole('checkbox', { name: /^Ready to automate/ }).click()
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/AIRAT-TC1/])
})

test('a key that stops to work pauses the AI, and the waiting work runs after the fix', async ({ page, browser }) => {
  await api.project('AI Paused', 'AIK')
  await api.member('Pat Tester', 'pat@example.test', 'tester', 'tester pass 1')
  await fakeAI.mode('key')

  await page.goto('/p/AIK/cases')
  await page.getByRole('button', { name: 'Draft cases with AI' }).click()
  await page.getByRole('dialog').getByLabel('Story or feature description').fill(story)
  await page.getByRole('dialog').getByRole('button', { name: 'Draft cases' }).click()
  await expect(page.getByText('The AI drafts the cases now.')).toBeVisible()

  // The provider refuses the key. Each member sees that the AI is paused.
  await expect.poll(async () => (await api.call<{ state: string }>('GET', '/ai/status')).state, { timeout: 20_000 }).toBe('paused')
  await page.reload()
  const banner = page.getByRole('alert').filter({ hasText: 'AI is paused.' })
  await expect(banner).toContainText('1 AI task waits and will run when the key works again.')
  await expect(banner).toContainText('Runs, results and the Playwright reporter still work.')

  const tester = await pageAs(browser, 'pat@example.test', 'tester pass 1')
  await tester.goto('/p/AIK/cases')
  await expect(tester.getByRole('alert').filter({ hasText: 'AI is paused.' })).toContainText('An admin must fix it.')
  // A new request is kept, and the answer says that it waits.
  await tester.getByRole('button', { name: 'Draft cases with AI' }).click()
  await tester.getByRole('dialog').getByLabel('Story or feature description').fill(story)
  await tester.getByRole('dialog').getByRole('button', { name: 'Draft cases' }).click()
  await expect(tester.getByText('The request waits. The AI is paused until an admin fixes the AI key.')).toBeVisible()
  // All other work goes on.
  await tester.goto('/p/AIK/cases/new')
  await tester.getByLabel('Title').fill('A case that a person wrote')
  await tester.getByRole('button', { name: 'Create case' }).click()
  await expect(tester.getByText(/Created AIK-TC\d+/)).toBeVisible()
  await tester.context().close()

  // ---- The admin page says why, and what waits ----
  await banner.getByRole('link', { name: 'Fix the key' }).click()
  await expect(page).toHaveURL(/\/admin\/ai$/)
  const alert = page.getByRole('alert').filter({ hasText: /AI is paused since/ })
  await expect(alert).toContainText('401 · invalid x-api-key')
  await expect(alert).toContainText('Waiting for the key.')
  await expect(alert.getByRole('listitem')).toHaveCount(2)
  await expect(page.getByText('Paused', { exact: true })).toBeVisible()
  // The test of the key gives the same answer of the provider.
  await page.getByRole('button', { name: 'Test key' }).click()
  await expect(page.getByText('401 · invalid x-api-key').last()).toBeVisible()

  // ---- The fix: the provider takes the key again, and the admin saves a key ----
  await fakeAI.mode('')
  await page.getByLabel('API key').fill(goodAIKey)
  await page.getByRole('button', { name: 'Save key' }).click()
  await expect(page.getByText(/The key works with claude-/)).toBeVisible()
  await expect(page.getByText('Connected', { exact: true })).toBeVisible()
  await expect(alert).toBeHidden()
  // The 2 requests that waited ran: 2 drafts for each.
  await waiting('AIK', 4)
  await page.goto('/p/AIK/inbox')
  await expect(page.getByRole('alert').filter({ hasText: 'AI is paused.' })).toBeHidden()
  await expect(page.getByText(/^4 waiting/)).toBeVisible()
})

test('a busy provider only delays the AI, and testgem tries again by itself', async ({ page }) => {
  // The worker of the server looks for work every 15 seconds.
  test.slow()
  await api.project('AI Busy', 'AIB')
  await fakeAI.mode('busy')
  await api.draft('AIB')
  await expect.poll(async () => (await api.call<{ state: string }>('GET', '/ai/status')).state, { timeout: 20_000 }).toBe('delayed')

  await page.goto('/p/AIB/inbox')
  const note = page.getByRole('status').filter({ hasText: 'AI is slower than usual.' })
  await expect(note).toContainText('The provider is busy, so testgem tries again automatically. 1 task waits. Nothing for you to do.')
  // It is not a pause: there is no warning about the key.
  await expect(page.getByRole('alert').filter({ hasText: 'AI is paused.' })).toBeHidden()

  await page.goto('/admin/ai')
  await expect(page.getByRole('status').filter({ hasText: 'AI is slower than usual.' }).last()).toContainText('529')
  await expect(page.getByText('Connected', { exact: true })).toBeVisible()

  // The provider answers again. testgem waits 30 seconds or more before the
  // next try; the test moves that time to now, so it does not have to wait.
  await fakeAI.mode('')
  sql(`update ai_jobs set run_after = now() where status = 'queued'`, `update ai_jobs set run_after = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') where status = 'queued'`)
  await waiting('AIB', 2, 40_000)
  await page.goto('/p/AIB/inbox')
  await expect(page.getByText(/^2 waiting/)).toBeVisible()
  await expect(note).toBeHidden()
})

test('a task that the provider refuses shows as failed, and an admin can try it again', async ({ page }) => {
  await api.project('AI Failed', 'AIF')
  await fakeAI.mode('bad')
  await api.draft('AIF')
  await expect.poll(async () => (await api.inbox('AIF')).failed.length, { timeout: 20_000 }).toBe(1)

  // The project inbox tells the members.
  await page.goto('/p/AIF/inbox')
  const failed = page.getByRole('alert').filter({ hasText: 'An AI task did not finish.' })
  await expect(failed).toContainText('400 · the schema is not valid')
  // One failed task does not pause the AI.
  await expect(page.getByRole('alert').filter({ hasText: 'AI is paused.' })).toBeHidden()
  await failed.getByRole('link', { name: 'Open Admin › AI to try again.' }).click()

  const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'AI tasks that failed' }) })
  const task = card.getByRole('listitem').filter({ hasText: 'for AIF' })
  await expect(task).toContainText('400 · the schema is not valid')
  await fakeAI.mode('')
  await task.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('The task is in the queue again')).toBeVisible()
  await waiting('AIF', 2)
  await page.reload()
  await expect(task).toBeHidden()
  await page.goto('/p/AIF/inbox')
  await expect(failed).toBeHidden()
})

test('the monthly limit of testgem pauses the AI until an admin raises it', async ({ page }) => {
  await api.project('AI Limit', 'AIL')

  await page.goto('/admin/ai')
  const spend = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Spend this month' }) })
  // The calls of the tests before cost a little. testgem counts it from the tokens.
  await expect(spend).toContainText(/\$0\.\d\d/)
  // The test sets a high cost on the old tasks, to reach a limit of 4 dollars.
  sql(`update ai_jobs set cost_usd = 5 where id = (select min(id) from ai_jobs where status = 'done')`)
  await spend.getByLabel('Monthly limit (USD)').fill('4')
  await spend.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()
  await expect(spend).toContainText('of $4 limit')
  await expect(spend.getByRole('img', { name: '100% of the limit' })).toBeVisible()

  await api.draft('AIL')
  await expect.poll(async () => (await api.call<{ state: string }>('GET', '/ai/status')).state, { timeout: 20_000 }).toBe('paused')
  await page.reload()
  await expect(page.getByRole('alert').filter({ hasText: /AI is paused since/ })).toContainText(
    'The monthly limit of $4 that you set in testgem is reached. Raise the limit, or wait for the next month.',
  )

  // With no limit the AI works again, and the task that waited runs.
  await spend.getByLabel('Monthly limit (USD)').fill('0')
  await spend.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('alert').filter({ hasText: /AI is paused since/ })).toBeHidden()
  await waiting('AIL', 2, 40_000)
  sql(`update ai_jobs set cost_usd = 0.01 where cost_usd = 5`)
})

test('a secret test data value never goes to the model', async () => {
  const secret = 'hunter2-secret-value'
  await api.project('AI Secrets', 'AIX')
  await api.newCase('AIX', 'Sign in with a password', [['Sign in with {password}.', 'The home page shows.']], {
    params: [{ key: 'password', type: 'secret', options: [] }],
    rows: [{ row_key: '', values: { password: secret } }],
  })
  const token = await api.token('secrets')
  await fakeAI.clear()
  // The error text of the test holds the secret value, as a real log can.
  await sendReport('AIX', token, [
    { title: 'login.spec.ts › signs in', tags: ['@AIX-TC1'], status: 'failed', error: `expected the home page after a sign-in with "${secret}"` },
  ])
  await expect.poll(async () => (await modelRequests('groups')).length, { timeout: 20_000 }).toBe(1)

  const sent = await fakeAI.requests()
  expect(sent.length).toBeGreaterThan(0)
  for (const r of sent) expect(r.system + r.user).not.toContain(secret)
  expect(sent.some((r) => r.user.includes('expected the home page after a sign-in with "[secret]"'))).toBe(true)
})

test('an admin chooses the model for a kind of task', async ({ page }) => {
  await page.goto('/admin/ai')
  await expect(page.getByLabel('Default model')).toHaveText('Claude Sonnet 5.5 (recommended)')
  await expect(page.getByLabel('Failure triage')).toHaveText('Claude Haiku 5.5')
  await page.getByLabel('Failure triage').click()
  await page.getByRole('option', { name: 'Same as the default' }).click()
  await expect(page.getByLabel('Failure triage')).toHaveText('Same as the default')
  await page.getByLabel('Default model').click()
  await page.getByRole('option', { name: 'Claude Opus 5.5' }).click()
  await expect(page.getByLabel('Default model')).toHaveText('Claude Opus 5.5')

  await api.project('AI Models', 'AIM')
  await api.newCase('AIM', 'Pay with a saved card')
  const token = await api.token('models')
  await fakeAI.clear()
  await sendReport('AIM', token, [{ title: 'checkout.spec.ts › pays', tags: ['@AIM-TC1'], status: 'failed', error: 'boom' }])
  await expect.poll(async () => (await modelRequests('groups')).length, { timeout: 20_000 }).toBe(1)
  expect((await modelRequests('groups')).at(-1)!.model).toBe('claude-opus-5-5')

  // Back to the models of a new install.
  await page.getByLabel('Default model').click()
  await page.getByRole('option', { name: /Claude Sonnet 5\.5/ }).click()
  await page.getByLabel('Failure triage').click()
  await page.getByRole('option', { name: 'Claude Haiku 5.5' }).click()
  await expect(page.getByLabel('Failure triage')).toHaveText('Claude Haiku 5.5')
})

test('an admin turns on the embeddings, and testgem makes one for each case', async ({ page }) => {
  await api.project('AI Embeddings', 'AIEMB')
  await api.newCase('AIEMB', 'Pay with a saved card', [['Open the checkout', 'The saved card shows']])
  const key = 'pa-e2e-key-9876'

  await page.goto('/admin/ai')
  const card = page.getByRole('region', { name: 'Embeddings' })
  await expect(card.getByLabel('Provider')).toHaveText('Off')
  await expect(card.getByLabel('API key')).toBeHidden()
  await card.getByLabel('Provider').click()
  await page.getByRole('option', { name: 'Voyage AI (recommended)' }).click()
  // The recommended model comes with the provider.
  await expect(card.getByLabel('Model')).toHaveText('Voyage 4 · $0.06 / 1M tokens')
  await expect(card.getByText('Off', { exact: true })).toBeVisible()

  // A key that the provider refuses pauses the embeddings, with the words of the provider.
  await card.getByLabel('API key').fill('pa-wrong-key')
  await card.getByRole('button', { name: 'Save key' }).click()
  await expect(card.getByRole('alert')).toContainText('The key does not work')
  await expect(card.getByRole('alert')).toContainText('401 · Provided API key is invalid.')
  await expect(card.getByText('Paused', { exact: true })).toBeVisible()

  await card.getByLabel('API key').fill(key)
  await card.getByRole('button', { name: 'Save key' }).click()
  await expect(card.getByText('The key works with voyage-4.')).toBeVisible()
  await expect(card.getByText('Saved key ends with 9876.')).toBeVisible()
  await expect(card.getByLabel('API key')).toHaveValue('')
  // The worker makes the embeddings by itself, and the card counts them.
  await expect(card.getByText(/^All \d+ cases ready$/)).toBeVisible({ timeout: 20_000 })
  await expect(card.getByText('On', { exact: true })).toBeVisible()
  const sent = await fakeEmbeddings.requests()
  expect(sent.some((r) => r.key === key && r.model === 'voyage-4' && r.texts.some((t) => t.includes('Pay with a saved card')))).toBe(true)
  // The database holds the key encrypted.
  expect(sql(`select value::text from settings where key = 'embed'`, `select value from settings where key = 'embed'`)).not.toContain(key)
  await expect(page.getByText('Embeddings: the title, tags, preconditions and steps of each case, with secrets masked.')).toBeVisible()
  await expect(page.getByRole('region', { name: 'Spend this month' }).getByText('Embeddings')).toBeVisible()

  // Another model asks first, then makes each embedding again.
  page.once('dialog', (d) => d.accept())
  await card.getByLabel('Model').click()
  await page.getByRole('option', { name: /^Voyage 4 Lite/ }).click()
  await expect(card.getByLabel('Model')).toHaveText('Voyage 4 Lite · $0.02 / 1M tokens')
  await expect
    .poll(async () => (await fakeEmbeddings.requests()).some((r) => r.model === 'voyage-4-lite' && r.texts.some((t) => t.includes('Pay with a saved card'))), { timeout: 20_000 })
    .toBe(true)
  await expect(card.getByText(/^All \d+ cases ready$/)).toBeVisible({ timeout: 20_000 })

  page.once('dialog', (d) => d.accept())
  await card.getByRole('button', { name: 'Remove key' }).click()
  await expect(page.getByText('The key is removed')).toBeVisible()
  await expect(card.getByText('Off', { exact: true })).toBeVisible()
  await expect(card.getByText('Saved key ends with 9876.')).toBeHidden()

  // Off removes the provider, and the line about the embeddings goes away.
  page.once('dialog', (d) => d.accept())
  await card.getByLabel('Provider').click()
  await page.getByRole('option', { name: 'Off' }).click()
  await expect(card.getByLabel('Provider')).toHaveText('Off')
  await expect(card.getByLabel('Model')).toBeHidden()
  await expect(page.getByText('Embeddings: the title')).toBeHidden()
})

test('an admin removes the key, and the AI is off again', async ({ page }) => {
  await page.goto('/admin/ai')
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Remove key' }).click()
  await expect(page.getByText('The key is removed')).toBeVisible()
  await expect(page.getByText('Not connected')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Test key' })).toBeHidden()

  await page.goto('/p/AIO/inbox')
  await expect(page.getByText('The AI is off.')).toBeVisible()
  // With no key, a failed CI run makes no AI work.
  await fakeAI.clear()
  const token = await api.token('off')
  await api.newCase('AIO', 'Pay with a saved card')
  await sendReport('AIO', token, [{ title: 'checkout.spec.ts › pays', tags: ['@AIO-TC1'], status: 'failed', error: 'boom' }])
  await page.waitForTimeout(1500)
  expect(await fakeAI.requests()).toHaveLength(0)
})
