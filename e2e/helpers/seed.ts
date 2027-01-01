import type { APIRequestContext } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

let n = 0

/** Call an MCP tool the way an agent does: stateless JSON-RPC over HTTP. */
export async function agent(request: APIRequestContext, name: string, args: Record<string, unknown>) {
  const res = await request.post('/mcp', {
    headers: { accept: 'application/json, text/event-stream' },
    data: { jsonrpc: '2.0', id: ++n, method: 'tools/call', params: { name, arguments: { agent: 'Claude', ...args } } },
  })
  const body = await res.json()
  if (body.error || body.result?.isError) throw new Error(`${name}: ${JSON.stringify(body.error ?? body.result)}`)
  return body.result
}

/** A believable project: done, running, waiting for you, in review, blocked, and proposed work. */
export async function seed(request: APIRequestContext) {
  const text = readFileSync(join(import.meta.dirname, '..', 'fixtures', 'pantry.md'), 'utf8')
  const res = await request.post('/api/import', { data: { key: 'pan', name: 'Pantry', text } })
  if (!res.ok()) throw new Error(`import: ${res.status()} ${await res.text()}`)

  await agent(request, 'start_issue', { issue: 'PAN-2' })
  await agent(request, 'add_note', { issue: 'PAN-2', text: 'Changes now go into a local queue. Next is replaying them in order.' })
  await agent(request, 'set_checks', { issue: 'PAN-2', done: [] })

  await agent(request, 'start_issue', { issue: 'PAN-5' })
  await agent(request, 'ask_user', {
    issue: 'PAN-5',
    question: 'Which privacy text should the page use?',
    context: 'I recommend the short version: the app stores everything on the device and sends nothing.',
    options: ['Short version', 'Full legal text', 'Link to a website'],
  })

  await agent(request, 'propose_issue', {
    project: 'PAN',
    title: 'Add a search box for recipes',
    why: 'The list gets long once a few dozen recipes are stored.',
    checks: ['Typing filters the list', 'Clearing the box shows all recipes'],
  })
}
