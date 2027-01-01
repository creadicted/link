import { test, expect } from '@playwright/test'
import { ID, QUESTION, seed } from '../helpers/seed'
import { shot } from '../helpers/shot'

test.describe.configure({ mode: 'serial' })

test.beforeAll(async ({ playwright, baseURL }) => {
  const request = await playwright.request.newContext({ baseURL })
  await seed(request)
  await request.dispose()
})

/** Open a route and wait until the page has rendered. */
async function open(page: import('@playwright/test').Page, hash: string) {
  await page.goto('/#/' + hash)
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
}

test('catch up shows what needs you', async ({ page }) => {
  await open(page, 'home')
  await expect(page.getByText(QUESTION).first()).toBeVisible()
  await shot(page, '01-catch-up')
})

test('inbox holds proposals from agents', async ({ page }) => {
  await open(page, 'inbox')
  await expect(page.getByText('Add a search box for recipes').first()).toBeVisible()
  await shot(page, '02-inbox')
})

test('projects list', async ({ page }) => {
  await open(page, 'projects')
  await expect(page.getByText('Pantry').first()).toBeVisible()
  await shot(page, '03-projects')
})

for (const [tab, name] of [['overview', '04-project-overview'], ['board', '05-board'], ['list', '06-list'], ['timeline', '07-timeline'], ['chains', '08-chains'], ['file', '09-tasks-md']] as const) {
  test(`project ${tab}`, async ({ page }) => {
    await open(page, `p/PAN/${tab}`)
    await expect(page.getByRole('navigation', { name: 'Project' }).getByRole('link', { name: /./ }).first()).toBeVisible()
    await shot(page, name)
  })
}

test('issue that waits for an answer', async ({ page }) => {
  await open(page, 'i/' + ID.privacy)
  await expect(page.getByText(QUESTION).first()).toBeVisible()
  await shot(page, '10-issue-question')
})

test('issue in review', async ({ page }) => {
  await open(page, 'i/' + ID.invite)
  await expect(page.getByText('Check the link opens on a phone').first()).toBeVisible()
  await shot(page, '11-issue-review')
})

test('issue in progress', async ({ page }) => {
  await open(page, 'i/' + ID.queue)
  await expect(page.getByText('Airplane mode on a device').first()).toBeVisible()
  await shot(page, '17-issue-running')
})

for (const [view, name] of [['running', '12-running'], ['week', '13-this-week'], ['next', '14-up-next']] as const) {
  test(`view ${view}`, async ({ page }) => {
    await open(page, `v/${view}`)
    await shot(page, name)
  })
}

test('plan', async ({ page }) => {
  await open(page, 'plan')
  await shot(page, '15-plan')
})

test('connect agent', async ({ page }) => {
  await open(page, 'setup')
  await shot(page, '16-connect-agent')
})

test('needs refinement lists ready issues without description or checks', async ({ page }) => {
  await open(page, 'v/refine')
  await expect(page.getByRole('heading', { name: 'Needs refinement' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Needs refinement' })).toBeVisible()
})
