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
  await api.aiSettings({ api_key: '' })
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
  // The name in the main menu shows when the project (with its access to the repository) has loaded.
  await expect(page.getByRole('navigation', { name: 'Main' })).toContainText('GitHub Links')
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
  await expect(issues.getByRole('group', { name: 'Issue 12' })).toContainText('Pay with a saved card')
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

  // A closed issue is linked, but hidden until "1 closed" shows it.
  await fakeGitHub.issues({ number: 31, title: 'The old checkout page', state: 'closed' })
  await page.getByLabel('Issue to link').fill('#31')
  await page.getByRole('button', { name: 'Add link' }).click()
  await expect(page.getByText('Linked #31. It is closed, so it is hidden.')).toBeVisible()
  await expect(issues.getByRole('group', { name: 'Issue 31' })).toBeHidden()
  await issues.getByRole('button', { name: '1 closed' }).click()
  await expect(issues.getByRole('group', { name: 'Issue 31' })).toContainText('The old checkout page')
  await issues.getByRole('button', { name: 'Hide closed' }).click()
  await expect(issues.getByRole('group', { name: 'Issue 31' })).toBeHidden()

  // The linked issues are above the tabs, so they show on each tab.
  await page.getByRole('tab', { name: 'History' }).click()
  await expect(issues.getByRole('link', { name: '#12' })).toBeVisible()
  await page.getByRole('tab', { name: 'Steps & data' }).click()

  // A shown closed issue can be removed; later tests count the links of this case.
  await issues.getByRole('button', { name: '1 closed' }).click()
  await page.getByRole('button', { name: 'Remove the link to issue 31' }).click()
  await expect(issues.getByRole('group', { name: 'Issue 31' })).toBeHidden()
  await expect(issues.getByRole('button', { name: 'Hide closed' })).toBeHidden()

  await page.getByRole('button', { name: 'Remove the link to issue 30' }).click()
  await expect(issues.getByRole('link', { name: '#30' })).toBeHidden()
  await page.reload()
  await expect(issues.getByRole('link', { name: '#12' })).toBeVisible()
  await expect(issues.getByRole('link', { name: '#30' })).toBeHidden()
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

/**
 * A Playwright test file for the case KEY-TC1 with one step. The step has one check (an expect call), but not
 * with check: false. note goes into the code as a comment: the AI stand-in says that a test follows its case
 * when its code has "same meaning" in it.
 */
const checkSpec = (key: string, step: string, opts: { check?: boolean; note?: string } = {}) =>
  spec(
    key,
    `  await test.step('${step}', async () => {${opts.note ? `\n    // ${opts.note}` : ''}\n  ${payNow}${
      opts.check === false ? '' : `\n    await expect(page.getByText('Order confirmed')).toBeVisible()`
    }\n  })`,
  )

/** Waits until the check of the test of KEY-TC1 has this result ("same", "differs", "waiting"). */
async function compareIs(key: string, compare: string) {
  await expect
    .poll(async () => (await api.call<T.CaseCode>('GET', `/projects/${key}/cases/1/code`)).compare, { timeout: 20_000, message: `the check of ${key}-TC1` })
    .toBe(compare)
}

/** The check of the open test, in the Automation tab of the case. */
const review = (page: Page) => page.getByRole('region', { name: 'Check of the test' })
/** Opens the steps of the open test. */
const openSteps = (page: Page) => review(page).getByRole('button', { name: /^What the test does/ }).click()

test('a changed test: the AI accepts a change that follows the case, a missing check goes to a person, and a lead decides', async ({ page, browser }) => {
  await api.project('GitHub Drift', 'GHC', { repo_url: 'acme/shop' })
  await api.newCase('GHC', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.member('Dee Tester', 'dee@example.test', 'tester', 'tester pass 1')
  await fakeGitHub.files({ 'tests/ghc.spec.ts': checkSpec('GHC', 'Select Pay now'), 'src/app.ts': 'export const app = 1\n' })

  // A lead says where the Playwright tests are.
  await page.goto('/p/GHC/settings')
  const code = page.getByRole('form', { name: 'Test code' })
  await code.getByLabel('Playwright folders').fill('tests')
  await expect(code.getByLabel('Check Playwright tests against their cases')).toBeChecked()
  await code.getByRole('button', { name: 'Save test code settings' }).click()
  await expect(page.getByText(/^Saved. The folders and the branch count from the next sync/)).toBeVisible()

  // The sync finds the tag of the case in the code: the case is automated, with no report. The step of the
  // test has the words of the step of the case, so the test follows the case with no AI call.
  await fakeAI.clear()
  let done = await syncNow(page, 'GHC')
  await expect(done).toContainText('1 case is automated now: testgem found its tags in the code.')
  expect(await fakeAI.requests()).toHaveLength(0)

  // The Automation tab of the case shows the test, and that it follows the case.
  await page.goto('/p/GHC/cases/1')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('group', { name: 'The test of this case' })).toContainText('pays with a saved card')
  // The steps of the test and its code are closed: the result comes first.
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toHaveCount(0)
  await openSteps(page)
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Select Pay now')
  await expect(page.getByRole('link', { name: 'Open on GitHub' })).toHaveAttribute('href', 'https://github.com/acme/shop/blob/HEAD/tests/ghc.spec.ts#L3')
  await expect(page.getByRole('tabpanel')).toContainText('This test follows the guide')
  await expect(page.getByRole('tabpanel')).toContainText('The steps have the same words')
  await expect(page.getByLabel('Code of the test')).toBeHidden()
  await page.getByRole('button', { name: /^Code · \d+ lines$/ }).click()
  await expect(page.getByRole('tabpanel')).toContainText('tests/ghc.spec.ts:3')
  await expect(page.getByLabel('Code of the test')).toContainText("test.step('Select Pay now'")
  await expect(page.getByRole('button', { name: /^Code · / })).toHaveAttribute('aria-expanded', 'true')

  // "Steps & data" shows the steps of the case, and says how many tests the case has.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now.')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toBeHidden()
  await expect(page.getByText(/^1 test for this case·See the tests$/)).toBeVisible()
  await page.getByRole('link', { name: 'See the tests' }).click()
  await expect(review(page)).toContainText('This test follows the guide')
  // The case list shows the mark too.
  await page.goto('/p/GHC/cases')
  await expect(page.getByRole('link', { name: /^GHC-TC1\b/ })).toContainText('Follows steps')

  // Someone gives the step of the test another name. No rule of testgem finds a problem, so the AI reads the
  // case, the approved test and the test now. It says that the test still follows the case.
  await fakeGitHub.files({ 'tests/ghc.spec.ts': checkSpec('GHC', 'Choose Pay now', { note: 'same meaning' }) })
  await fakeAI.clear()
  done = await syncNow(page, 'GHC')
  await expect(done).toContainText('1 test is new or changed. The AI checks if it still follows the case. Until then the case shows "Not checked".')
  await compareIs('GHC', 'same')
  const asked = (await fakeAI.requests()).at(-1)!
  expect(asked.user).toContain('1. Select Pay now. => The order is confirmed.')
  expect(asked.user).toContain('<<<APPROVED')
  expect(asked.user).toContain("test.step('Choose Pay now'")
  await waiting('GHC', 0)

  // The Automation page lists the check, with the change that the AI accepted.
  await page.goto('/p/GHC/automation')
  const checks = page.getByRole('list', { name: 'Code checks' })
  const byAI = checks.getByRole('listitem').filter({ hasText: 'Accepted by AI' })
  await expect(byAI).toContainText('GHC-TC1')
  await expect(byAI).toContainText('The test does what the case says.')
  await byAI.getByRole('button', { name: 'Show the change' }).click()
  const change = byAI.getByRole('group', { name: 'Change of the test' })
  await expect(change).toContainText("Removed:   await test.step('Select Pay now'")
  await expect(change).toContainText("Added:   await test.step('Choose Pay now'")
  await page.getByRole('radio', { name: 'Sent to a person' }).click()
  await expect(page.getByText('No check with this result.')).toBeVisible()
  await page.getByRole('radio', { name: 'Accepted by AI' }).click()

  // A lead does not agree with the AI: "Not OK". The case waits for a person.
  await byAI.getByRole('button', { name: 'Not OK: the change of the test of GHC-TC1' }).click()
  await expect(page.getByText('The test of GHC-TC1 waits for a person again')).toBeVisible()
  await expect(byAI).toContainText('Taken back')
  await page.goto('/p/GHC/cases/1')
  await expect(page.getByText('Drifted', { exact: true })).toBeVisible()
  // The tab has a warning icon. The hover says what is wrong, and the click opens the details.
  const tab = page.getByRole('tab', { name: 'Automation Warning: The test does not follow the guide.' })
  await tab.hover()
  await expect(page.getByRole('tooltip')).toContainText('The test does not follow the guide.')
  await tab.click()
  await expect(review(page)).toContainText('Maya Admin said that this change is not OK.')
  await review(page).getByRole('button', { name: 'Show the change' }).click()
  await expect(review(page).getByRole('group', { name: 'Change of the test' })).toContainText("Added:   await test.step('Choose Pay now'")
  // "This is fine": the test as it is now is the approved test.
  await review(page).getByRole('button', { name: 'More answers for the test of GHC-TC1' }).click()
  await page.getByRole('menuitem', { name: /^This is fine/ }).click()
  await expect(page.getByText('The test of GHC-TC1 is approved as it is')).toBeVisible()
  await expect(page.getByRole('tabpanel')).toContainText('This test follows the guide')
  await expect(page.getByRole('tabpanel')).toContainText('Approved by Maya Admin')
  await expect(page.getByText('Follows steps', { exact: true })).toBeVisible()

  // The check of the test goes away. testgem finds that itself and asks no model: the code still says
  // "same meaning", but a test with fewer checks always goes to a person.
  await fakeGitHub.files({ 'tests/ghc.spec.ts': checkSpec('GHC', 'Choose Pay now', { note: 'same meaning', check: false }) })
  await fakeAI.clear()
  done = await syncNow(page, 'GHC')
  await expect(done).toContainText('1 test waits for a person: it has fewer checks or steps, or a skip.')
  expect(await fakeAI.requests()).toHaveLength(0)
  await page.goto('/p/GHC/cases')
  await expect(page.getByRole('link', { name: /^GHC-TC1\b/ })).toContainText('Drifted')
  // The search page has a filter for the drifted cases, with their count.
  await page.goto('/p/GHC/search?status=drifted')
  await expect(page.getByRole('group', { name: 'Status' }).locator('label', { hasText: 'Drifted' })).toContainText('1')
  await expect(page.getByRole('list', { name: 'Results' }).getByRole('listitem')).toHaveText([/GHC-TC1/])

  // The AI inbox has the warning. A tester can raise an issue or ask for an update, but cannot say "This is fine".
  const tester = await pageAs(browser, 'dee@example.test', 'tester pass 1')
  await tester.goto('/p/GHC/inbox')
  const forTester = proposal(tester, 'Check the test of GHC-TC1 in tests/ghc.spec.ts: it has fewer checks')
  await expect(forTester).toContainText('1 check is gone: the approved test had 1, the test has 0 now.')
  await expect(forTester.getByRole('button', { name: 'The guide: raise an issue for the test of GHC-TC1' })).toBeVisible()
  await expect(forTester.getByRole('button', { name: /^More answers/ })).toHaveCount(0)
  await tester.context().close()

  // A lead raises an issue from the warning. testgem wrote the text, and the lead changes the title.
  await page.goto('/p/GHC/inbox')
  const warning = proposal(page, 'Check the test of GHC-TC1 in tests/ghc.spec.ts: it has fewer checks')
  await expect(warning.getByRole('button', { name: 'Reject' })).toHaveCount(0)
  await warning.getByRole('button', { name: 'The guide: raise an issue for the test of GHC-TC1' }).click()
  const issue = page.getByRole('dialog', { name: 'Raise an issue' })
  await expect(issue.getByLabel('Title')).toHaveValue('The test of GHC-TC1 does not follow its test case')
  await expect(issue.getByLabel('Description (Markdown)')).toHaveValue(/- 1 check is gone[\s\S]*1\. Select Pay now\.\n {3}- Expected: The order is confirmed\./)
  await issue.getByLabel('Title').fill('Put the order check back')
  await issue.getByRole('button', { name: 'Create GitHub issue' }).click()
  await expect(page.getByText('The issue is on GitHub')).toBeVisible()
  await expect(issue).toBeHidden()
  const filed = (await fakeGitHub.created()).at(-1)!
  expect(filed.title).toBe('Put the order check back')
  expect(filed.body).toContain(`From testgem: ${baseURL}/p/GHC/cases/1`)
  // The warning stays: the test did not change yet. The case names the issue.
  await warning.getByRole('link', { name: 'Open GHC-TC1' }).click()
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(review(page)).toContainText('An issue asks to change the test')
  await expect(review(page).getByRole('button', { name: 'The guide: raise another issue for the test of GHC-TC1' })).toBeVisible()

  // The team decides that the test is right. A lead asks the AI to update the guide from the code.
  await review(page).getByRole('button', { name: 'The test: update the guide of GHC-TC1' }).click()
  await expect(page.getByText(/^The AI reads the code now/)).toBeVisible()
  await waiting('GHC', 2)
  // The model got the code and its step names.
  expect((await fakeAI.requests()).at(-1)!.user).toContain('1. Choose Pay now')

  // The proposal shows what goes away and what comes. It waits for a lead: no rule accepts it.
  await page.goto('/p/GHC/inbox')
  const update = proposal(page, /^Update GHC-TC1/)
  await expect(update).toContainText('Removed: ')
  await expect(update).toContainText('Select Pay now.')
  await expect(update).toContainText('Added: ')
  await expect(update).toContainText('Select Pay now and wait for the payment frame.')
  await expect(update).toContainText('Updates GHC-TC1. The old version stays in the case history.')
  await update.getByRole('button', { name: 'Update case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()
  // The accept takes the test as approved: the warning is gone with it.
  await waiting('GHC', 0)

  // The case has a new version from the AI, and its test follows it, with no sync.
  await page.goto('/p/GHC/cases/1')
  await expect(page.getByText('Follows steps', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('This test follows the guide')
  await expect(page.getByRole('tabpanel')).toContainText('Guide updated by Maya Admin')
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('AI suggestion · accepted by Maya Admin')
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('Update from the code')

  // A test that only moved to another line still follows the case.
  await fakeGitHub.files({
    'tests/ghc.spec.ts': checkSpec('GHC', 'Choose Pay now', { note: 'same meaning', check: false }).replace("test('pays", "test('a new test above', async () => {})\n\ntest('pays"),
  })
  done = await syncNow(page, 'GHC')
  await expect(done).toContainText('All in sync with acme/shop.')
  await waiting('GHC', 0)

  // With the check off, the tab shows the steps of the code with no result, and the case is "Automated".
  await page.goto('/p/GHC/settings')
  await page.getByRole('form', { name: 'Test code' }).getByLabel('Check Playwright tests against their cases').uncheck()
  await page.getByRole('form', { name: 'Test code' }).getByRole('button', { name: 'Save test code settings' }).click()
  await expect(page.getByText(/^Saved. The folders and the branch count from the next sync/)).toBeVisible()
  await page.goto('/p/GHC/cases/1')
  await expect(page.getByText('Automated', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('The check of Playwright tests is off in the project settings.')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Choose Pay now')
})

test('the beforeEach of a file is a part of its test: a change of it alone needs a new check', async ({ page }) => {
  await api.project('Hook shop', 'GHH', { repo_url: 'acme/shop' })
  await api.newCase('GHH', 'Pay with a saved card', [['Choose Pay now.', 'The order is confirmed.']])
  const file = (login: string) => ({
    'tests/ghh.spec.ts': checkSpec('GHH', 'Choose Pay now').replace("test('pays", `test.beforeEach(async ({ page }) => {\n  ${login}\n})\n\ntest('pays`),
  })
  await fakeGitHub.files(file('await login(page) // same meaning'))
  await api.call('PATCH', '/projects/GHH', { playwright_dirs: ['tests'] })
  await api.call('POST', '/projects/GHH/sync')
  await compareIs('GHH', 'same')

  await fakeGitHub.files(file("await page.goto('/')"))
  await api.call('POST', '/projects/GHH/sync')
  await compareIs('GHH', 'differs')
  await page.goto('/p/GHH/cases/1?tab=code')
  await review(page).getByRole('button', { name: 'Show the change' }).click()
  const change = review(page).getByRole('group', { name: 'Change of the test' })
  await expect(change).toContainText('Removed:   await login(page)')
  await expect(change).toContainText("Added:   await page.goto('/')")
  await review(page).getByRole('button', { name: /^Code ·/ }).click()
  await expect(page.getByLabel('Code of the test')).toContainText(/^\/\/ Before the test\s+test\.beforeEach\(/)
})

test('an update from the code always waits for a lead: no rule accepts it', async ({ page }) => {
  // The rule of this kind is locked. A request for "accept and notify" changes nothing.
  await api.aiSettings({ rules: { drift: { mode: 'notify', min_confidence: 0, locked: false } } })
  await page.goto('/admin/ai')
  await expect(page.getByRole('listitem').filter({ hasText: 'An accept approves the test as it is, so a person always decides.' })).toContainText('Always ask first')

  await api.project('GitHub Drift Auto', 'GHA', { repo_url: 'acme/shop' })
  await api.newCase('GHA', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  const token = await api.token('drift-auto')
  // No test folders: the report of CI links the test of the case.
  await fakeGitHub.files({ 'tests/gha.spec.ts': stepSpec('GHA', 'Select Pay now and wait for the payment frame') })
  await sendReport('GHA', token, [{ title: 'gha.spec.ts › pays with a saved card', tags: ['@GHA-TC1'], status: 'passed', file: 'tests/gha.spec.ts', line: 3 }])
  // The step of the test has other words than the case, so the AI reads the test. The stand-in says that it
  // does not follow the case: a warning waits for a person.
  await syncNow(page, 'GHA')
  await compareIs('GHA', 'differs')
  await waiting('GHA', 1)

  await page.goto('/p/GHA/cases/1')
  await page.getByRole('tab', { name: /^Automation Warning/ }).click()
  await expect(review(page)).toContainText('Checked by AI')
  // The step of the guide has the problem next to it, with its expected result.
  await expect(review(page).getByRole('heading', { name: 'This test misses 1 of 1 guide step' })).toBeVisible()
  await expect(review(page).getByRole('list', { name: 'Steps of the guide' }).getByRole('listitem')).toHaveText(/1Problem: Select Pay now\.→ The order is confirmed\.Not in the test\./)
  // The first check of a test has no approved test to compare with.
  await expect(review(page).getByRole('button', { name: 'Show the change' })).toHaveCount(0)
  await review(page).getByRole('button', { name: 'The test: update the guide of GHA-TC1' }).click()
  await expect(page.getByText(/^The AI reads the code now/)).toBeVisible()
  await waiting('GHA', 2)

  // The update waits for a person, with no notice of a rule.
  await page.goto('/p/GHA/inbox')
  const update = proposal(page, /^Update GHA-TC1/)
  await expect(page.getByText(/A rule accepted this change/)).toHaveCount(0)
  await update.getByRole('button', { name: 'Update case' }).click()
  await expect(page.getByText(/^Accepted: /)).toBeVisible()
  await waiting('GHA', 0)

  // The case has the new steps, and the test is approved with them.
  await page.goto('/p/GHA/cases/1')
  await expect(page.getByRole('tab', { name: 'Automation', exact: true })).toBeVisible()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('AI suggestion · accepted by Maya Admin')
})

test('"Edit first": a lead changes the text of an update from the code, then accepts it', async ({ page }) => {
  await api.project('GitHub Edit First', 'GHE', { repo_url: 'acme/shop' })
  await api.newCase('GHE', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.call('POST', '/projects/GHE/shared-steps', { title: 'Sign in', steps: [{ action: 'Sign in as a customer.', expected: 'The account page shows.' }], params: [] })
  await api.call('PATCH', '/projects/GHE', { playwright_dirs: ['tests'] })
  // The test has two step names. The case has one step: the AI stand-in says that the test does not follow it.
  await fakeGitHub.files({ 'tests/ghe.spec.ts': stepSpec('GHE', 'Select Pay now', 'Wait for the confirmation') })
  await syncNow(page, 'GHE')
  await compareIs('GHE', 'differs')
  await api.call('POST', '/projects/GHE/cases/1/code-update')
  await waiting('GHE', 2)

  await page.goto('/p/GHE/inbox')
  const drift = proposal(page, /^Update GHE-TC1/)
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

  // The case has the text of the person, as one new version. The person read the code for it, so the test is approved.
  await page.goto('/p/GHE/cases/1')
  await expect(page.getByLabel('Step 1 expected result')).toHaveValue('The payment frame shows "Ready".')
  await expect(page.getByLabel('Step 2 action')).toHaveValue('Wait for the confirmation.')
  await expect(page.getByText(/Version 2 · saved/)).toBeVisible()
  await expect(page.getByRole('tab', { name: 'Automation', exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('a person changed the proposal before the accept')
})

test('a Gherkin scenario: the Background and the scenario show as the code has them, and a Then line that goes away needs a person', async ({ page }) => {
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
    preconditions: [{ text: 'The customer is signed in.', steps: [] }],
  })
  // The Background has the precondition of the case and the one of the folder, in another order.
  const feature = `Feature: Pay

  Background:
    Given the customer is signed in
    And the shop has an item in stock

  @GHG-TC1
  Scenario: Pay with a saved card
    When I select Pay now
    Then the order is confirmed
`
  await fakeGitHub.files({ 'features/pay.feature': feature })
  await fakeAI.clear()
  await syncNow(page, 'GHG')

  // The words are the same as the case and its preconditions: the scenario follows the case, with no AI call.
  await page.goto('/p/GHG/cases/1')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await openSteps(page)
  await expect(page.getByRole('list', { name: 'Background of the scenario' })).toContainText('the customer is signed in')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('I select Pay now')
  await expect(page.getByRole('list', { name: 'Steps of the test' })).toContainText('Then the order is confirmed')
  await expect(page.getByRole('tabpanel')).toContainText('This test follows the guide')
  expect(await fakeAI.requests()).toHaveLength(0)
  // The two parts of a scenario have a heading of their own.
  await expect(page.getByRole('heading', { name: 'Background', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Scenario', exact: true })).toBeVisible()

  // The Then line goes away: the scenario has one check less. A person must decide, and the AI is not asked.
  await fakeGitHub.files({ 'features/pay.feature': feature.replace('    Then the order is confirmed\n', '') })
  const done = await syncNow(page, 'GHG')
  await expect(done).toContainText('1 test waits for a person')
  expect(await fakeAI.requests()).toHaveLength(0)
  await page.goto('/p/GHG/cases/1')
  await page.getByRole('tab', { name: /^Automation Warning/ }).click()
  await expect(review(page)).toContainText('1 check is gone: the approved test had 1, the test has 0 now.')
  await expect(review(page)).toContainText('the order is confirmed')
  await expect(review(page)).toContainText('Found by the rules of testgem')
  // Only the AI answers for each step, so a finding of a rule shows no marks.
  await expect(review(page).getByRole('list', { name: 'Steps of the guide' })).toHaveCount(0)

  // An edit that is not saved stops the update: the AI reads the saved case.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await page.getByLabel('Title').fill('Pay with a saved Visa card')
  await page.getByRole('tab', { name: 'Automation' }).click()
  await expect(review(page).getByRole('button', { name: 'The test: update the guide of GHG-TC1' })).toBeDisabled()
  await expect(review(page)).toContainText('save the case first: the AI reads the saved case.')
})

/** A Playwright file with one test in a loop over rows 1 and 2 of RWT-TC1: the tag computes the row. */
const rowLoopSpec = `import { test } from '@playwright/test'

for (const { row, card } of [{ row: 1, card: 'Visa' }, { row: 2, card: 'Amex' }]) {
  test(\`pays with \${card}\`, { tag: \`@RWT-TC1-\${row}\` }, async ({ page }) => {
    await test.step(\`Pay with \${card}\`, async () => {})
  })
}
`

test('a case with data rows: the rows with a test, a CI run that leaves out a row, and the partly automated list', async ({ page }) => {
  await api.project('Row Tests', 'RWT', { repo_url: 'acme/shop' })
  await api.call('PATCH', '/projects/RWT', { playwright_dirs: ['tests'] })
  await api.newCase('RWT', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text' }],
    rows: ['Visa', 'Amex', 'Diners'].map((card) => ({ row_key: '', values: { card } })),
  })
  await fakeGitHub.files({ 'tests/rwt.spec.ts': rowLoopSpec })
  const done = await syncNow(page, 'RWT')
  await expect(done).toContainText('1 case is automated now')

  // The tag computes the row: testgem knows the rows of the test after a CI report only.
  await page.goto('/p/RWT/cases/1?tab=code')
  // Until then the rows are "not known yet", not "not automated", and the case is not partly automated.
  await expect(page.getByRole('heading', { name: '0 of 3 rows are automated · 3 not known yet' })).toBeVisible()
  await expect(page.getByText('testgem learns its rows from the next CI run.')).toBeVisible()
  await expect(page.getByText('These rows are not in CI runs.')).toHaveCount(0)
  await expect(page.getByText('Partly automated', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('group', { name: 'The test of this case' })).toContainText('Known after the next CI run')
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await expect(page.getByRole('img', { name: 'RWT-TC1-3: not known yet if a test covers it' })).toBeVisible()
  await expect(page.getByText(/^0 automated·3 not known yet$/)).toBeVisible()
  await expect(page.getByText(/^1 test, rows not known yet·See the tests$/)).toBeVisible()

  // CI reports rows 1 and 2. The run leaves out row 3, and says so.
  const token = await api.token()
  const receipt = await sendReport('RWT', token, [
    { title: 'pays with Visa', tags: ['@RWT-TC1-1'], status: 'passed', file: 'tests/rwt.spec.ts', line: 4 },
    { title: 'pays with Amex', tags: ['@RWT-TC1-2'], status: 'passed', file: 'tests/rwt.spec.ts', line: 4 },
  ])
  await page.goto(`/p/RWT/runs/${receipt.run}`)
  await expect(page.getByRole('tablist', { name: 'Data rows' }).getByRole('tab')).toHaveCount(2)
  await expect(page.getByRole('note')).toContainText('1 row has no test, so it is not in this run: RWT-TC1-3. Test it in a manual run.')
  await page.getByRole('note').getByRole('link', { name: 'See the tests of this case' }).click()

  // The Automation tab of the case: 2 of 3 rows, and the tag of row 3 to copy.
  await expect(page).toHaveURL(/\/p\/RWT\/cases\/1\?tab=code$/)
  await expect(page.getByRole('heading', { name: '2 of 3 rows are automated' })).toBeVisible()
  await expect(page.getByRole('img', { name: 'Rows 1 and 2 are automated. Row 3: not automated.' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Copy tag @RWT-TC1-3' })).toBeVisible()
  await expect(page.getByRole('group', { name: 'The test of this case' })).toContainText('RWT-TC1-1RWT-TC1-2')
  await expect(page.getByText('Partly automated', { exact: true })).toBeVisible()

  // The test data: a gear before each row ID. The gear of a row with a test opens its test.
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await expect(page.getByRole('img', { name: 'RWT-TC1-3 is not automated' })).toBeVisible()
  await expect(page.getByText(/^2 automated·1 not automated$/)).toBeVisible()
  await expect(page.getByText(/^1 test for 2 of 3 rows·See the tests$/)).toBeVisible()
  await page.getByRole('link', { name: 'RWT-TC1-2 is automated. Open its test' }).click()
  await expect(page).toHaveURL(/\?tab=code&test=\d+$/)
  await expect(page.getByRole('group', { name: 'The test of this case' })).toBeVisible()

  // The Automation page counts the case as partly automated, and lists its rows.
  await page.goto('/p/RWT/automation')
  await expect(page.getByRole('link', { name: /^1\s*Partly automated/ })).toBeVisible()
  const partly = page.getByRole('table', { name: 'Partly automated' })
  await expect(partly.getByRole('row', { name: /RWT-TC1/ })).toContainText('RWT-TC1-1RWT-TC1-2')
  await expect(partly.getByRole('row', { name: /RWT-TC1/ })).toContainText('RWT-TC1-31 of 3')

  // A second test covers row 3. A click on it keeps the tab on the screen while it loads, and marks it.
  await fakeGitHub.files({
    'tests/rwt.spec.ts': rowLoopSpec,
    'tests/diners.spec.ts': "import { test } from '@playwright/test'\n\ntest('pays with Diners', { tag: '@RWT-TC1-3' }, async () => {})\n",
  })
  await syncNow(page, 'RWT')
  await page.goto('/p/RWT/cases/1?tab=code')
  // Each row has a test: the tab says nothing about rows with no test.
  const tests = page.getByRole('list', { name: 'Tests of this case' })
  await expect(tests.getByRole('listitem')).toHaveCount(2)
  await expect(page.getByRole('heading', { name: /rows are automated/ })).toHaveCount(0)
  // The answer for the clicked test waits until the checks below are done.
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route(/\/api\/projects\/RWT\/cases\/1\/code\?test=\d+$/, async (route) => {
    await held
    await route.fallback()
  })
  const diners = tests.getByRole('button', { name: /^pays with Diners/ })
  await diners.click()
  await expect(diners).toHaveAttribute('aria-pressed', 'true', { timeout: 3000 })
  await expect(tests).toBeVisible({ timeout: 3000 })
  await expect(page.getByLabel('Loading the test code')).toHaveCount(0)
  release()
  await expect(page.getByRole('link', { name: 'Open on GitHub' })).toHaveAttribute('href', /tests\/diners\.spec\.ts#L3$/)
})

test('a data row with two tests: the warning on the case and on the Automation page, until each test has its own row', async ({ page }) => {
  await api.project('Row Clash', 'RWC', { repo_url: 'acme/shop' })
  await api.call('PATCH', '/projects/RWC', { playwright_dirs: ['tests'] })
  await api.newCase('RWC', 'Pay with a card', [['Pay with {card}.', 'The order is confirmed.']], {
    params: [{ key: 'card', type: 'text' }],
    rows: ['Visa', 'Amex'].map((card) => ({ row_key: '', values: { card } })),
  })
  const spec = (title: string, row: number) =>
    `import { test } from '@playwright/test'\n\ntest('${title}', { tag: '@RWC-TC1-${row}' }, async () => {\n  await test.step('Pay', async () => {})\n})\n`
  await fakeGitHub.files({ 'tests/one.spec.ts': spec('pays with Visa', 1), 'tests/two.spec.ts': spec('pays again', 1) })
  await syncNow(page, 'RWC')

  // The case says it, and the gear of the row opens its tests.
  await page.goto('/p/RWC/cases/1')
  // The icon on the Automation tab holds both problems.
  await expect(page.getByRole('tab', { name: 'Automation Warning: The test does not follow the guide. Row 1 has 2 tests.' })).toBeVisible()
  await expect(page.getByText(/^1 with more than one test·1 not automated$/)).toBeVisible()
  await page.getByRole('link', { name: 'RWC-TC1-1 has 2 tests. Open its tests' }).click()

  // The Automation tab names both tests, and says how to fix it.
  const box = page.getByRole('region', { name: 'Row 1 has 2 tests.' })
  await expect(box).not.toContainText('Merge the tests')
  await box.getByRole('button', { name: 'How to fix' }).click()
  await expect(box).toContainText('Merge the tests')
  await expect(box).toContainText('Split the row')
  await expect(box).toContainText('Make a separate case')
  const second = page.getByRole('list', { name: 'Tests of this case' }).getByRole('button', { name: /^pays again/ })
  await expect(second).toContainText('1 problem')
  await second.click()
  await expect(second).toHaveAttribute('aria-pressed', 'true')

  await page.goto('/p/RWC/automation')
  const list = page.getByRole('table', { name: 'More than one test for a row' })
  await expect(list.getByRole('row', { name: /RWC-TC1/ })).toContainText('pays with Visa')
  await list.getByRole('link', { name: 'pays again' }).click()
  await expect(page).toHaveURL(/\/cases\/1\?tab=code&test=\d+$/)

  // Each test gets its own row: the warnings go.
  await fakeGitHub.files({ 'tests/one.spec.ts': spec('pays with Visa', 1), 'tests/two.spec.ts': spec('pays again', 2) })
  await syncNow(page, 'RWC')
  await expect(page.getByRole('heading', { name: 'More than one test for a row' })).toHaveCount(0)
  await page.goto('/p/RWC/cases/1')
  await expect(page.getByText(/^2 tests for 2 of 2 rows·See the tests$/)).toBeVisible()
  await expect(page.getByRole('tab', { name: /^Automation/ })).not.toHaveAccessibleName(/Row 1 has 2 tests/)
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

test('when the text of a linked issue changes, a rule accepts the update of the case, and a person can undo it', async ({ page }) => {
  // The rule of this kind: accept, and keep a notice in the inbox.
  await api.aiSettings({ rules: { stale: { mode: 'notify', min_confidence: 0, locked: false } } })
  // GHL-TC1 is linked to issue 12.
  let done = await syncNow(page, 'GHL')
  await expect(done).toContainText('testgem checked 1 linked issues')

  await fakeGitHub.issues({ number: 12, title: 'Pay with a saved card', body: 'The default saved card is pre-selected. An expired card cannot be used.' })
  await fakeAI.clear()
  done = await syncNow(page, 'GHL')
  await expect(done).toContainText('1 linked issue changed. The AI checks the cases.')
  // The rule accepts the update. A notice stays in the inbox.
  await expect.poll(async () => (await api.inbox('GHL')).items.filter((i) => i.notice).length, { timeout: 20_000 }).toBe(1)
  expect((await fakeAI.requests()).at(-1)!.user).toContain('An expired card cannot be used.')

  await page.goto('/p/GHL/inbox')
  const notice = page.getByRole('listitem').filter({ hasText: 'Story changed' })
  await expect(notice.getByRole('link', { name: /#12/ })).toBeVisible()
  await expect(notice).toContainText(/A rule accepted this change .*You can undo it for 7 days\./)
  await expect(notice.getByRole('button', { name: 'Mark as seen' })).toBeVisible()

  // The case has the new steps already. Its history offers the undo.
  await page.goto('/p/GHL/cases/1')
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now and wait for the payment frame.')
  await page.getByRole('tab', { name: 'History · 2' }).click()
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('AI · accepted automatically')
  await expect(page.getByRole('button', { name: /^v2/ })).toContainText('Story change')
  await page.getByRole('button', { name: /^v2/ }).click()
  await expect(page.getByText(/Can be undone for \d more days?/)).toBeVisible()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Undo this change' }).click()
  await expect(page.getByText('The change is undone')).toBeVisible()
  // The undo is a new version with the old content.
  await expect(page.getByRole('tab', { name: 'History · 3' })).toBeVisible()
  await page.getByRole('tab', { name: 'Steps & data' }).click()
  await expect(page.getByLabel('Step 1 action')).toHaveValue('Select Pay now.')
  await api.aiSettings({ rules: { stale: { mode: 'ask', min_confidence: 0, locked: false } } })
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

test('"Reject all" clears the duplicates of the inbox, and the next sync does not bring them back', async ({ page }) => {
  await api.project('GitHub Reject All', 'GHJ')
  for (const group of ['Cart', 'Order']) {
    const same: [string, string][] = [1, 2, 3].map((n) => [`${group} step ${n}.`, ''])
    for (const n of [1, 2]) await api.newCase('GHJ', `${group} case ${n}`, [...same, [`${group} end ${n}.`, '']])
  }
  await syncNow(page, 'GHJ')
  await page.goto('/p/GHJ/inbox')
  await expect(proposal(page, /^Make ".*" a shared step$/)).toHaveCount(2)
  // The button is for one kind, not for the tab "All".
  await expect(page.getByRole('button', { name: /^Reject all/ })).toHaveCount(0)
  await page.getByRole('tab', { name: 'Duplicates' }).click()
  const all = page.getByRole('button', { name: 'Reject all 2' })
  await all.click()

  // Cancel changes nothing.
  const dialog = page.getByRole('alertdialog', { name: 'Reject all 2 duplicates?' })
  await expect(dialog).toContainText('You cannot undo this.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  await expect(proposal(page, /^Make ".*" a shared step$/)).toHaveCount(2)

  // A request that fails says why in the dialog, and a second try works.
  await page.route('**/api/projects/GHJ/inbox/reject', (route) => route.fulfill({ status: 500, json: { error: 'Something went wrong.' } }), { times: 1 })
  await all.click()
  await dialog.getByRole('button', { name: 'Reject 2' }).click()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await dialog.getByRole('button', { name: 'Reject 2' }).click()
  await expect(page.getByText('Rejected 2 proposals')).toBeVisible()
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Nothing waiting here.')).toBeVisible()
  await expect(all).toBeHidden()

  const again = await syncNow(page, 'GHJ')
  await expect(again).not.toContainText('in more than one case')
})

test('a tab of the inbox shows its proposals and says what is not shown, also with more than 200 of another kind', async ({ page }) => {
  await api.project('GitHub Many', 'GHN')
  await api.newCase('GHN', 'Old draft', [['Pay.', '']])
  // Hundreds of proposals: too many for the sync of a test.
  const many = (kind: string, count: number, title: string, payload: string) =>
    sql(`with recursive n(i) as (select 1 union all select i + 1 from n where i < ${count})
      insert into ai_suggestions (project_id, kind, title, why, source, source_url, model, payload)
      select p.id, '${kind}', '${title} ' || n.i, '', '', '', '', '${payload}' from projects p, n where p.key = 'GHN'`)
  many('label', 2, 'Old label', '{"type":"other"}')
  many('dup', 203, 'Repeat', '{"type":"shared"}')

  await page.goto('/p/GHN/inbox')
  await expect(page.getByText('205 waiting · the newest 200 are shown')).toBeVisible()
  // The old proposals are not in the newest 200, but their tab shows them.
  await page.getByRole('tab', { name: 'Failure labels' }).click()
  await expect(proposal(page, 'Old label 1')).toBeVisible()
  await expect(page.getByText(/^2 waiting · oldest is from/)).toBeVisible()

  await page.getByRole('tab', { name: 'Duplicates' }).click()
  await page.getByRole('button', { name: 'Reject all 203' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Reject all 203 duplicates?' })
  await expect(dialog).toContainText('3 of them are older and not on this page.')
  await dialog.getByRole('button', { name: 'Reject 203' }).click()
  await expect(page.getByText('Rejected 203 proposals')).toBeVisible()
  await expect(page.getByText('Nothing waiting here.')).toBeVisible()

  // A count with no loaded proposal has no "Reject all": the person saw nothing.
  await page.route('**/api/projects/GHN/inbox?*', (route) => route.fulfill({ json: { items: [], failed: [], counts: { label: 2 }, auto_today: 0 } }))
  await page.getByRole('tab', { name: 'Failure labels' }).click()
  await expect(page.getByText(/^2 waiting/)).toBeVisible()
  await expect(page.getByText('Nothing waiting here.')).toBeVisible()
  await expect(page.getByRole('button', { name: /^Reject all/ })).toHaveCount(0)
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
  // The stand-in numbers the issues from 500. The test of the changed test code raised #500.
  await expect(page.getByRole('link', { name: 'Bug on GitHub: #501' })).toHaveAttribute('href', 'https://github.test/acme/shop/issues/501')

  // GitHub got the issue, with a link back to the run and with no secret value.
  // (The test of the changed test code raised an issue before this one.)
  const created = (await fakeGitHub.created()).filter((c) => c.title !== 'Put the order check back')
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
  await expect(page.getByRole('navigation', { name: 'Main' })).toContainText('GitHub Links')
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
