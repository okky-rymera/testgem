import { expect, type Page } from '@playwright/test'

import { Api, mainMenu, type T, test } from './lib'

// The top bar looks the same on each page: the name of the section in the main menu, at one place and size. On the page
// of an item (a case, a shared step, a run) the name is a link to the section. The path and the ID of the item are
// above its title. The project is not in the bar: the main menu shows it.

/** The title in the bar, as text: some pages have their main heading in the content. */
const bar = (page: Page, title: string) => page.getByRole('main').getByText(title, { exact: true }).first()
/** The same title as a link to the section, on the page of an item. */
const section = (page: Page, name: string) => page.getByRole('main').getByRole('link', { name, exact: true })
const path = (page: Page) => page.getByRole('navigation', { name: 'Breadcrumb' })

let api: Api
let folder: T.Folder

test.beforeAll(async () => {
  api = await Api.admin()
  await api.project('Header project', 'HEAD')
  folder = await api.call<T.Folder>('POST', '/projects/HEAD/folders', { name: 'Checkout', parent_id: null, kind: 'case' })
  await api.newCase('HEAD', 'Pay with a card', [['Pay.', 'The order is paid.']], { folder_id: folder.id })
  await api.call('POST', '/projects/HEAD/shared-steps', { folder_id: null, title: 'Sign in', owner_id: null, steps: [{ action: 'Sign in.', expected: 'The home page shows.' }], params: [] })
  await api.call('POST', '/projects/HEAD/runs', { name: 'First round', environment: 'staging', case_numbers: [1] })
})
test.afterAll(() => api.dispose())

test('each page shows the name of its section in the top bar, at the same place and size', async ({ page }) => {
  let at: { y: number; height: number } | undefined
  // The title, and the main heading of the page when it is in the content.
  for (const [url, title, heading = title] of [
    ['/', 'Projects'],
    ['/p/HEAD', 'Overview'],
    ['/p/HEAD/inbox', 'AI inbox'],
    ['/p/HEAD/cases', 'Test cases', 'All test cases'],
    [`/p/HEAD/cases?folder=${folder.id}`, 'Test cases', 'Checkout'],
    ['/p/HEAD/cases/1', 'Test cases'],
    ['/p/HEAD/shared', 'Shared steps', 'All shared steps'],
    ['/p/HEAD/shared/1', 'Shared steps', 'Sign in'],
    ['/p/HEAD/definitions', 'Definitions'],
    ['/p/HEAD/runs', 'Runs'],
    ['/p/HEAD/runs/1', 'Runs', 'First round'],
    ['/p/HEAD/automation', 'Automation'],
    ['/p/HEAD/settings', 'Settings'],
    ['/p/HEAD/search', 'Search'],
    ['/admin/audit', 'Admin'],
    ['/settings', 'Your settings'],
    ['/help', 'Help', 'What testgem is'],
  ]) {
    await page.goto(url)
    await expect(bar(page, title), url).toBeVisible()
    await expect(page.getByRole('heading', { level: 1 }), `${url}: one main heading`).toHaveText([heading])
    // The box of the text itself: on the page of an item, a link is around it.
    const box = await bar(page, title).evaluate((el) => {
      const range = document.createRange()
      range.selectNodeContents(el)
      const r = range.getBoundingClientRect()
      return { x: r.x, y: r.y, height: r.height }
    })
    at ??= box
    expect(Math.abs(box.y - at.y), `${url}: the title is at the height of the others`).toBeLessThan(1)
    expect(box.height, url).toBe(at.height)
    // The path of a case is below the top bar.
    if (url === '/p/HEAD/cases/1') expect((await path(page).boundingBox())!.y).toBeGreaterThan(box.y + box.height)
  }
})

test('the page of an item links to its section, and shows its path and its ID above its title', async ({ page }) => {
  await page.goto('/p/HEAD/cases/1')
  await expect(path(page).getByRole('link')).toHaveText(['Checkout'])
  await expect(path(page).getByRole('button', { name: 'Copy ID HEAD-TC1' })).toBeVisible()
  await section(page, 'Test cases').click()
  await expect(page).toHaveURL(/\/p\/HEAD\/cases$/)

  await page.goto('/p/HEAD/runs/1')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('First round')
  const id = (await page.getByRole('button', { name: 'Copy ID RUN-1' }).boundingBox())!
  expect(id.y + id.height).toBeLessThanOrEqual((await page.getByRole('heading', { level: 1 }).boundingBox())!.y)
  // Paper has no main menu: the project shows above the header there, and not on the screen.
  const project = page.getByRole('main').getByText('Header project', { exact: true })
  await expect(project).toBeHidden()
  await page.emulateMedia({ media: 'print' })
  await expect(project).toBeVisible()
  await expect(page.getByText('RUN-1', { exact: true })).toBeVisible()
  await page.emulateMedia({ media: null })
  await section(page, 'Runs').click()
  await expect(page).toHaveURL(/\/p\/HEAD\/runs$/)

  // An item that is not there keeps the way back to its section.
  for (const [url, title] of [
    ['/p/HEAD/cases/99', 'Test cases'],
    ['/p/HEAD/shared/99', 'Shared steps'],
    ['/p/HEAD/runs/99', 'Runs'],
  ]) {
    await page.goto(url)
    await expect(section(page, title), url).toBeVisible()
    await expect(path(page), url).toHaveCount(0)
  }
  await expect(mainMenu(page)).toContainText('Header project')
})

test('a long title of a case or a shared step wraps and shows whole, and the page of a case fits on a phone', async ({ page }) => {
  await api.project('Long titles wrap', 'LWRP')
  const long = 'The retail price stays hidden for a wholesale customer who signs in, adds a product to the cart, changes the currency, and goes back to the shop page'
  await api.newCase('LWRP', long, [['Open the shop.', 'No retail price shows.']])
  await api.call('POST', '/projects/LWRP/shared-steps', { folder_id: null, title: long, owner_id: null, steps: [{ action: 'Sign in.', expected: 'The shop shows.' }], params: [] })
  const title = page.getByLabel('Title')
  const whole = () => title.evaluate((el) => el.scrollHeight <= el.clientHeight && el.scrollWidth <= el.clientWidth)

  for (const [width, lines] of [
    [1280, 2],
    [375, 5],
  ]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/p/LWRP/cases/1')
    await expect(title).toHaveValue(long)
    await expect.poll(whole, { message: `the title of the case at ${width} px` }).toBe(true)
    expect((await title.boundingBox())!.height, `${width} px`).toBeGreaterThan((lines - 0.5) * 32)
    // The tabs go to a second line before they make the page wider than the window.
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `the width of the page at ${width} px`).toBe(width)
    // A click on "Edit" of a shared step keeps the height of the title.
    await page.goto('/p/LWRP/shared/1')
    const read = (await page.getByRole('heading', { level: 1, name: long }).boundingBox())!
    await page.getByRole('button', { name: 'Edit', exact: true }).click()
    await expect.poll(whole, { message: `the title of the shared step at ${width} px` }).toBe(true)
    expect(Math.abs((await title.boundingBox())!.height - read.height), `${width} px`).toBeLessThan(1)
  }
  // The smallest phones.
  await page.setViewportSize({ width: 320, height: 800 })
  for (const url of ['/p/LWRP/cases/1', '/p/LWRP/shared/1']) {
    await page.goto(url)
    await expect(page.getByRole('tab', { name: 'History' })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `the width of ${url} at 320 px`).toBe(320)
  }

  // The title is one line of text: a pasted line break becomes a space, and Enter saves. With no change, Enter does nothing.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/p/LWRP/cases/1')
  await title.press('Enter')
  await expect(title).toHaveValue(long)
  // Enter that ends a word in an input method (Japanese, Chinese) saves nothing. In Safari only the key code 229 tells it.
  await title.fill('Pay with')
  await title.dispatchEvent('keydown', { key: 'Enter', isComposing: true })
  await title.dispatchEvent('keydown', { key: 'Enter', keyCode: 229 })
  await title.fill('Pay with\n a card')
  await expect(title).toHaveValue('Pay with a card')
  await title.press('Enter')
  await expect(page.getByRole('button', { name: 'Save as version 3' })).toBeVisible()
  await expect(title).toHaveValue('Pay with a card')
})
