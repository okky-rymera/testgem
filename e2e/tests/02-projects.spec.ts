import { expect } from '@playwright/test'

import { Api, mainMenu, pageAs, type T, test } from './lib'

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
  // testgem suggests a key from the name: the first letter of each word.
  await expect(dialog.getByText('Suggested from the name. You can change it.')).toBeVisible()
  await expect(dialog.getByLabel('Key')).toHaveValue('SF')

  // A key that does not follow the rule is refused before the save.
  await dialog.getByLabel('Key').fill('1A')
  await expect(dialog.getByText('Use 2–16 letters or digits, starting with a letter.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Create project' })).toBeDisabled()

  // A key has 16 characters at most: the field keeps the first 16 of a longer one, and that key is valid.
  await dialog.getByLabel('Key').fill('WCVBOOKINGSYSTEMX')
  await expect(dialog.getByLabel('Key')).toHaveValue('WCVBOOKINGSYSTEM')
  await expect(dialog.getByText('Available')).toBeVisible()

  // The person types a key. Lower case becomes upper case.
  await dialog.getByLabel('Key').fill('shop')
  await expect(dialog.getByLabel('Key')).toHaveValue('SHOP')
  await expect(dialog.getByText('Available')).toBeVisible()
  // The dialog shows no example IDs (owner, 2026-12-07).
  await expect(dialog.getByText(/Cases get IDs like/)).toHaveCount(0)

  await dialog.getByLabel('Project group').click()
  await page.getByRole('option', { name: 'Web' }).click()
  await dialog.getByLabel('Repository (optional)').fill('github.com/acme/shop')
  await dialog.getByRole('button', { name: 'Create project' }).click()

  await expect(page).toHaveURL(/\/p\/SHOP\/cases$/)
  await expect(page.getByRole('heading', { name: 'No test cases here yet' })).toBeVisible()
  await expect(mainMenu(page)).toContainText('Shop Frontend')

  // The projects page shows it in its group.
  await mainMenu(page).getByRole('link', { name: 'All projects' }).click()
  const card = page.getByRole('article', { name: 'Shop Frontend' })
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
  await expect(dialog).toContainText('OLDK-TC1 becomes NEWK-TC1')
  await dialog.getByRole('button', { name: 'Change key' }).click()

  await expect(page.getByText('The key is now NEWK')).toBeVisible()
  await expect(page).toHaveURL(/\/p\/NEWK\/settings$/)
  await expect(page.getByLabel('Key')).toHaveValue('NEWK')
  await expect(page.getByText('Old keys still accepted: OLDK.')).toBeVisible()

  // The case list shows the new ID.
  await page.goto('/p/NEWK/cases')
  await expect(page.getByRole('link', { name: /NEWK-TC1.*Pay with a saved card/ })).toBeVisible()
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
  // The dialog offers a backup of the project first: one JSON file.
  const download = page.waitForEvent('download')
  await dialog.getByRole('link', { name: /Download a backup first/ }).click()
  const file = await download
  expect(file.suggestedFilename()).toBe('testgem-DEL-backup.json')
  let text = ''
  for await (const chunk of await file.createReadStream()) text += chunk
  const backup = JSON.parse(text)
  expect(backup.format).toBe('testgem-backup-1')
  expect(backup.project.name).toBe('Delete Me')
  expect(backup.cases).toEqual([])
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

test('the cards show the last run and the health, and a member finds a project by star, by "my projects" and by sort', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Card Alpha', 'CRDA')
  await api.project('Card Beta', 'CRDB')
  await api.newCase('CRDB', 'First case')
  await api.newCase('CRDB', 'Second case')
  const run = await api.call<T.Run>('POST', '/projects/CRDB/runs', { name: 'Round one' })
  const ids = run.items.map((i) => i.results[0].id)
  await api.call('PUT', `/projects/CRDB/runs/1/results/${ids[0]}`, { status: 'passed', actual: '', step_marks: {} })
  await api.call('PUT', `/projects/CRDB/runs/1/results/${ids[1]}`, { status: 'failed', actual: '', step_marks: {} })
  await api.call('POST', '/projects/CRDB/runs/1/close')

  await page.goto('/')
  await page.getByLabel('Filter projects').fill('Card ')
  const alpha = page.getByRole('article', { name: 'Card Alpha' })
  const beta = page.getByRole('article', { name: 'Card Beta' })
  await expect(alpha).toContainText('No closed run yet')
  await expect(beta).toContainText('Last run · just now')
  await expect(beta).toContainText('50% passed')
  await expect(beta).toContainText('2 cases')
  await expect(beta).toContainText('0% automated')
  // A failure with no cause: a person must look at it first.
  await expect(beta).toContainText('Needs triage')
  await api.call('PUT', `/projects/CRDB/runs/1/results/${ids[1]}/label`, { label: 'product_bug' })
  await page.reload()
  await page.getByLabel('Filter projects').fill('Card ')
  await expect(beta).toContainText('Failing')

  // Sort: the names first, then the project with the most cases, then the project with the last run.
  const names = page.getByRole('article')
  await expect(names).toHaveText([/Card Alpha/, /Card Beta/])
  await page.getByRole('combobox', { name: 'Sort' }).click()
  await page.getByRole('option', { name: 'Sort: Most cases' }).click()
  await expect(names).toHaveText([/Card Beta/, /Card Alpha/])
  await page.getByRole('combobox', { name: 'Sort' }).click()
  await page.getByRole('option', { name: 'Sort: Last run' }).click()
  await expect(names).toHaveText([/Card Beta/, /Card Alpha/])

  // A star keeps a project in the "Starred" tab. A click on the star does not open the project.
  await alpha.getByRole('button', { name: 'Give Card Alpha a star' }).click()
  await expect(alpha.getByRole('button', { name: 'Remove the star from Card Alpha' })).toHaveAttribute('aria-pressed', 'true')
  await expect(page).toHaveURL(/\/$/)
  await page.getByRole('tab', { name: 'Starred' }).click()
  await expect(alpha).toBeVisible()
  await expect(beta).toBeHidden()
  await alpha.getByRole('button', { name: 'Remove the star from Card Alpha' }).click()
  await expect(page.getByText('You have no projects with a star.')).toBeHidden() // the filter text is still there
  await expect(page.getByRole('heading', { name: 'No projects match' })).toBeVisible()

  // The admin made the two projects, so they are "my projects".
  await page.getByRole('tab', { name: 'My projects' }).click()
  await expect(alpha).toBeVisible()
  await expect(beta).toBeVisible()
  // A click on the card opens the project.
  await beta.click()
  await expect(page).toHaveURL(/\/p\/CRDB$/)
  await api.dispose()
})

test('a lead drags a project onto a group, and a tester cannot', async ({ page, browser }) => {
  const api = await Api.admin()
  const group = await api.call<T.Group>('POST', '/groups', { name: 'Drag Target', color: '#2D55E0' })
  await api.project('Drag Me', 'DRAG')
  await api.member('Tess Drag', 'tess.drag@example.test', 'tester', 'tester pass 123')

  await page.goto('/')
  const target = page.getByRole('region', { name: 'Drag Target' })
  // A group with no projects shows, as a place to drop one.
  await expect(target).toContainText('No projects in this group. Drag a project here.')
  await page.getByRole('article', { name: 'Drag Me' }).dragTo(target)
  await expect(page.getByText('Moved Drag Me to Drag Target')).toBeVisible()
  await expect(target.getByRole('article', { name: 'Drag Me' })).toBeVisible()
  const moved = await api.call<T.Project>('GET', '/projects/DRAG')
  expect(moved.group_id).toBe(group.id)

  // Back to no group.
  // The drop point is the heading line of the section. The section can be long, with its middle far down the page.
  await page.getByRole('article', { name: 'Drag Me' }).dragTo(page.getByRole('region', { name: 'No group' }), { targetPosition: { x: 60, y: 10 } })
  await expect(page.getByText('Moved Drag Me to no group')).toBeVisible()
  expect((await api.call<T.Project>('GET', '/projects/DRAG')).group_id).toBeNull()

  // A tester cannot move a project, and sees no empty groups.
  const tess = await pageAs(browser, 'tess.drag@example.test', 'tester pass 123')
  await tess.goto('/')
  await expect(tess.getByRole('article', { name: 'Drag Me' })).toHaveAttribute('draggable', 'false')
  await expect(tess.getByRole('region', { name: 'Drag Target' })).toBeHidden()
  await tess.context().close()
  await api.call('DELETE', `/groups/${group.id}`)
  await api.dispose()
})

test('a project is for its members only, and a member has another role in the project', async ({ page, browser }) => {
  const api = await Api.admin()
  await api.project('Members Only', 'MEMB')
  await api.newCase('MEMB', 'A private case')
  await api.member('Vera Inside', 'vera.inside@example.test', 'viewer', 'viewer pass 123')
  await api.member('Otto Outside', 'otto.outside@example.test', 'lead', 'lead pass 12345')

  // The admin closes the project and gives Vera (a viewer of the install) the tester role in it.
  await page.goto('/p/MEMB/settings')
  const members = page.getByRole('region', { name: 'Members' })
  await members.getByRole('radio', { name: /Project members only/ }).check()
  await members.getByRole('combobox', { name: 'Add a member to the project' }).click()
  // An admin always has access, so the list of people to add has no admin.
  await expect(page.getByRole('option', { name: 'Maya Admin' })).toBeHidden()
  await page.getByRole('option', { name: 'Vera Inside' }).click()
  const row = members.getByRole('listitem').filter({ hasText: 'Vera Inside' })
  await expect(row).toContainText('Viewer of the install')
  await expect(row.getByRole('combobox', { name: 'Role of Vera Inside in this project' })).toHaveText('Tester')
  await members.getByRole('button', { name: 'Save members' }).click()
  await expect(page.getByText('Saved the members')).toBeVisible()
  await page.reload()
  await expect(members.getByRole('radio', { name: /Project members only/ })).toBeChecked()
  await expect(members.getByRole('listitem').filter({ hasText: 'Vera Inside' })).toBeVisible()

  // Vera sees the project and can write in it, with the viewer role of the install.
  const vera = await pageAs(browser, 'vera.inside@example.test', 'viewer pass 123')
  await vera.goto('/')
  await vera.getByRole('article', { name: 'Members Only' }).click()
  await vera.goto('/p/MEMB/cases')
  await vera.getByRole('link', { name: 'New case' }).click()
  await vera.getByLabel('Title').fill('A case by Vera')
  await vera.getByRole('button', { name: 'Create case' }).click()
  await expect(vera.getByText('Created MEMB-TC2')).toBeVisible()
  // She is a tester of the project, not a lead: the settings are read only for her.
  await vera.goto('/p/MEMB/settings')
  await expect(vera.getByLabel('Project name')).toBeDisabled()
  await expect(vera.getByRole('button', { name: 'Save members' })).toBeHidden()

  // Otto is a lead of the install, and not a member: the project is not there for him.
  const otto = await pageAs(browser, 'otto.outside@example.test', 'lead pass 12345')
  await otto.goto('/')
  await otto.getByLabel('Filter projects').fill('Members Only')
  await expect(otto.getByRole('heading', { name: 'No projects match' })).toBeVisible()
  await otto.goto('/p/MEMB/cases')
  await expect(otto.getByText('No such project.')).toBeVisible()
  await expect(otto.getByText('A private case')).toBeHidden()
  await otto.goto('/p/MEMB/cases/1')
  await expect(otto.getByText('No such project.')).toBeVisible()

  // The admin opens the project to all, with Otto as a viewer of it: a lead of the install who can only read here.
  await members.getByRole('radio', { name: /All members of the install/ }).check()
  await members.getByRole('combobox', { name: 'Add a member to the project' }).click()
  await page.getByRole('option', { name: 'Otto Outside' }).click()
  await members.getByRole('combobox', { name: 'Role of Otto Outside in this project' }).click()
  await page.getByRole('option', { name: 'Viewer' }).click()
  await members.getByRole('button', { name: 'Save members' }).click()
  await expect(page.getByText('Saved the members')).toBeVisible()
  await otto.goto('/p/MEMB/cases')
  await expect(otto.getByRole('link', { name: /MEMB-TC1/ })).toBeVisible()
  await expect(otto.getByRole('link', { name: 'New case' })).toBeHidden()
  await expect(otto.getByRole('checkbox')).toHaveCount(0)
  // In a project where he has no project role, he is a lead as before.
  await api.project('Members Open', 'MEMO')
  await otto.goto('/p/MEMO/cases')
  await expect(otto.getByRole('link', { name: 'New case' })).toBeVisible()

  await vera.context().close()
  await otto.context().close()
  await api.dispose()
})

test('a new project shows a setup list, and the sample project shows the pages with content', async ({ page }) => {
  const api = await Api.admin()
  await api.project('Setup List', 'SETUP')

  await page.goto('/p/SETUP')
  const setup = page.getByRole('region', { name: 'Set up Setup List' })
  // The project is made. In these tests the install has no AI key, and more than one member.
  await expect(setup).toContainText('1 of 4 steps done')
  await expect(setup.getByRole('progressbar', { name: 'Setup progress' })).toHaveAttribute('aria-valuenow', '1')
  const steps = setup.getByRole('list', { name: 'Setup steps' })
  await expect(steps.getByRole('listitem', { name: 'Create the project: done' })).toBeVisible()
  await expect(steps.getByRole('listitem', { name: 'Add an AI key: to do' })).toContainText('Admin › AI')
  await expect(steps.getByRole('listitem', { name: 'Connect Playwright: to do' })).toBeVisible()
  await expect(steps.getByRole('listitem', { name: 'Set the GitHub repository: to do' })).toContainText('Optional')
  await expect(steps.getByRole('listitem', { name: 'Add your team: done' })).toBeVisible()

  // A step is done when testgem finds its result. Nobody ticks it.
  await api.newCase('SETUP', 'A first case')
  await page.reload()
  await expect(setup).toContainText('2 of 4 steps done')
  await expect(steps.getByRole('listitem', { name: 'Write or draft the first test cases: done' })).toBeVisible()

  // A lead or an admin hides the list.
  await setup.getByRole('button', { name: 'Hide setup' }).click()
  await expect(setup).toBeHidden()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Latest run of each type' })).toBeVisible()
  await expect(setup).toBeHidden()

  // The sample project, from a project with no content.
  await api.project('Setup Empty', 'SETE')
  await page.goto('/p/SETE')
  await expect(page.getByRole('region', { name: 'What shows here later' })).toContainText('After your first run, this page shows')
  await page.getByRole('button', { name: 'Open the sample project' }).click()
  await expect(page).toHaveURL(/\/p\/DEMO$/)
  await expect(page.getByRole('heading', { name: 'Latest run of each type' })).toBeVisible()
  // The newest run of each run type: an open Smoke run, and a Full run that met its rule.
  await expect(page.getByRole('link', { name: /^Smoke In progress/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Full Passed/ })).toBeVisible()
  await expect(page.getByRole('img', { name: /^Pass rate of the last 2 closed runs/ })).toBeVisible()
  await mainMenu(page).getByRole('link', { name: /Test cases/ }).click()
  await expect(page.getByRole('link', { name: /^DEMO-TC1 Pay with a saved card/ })).toBeVisible()
  await expect(page.getByText('6 cases')).toBeVisible()

  // The sample is a normal project: the admin deletes it.
  await api.call('DELETE', '/projects/DEMO?confirm=Sample+project')
  await api.dispose()
})
