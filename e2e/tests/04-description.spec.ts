import { test, expect } from '@playwright/test'

const TASK = `| id | E3 |
| --- | --- |
| title | Scenario runner |
| topic | guards |
| status | todo |

## Goal

Headless scenarios with a \`TargetPuppet\` and a **small** scenario object.

## Read first

- \`docs/proposals/enemy.md\` section 8.2
- [spec](https://example.com/spec)
- [bad](javascript:alert(1))

## Done when

- A body in view alarms
- Noise makes it suspicious

## Out of scope

Bird's view camera.
`

test('a task file imports with its description, topic and checks', async ({ page, request }) => {
  const res = await request.post('/api/import', { data: { key: 'DSC', name: 'Descriptions', text: TASK, source: 'tasks/items/e3.md' } })
  expect(res.ok()).toBeTruthy()
  const errors: string[] = []
  page.on('pageerror', e => errors.push(String(e)))
  await page.goto('/#/i/DSC-1')
  const md = page.locator('.md')
  await expect(md.getByRole('heading', { name: 'Goal' })).toBeVisible()
  await expect(md.getByRole('heading', { name: 'Out of scope' })).toBeVisible()
  await expect(md.locator('code', { hasText: 'TargetPuppet' })).toBeVisible()
  await expect(md.locator('strong')).toHaveText('small')
  await expect(md.locator('a[href^="https://example.com"]')).toHaveCount(1)
  await expect(md.locator('a[href^="javascript"]')).toHaveCount(0)
  await expect(page.getByText('guards')).toBeVisible()
  await expect(page.getByText('Noise makes it suspicious')).toBeVisible() // a check, not in the description
  await expect(md.getByText('Noise makes it suspicious')).toHaveCount(0)
  expect(errors).toEqual([])
  // Edit: the description field holds the markdown.
  await page.getByRole('button', { name: 'Edit issue' }).click()
  await expect(page.getByLabel('Description (markdown)')).toHaveValue(/## Goal/)
})
