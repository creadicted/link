import { defineConfig } from '@playwright/test'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const PORT = 4701
const bin = join(import.meta.dirname, '.bin', process.platform === 'win32' ? 'link.exe' : 'link')
// A fresh database per run, so the seeded data is the only data.
const dir = process.env.LINK_E2E_DIR ?? mkdtempSync(join(tmpdir(), 'link-e2e-'))

export default defineConfig({
  testDir: './tests',
  fullyParallel: false,
  workers: 1, // one shared server and database
  retries: process.env.CI ? 1 : 0,
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL: `http://localhost:${PORT}`,
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    colorScheme: 'dark', // the docs show dark unless a test picks light
    reducedMotion: 'reduce',
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
  webServer: {
    // Build first, then run: `go run` puts the binary in a temp folder that some security software blocks.
    command: `go build -o "${bin}" . && "${bin}" -port ${PORT} -db "${join(dir, 'link.db')}"`,
    cwd: '..',
    url: `http://localhost:${PORT}/api/state`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
