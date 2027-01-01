import type { Locator, Page } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

const OUT = join(import.meta.dirname, '..', '..', 'docs', 'public', 'screenshots')

/**
 * Save documentation screenshots as docs/public/screenshots/<name>-dark.png and <name>-light.png.
 * The docs site shows the one that matches its own colour scheme.
 */
export async function shot(page: Page, name: string, opts: { locator?: Locator; mask?: Locator[]; dir?: string } = {}) {
  const out = opts.dir ?? OUT
  mkdirSync(out, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const target = opts.locator ?? page
  const before = await page.evaluate(() => document.documentElement.dataset.theme ?? 'dark')
  try {
    for (const scheme of ['dark', 'light'] as const) {
      await page.evaluate(s => { document.documentElement.dataset.theme = s }, scheme)
      await target.screenshot({ path: join(out, `${name}-${scheme}.png`), mask: opts.mask, maskColor: scheme === 'dark' ? '#26262b' : '#d9dbe0', animations: 'disabled' })
    }
  } finally {
    await page.evaluate(s => { document.documentElement.dataset.theme = s }, before)
  }
}

/** The screenshots that are committed, for the README. */
export const README_DIR = join(import.meta.dirname, '..', '..', 'docs', 'assets')
