import { expect, test } from '@playwright/test'

import { adminState } from '../playwright.config'
import { admin } from './lib'

// This runs first, on the empty database. All other tests use the session that it saves.
test('a new server asks for the first account, and that account is the admin', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Set up testgem' })).toBeVisible()

  // A short password is refused, with the message next to the field.
  await page.getByLabel('Your name').fill(admin.name)
  await page.getByLabel('Work email').fill(admin.email)
  await page.getByLabel('Password').fill('short')
  await page.getByRole('button', { name: 'Create the admin account' }).click()
  await expect(page.getByRole('alert')).toHaveText('Use 10 characters or more.')

  await page.getByLabel('Password').fill(admin.password)
  await page.getByRole('button', { name: 'Create the admin account' }).click()

  // The person is signed in, and the menu shows the admin area.
  await expect(page.getByRole('navigation', { name: 'Main' })).toContainText(admin.name)
  await expect(page.getByRole('link', { name: 'Admin', exact: true })).toBeVisible()

  await page.context().storageState({ path: adminState })
})
