import { test, expect } from '@playwright/test'
import { shot } from '../helpers/shot'

// Runs after 01-tour, which seeds the data.
test('light scheme', async ({ page }) => {
  await page.goto('/#/home')
  const html = page.locator('html')
  await expect(html).toHaveAttribute('data-theme', 'dark')

  await page.getByRole('button', { name: 'Light mode' }).click()
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect(page.getByRole('button', { name: 'Dark mode' })).toBeVisible()
  await shot(page, '17-light-catch-up')

  // The pick survives a reload.
  await page.reload()
  await expect(html).toHaveAttribute('data-theme', 'light')

  await page.goto('/#/p/PAN/board')
  await expect(page.getByRole('navigation', { name: 'Project', exact: true })).toBeVisible()
  await shot(page, '18-light-board')

  await page.getByRole('button', { name: 'Dark mode' }).click()
  await expect(html).toHaveAttribute('data-theme', 'dark')
})

test('follows the system until a choice is made', async ({ browser, baseURL }) => {
  const ctx = await browser.newContext({ baseURL, colorScheme: 'light' })
  const page = await ctx.newPage()
  await page.goto('/#/home')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await ctx.close()
})
