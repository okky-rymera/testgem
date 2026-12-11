import { expect, type Page } from '@playwright/test'

import { baseURL } from '../playwright.config'
import { Api, fakeAI, fakeGitHub, goodAIKey, goodGitHubToken, pageAs, sendReport, sql, type T, test } from './lib'

// GitHub with a personal token: issue links, drafts from issues, the sync of
// issues and test code, and bug filing.
//
// GitHub is the stand-in in standins/server.mjs. Its one repository is
// acme/shop. The token and the AI key are settings for the whole install, so
// these tests run in order, and the end removes both again.

test.describe.configure({ mode: 'serial' })

let api: Api
test.beforeAll(async () => {
  api = await Api.admin()
  await fakeGitHub.reset()
  await fakeGitHub.issues(
    { number: 12, title: 'Pay with a saved card', body: 'The default saved card is pre-selected.' },
    { number: 30, title: 'Klarna for orders of $35 or more', body: 'Show Klarna at $35.' },
  )
  await fakeAI.mode('')
  await api.aiSettings({ api_key: goodAIKey })
})
test.afterAll(async () => {
  await api.aiSettings({ api_key: '', rules: { drift: { mode: 'notify', min_confidence: 0, locked: false } } })
  await api.call('PATCH', '/admin/github', { token: '' })
  await fakeGitHub.reset()
  await api.dispose()
})

async function waiting(key: string, count: number) {
  await expect
    .poll(async () => Object.values((await api.inbox(key)).counts).reduce((a, b) => a + b, 0), { timeout: 20_000, message: `waiting proposals in ${key}` })
    .toBe(count)
}

/** Selects "Sync now" on the Automation page and gives the box with the result. */
async function syncNow(page: Page, key: string) {
  await page.goto(`/p/${key}/automation`)
  await page.getByRole('button', { name: 'Sync now' }).click()
  const done = page.getByRole('status').filter({ hasText: 'Sync done.' })
  await expect(done).toBeVisible()
  return done
}

const proposal = (page: Page, title: string | RegExp) => page.getByRole('listitem').filter({ has: page.getByRole('heading', { name: title }) })

/** A Playwright test file with one test for the case KEY-TC1. */
const spec = (key: string, body: string) => `import { test } from '@playwright/test'

test('pays with a saved card', { tag: '@${key}-TC1' }, async ({ page }) => {
${body}
})
`
const payNow = `  await page.getByRole('button', { name: 'Pay now' }).click()`

/** The amber notice of a project that testgem cannot read the repository of. */
const githubBanner = (page: Page) => page.getByRole('alert').filter({ hasText: /GitHub/ })

test('before GitHub is connected, the screens say what is missing', async ({ page }) => {
  await api.project('GitHub Links', 'GHL', { repo_url: 'github.com/acme/shop' })
  await api.newCase('GHL', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  // An address with no repository name waits for a new address, not for GitHub.
  await api.project('Wrong Address', 'GHW', { repo_url: 'github.com/acme' })

  await page.goto('/admin/integrations')
  await expect(page.getByText('Not connected')).toBeVisible()
  const waiting = page.getByText(/names? a repository and waits? for GitHub: /)
  await expect(waiting).toContainText('GitHub Links')
  await expect(waiting).not.toContainText('Wrong Address')

  // The overview and the Automation page warn before anybody syncs, and the setup list says why.
  await page.goto('/p/GHL')
  await expect(githubBanner(page)).toContainText('GitHub is not connected. testgem cannot read the issues and the test code of this project.')
  await expect(page.getByRole('listitem', { name: 'Set the GitHub repository: to do' })).toContainText('acme/shop is set, but GitHub is not connected.')
  await githubBanner(page).getByRole('link', { name: 'Connect GitHub' }).click()
  await expect(page).toHaveURL(/\/admin\/integrations$/)
  await page.goto('/p/GHL/automation')
  await expect(githubBanner(page)).toContainText('GitHub is not connected.')

  // The Repository field warns too, and the project is still made.
  await page.goto('/p/GHL/settings')
  await expect(page.getByText('GitHub is not connected, so testgem cannot read this repository yet.')).toBeVisible()
  await page.goto('/')
  await page.getByRole('button', { name: 'New project' }).click()
  const dialog = page.getByRole('dialog', { name: 'New project' })
  await dialog.getByLabel('Repository (optional)').fill('github.com/acme/shop')
  await dialog.getByLabel('Repository (optional)').blur()
  await expect(dialog.getByText('GitHub is not connected, so testgem cannot read this repository yet.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  await page.goto('/p/GHL/cases/1')
  await page.getByLabel('Issue to link').fill('#12')
  await page.getByRole('button', { name: 'Add link' }).click()
  await expect(page.getByText('GitHub is not connected. An admin can connect it in Admin › Integrations.')).toBeVisible()

  const done = await syncNow(page, 'GHL')
  await expect(done).toContainText('not connected')
  await expect(page.getByText('No sync with GitHub yet')).toBeVisible()
})

test('an admin connects GitHub with a personal token, and testgem tests the token first', async ({ page }) => {
  await page.goto('/admin/integrations')
  // A token that GitHub refuses is not saved.
  await page.getByLabel('Personal access token').fill('ghp_expired')
  await page.getByRole('button', { name: 'Save token' }).click()
  await expect(page.getByRole('alert')).toHaveText('GitHub refused this token. Check that you copied all of it and that it has not expired.')
  await expect(page.getByText('Not connected')).toBeVisible()

  await page.getByLabel('Personal access token').fill(goodGitHubToken)
  await page.getByRole('button', { name: 'Save token' }).click()
  await expect(page.getByText('Connected as maya').first()).toBeVisible()
  await expect(page.getByLabel('Personal access token')).toHaveValue('')
  await expect(page.getByText('A token is saved (it ends with good). Paste a new token to replace it.')).toBeVisible()
  // testgem checked the repository of each project with the new token: no notice any more.
  await page.goto('/p/GHL')
  // The name in the path shows when the project (with its access to the repository) has loaded.
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('GitHub Links')
  await expect(githubBanner(page)).toBeHidden()
  // The database holds the token encrypted.
  expect(sql(`select value::text from settings where key = 'github'`, `select value from settings where key = 'github'`)).not.toContain(goodGitHubToken)
})

test('a member links GitHub issues to a case', async ({ page }) => {
  await page.goto('/p/GHL/cases/1')
  // By number, with the Enter key. The Enter key must not save the case.
  await page.getByLabel('Issue to link').fill('#12')
  await page.getByLabel('Issue to link').press('Enter')
  const issues = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Linked issues' }) })
  await expect(issues.getByRole('link', { name: '#12' })).toHaveAttribute('href', 'https://github.test/acme/shop/issues/12')
  await expect(issues).toContainText('Pay with a saved card')
  await expect(issues).toContainText('Open')
  await expect(page.getByLabel('Issue to link')).toHaveValue('')
  await expect(page.getByText(/Version 1 · saved/)).toBeVisible()

  // By address.
  await page.getByLabel('Issue to link').fill('https://github.test/acme/shop/issues/30')
  await page.getByRole('button', { name: 'Add link' }).click()
  await expect(issues.getByRole('link', { name: '#30' })).toBeVisible()
  await expect(issues).toContainText('Klarna for orders of $35 or more')

  // An issue that is not in the repository.
  await page.getByLabel('Issue to link').fill('#999')
  await page.getByRole('button', { name: 'Add link' }).click()
  await expect(page.getByText('GitHub has no issue #999 in acme/shop that the token can see.')).toBeVisible()

  await page.getByRole('button', { name: 'Remove the link to issue 30' }).click()
  await expect(issues.getByRole('link', { name: '#30' })).toBeHidden()
  await page.reload()
  await expect(issues.getByRole('link', { name: '#12' })).toBeVisible()
  await expect(issues.getByRole('link', { name: '#30' })).toBeHidden()
})

test('the AI checks the acceptance criteria of a linked issue against the steps of the case', async ({ page }) => {
  await page.goto('/p/GHL/cases/1')
  const issue = page.getByRole('group', { name: 'Issue 12' })
  await expect(issue).toBeVisible()
  await fakeAI.clear()
  await issue.getByRole('button', { name: 'Check acceptance criteria' }).click()
  await expect(page.getByText('The AI reads the issue now.')).toBeVisible()

  // The result shows below the issue: a step for a criterion that the case covers, and a gap.
  const criteria = issue.getByRole('list', { name: 'Acceptance criteria of issue 12' })
  await expect(criteria.getByRole('listitem')).toHaveCount(2, { timeout: 20_000 })
  await expect(issue).toContainText('The AI read 2 acceptance criteria')
  await expect(criteria.getByRole('listitem').nth(0)).toContainText('The default saved card is selected. · this case, step 1')
  await expect(criteria.getByRole('listitem').nth(1)).toContainText('An expired saved card cannot be used. · no step of this case covers it')
  // The model got the text of the issue and the steps of the case.
  const [request] = (await fakeAI.requests()).filter((r) => r.required.includes('criteria'))
  expect(request.user).toContain('The issue #12')
  expect(request.user).toContain('The test case GHL-TC1')
  // The check is not a change: the case has no new version, and the AI inbox has no proposal.
  await expect(page.getByText(/Version 1 · saved/)).toBeVisible()
  expect((await api.inbox('GHL')).items).toHaveLength(0)

  // For a gap, the draft dialog opens with the issue. The drafts go to the AI inbox, and the case is not saved.
  await issue.getByRole('button', { name: 'Draft cases for #12 with AI' }).click()
  const dialog = page.getByRole('dialog', { name: 'Draft cases with AI' })
  await expect(dialog.getByRole('tab', { name: 'From a GitHub issue' })).toHaveAttribute('aria-selected', 'true')
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // The case of this project is used by later tests, so this test does not change it.
  // The server test covers "a change of the case makes the check old".
  await expect(issue.getByRole('button', { name: 'Check again' })).toBeVisible()
})

test('the AI drafts cases from a GitHub issue, and an accepted draft is linked to the issue', async ({ page }) => {
  await api.project('GitHub Drafts', 'GHD', { repo_url: 'acme/shop' })
  await fakeAI.clear()

  await page.goto('/p/GHD/cases')
  await page.getByRole('button', { name: 'Draft cases with AI' }).click()
  const dialog = page.getByRole('dialog', { name: 'Draft cases with AI' })
  await dialog.getByRole('tab', { name: 'From a GitHub issue' }).click()
  await dialog.getByRole('textbox', { name: 'Issue' }).fill('#998')
  await dialog.getByRole('button', { name: 'Draft cases' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('GitHub has no issue #998 in acme/shop that the token can see.')
  await dialog.getByRole('textbox', { name: 'Issue' }).fill('#30')
  await dialog.getByRole('button', { name: 'Draft cases' }).click()
  await expect(page.getByText('The AI drafts the cases now.')).toBeVisible()
  await waiting('GHD', 2)
  // The model got the text of the issue.
  expect((await fakeAI.requests()).at(-1)!.user).toContain('Show Klarna at $35.')

  await page.goto('/p/GHD/inbox')
  const draft = proposal(page, 'Klarna shows for orders of $35 or more')
  await expect(draft.getByRole('link', { name: /#30/ })).toHaveAttribute('href', 'https://github.test/acme/shop/issues/30')
  await expect(draft).toContainText('Adds the case as Manual and links it to #30.')
  await draft.getByRole('button', { name: 'Accept case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()

  await page.goto('/p/GHD/cases/1')
  await expect(page.locator('section').filter({ has: page.getByRole('heading', { name: 'Linked issues' }) }).getByRole('link', { name: '#30' })).toBeVisible()
})

test('the sync drafts cases for the issues with the story label that have no case', async ({ page }) => {
  await api.project('GitHub Stories', 'GHS', { repo_url: 'acme/shop' })
  await api.newCase('GHS', 'A case with no issue', [['Do it.', 'It works.']])
  await fakeGitHub.issues({ number: 40, title: 'Gift cards', body: 'A customer pays with a gift card.', label: 'shop-story' })

  // The story label is a setting of the project.
  await page.goto('/p/GHS/settings')
  await page.getByLabel('Story label (optional)').fill('shop-story')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()

  let done = await syncNow(page, 'GHS')
  await expect(done).toContainText('1 issue with the label "shop-story" has no case. The AI drafts cases.')
  await expect(page.getByText(/Last sync with GitHub (just now|\d+ \w+ ago)/)).toBeVisible()
  await waiting('GHS', 2)

  await done.getByRole('link', { name: 'Open the AI inbox' }).click()
  await expect(page.getByRole('tab', { name: /^Coverage gaps\s*2$/ })).toBeVisible()
  const gap = proposal(page, 'Klarna shows for orders of $35 or more')
  await expect(gap).toContainText('Coverage gap')
  await expect(gap).toContainText('#40')

  // A second sync does not ask again for the same issue.
  done = await syncNow(page, 'GHS')
  await expect(done).not.toContainText('has no case')
  await waiting('GHS', 2)
})

/** A Playwright test file for the case KEY-TC1, with one test.step() for each step name. */
const stepSpec = (key: string, ...steps: string[]) =>
  spec(key, steps.map((name) => `  await test.step('${name}', async () => {\n  ${payNow}\n  })`).join('\n'))

test('the code does not follow the steps: the Automation tab shows it, and a lead accepts the update from the code', async ({ page, browser }) => {
  await api.project('GitHub Drift', 'GHC', { repo_url: 'acme/shop' })
  await api.newCase('GHC', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.member('Dee Tester', 'dee@example.test', 'tester', 'tester pass 1')
  // For this test a person decides. On a new install the rule is "accept and notify".
  await api.aiSettings({ rules: { drift: { mode: 'ask', min_confidence: 0, locked: false } } })
  await fakeGitHub.files({ 'tests/ghc.spec.ts': stepSpec('GHC', 'Select Pay now'), 'src/app.ts': 'export const app = 1\n' })

  // A lead says where the Playwright tests are.
  await page.goto('/p/GHC/settings')
  const code = page.getByRole('form', { name: 'Test code' })
  await code.getByLabel('Playwright folders').fill('tests')
  await expect(code.getByLabel('Compare the steps of Playwright tests')).toBeChecked()
  await code.getByRole('button', { name: 'Save test code settings' }).click()
  await expect(page.getByText(/^Saved. The folders and the branch count from the next sync/)).toBeVisible()

  // The sync finds the tag of the case in the code: the case is automated, with no report.
  let done = await syncNow(page, 'GHC')
  await expect(done).toContainText('1 case is automated now: testgem found its tags in the code.')

  // The Automation tab of the case shows the test, and that it follows the steps.
  await page.goto('/p/GHC/cases/1')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Select Pay now')
  await expect(page.getByRole('link', { name: 'tests/ghc.spec.ts:3' })).toHaveAttribute('href', 'https://github.com/acme/shop/blob/HEAD/tests/ghc.spec.ts#L3')
  await expect(page.getByRole('tabpanel')).toContainText('Follows the steps')
  // The flag is not a button when the code follows the steps.
  await expect(page.getByRole('button', { name: /Follows the steps/ })).toHaveCount(0)
  // The code is closed, because the steps say what the test does.
  await expect(page.getByLabel('Code of the test')).toBeHidden()
  await page.getByRole('button', { name: /^Show the code · \d+ lines$/ }).click()
  await expect(page.getByLabel('Code of the test')).toContainText("test.step('Select Pay now'")
  await expect(page.getByRole('button', { name: /^Hide the code/ })).toHaveAttribute('aria-expanded', 'true')
  // The case list shows the mark too.
  await page.goto('/p/GHC/cases')
  await expect(page.getByRole('link', { name: /^GHC-TC1\b/ })).toContainText('Follows steps')

  // Someone changes the step of the test in the repository. The sync asks no model.
  await fakeGitHub.files({ 'tests/ghc.spec.ts': stepSpec('GHC', 'Select Pay now and wait for the payment frame') })
  await fakeAI.clear()
  done = await syncNow(page, 'GHC')
  await expect(done).toContainText('The code of 1 test does not follow the steps of its case.')
  expect(await fakeAI.requests()).toHaveLength(0)

  // The case shows that its code does not follow it.
  await page.goto('/p/GHC/cases')
  await expect(page.getByRole('link', { name: /^GHC-TC1\b/ })).toContainText('Drifted')
  // The search page has a filter for the drifted cases, with their count.
  await page.goto('/p/GHC/search?status=drifted')
  await expect(page.getByRole('group', { name: 'Status' }).locator('label', { hasText: 'Drifted' })).toContainText('1')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/GHC-TC1/])
  await page.goto('/p/GHC/cases')
  await page.getByRole('link', { name: /^GHC-TC1\b/ }).click()
  await expect(page.getByText('The automated test of this case does not follow its steps, or testgem cannot find the test.')).toBeVisible()
  await page.getByRole('tab', { name: 'Automation' }).click()
  // The tab shows the steps of the code with no marks. The flag opens the differences.
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Select Pay now and wait for the payment frame')
  await expect(page.getByRole('button', { name: 'Update the case from the code' })).toBeHidden()
  await page.getByRole('button', { name: 'Differs from the steps · 1 difference' }).click()
  const diff = page.getByRole('dialog', { name: '1 difference between the case and the code' })
  const table = diff.getByRole('table', { name: 'Steps that differ' })
  await expect(table).toContainText('Select Pay now.')
  await expect(table).toContainText('Select Pay now and wait for the payment frame')
  await expect(table).toContainText('Different')
  // Only the rows that differ: a Playwright test has no Background to compare.
  await expect(diff.getByRole('table', { name: 'Preconditions that differ' })).toHaveCount(0)

  // A lead asks the AI to update the case from the code.
  await diff.getByRole('button', { name: 'Update the case from the code' }).click()
  await expect(page.getByText(/^The AI reads the code now/)).toBeVisible()
  await expect(diff).toBeHidden()
  await waiting('GHC', 1)
  // The model got the code and its step names.
  const sent = (await fakeAI.requests()).at(-1)!
  expect(sent.user).toContain('1. Select Pay now and wait for the payment frame')

  // A tester cannot decide a change to an existing case.
  const tester = await pageAs(browser, 'dee@example.test', 'tester pass 1')
  await tester.goto('/p/GHC/inbox')
  await expect(tester.getByRole('listitem').filter({ hasText: 'Test code' })).toContainText('A lead or an admin decides this kind.')
  await expect(tester.getByRole('button', { name: 'Update case' })).toBeHidden()
  await tester.context().close()

  // The proposal shows what goes away and what comes.
  await page.goto('/p/GHC/inbox')
  const drift = page.getByRole('listitem').filter({ hasText: 'Test code' })
  await expect(drift).toContainText('Removed: ')
  await expect(drift).toContainText('Select Pay now.')
  await expect(drift).toContainText('Added: ')
  await expect(drift).toContainText('Select Pay now and wait for the payment frame.')
  await expect(drift).toContainText('Updates GHC-TC1. The old version stays in the case history.')
  await drift.getByRole('button', { name: 'Update case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()

  // The case has a new version from the AI, and its code follows it again, with no sync.
  await page.goto('/p/GHC/cases/1')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  await expect(page.getByText('Follows steps', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('Follows the steps')
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('AI suggestion · accepted by Maya Admin')
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('Update from the code')

  // A test that only moved to another line still follows the steps.
  await fakeGitHub.files({
    'tests/ghc.spec.ts': stepSpec('GHC', 'Select Pay now and wait for the payment frame').replace("test('pays", "test('a new test above', async () => {})\n\ntest('pays"),
  })
  done = await syncNow(page, 'GHC')
  await expect(done).toContainText('All in sync with acme/shop.')
  await waiting('GHC', 0)

  // With the compare off, the tab shows the steps of the code with no flag to open, and the case is "Automated".
  await page.goto('/p/GHC/settings')
  await page.getByRole('form', { name: 'Test code' }).getByLabel('Compare the steps of Playwright tests').uncheck()
  await page.getByRole('form', { name: 'Test code' }).getByRole('button', { name: 'Save test code settings' }).click()
  await expect(page.getByText(/^Saved. The folders and the branch count from the next sync/)).toBeVisible()
  await page.goto('/p/GHC/cases/1')
  await expect(page.getByText('Automated', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('Not compared')
  await expect(page.getByText('The compare of Playwright tests is off in the project settings.')).toBeVisible()
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Select Pay now and wait for the payment frame')
  await expect(page.getByRole('button', { name: /Differs from the steps/ })).toHaveCount(0)
})

test('update from the code with the rule of a new install: the update is done at once, and a person can undo it', async ({ page }) => {
  await api.aiSettings({ rules: { drift: { mode: 'notify', min_confidence: 0, locked: false } } })
  await api.project('GitHub Drift Auto', 'GHA', { repo_url: 'acme/shop' })
  await api.newCase('GHA', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  const token = await api.token('drift-auto')
  // No test folders: the report of CI links the test of the case.
  await fakeGitHub.files({ 'tests/gha.spec.ts': stepSpec('GHA', 'Select Pay now and wait for the payment frame') })
  await sendReport('GHA', token, [{ title: 'gha.spec.ts › pays with a saved card', tags: ['@GHA-1'], status: 'passed', file: 'tests/gha.spec.ts', line: 3 }])
  await syncNow(page, 'GHA')

  await page.goto('/p/GHA/cases/1')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await page.getByRole('button', { name: /^Differs from the steps/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Update the case from the code' }).click()
  // The rule accepts the update. A notice stays in the inbox.
  await expect.poll(async () => (await api.inbox('GHA')).items.filter((i) => i.notice).length, { timeout: 20_000 }).toBe(1)

  await page.goto('/p/GHA/inbox')
  const notice = page.getByRole('listitem').filter({ hasText: 'Test code' })
  await expect(notice).toContainText(/A rule accepted this change .*You can undo it for 7 days\./)
  await expect(notice.getByRole('button', { name: 'Mark as seen' })).toBeVisible()

  // The case has the new steps already. Its history offers the undo.
  await page.goto('/p/GHA/cases/1')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await expect(page.getByText('The automated test of this case does not follow its steps, or testgem cannot find the test.')).toBeHidden()
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('AI · accepted automatically')
  await page.getByRole('button', { name: /^v2/ }).click()
  await expect(page.getByText(/Can be undone for \d more days?/)).toBeVisible()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Undo this change' }).click()
  await expect(page.getByText('The change is undone')).toBeVisible()
  // The undo is a new version with the old content, which does not follow the code.
  await expect(page.getByRole('tab', { name: 'History · 3' })).toBeVisible()
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now.')
  await expect(page.getByText('The automated test of this case does not follow its steps, or testgem cannot find the test.')).toBeVisible()
})

test('"Edit first": a lead changes the text of an update from the code, then accepts it', async ({ page }) => {
  await api.project('GitHub Edit First', 'GHE', { repo_url: 'acme/shop' })
  await api.newCase('GHE', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.call('POST', '/projects/GHE/shared-steps', { title: 'Sign in', steps: [{ action: 'Sign in as a customer.', expected: 'The account page shows.' }], params: [] })
  await api.aiSettings({ rules: { drift: { mode: 'ask', min_confidence: 0, locked: false } } })
  await api.call('PATCH', '/projects/GHE', { playwright_dirs: ['tests'] })
  // The test has two step names. The case has one step.
  await fakeGitHub.files({ 'tests/ghe.spec.ts': stepSpec('GHE', 'Select Pay now', 'Wait for the confirmation') })
  await syncNow(page, 'GHE')
  await api.call('POST', '/projects/GHE/cases/1/code-update')
  await waiting('GHE', 1)

  await page.goto('/p/GHE/inbox')
  const drift = page.getByRole('listitem').filter({ hasText: 'Test code' })
  await drift.getByRole('button', { name: /^Edit first/ }).click()
  const dialog = page.getByRole('dialog', { name: 'Edit the proposal for GHE-TC1' })
  // The dialog starts with the text of the AI.
  await expect(dialog.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await dialog.getByLabel('Step 1 action').fill('Select Pay now.')
  await dialog.getByLabel('Step 1 expected result').fill('The payment frame shows "Ready".')
  await dialog.getByRole('button', { name: '+ Add step' }).click()
  await dialog.getByLabel('Step 2 action').fill('Wait for the confirmation.')
  await dialog.getByLabel('Step 2 expected result').fill('The order is confirmed.')
  // The picker of shared steps takes the place of the proposal in the same popup. Esc goes back, and the text stays.
  await dialog.getByRole('button', { name: '+ Insert shared steps' }).click()
  const picker = page.getByRole('dialog', { name: 'Insert shared steps' })
  await expect(picker).toContainText('Into the steps of the proposal for GHE-TC1.')
  await expect(picker.getByRole('option', { name: /GHE-S1.*Sign in/ })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Escape')
  await expect(dialog.getByLabel('Step 2 action')).toHaveValue('Wait for the confirmation.')
  await dialog.getByRole('button', { name: '+ Insert shared steps' }).click()
  await picker.getByRole('button', { name: 'Insert shared step' }).click()
  await expect(dialog.getByRole('group', { name: 'Step 3' })).toContainText('GHE-S1')
  await dialog.getByRole('button', { name: 'Delete step 3' }).click()
  await dialog.getByRole('button', { name: 'Accept with these changes' }).click()
  await expect(page.getByText('Updated GHE-TC1 with your changes')).toBeVisible()
  await expect(drift).toBeHidden()

  // The case has the text of the person, as one new version. Its code follows it now.
  await page.goto('/p/GHE/cases/1')
  await expect(page.getByLabel('Step 1 expected result')).toHaveValue('The payment frame shows "Ready".')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Wait for the confirmation.')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  await expect(page.getByText('The automated test of this case does not follow its steps, or testgem cannot find the test.')).toBeHidden()
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('a person changed the proposal before the accept')
})

test('a Gherkin scenario: the Background is compared with the preconditions, and the flag opens the differences', async ({ page }) => {
  await api.project('GitHub Gherkin', 'GHG', { repo_url: 'acme/shop' })
  await api.call('PATCH', '/projects/GHG', { gherkin_dirs: ['features'] })
  const folder = await api.call<T.Folder>('POST', '/projects/GHG/folders', { name: 'Checkout', parent_id: null, kind: 'case', description: null })
  await api.call('PATCH', `/projects/GHG/folders/${folder.id}`, {
    name: null,
    description: null,
    preconditions: [{ text: 'The shop has an item in stock.', steps: [] }],
    preconditions_rev: folder.preconditions_rev,
  })
  await api.newCase('GHG', 'Pay with a saved card', [['I select Pay now.', 'The order is confirmed.']], {
    folder_id: folder.id,
    preconditions: [{ text: 'The customer has a saved card.', steps: [] }],
  })
  // The Background has the precondition of the folder on its second line, and one line that the case does not have.
  await fakeGitHub.files({
    'features/pay.feature': `Feature: Pay

  Background:
    Given the customer is signed in
    And the shop has an item in stock

  @GHG-TC1
  Scenario: Pay with a saved card
    When I select Pay now
    Then the order is confirmed
`,
  })
  await syncNow(page, 'GHG')

  // The tab shows the Background and the scenario as the code has them.
  await page.goto('/p/GHG/cases/1')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('list', { name: 'Background of the scenario' })).toContainText('the customer is signed in')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('I select Pay now')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Then the order is confirmed')

  // The steps are the same. Two preconditions differ: a line with no precondition, and a precondition with no line.
  await page.getByRole('button', { name: 'Differs from the steps · 2 differences' }).click()
  const diff = page.getByRole('dialog', { name: '2 differences between the case and the code' })
  const pre = diff.getByRole('table', { name: 'Preconditions that differ' })
  await expect(pre.getByRole('row')).toHaveCount(3)
  await expect(pre.getByRole('row').nth(1)).toContainText('No precondition')
  await expect(pre.getByRole('row').nth(1)).toContainText('the customer is signed in')
  await expect(pre.getByRole('row').nth(2)).toContainText('The customer has a saved card.')
  await expect(pre.getByRole('row').nth(2)).toContainText('No line')
  // The line of the folder matches, in another order. The steps match too.
  await expect(diff).not.toContainText('The shop has an item in stock.')
  await expect(diff.getByRole('table', { name: 'Steps that differ' })).toHaveCount(0)
  await expect(diff).toContainText('2 other rows are the same.')
  await diff.getByRole('button', { name: 'Close' }).first().click()
  await expect(diff).toBeHidden()

  // An edit that is not saved stops the update: the AI reads the saved case.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await page.getByLabel('Title').fill('Pay with a saved Visa card')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await page.getByRole('button', { name: /^Differs from the steps/ }).click()
  await expect(diff.getByRole('button', { name: 'Update the case from the code' })).toBeDisabled()
  await expect(diff).toContainText('Save the case first: the AI reads the saved case.')
})

test('when the test is gone from the code, a person decides if the case is manual again', async ({ page }) => {
  // GHA-TC1 is automated, and its test is in tests/gha.spec.ts.
  await fakeGitHub.files({ 'tests/gha.spec.ts': `import { test } from '@playwright/test'\n\ntest('another test', async () => {})\n` })
  const before = (await api.inbox('GHA')).items.length
  const done = await syncNow(page, 'GHA')
  await expect(done).toContainText('1 test is not in the code any more. See the AI inbox.')

  await page.goto('/p/GHA/inbox')
  const gone = proposal(page, 'The test of GHA-TC1 is not in the code any more')
  await expect(gone).toContainText('testgem cannot find a test with the tag @GHA-TC1')
  await expect(gone).toContainText('Removed: tests/gha.spec.ts')
  await expect(gone).toContainText('Marks the case as Manual.')
  expect((await api.inbox('GHA')).items.length).toBe(before + 1)
  // No rule accepts this kind. A person selects it.
  await gone.getByRole('button', { name: 'Mark manual' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()
  await page.goto('/p/GHA/cases')
  await expect(page.getByRole('link', { name: /^GHA-TC1\b/ })).toContainText('Manual')
})

test('when the text of a linked issue changes, the AI proposes an update of the case', async ({ page }) => {
  // GHL-TC1 is linked to issue 12.
  let done = await syncNow(page, 'GHL')
  await expect(done).toContainText('testgem checked 1 linked issues')

  await fakeGitHub.issues({ number: 12, title: 'Pay with a saved card', body: 'The default saved card is pre-selected. An expired card cannot be used.' })
  await fakeAI.clear()
  done = await syncNow(page, 'GHL')
  await expect(done).toContainText('1 linked issue changed. The AI checks the cases.')
  await waiting('GHL', 1)
  expect((await fakeAI.requests()).at(-1)!.user).toContain('An expired card cannot be used.')

  await done.getByRole('link', { name: 'Open the AI inbox' }).click()
  const change = page.getByRole('listitem').filter({ hasText: 'Story changed' })
  await expect(change.getByRole('link', { name: /#12/ })).toBeVisible()
  await expect(change).toContainText('Updates GHL-TC1. The old version stays in the case history.')
  await change.getByRole('button', { name: 'Update case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()

  await page.goto('/p/GHL/cases/1')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('Story change')
})

test('the sync finds steps that repeat, and a lead makes them a shared step', async ({ page }) => {
  await api.project('GitHub Duplicates', 'GHU')
  const signIn: [string, string][] = [
    ['Open the sign-in page.', 'The form shows.'],
    ['Enter the email and the password.', 'The fields hold the values.'],
    ['Select Sign in.', 'The home page shows.'],
  ]
  await api.newCase('GHU', 'Pay with a saved card', [...signIn, ['Select Pay now.', 'The order is confirmed.']])
  await api.newCase('GHU', 'Refund an order', [...signIn, ['Select Refund.', 'The refund is made.']])

  const done = await syncNow(page, 'GHU')
  await expect(done).toContainText('1 group of steps repeats in more than one case. See the AI inbox.')

  await done.getByRole('link', { name: 'Open the AI inbox' }).click()
  const dup = proposal(page, /^Make ".*" a shared step$/)
  await expect(dup).toContainText('Duplicate')
  await expect(dup).toContainText('2 cases write these same 3 steps out by hand.')
  await expect(dup).toContainText('Open the sign-in page.')
  await dup.getByRole('button', { name: 'Create shared step' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()

  // The shared step exists, and the 2 cases use it in place of their own steps.
  await page.goto('/p/GHU/shared')
  const item = page.getByRole('link', { name: /^GHU-S1\b/ })
  await expect(item).toContainText('3 steps')
  await expect(item).toContainText('2 cases')
  await page.goto('/p/GHU/cases/1')
  const first = page.getByRole('group', { name: 'Step 1' })
  await expect(first).toContainText('GHU-S1')
  await expect(first.getByRole('button', { name: '3 steps of GHU-S1' })).toBeVisible()
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Select Pay now.')
  await expect(page.getByLabel('Step 3 action')).toBeHidden()

  // A second sync does not find the same steps again.
  const again = await syncNow(page, 'GHU')
  await expect(again).not.toContainText('repeats in more than one case')
})

test('a tester files a bug on GitHub from a failed result', async ({ page }) => {
  await api.project('GitHub Bugs', 'GHB', { repo_url: 'acme/shop' })
  await api.newCase('GHB', 'Pay with a card', [['Pay with {card} and the PIN {pin}.', 'The order is confirmed.']], {
    params: [
      { key: 'card', type: 'text', options: [] },
      { key: 'pin', type: 'secret', options: [] },
    ],
    rows: [{ row_key: '', values: { card: 'Visa', pin: 'pin-4711-secret' } }],
  })
  const run = await api.call<T.Run>('POST', '/projects/GHB/runs', {
    name: 'Bug run',
    run_type_id: null,
    environment: 'staging',
    build: '',
    case_numbers: [1],
    repeat_run: null,
    repeat_only_failed: false,
    assignee_id: null,
    split_between: [],
  })
  await api.call('PUT', `/projects/GHB/runs/1/results/${run.items[0].results[0].id}`, { status: 'failed', actual: 'The total shows in EUR.', step_marks: {} })
  await fakeAI.clear()

  await page.goto('/p/GHB/runs/1')
  await page.getByRole('button', { name: 'File a bug' }).click()
  const dialog = page.getByRole('dialog', { name: 'File a bug' })
  // The AI writes the report. The person can change it before it goes to GitHub.
  await expect(dialog.getByLabel('Title')).toHaveValue('Order page shows the wrong currency')
  await expect(dialog).toContainText('The AI wrote this report')
  await expect(dialog.getByLabel('Description (Markdown)')).toHaveValue(/Wrong currency\./)
  // The model got the note of the tester and the plain value of the row, not the secret value.
  const sent = (await fakeAI.requests()).at(-1)!
  expect(sent.user).toContain('The total shows in EUR.')
  expect(sent.user).toContain('Visa')
  expect(sent.user).not.toContain('pin-4711-secret')

  await dialog.getByLabel('Title').fill('Checkout shows the total in EUR')
  await dialog.getByRole('button', { name: 'Create GitHub issue' }).click()
  await expect(page.getByText('The bug is filed on GitHub')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Bug on GitHub: #500' })).toHaveAttribute('href', 'https://github.test/acme/shop/issues/500')

  // GitHub got the issue, with a link back to the run and with no secret value.
  const created = await fakeGitHub.created()
  expect(created).toHaveLength(1)
  expect(created[0].title).toBe('Checkout shows the total in EUR')
  expect(created[0].body).toContain(`From testgem: ${baseURL}/p/GHB/runs/1`)
  expect(created[0].body).not.toContain('pin-4711-secret')

  // The link can be removed, and an existing issue can be linked in its place.
  await page.getByRole('button', { name: 'Remove the link to the bug' }).click()
  await expect(page.getByRole('link', { name: /Bug on GitHub/ })).toBeHidden()
  await page.getByLabel('Existing issue').fill('#12')
  await page.getByRole('button', { name: 'Link', exact: true }).click()
  await expect(page.getByRole('link', { name: 'Bug on GitHub: #12' })).toBeVisible()

  // The report of the closed run shows the bug next to the failure.
  await page.getByRole('button', { name: 'Close run & report' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close run' }).click()
  const report = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Failures, grouped by cause' }) })
  await expect(report.getByRole('link', { name: '#12' })).toBeVisible()
})

test('the AI picks the cases of a run for what changed in the repository, and a person changes the list', async ({ page }) => {
  await api.project('GitHub Picks', 'GHP', { repo_url: 'acme/shop' })
  await api.newCase('GHP', 'Add a product to the cart', [['Select Add to cart.', 'The cart has one product.']])
  await api.newCase('GHP', 'Search for a product', [['Search for "mug".', 'The mug shows.']])
  await api.newCase('GHP', 'Sign in', [['Sign in.', 'The account page shows.']], { tags: ['smoke'] })
  await fakeGitHub.commit('aaa111')

  // A lead makes a run type where the AI picks the cases.
  await page.goto('/p/GHP/settings')
  await page.getByRole('button', { name: 'Add run type' }).click()
  const form = page.getByRole('dialog', { name: 'Add run type' })
  await form.getByLabel('Name').fill('Changed')
  await form.getByLabel('Which cases').click()
  await page.getByRole('option', { name: 'The AI picks the cases for what changed' }).click()
  await expect(form.getByText('The person can change the list before the run starts.')).toBeVisible()
  await form.getByLabel('Always include the cases with these tags (optional)').fill('smoke')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row', { name: /^Changed/ })).toContainText('The AI picks the cases for what changed, and always the cases tagged smoke')

  // The first run of the type: nothing to compare with, so the list has all cases.
  await page.goto('/p/GHP/runs')
  await page.getByRole('button', { name: 'Start a run' }).click()
  let dialog = page.getByRole('dialog', { name: 'New run' })
  await dialog.getByRole('radio', { name: /^Changed/ }).click()
  await expect(dialog.getByRole('button', { name: 'Start run' })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Ask the AI to pick the cases' }).click()
  let list = dialog.getByRole('list', { name: 'Cases that the AI picked' })
  await expect(list.getByRole('listitem')).toHaveCount(3, { timeout: 20_000 })
  await expect(dialog.getByText('No run of this type has a commit to compare with yet. The list has all cases.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Start run' }).click()
  await expect(page).toHaveURL(/\/p\/GHP\/runs\/1$/)

  // A commit changes the cart page. The AI picks the cart case, and "smoke" comes with it.
  await fakeGitHub.commit('bbb222', ['src/pages/cart.tsx'])
  await fakeAI.clear()
  await page.goto('/p/GHP/runs')
  await page.getByRole('button', { name: 'New run' }).click()
  dialog = page.getByRole('dialog', { name: 'New run' })
  await dialog.getByRole('radio', { name: /^Changed/ }).click()
  await dialog.getByRole('button', { name: 'Ask the AI again' }).click()
  list = dialog.getByRole('list', { name: 'Cases that the AI picked' })
  await expect(dialog.getByText('1 file changed since RUN-1.')).toBeVisible({ timeout: 20_000 })
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await expect(list.getByRole('listitem').nth(0)).toContainText('Add a product to the cart')
  await expect(list.getByRole('listitem').nth(0)).toContainText('src/pages/cart.tsx changed.')
  await expect(list.getByRole('listitem').nth(1)).toContainText('Always in a run of this type: it has the tag "smoke".')
  // The model got the file and the titles of the cases, not their steps.
  const sent = (await fakeAI.requests()).at(-1)!
  expect(sent.user).toContain('- src/pages/cart.tsx (modified)')
  expect(sent.user).toContain('2 | Search for a product')
  expect(sent.user).not.toContain('Select Add to cart.')

  // The person takes "Sign in" out and adds "Search for a product".
  await list.getByRole('checkbox', { name: /Sign in/ }).click()
  await dialog.getByLabel('Add another case').fill('search')
  await dialog.getByRole('button', { name: 'Add Search for a product' }).click()
  await expect(list.getByRole('listitem').nth(2)).toContainText('You added this case.')
  await expect(dialog.getByText('2 cases', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Start run' }).click()
  await expect(page).toHaveURL(/\/p\/GHP\/runs\/2$/)

  // The run page says why each case is in the run.
  await expect(page.getByText('Why in this run: src/pages/cart.tsx changed.')).toBeVisible()
  const run = await api.call<T.Run>('GET', '/projects/GHP/runs/2')
  expect(run.items.map((i) => [i.case_number, i.pick_reason])).toEqual([
    [1, 'src/pages/cart.tsx changed.'],
    [2, 'A person added this case to the run.'],
  ])
})

test('a repository that the token cannot see, and a token that GitHub starts to refuse', async ({ page }) => {
  // The Repository field checks a new address when the person leaves it. The save still works.
  await page.goto('/p/GHL/settings')
  const repo = page.getByLabel('Repository', { exact: true })
  // An address with no repository name.
  await repo.fill('github.com/acme')
  await repo.blur()
  await expect(page.getByText('This is not the address of a GitHub repository. Enter it as github.com/owner/name.')).toBeVisible()
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()
  await page.goto('/p/GHL')
  await expect(githubBanner(page)).toContainText('The repository address is not the address of a GitHub repository.')
  await expect(githubBanner(page).getByRole('link', { name: 'Check the address' })).toBeVisible()

  // An address that the token cannot see.
  await page.goto('/p/GHL/settings')
  await repo.fill('github.com/acme/secret')
  await repo.blur()
  await expect(page.getByText('The GitHub token cannot see this repository. Check the address, or give the token access on GitHub.')).toBeVisible()
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()
  await page.goto('/admin/integrations')
  const unseen = page.getByRole('list', { name: 'Repositories that the token cannot see' })
  await expect(unseen.getByRole('listitem').filter({ hasText: 'GitHub Links' })).toContainText('acme/secret')
  await page.goto('/p/GHL')
  await expect(githubBanner(page)).toContainText('The GitHub token cannot see acme/secret.')
  await githubBanner(page).getByRole('link', { name: 'Check the address' }).click()
  await expect(page).toHaveURL(/\/p\/GHL\/settings$/)
  await repo.fill('github.com/acme/shop')
  await repo.blur()
  await expect(page.getByText('testgem can read this repository.')).toBeVisible()
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()

  // The token expires: the next sync finds it, and the screens say it before the next "Sync now".
  await fakeGitHub.refuse(true)
  await syncNow(page, 'GHL')
  await page.goto('/p/GHL')
  await expect(githubBanner(page)).toContainText(/GitHub refused the token on .+\. The sync of issues and test code stopped\./)
  await expect(githubBanner(page).getByRole('link', { name: 'Add a new token' })).toBeVisible()
  await page.goto('/admin/integrations')
  await expect(page.getByText('Token refused')).toBeVisible()
  const refused = page.getByRole('alert').filter({ hasText: 'GitHub refused the token' })
  await expect(refused).toContainText('401 · Bad credentials')
  await refused.getByRole('button', { name: 'Test token' }).click()
  await expect(page.getByText('GitHub still refuses the token.')).toBeVisible()

  // GitHub takes the token again (for example, the owner of the token renewed it).
  await fakeGitHub.refuse(false)
  await refused.getByRole('button', { name: 'Test token' }).click()
  await expect(page.getByText('The token works.')).toBeVisible()
  await expect(page.getByText('Connected as maya').first()).toBeVisible()
  await page.goto('/p/GHL')
  await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText('GitHub Links')
  await expect(githubBanner(page)).toBeHidden()
})

test('an admin disconnects GitHub', async ({ page }) => {
  await page.goto('/admin/integrations')
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Disconnect' }).click()
  await expect(page.getByText('Disconnected')).toBeVisible()
  await expect(page.getByText('Not connected')).toBeVisible()

  const done = await syncNow(page, 'GHL')
  await expect(done).toContainText('not connected')
})
