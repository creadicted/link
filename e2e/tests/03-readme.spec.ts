import { test, expect } from '@playwright/test'
import { README_DIR, shot } from '../helpers/shot'
import { QUESTION } from '../helpers/seed'

// Runs after 01-tour, which seeds the data. Unlike the docs screenshots, these two are committed
// (docs/assets/readme-*.png) because GitHub shows the README without building the docs.
test('README screenshot', async ({ page }) => {
  await page.goto('/#/home')
  await expect(page.getByText(QUESTION).first()).toBeVisible()
  await shot(page, 'readme', { dir: README_DIR })
})
