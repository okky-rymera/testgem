import { expect, test } from '@playwright/test'

import { Api, mainMenu } from './lib'

// Projects and project groups. Project keys of this file: SHOP, PAY, ARC, OLDK, NEWK, DEL.

test('a new project gets a suggested key, a group, and opens on its case list', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'New group' }).click()
  const groupDialog = page.getByRole('dialog', { name: 'New group' })
  await groupDialog.getByLabel('Group name').fill('Web')
  await groupDialog.getByRole('radio', { name: 'Color #1E7B4A' }).click()
  await groupDialog.getByRole('button', { name: 'Create group' }).click()
  await expect(groupDialog).toBeHidden()

  await page.getByRole('button', { name: 'New project' }).click()
  const dialog = page.getByRole('dialog', { name: 'New project' })
  await dialog.getByLabel('Project name').fill('Shop Frontend')
  // testgem suggests a key from the name.
  await expect(dialog.getByText('Suggested from the name. You can change it.')).toBeVisible()
  await expect(dialog.getByLabel('Key')).not.toHaveValue('')

  // A key that does not follow the rule is refused before the save.
  await dialog.getByLabel('Key').fill('1A')
  await expect(dialog.getByText('Use 2–6 letters or digits, starting with a letter.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Create project' })).toBeDisabled()

  // The person types a key. Lower case becomes upper case.
  await dialog.getByLabel('Key').fill('shop')
  await expect(dialog.getByLabel('Key')).toHaveValue('SHOP')
  await expect(dialog.getByText('Available')).toBeVisible()
  await expect(dialog.getByText('Cases get IDs like SHOP-1')).toBeVisible()

  await dialog.getByLabel('Project group').click()
  await page.getByRole('option', { name: 'Web' }).click()
  await dialog.getByLabel('Repository (optional)').fill('github.com/acme/shop')
  await dialog.getByRole('button', { name: 'Create project' }).click()

  await expect(page).toHaveURL(/\/p\/SHOP\/cases$/)
  await expect(page.getByRole('heading', { name: 'No test cases here yet' })).toBeVisible()
  await expect(mainMenu(page)).toContainText('Shop Frontend')

  // The projects page shows it in its group.
  await mainMenu(page).getByRole('link', { name: 'All projects' }).click()
  const card = page.getByRole('link', { name: /Shop Frontend/ })
  await expect(card).toContainText('acme/shop')
  await expect(card).toContainText('0 cases')
  await expect(page.getByRole('heading', { name: 'Web', exact: true })).toBeVisible()
})

test('a key that another project uses is refused', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Payments', 'PAY')
  await api.dispose()

  await page.goto('/')
  await page.getByRole('button', { name: 'New project' }).click()
  const dialog = page.getByRole('dialog', { name: 'New project' })
  await dialog.getByLabel('Project name').fill('Payroll')
  await dialog.getByLabel('Key').fill('PAY')
  await expect(dialog.getByText('PAY is already used by Payments.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Create project' })).toBeDisabled()
})

test('the filter and the archive tab choose which projects show', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Archive Me', 'ARC')
  await api.project('Keep Me', 'KEEP')
  await api.dispose()

  await page.goto('/')
  await page.getByLabel('Filter projects').fill('archive')
  await expect(page.getByRole('link', { name: /Archive Me/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /Keep Me/ })).toBeHidden()
  await page.getByLabel('Filter projects').fill('no such project')
  await expect(page.getByRole('heading', { name: 'No projects match' })).toBeVisible()

  // Archive the project in its settings.
  await page.goto('/p/ARC/settings')
  await page.getByRole('button', { name: 'Archive', exact: true }).click()
  await expect(page.getByText('Take the project out of the archive')).toBeVisible()

  await page.goto('/')
  await expect(page.getByRole('link', { name: /Keep Me/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /Archive Me/ })).toBeHidden()
  await page.getByRole('tab', { name: 'Archived' }).click()
  await expect(page.getByRole('link', { name: /Archive Me/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /Keep Me/ })).toBeHidden()

  // Restore it.
  await page.goto('/p/ARC/settings')
  await page.getByRole('button', { name: 'Restore' }).click()
  await expect(page.getByText('Archive project')).toBeVisible()
  await page.goto('/')
  await expect(page.getByRole('link', { name: /Archive Me/ })).toBeVisible()
})

test('a group can be renamed and deleted, and its projects stay', async ({ page }) => {
  const api = await Api.admin()
  const group = await api.call<{ id: number }>('POST', '/groups', { name: 'Mobile', color: '#6941C6' })
  await api.project('Mobile App', 'MOB', { group_id: group.id })
  await api.dispose()

  await page.goto('/')
  const section = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Mobile', exact: true }) })
  await section.getByRole('button', { name: 'Rename' }).click()
  const dialog = page.getByRole('dialog', { name: 'Rename group' })
  await dialog.getByLabel('Group name').fill('Apps')
  await dialog.getByRole('button', { name: 'Rename' }).click()
  await expect(page.getByRole('heading', { name: 'Apps', exact: true })).toBeVisible()

  page.once('dialog', (d) => d.accept())
  await page
    .locator('section')
    .filter({ has: page.getByRole('heading', { name: 'Apps', exact: true }) })
    .getByRole('button', { name: 'Delete group' })
    .click()
  await expect(page.getByRole('heading', { name: 'Apps', exact: true })).toBeHidden()
  const noGroup = page.locator('section').filter({ has: page.getByRole('heading', { name: 'No group', exact: true }) })
  await expect(noGroup.getByRole('link', { name: /Mobile App/ })).toBeVisible()
})

test('the project settings save the name, the repository and the story label', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Settings Demo', 'SETT')
  await api.dispose()

  await page.goto('/p/SETT/settings')
  await page.getByLabel('Project name').fill('Settings Demo 2')
  await page.getByLabel('Repository').fill('github.com/acme/shop')
  await page.getByLabel('Story label (optional)').fill('story')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved', { exact: true })).toBeVisible()

  await page.reload()
  await expect(page.getByLabel('Project name')).toHaveValue('Settings Demo 2')
  await expect(page.getByLabel('Repository')).toHaveValue(/acme\/shop/)
  await expect(page.getByLabel('Story label (optional)')).toHaveValue('story')
  await expect(mainMenu(page)).toContainText('Settings Demo 2')
})

test('after a key change the old IDs and addresses keep working', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Key Change', 'OLDK')
  await api.newCase('OLDK', 'Pay with a saved card', [['Select Pay now.', 'The order is confirmed.']])
  await api.dispose()

  await page.goto('/p/OLDK/settings')
  await page.getByRole('button', { name: 'Change key' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change the key of Key Change' })
  await dialog.getByLabel('New key').fill('OLDK')
  await expect(dialog.getByText("That's the current key.")).toBeVisible()
  await dialog.getByLabel('New key').fill('NEWK')
  await expect(dialog.getByText('Available')).toBeVisible()
  await expect(dialog).toContainText('OLDK-1 becomes NEWK-1')
  await dialog.getByRole('button', { name: 'Change key' }).click()

  await expect(page.getByText('The key is now NEWK')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/NEWK\/settings$/)
  await expect(page.getByLabel('Key')).toHaveValue('NEWK')
  await expect(page.getByText('Old keys still accepted: OLDK.')).toBeVisible()

  // The case list shows the new ID.
  await page.goto('/p/NEWK/cases')
  await expect(page.getByRole('link', { name: /NEWK-1.*Pay with a saved card/ })).toBeVisible()
  // An old link still opens the case.
  await page.goto('/p/OLDK/cases/1')
  await expect(page.getByLabel('Title')).toHaveValue('Pay with a saved card')
  // No other project can take the old key.
  await page.goto('/')
  await page.getByRole('button', { name: 'New project' }).click()
  await page.getByRole('dialog').getByLabel('Project name').fill('Other')
  await page.getByRole('dialog').getByLabel('Key').fill('OLDK')
  await expect(page.getByRole('dialog').getByText('OLDK is already used by Key Change.')).toBeVisible()
})

test('an admin deletes a project after typing its name', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Delete Me', 'DEL')
  await api.dispose()

  await page.goto('/p/DEL/settings')
  await page.getByRole('button', { name: 'Delete project' }).click()
  const dialog = page.getByRole('dialog', { name: 'Delete Delete Me?' })
  await dialog.getByRole('textbox').fill('Delete')
  await expect(dialog.getByRole('button', { name: 'Delete project' })).toBeDisabled()
  await dialog.getByRole('textbox').fill('Delete Me')
  await dialog.getByRole('button', { name: 'Delete project' }).click()

  await expect(page).toHaveURL(/127\.0\.0\.1:\d+\/$/)
  await expect(page.getByRole('heading', { name: 'Projects', exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /Delete Me/ })).toBeHidden()
})

test('an empty project shows three ways to start', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Empty Project', 'EMPT')
  await api.dispose()

  await page.goto('/p/EMPT')
  await expect(page.getByRole('heading', { name: 'Set up Empty Project' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Connect Playwright' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Draft cases with AI' })).toBeVisible()
  await page.getByRole('link', { name: 'Write a case' }).click()
  await expect(page).toHaveURL(/\/p\/EMPT\/cases\/new$/)
})
