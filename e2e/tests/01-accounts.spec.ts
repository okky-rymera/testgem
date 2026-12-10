import { expect } from '@playwright/test'

import { admin, Api, mainMenu, pageAs, signedOutPage, signIn, test } from './lib'

// Members, roles, sign-in and personal settings.
// The member of these tests is Lena. The tests run in order and build on each other.
test.describe.configure({ mode: 'serial' })

const lena = { name: 'Lena Tester', email: 'lena@example.test', password: 'tester pass 1' }

test('an admin adds a member', async ({ page }) => {
  await page.goto('/admin/members')
  await page.getByRole('button', { name: 'Add member' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add member' })
  await dialog.getByLabel('Name').fill(lena.name)
  await dialog.getByLabel('Email').fill(lena.email)

  // A short password is refused.
  await dialog.getByLabel('First password').fill('short')
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(dialog.getByRole('alert')).toHaveText('Use 10 characters or more.')

  await dialog.getByLabel('First password').fill(lena.password)
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(dialog).toBeHidden()

  const row = page.getByRole('row', { name: new RegExp(lena.email) })
  await expect(row).toBeVisible()
  // A new member is a tester unless the admin picks another role.
  await expect(row.getByRole('combobox', { name: `Role of ${lena.name}` })).toHaveText('Tester')
})

test('a person with no session is sent to the sign-in page', async ({ browser }) => {
  const page = await signedOutPage(browser)
  await page.goto('/admin/members')
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Sign in to testgem' })).toBeVisible()
  await page.context().close()
})

test('a wrong password is refused, the correct one signs in, and sign out ends the session', async ({ browser }) => {
  const page = await signedOutPage(browser)
  await signIn(page, lena.email, 'not the password')
  await expect(page.getByRole('alert')).toHaveText('The email or password is not correct.')

  await signIn(page, lena.email, lena.password)
  await expect(mainMenu(page)).toContainText(lena.name)
  await expect(mainMenu(page)).toContainText('Tester')

  // A tester gets no admin area.
  await expect(page.getByRole('link', { name: 'Admin', exact: true })).toBeHidden()
  await page.goto('/admin/ai')
  await expect(page).toHaveURL(/127\.0\.0\.1:\d+\/$/)
  // A tester cannot make projects.
  await expect(page.getByRole('heading', { name: 'Projects', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'New project' })).toBeHidden()

  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login$/)
  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)
  await page.context().close()
})

test('a member changes the name and the password in the personal settings', async ({ browser }) => {
  const page = await signedOutPage(browser)
  await signIn(page, lena.email, lena.password)
  await mainMenu(page).getByRole('link', { name: lena.name }).click()
  await expect(page.getByRole('heading', { name: 'Profile' })).toBeVisible()

  // The wrong current password is refused.
  await page.getByLabel('Full name').fill('Lena Q. Tester')
  await page.getByLabel('Current password').fill('not the password')
  await page.getByLabel('New password').fill('tester pass 2')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByRole('alert')).toBeVisible()

  // The member has an API token: the form says that a new password removes it.
  await page.getByLabel('Token name').fill('Lena old CI')
  await page.getByRole('button', { name: 'New token' }).click()
  await expect(page.getByRole('listitem').filter({ hasText: 'Lena old CI' })).toBeVisible()
  await expect(page.getByText('A new password signs you out on your other devices and removes your 1 API token. Make new tokens for your programs after the save.')).toBeVisible()

  // The list of tokens does not load: the form still says that the tokens go, with no number.
  await page.route('**/api/tokens', (route) => (route.request().method() === 'GET' ? route.abort() : route.fallback()))
  await page.reload()
  await page.getByLabel('New password').fill('tester pass 2')
  await expect(page.getByText('A new password signs you out on your other devices and removes your API tokens. Make new tokens for your programs after the save.')).toBeVisible()
  await page.unroute('**/api/tokens')
  await page.reload()

  // The save removes the tokens, also the one that the page still shows from "New token".
  await page.getByLabel('Token name').fill('Lena CI')
  await page.getByRole('button', { name: 'New token' }).click()
  await expect(page.getByText('Copy the token now. testgem does not show it again.')).toBeVisible()
  await page.getByLabel('Full name').fill('Lena Q. Tester')
  await page.getByLabel('New password').fill('tester pass 2')
  await expect(page.getByText('A new password signs you out on your other devices and removes your 2 API tokens. Make new tokens for your programs after the save.')).toBeVisible()
  await page.getByLabel('Current password').fill(lena.password)
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved. Your other devices are signed out, and your 2 API tokens are removed.')).toBeVisible()
  await expect(page.getByText('No tokens yet.')).toBeVisible()
  await expect(page.getByText('Copy the token now. testgem does not show it again.')).toBeHidden()
  await expect(mainMenu(page)).toContainText('Lena Q. Tester')
  lena.name = 'Lena Q. Tester'
  lena.password = 'tester pass 2'

  // The new password works on a new sign-in.
  await page.getByRole('button', { name: 'Sign out' }).click()
  await signIn(page, lena.email, lena.password)
  await expect(mainMenu(page)).toContainText(lena.name)
  await page.context().close()
})

test('an admin changes a role, and the member gets the new rights', async ({ page, browser }) => {
  await page.goto('/admin/members')
  await page.getByRole('combobox', { name: `Role of ${lena.name}` }).click()
  await page.getByRole('option', { name: 'Lead' }).click()
  await expect(page.getByRole('combobox', { name: `Role of ${lena.name}` })).toHaveText('Lead')

  const member = await signedOutPage(browser)
  await signIn(member, lena.email, lena.password)
  await expect(mainMenu(member)).toContainText('Lead')
  // A lead can make projects, but gets no admin area.
  await expect(member.getByRole('button', { name: 'New project' })).toBeVisible()
  await expect(member.getByRole('link', { name: 'Admin', exact: true })).toBeHidden()
  await member.context().close()
})

test('an admin sets a new password for a member', async ({ page, browser }) => {
  await page.goto('/admin/members')
  const row = page.getByRole('row', { name: new RegExp(lena.email) })
  await row.getByRole('button', { name: 'Set password' }).click()
  const dialog = page.getByRole('dialog', { name: `Set a new password for ${lena.name}` })
  await expect(dialog).toContainText(`This signs ${lena.name} out on all devices and removes each API token of ${lena.name}.`)
  // The button stays off until the password has 10 characters.
  await dialog.getByLabel('New password').fill('short')
  await expect(dialog.getByRole('button', { name: 'Set password' })).toBeDisabled()
  await dialog.getByLabel('New password').fill('tester pass 3')
  await dialog.getByRole('button', { name: 'Set password' }).click()
  await expect(dialog).toBeHidden()

  const member = await signedOutPage(browser)
  await signIn(member, lena.email, lena.password)
  await expect(member.getByRole('alert')).toHaveText('The email or password is not correct.')
  lena.password = 'tester pass 3'
  await signIn(member, lena.email, lena.password)
  await expect(mainMenu(member)).toContainText(lena.name)
  await member.context().close()
})

test('5 wrong passwords lock the sign-in of an account, and a new password from an admin ends the wait', async ({ page, browser }) => {
  // An own member: the lock must not reach the other tests.
  const omar = { name: 'Omar Locked', email: 'omar@example.test', password: 'omar pass 123' }
  const api = await Api.admin()
  await api.member(omar.name, omar.email, 'tester', omar.password)
  await api.dispose()

  const visitor = await signedOutPage(browser)
  for (let i = 0; i < 5; i++) {
    await signIn(visitor, omar.email, `a wrong guess ${i}`)
    await expect(visitor.getByRole('alert')).toHaveText('The email or password is not correct.')
  }
  // The next try is refused, also with the correct password.
  await signIn(visitor, omar.email, omar.password)
  await expect(visitor.getByRole('alert')).toHaveText('Too many wrong passwords. Try again in 1 minute.')
  await expect(visitor).toHaveURL(/\/login$/)
  // Another account still signs in.
  await signIn(visitor, lena.email, lena.password)
  await expect(mainMenu(visitor)).toContainText(lena.name)
  await visitor.getByRole('button', { name: 'Sign out' }).click()
  await expect(visitor).toHaveURL(/\/login$/)

  // An admin sets a new password: the member signs in at once.
  await page.goto('/admin/members')
  await page.getByRole('row', { name: new RegExp(omar.email) }).getByRole('button', { name: 'Set password' }).click()
  const dialog = page.getByRole('dialog', { name: `Set a new password for ${omar.name}` })
  await dialog.getByLabel('New password').fill('omar pass 456')
  await dialog.getByRole('button', { name: 'Set password' }).click()
  await expect(dialog).toBeHidden()
  await signIn(visitor, omar.email, 'omar pass 456')
  await expect(mainMenu(visitor)).toContainText(omar.name)
  await visitor.context().close()
})

test('a disabled member cannot sign in, and loses the open session', async ({ page, browser }) => {
  const member = await signedOutPage(browser)
  await signIn(member, lena.email, lena.password)
  await expect(mainMenu(member)).toContainText(lena.name)

  await page.goto('/admin/members')
  const row = page.getByRole('row', { name: new RegExp(lena.email) })
  await row.getByRole('button', { name: 'Disable' }).click()
  await expect(row).toContainText('Disabled')

  await member.goto('/')
  await expect(member).toHaveURL(/\/login$/)
  await signIn(member, lena.email, lena.password)
  await expect(member.getByRole('alert')).toHaveText('The email or password is not correct.')

  // The admin enables the member again.
  await row.getByRole('button', { name: 'Enable' }).click()
  await expect(row).not.toContainText('Disabled')
  await signIn(member, lena.email, lena.password)
  await expect(mainMenu(member)).toContainText(lena.name)
  await member.context().close()
})

test('the last admin cannot lose the admin role', async ({ page }) => {
  await page.goto('/admin/members')
  await page.getByRole('combobox', { name: `Role of ${admin.name}` }).click()
  await page.getByRole('option', { name: 'Viewer' }).click()
  await expect(page.getByText('There must be one active admin or more.')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('combobox', { name: `Role of ${admin.name}` })).toHaveText('Admin')
})

test('a viewer can read a project but cannot change it', async ({ browser }) => {
  const api = await Api.admin()
  await api.project('Viewer Demo', 'VIEW')
  await api.newCase('VIEW', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.member('Vic Viewer', 'vic@example.test', 'viewer', 'viewer pass 1')
  await api.dispose()

  const page = await signedOutPage(browser)
  await signIn(page, 'vic@example.test', 'viewer pass 1')
  await expect(mainMenu(page)).toContainText('Vic Viewer')
  await page.goto('/p/VIEW/cases')
  await expect(page.getByText('Pay with a saved card')).toBeVisible()
  await expect(page.getByRole('link', { name: 'New case' })).toBeHidden()
  await expect(page.getByRole('button', { name: 'New case' })).toBeHidden()

  await page.goto('/p/VIEW/settings')
  await expect(page.getByLabel('Project name')).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Save changes' })).toBeHidden()
  await expect(page.getByRole('heading', { name: 'Danger zone' })).toBeHidden()
  await page.context().close()
})

test('an admin reads the audit log, filters it and downloads it', async ({ page, browser }) => {
  const api = await Api.admin()
  await api.member('Aud Tester', 'aud@example.test', 'tester', 'tester pass 123')
  await api.project('Audit Trail', 'AUDIT')
  await api.token('audit-token')

  await page.goto('/admin/ai')
  await page.getByRole('link', { name: 'Open audit log' }).click()
  await expect(page).toHaveURL(/\/admin\/audit$/)
  const log = page.getByRole('table', { name: 'Audit log' })
  await expect(log.getByRole('row', { name: /Maya Admin .*Made the API token "audit-token"/ })).toBeVisible()
  await expect(log.getByRole('row', { name: /Maya Admin AUDIT Made the project Audit Trail \(AUDIT\)/ })).toBeVisible()
  await expect(log.getByRole('row', { name: /Added the member Aud Tester as tester/ })).toBeVisible()

  // The filters.
  await page.getByLabel('Search the audit log').fill('audit trail')
  await expect(log.getByRole('row')).toHaveCount(2) // the heading line and one entry
  await page.getByLabel('Search the audit log').fill('')
  await page.getByRole('combobox', { name: 'Project' }).click()
  await page.getByRole('option', { name: 'Audit Trail' }).click()
  await expect(log.getByRole('row', { name: /Made the project Audit Trail/ })).toBeVisible()
  await expect(log.getByRole('row', { name: /audit-token/ })).toBeHidden()
  await page.getByRole('combobox', { name: 'Who' }).click()
  await page.getByRole('option', { name: 'testgem AI' }).click()
  await expect(page.getByText('No entries match.')).toBeVisible()

  // The CSV file has the entries of the filters.
  await page.getByRole('combobox', { name: 'Who' }).click()
  await page.getByRole('option', { name: 'Who: all' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download CSV' }).click()
  const file = await (await download).createReadStream()
  let text = ''
  for await (const chunk of file) text += chunk
  expect(text.split('\n')[0]).toBe('time,who,project,what')
  expect(text).toContain(',Maya Admin,AUDIT,Made the project Audit Trail (AUDIT)')
  expect(text).not.toContain('audit-token')

  // A member who is not an admin does not get the page.
  const tester = await pageAs(browser, 'aud@example.test', 'tester pass 123')
  await tester.goto('/admin/audit')
  await expect(tester).toHaveURL(/\/$/)
  await tester.context().close()
  // Other tests start with no tokens for the admin.
  for (const t of await api.call<{ id: number; name: string }[]>('GET', '/tokens')) if (t.name === 'audit-token') await api.call('DELETE', `/tokens/${t.id}`)
  await api.dispose()
})

test('the help opens from the menu, and a member finds a page with the search', async ({ page }) => {
  await page.goto('/')
  await mainMenu(page).getByRole('link', { name: 'Help' }).click()
  await expect(page).toHaveURL(/\/help$/)
  await expect(page.getByRole('heading', { level: 1, name: 'What testgem is' })).toBeVisible()

  const topics = page.getByRole('navigation', { name: 'Help topics' })
  await page.getByLabel('Search the help').fill('secret')
  await expect(topics.getByRole('link')).toHaveText(['Test data, secrets and data sets', 'What goes to the model'])
  await topics.getByRole('link', { name: 'What goes to the model' }).click()
  await expect(page).toHaveURL(/\/help\/ai-data$/)
  await expect(page.getByRole('article')).toContainText('testgem cannot find a secret inside a picture.')

  // The pages are in one order, with links to the page before and after.
  await page.getByLabel('Search the help').fill('')
  await page.getByRole('article').getByRole('link', { name: /^Next/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'The AI inbox and the rules' })).toBeVisible()
  await page.getByRole('article').getByRole('link', { name: /^Previous/ }).click()
  await expect(page).toHaveURL(/\/help\/ai-data$/)
  await page.getByLabel('Search the help').fill('no such words here')
  await expect(page.getByText('No help page matches.')).toBeVisible()

  await page.goto('/help/not-a-page')
  await expect(page.getByText('This help page does not exist.')).toBeVisible()
})

test('an admin names the install and sets the sign-in rules, signs a member out, and deletes a token', async ({ page, browser }) => {
  const api = await Api.admin()
  await api.member('Sam Security', 'sam.sec@example.test', 'tester', 'tester pass 123')
  const sam = await pageAs(browser, 'sam.sec@example.test', 'tester pass 123')
  await sam.goto('/settings')
  await sam.getByLabel('Token name').fill('Sam laptop')
  await sam.getByRole('button', { name: 'New token' }).click()
  await expect(sam.getByText(/^tgm_/).first()).toBeVisible()

  // General: the name of the install shows in the menu and in the tab of the browser.
  await page.goto('/admin/general')
  await page.getByLabel('Name', { exact: true }).fill('Acme QA')
  await page.getByRole('button', { name: 'Save name' }).click()
  await expect(page.getByText('Saved the name')).toBeVisible()
  await expect(mainMenu(page)).toContainText('Acme QA')
  await expect(page).toHaveTitle('Acme QA · testgem')

  // Security: a longer shortest password. The forms for a new password say it and follow it.
  await page.getByRole('tab', { name: 'Security' }).click()
  await page.getByLabel('Shortest password').fill('16')
  await page.getByRole('button', { name: 'Save rules' }).click()
  await expect(page.getByText('Saved the sign-in rules')).toBeVisible()
  await page.getByRole('tab', { name: 'Members & roles' }).click()
  await page.getByRole('button', { name: 'Add member' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Use 16 characters or more.')
  await dialog.getByLabel('Name').fill('Too Short')
  await dialog.getByLabel('Email').fill('short@example.test')
  await dialog.getByLabel('First password').fill('only 15 chars..')
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Use 16 characters or more.')
  await page.keyboard.press('Escape')

  // The token of the other member is in the list of all tokens. The admin deletes it.
  await page.getByRole('tab', { name: 'Security' }).click()
  const tokens = page.getByRole('table', { name: 'API tokens of all members' })
  const row = tokens.getByRole('row', { name: /Sam laptop/ })
  await expect(row).toContainText('Sam Security')
  page.once('dialog', (d) => d.accept())
  await row.getByRole('button', { name: 'Delete the token Sam laptop of Sam Security' }).click()
  await expect(page.getByText('Deleted the token')).toBeVisible()
  await expect(row).toBeHidden()

  // Sign the member out on all devices: the next page of the member is the sign-in page.
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Sign Sam Security out on all devices' }).click()
  await expect(page.getByText('Ended 1 sign-in of Sam Security')).toBeVisible()
  await sam.goto('/settings')
  await expect(sam).toHaveURL(/\/login$/)

  // Back to the state that the other tests expect.
  await api.call('PATCH', '/admin/install', { name: '', min_password: 10, session_days: 30 })
  await sam.context().close()
  await api.dispose()
})

test('a member sets a photo in "Your settings", the others see it, and the member removes it', async ({ page, browser }) => {
  const api = await Api.admin()
  await api.member('Fay Photo', 'fay.photo@example.test', 'tester', 'tester pass 12345')
  const fay = await pageAs(browser, 'fay.photo@example.test', 'tester pass 12345')
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')

  await fay.goto('/settings')
  await expect(fay.getByRole('img', { name: 'Your initials' })).toHaveText('FP')
  // A file that is not a picture is refused, also with the name of a picture.
  await fay.getByLabel('Photo file').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: Buffer.from('<html>not a picture</html>') })
  await expect(fay.getByRole('alert')).toHaveText('Use a PNG, JPEG, GIF or WebP picture.')
  await expect(fay.getByRole('img', { name: 'Your initials' })).toBeVisible()

  await fay.getByLabel('Photo file').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: png })
  await expect(fay.getByText('Photo saved')).toBeVisible()
  const photo = fay.getByRole('img', { name: 'Your photo' })
  await expect(photo).toHaveAttribute('src', /^\/api\/users\/\d+\/photo\?v=\d+$/)
  // The browser can load the picture.
  await expect.poll(() => photo.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(1)

  // The admin sees the photo in the list of members.
  await page.goto('/admin/members')
  const row = page.getByRole('row', { name: /Fay Photo/ })
  await expect(row.locator('img')).toHaveAttribute('src', /\/photo\?v=/)

  await fay.getByRole('button', { name: 'Remove photo' }).click()
  await expect(fay.getByText('Photo removed')).toBeVisible()
  await expect(fay.getByRole('img', { name: 'Your initials' })).toBeVisible()
  await expect(fay.getByRole('button', { name: 'Remove photo' })).toBeHidden()
  await page.reload()
  await expect(row).toBeVisible()
  await expect(row.locator('img')).toHaveCount(0)
  await fay.context().close()
  await api.dispose()
})

test('a member chooses the dark appearance and a time zone in "Your settings"', async ({ page, browser }) => {
  const api = await Api.admin()
  await api.member('Dara Dark', 'dara.dark@example.test', 'lead', 'lead pass 12345')
  await api.project('Dark Mode', 'DARK')
  await api.newCase('DARK', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']], { tags: ['smoke'], priority: 'high' })
  const dara = await pageAs(browser, 'dara.dark@example.test', 'lead pass 12345')

  await dara.goto('/settings')
  const prefs = dara.getByRole('region', { name: 'Appearance and time zone' })
  const html = dara.locator('html')
  const background = () => dara.evaluate(() => getComputedStyle(document.body).backgroundColor)
  // The test browser has a light device, so "As the device" is light.
  await expect(prefs.getByRole('radio', { name: 'As the device' })).toBeChecked()
  await expect(html).not.toHaveClass(/dark/)
  expect(await background()).toBe('rgb(244, 244, 241)')

  // The choice shows as checked at once, with "Saving…"; the test waits for "Saved" next to it.
  await prefs.getByRole('radio', { name: 'Dark' }).click()
  await expect(prefs.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await expect(prefs.getByRole('radio', { name: 'Dark' })).toBeChecked()
  await expect(html).toHaveClass(/dark/)
  expect(await background()).toBe('rgb(17, 18, 21)')
  // The choice is saved for the member: it is there after a reload, on each page.
  await dara.goto('/p/DARK/cases')
  await expect(html).toHaveClass(/dark/)
  await expect(dara.getByRole('link', { name: /^DARK-TC1/ })).toBeVisible()
  await dara.goto('/p/DARK/cases/1')
  await expect(dara.getByLabel('Title')).toHaveValue('Pay with a saved card')
  await dara.goto('/help/playwright')
  await expect(dara.getByRole('heading', { level: 1 })).toBeVisible()
  // "As the device" follows the device, also while the page is open.
  await dara.goto('/settings')
  await prefs.getByRole('radio', { name: 'As the device' }).click()
  await expect(html).not.toHaveClass(/dark/)
  await dara.emulateMedia({ colorScheme: 'dark' })
  await expect(html).toHaveClass(/dark/)
  await dara.emulateMedia({ colorScheme: 'light' })
  await expect(html).not.toHaveClass(/dark/)
  // The choice is for one member: the admin still has the light page.
  await page.goto('/settings')
  await expect(page.locator('html')).not.toHaveClass(/dark/)

  // The time zone changes the dates that testgem shows. The admin reads the audit log in two zones a day apart.
  const zone = page.getByLabel('Time zone', { exact: true })
  const time = page.getByRole('table', { name: 'Audit log' }).getByRole('row').nth(1).getByRole('time')
  await zone.selectOption('Pacific/Kiritimati') // 14 hours after UTC
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await page.goto('/admin/audit')
  const east = await time.innerText()
  // The time of a version in the case history uses the time zone too.
  const versionTime = page.getByRole('tabpanel').getByRole('time').first()
  await page.goto('/p/DARK/cases/1')
  await page.getByRole('tab', { name: /^History/ }).click()
  const eastVersion = await versionTime.getAttribute('title')
  await page.goto('/settings')
  await zone.selectOption('Pacific/Pago_Pago') // 11 hours before UTC
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await page.goto('/admin/audit')
  await expect(time).not.toHaveText(east)
  await page.goto('/p/DARK/cases/1')
  await page.getByRole('tab', { name: /^History/ }).click()
  await expect(versionTime).not.toHaveAttribute('title', eastVersion!)
  // Back to the time zone of the device.
  await page.goto('/settings')
  await zone.selectOption('')
  await expect(zone).toHaveValue('')

  // "AI assistant" says the state of the AI for a member who is not an admin.
  await expect(dara.getByRole('region', { name: 'AI assistant' })).toContainText('The AI of this install is off.')
  await expect(dara.getByRole('region', { name: 'AI assistant' })).toContainText('An admin manages the key, the model and the rules.')

  await dara.context().close()
  await api.dispose()
})
