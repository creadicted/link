import type { APIRequestContext } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

let n = 0

/** Issue ids of the seeded data, named by what they are. Tests use these, not literals. */
export const ID = {
  queue: 'PAN-6', // running, with tests and cost
  conflicts: 'PAN-7', // blocked by the queue and by the sync server
  invite: 'PAN-10', // in review
  privacy: 'PAN-11', // waiting for a decision
  crash: 'PAN-13', // waiting for a decision
  shopping: 'PAN-15', // running, by a second agent
  proposal: 'PAN-19', // in the inbox
  merge: 'SYN-4', // running on the server
  health: 'SYN-6', // in review
} as const

export const QUESTION = 'Which privacy text should the page use?'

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

async function api(request: APIRequestContext, method: 'GET' | 'POST' | 'PATCH', path: string, data?: unknown) {
  const res = await request.fetch(path, { method, data })
  if (!res.ok()) throw new Error(`${method} ${path}: ${res.status()} ${await res.text()}`)
  const text = await res.text()
  return text ? JSON.parse(text) : {}
}

function fixture(name: string) {
  return readFileSync(join(import.meta.dirname, '..', 'fixtures', name), 'utf8')
}

/** ids of an issue's checks, in order */
async function checks(request: APIRequestContext, issue: string): Promise<number[]> {
  const i = await api(request, 'GET', `/api/issues/${issue}`)
  return i.checks.map((c: { id: number }) => c.id)
}

/** What Claude Code does: the hook ties a session to an issue, then usage events carry the price. */
async function spend(request: APIRequestContext, session: string, issue: string | null, requests: [model: string, usd: number, tokens: number][]) {
  if (issue) await api(request, 'POST', '/hook', { session_id: session, tool_name: 'mcp__link__start_issue', tool_input: { issue } })
  const str = (stringValue: string) => ({ stringValue })
  const logRecords = requests.map(([model, usd, tokens], k) => ({
    attributes: [
      { key: 'event.name', value: str('claude_code.api_request') },
      { key: 'session.id', value: str(session) },
      { key: 'request_id', value: str(`${session}-${k}`) },
      { key: 'model', value: str(model) },
      { key: 'cost_usd', value: str(usd.toFixed(4)) },
      { key: 'input_tokens', value: { intValue: String(Math.round(tokens * 0.7)) } },
      { key: 'output_tokens', value: { intValue: String(Math.round(tokens * 0.3)) } },
    ],
  }))
  await api(request, 'POST', '/v1/logs', { resourceLogs: [{ scopeLogs: [{ logRecords }] }] })
}

const OPUS = 'claude-opus-4-1'
const SONNET = 'claude-sonnet-4-5'
const HAIKU = 'claude-haiku-4-5'

/**
 * A believable product: a recipe app with a sync server behind it. Some work is done, some runs,
 * some waits for a decision or a review, some is blocked, and agents have proposed more.
 */
export async function seed(request: APIRequestContext) {
  await api(request, 'POST', '/api/import', { key: 'pan', name: 'Pantry', text: fixture('pantry.md') })
  await api(request, 'POST', '/api/import', { key: 'syn', name: 'Pantry Sync', text: fixture('sync-api.md') })

  // Project details and milestones
  const goal = 'Private beta: ten friends use Pantry on their own phones by mid-February'
  await api(request, 'PATCH', '/api/projects/PAN', { desc: 'Recipes and shopping lists that work without a network.', repo: 'github.com/example/pantry', version: '0.3.0-beta', goal })
  await api(request, 'PATCH', '/api/projects/SYN', { desc: 'The server that keeps phones in step.', repo: 'github.com/example/pantry-sync', version: '0.2.1', goal })
  const state = await api(request, 'GET', '/api/state')
  const due: Record<string, [string, string]> = {
    'PAN/Recipe library': ['2026-12-23', 'Recipes live on the device.'],
    'PAN/Offline sync': ['2027-01-15', 'Edit anywhere, even in airplane mode.'],
    'PAN/Public beta': ['2027-02-01', 'Ten friends can install Pantry and get started alone.'],
    'PAN/Shopping list': ['2027-02-12', 'Cook from a recipe, then shop for it.'],
    'SYN/Accounts': ['2026-12-18', 'People can sign in safely.'],
    'SYN/Sync endpoint': ['2027-01-20', 'Phones send and receive changes.'],
  }
  for (const m of state.milestones as { id: number; project: string; name: string }[]) {
    const d = due[`${m.project}/${m.name}`]
    if (d) await api(request, 'PATCH', `/api/milestones/${m.id}`, { due: d[0], goal: d[1] })
  }

  // The queue: running, with progress, notes, tests and cost.
  await agent(request, 'start_issue', { issue: ID.queue })
  const queue = await checks(request, ID.queue)
  await agent(request, 'set_checks', { issue: ID.queue, done: [queue[0]] })
  await agent(request, 'add_note', { issue: ID.queue, text: 'Edits now go into a local queue on the device. Next is replaying them in order.' })
  await agent(request, 'record_test', { issue: ID.queue, name: 'Unit tests', command: 'npm test', result: '42 passed, 0 failed', passed: true })
  await agent(request, 'record_test', { issue: ID.queue, name: 'Airplane mode on a device', command: 'npm run e2e:offline', result: '1 failed: the queue is empty after a restart', passed: false })
  await spend(request, 'sess-queue', ID.queue, [[OPUS, 0.82, 64000], [SONNET, 0.31, 52000], [SONNET, 0.44, 71000], [HAIKU, 0.03, 22000], [SONNET, 0.27, 40000]])

  // The shopping list: a second agent, at the same time.
  await agent(request, 'start_issue', { issue: ID.shopping, agent: 'Codex' })
  const list = await checks(request, ID.shopping)
  await agent(request, 'set_checks', { issue: ID.shopping, agent: 'Codex', done: [list[0]] })
  await agent(request, 'add_note', { issue: ID.shopping, agent: 'Codex', text: 'Ingredients keep their amounts. Merging duplicates is next.' })
  await spend(request, 'sess-shopping', ID.shopping, [[SONNET, 0.36, 58000], [SONNET, 0.22, 33000], [HAIKU, 0.02, 15000]])

  // Decisions that wait for you.
  await agent(request, 'start_issue', { issue: ID.privacy })
  await agent(request, 'ask_user', {
    issue: ID.privacy,
    question: QUESTION,
    context: 'I recommend the short version: the app stores everything on the device and sends nothing.',
    options: ['Short version', 'Full legal text', 'Link to a website'],
  })
  await spend(request, 'sess-privacy', ID.privacy, [[SONNET, 0.12, 19000], [HAIKU, 0.01, 6000]])
  await agent(request, 'start_issue', { issue: ID.crash })
  await agent(request, 'ask_user', {
    issue: ID.crash,
    question: 'Which crash reporting service should Pantry use?',
    context: 'Sentry has an EU region and lets us strip recipe text before anything leaves the phone. I recommend it.',
    options: ['Sentry (EU region)', 'Firebase Crashlytics', 'None for the beta'],
  })

  // The sync server: one issue running, one in review.
  await agent(request, 'start_issue', { issue: ID.merge })
  const merge = await checks(request, ID.merge)
  await agent(request, 'set_checks', { issue: ID.merge, done: merge.slice(0, 2) })
  await agent(request, 'add_note', { issue: ID.merge, text: 'Different fields merge cleanly. Same-field edits are reported as conflicts; replay is next.' })
  await agent(request, 'record_test', { issue: ID.merge, name: 'Go tests', command: 'go test ./...', result: '118 passed, 0 failed', passed: true })
  await spend(request, 'sess-merge', ID.merge, [[OPUS, 1.14, 88000], [SONNET, 0.52, 76000], [SONNET, 0.39, 61000]])
  await spend(request, 'sess-chat', null, [[SONNET, 0.09, 14000]]) // a session that never claimed an issue

  await agent(request, 'start_issue', { issue: ID.health })
  await agent(request, 'set_checks', { issue: ID.health, done: await checks(request, ID.health) })
  await agent(request, 'record_test', { issue: ID.health, name: 'Go tests', command: 'go test ./...', result: '121 passed, 0 failed', passed: true })
  await agent(request, 'submit_for_review', {
    issue: ID.health,
    summary: 'GET /health answers 200 when the database works and 503 when it does not. Covered by two tests.',
    review_steps: ['Stop the database and call /health to see the 503'],
  })

  // The phone app cannot resolve conflicts before the server can merge them.
  await api(request, 'POST', '/api/links', { kind: 'blocks', from: ID.merge, to: ID.conflicts })

  // Proposals from agents: two wait, one was refused, one was accepted.
  await agent(request, 'propose_issue', {
    project: 'PAN',
    title: 'Add a search box for recipes',
    why: 'The list gets long once a few dozen recipes are stored.',
    checks: ['Typing filters the list', 'Clearing the box shows all recipes'],
    found_in: ID.queue,
  })
  await agent(request, 'propose_issue', {
    project: 'PAN',
    title: 'Lock the app with Face ID',
    why: 'Some people keep private notes in recipes, such as gifts or diets.',
    priority: 'Low',
    found_in: ID.privacy,
  })
  const tablets = await agent(request, 'propose_issue', { project: 'PAN', title: 'Support tablets', why: 'The layout stretches on large screens.', priority: 'Low' })
  const icon = await agent(request, 'propose_issue', { project: 'PAN', title: 'Add a dark app icon', why: 'The icon looks harsh on a dark home screen.', milestone: 'Public beta', priority: 'Low' })
  const idOf = (r: { structuredContent?: { id: string }; content: { text: string }[] }) => r.structuredContent?.id ?? JSON.parse(r.content[0].text).id
  await api(request, 'POST', `/api/issues/${idOf(tablets)}/drop`, {})
  await api(request, 'POST', `/api/issues/${idOf(icon)}/accept`, {})

  // This week's plan
  for (const id of [ID.queue, ID.invite, ID.privacy, ID.crash, ID.shopping, ID.merge]) await api(request, 'PATCH', `/api/issues/${id}`, { week: 'true' })
}
