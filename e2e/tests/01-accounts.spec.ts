import { expect, test } from '@playwright/test'

import { admin, Api, mainMenu, signedOutPage, signIn } from './lib'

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

  await page.getByLabel('Current password').fill(lena.password)
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved. Your other devices are signed out.')).toBeVisible()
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
