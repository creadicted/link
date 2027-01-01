# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Link: small issue tracker for one person and their coding agents. Go 1.26, single `main` package. `main.go` holds DB, rules, JSON API, MCP server, cost collector and the server for the web UI (the UI itself is in `web/`). `README.md` covers user-facing setup (connecting JetBrains Air, agent tools).

## Commands

- Build: `go build -o link .` (Windows: `go build -o link.exe .`)
- Run: `./link` then open http://localhost:4700. Flags: `-port 4700`, `-db path/to/link.db` (default `<UserConfigDir>/link/link.db`, printed at start).
- Makefile wraps these: `make build|run|test|vet|fmt|tidy|clean`; `make run ARGS="-port 4701"`; `make test-one T=TestAgentLoop`.
- Test all: `go test ./...`
- Test one: `go test -run TestAgentLoop ./...`
- Deps: `modelcontextprotocol/go-sdk` (MCP), `modernc.org/sqlite` (pure Go, no cgo).

## Architecture

All Go code in `main.go` (plus `migrate.go` for schema migrations), split by `// ---- section` comments: database, state, rules, import/export, cost, MCP, HTTP, web UI (serves `web/`, at the bottom). The UI is plain files in `web/`: `index.html`, `css/` (tokens, base, layout, components), `js/` (ES modules: `app.js` router and render loop, `lib/` state and helpers, `ui/` shared pieces, `pages/` one file per page), `fonts/` (Inter). Embedded with `go:embed`, so still one binary. `make run ARGS="-web web"` serves them from disk, so edits show on reload.

- **DB**: `migrate.go`. `migrations` is an append-only list; position = schema version, stored in `PRAGMA user_version` in the same tx as the step. `open()` runs pending steps on startup. Never edit or reorder a shipped migration; add a new one that changes shape *and* data (backfill, convert). Foreign keys are off during a step and `foreign_key_check`ed before commit; use `rebuild()` for what `ALTER TABLE` cannot do (new CHECK, dropped column) and recreate indexes after. Newer-than-known DB is refused untouched. Before upgrading a DB with data, `VACUUM INTO <db>.bak-v<old>` writes a backup. Test a new migration: add a row to `later`-style tests in `migrate_test.go`, and keep `testdata/v1.sql` frozen (add `vN.sql` if shape changes). WAL, `foreign_keys(1)`, `SetMaxOpenConns(1)` — single writer is what keeps the rules race-free.
- **Milestones**: per-project `num`, code `KEY-M<n>` (set in `load()`), page `#/m/<code>` (`pages/milestone.js`). Insert through `Tx.addMilestone`, never raw SQL, so `num` is set.
- **Write path**: `App.write(fn)` opens one tx, `load()`s the full `State` first, runs `fn(*Tx)`, commits, then `App.notify()` wakes SSE subscribers (`GET /api/events`) so open pages refresh. `Tx.exec` records first error and no-ops after (sticky `t.err`), so check once at end. Reads use `App.state()`.
- **Issue rules**: statuses `inbox/ready/running/needs/done/dropped`. Transitions live in `App` methods (`start`, `ask`, `answer`, `review`, `finish`, `sort`, `setChecks`, `link`), many via `act()`. The person can drop an inbox, ready or needs issue (`App.sort`), never a running one, and delete a `dropped` issue for good (`App.remove`, `DELETE /api/issues/{id}`); no agent tool. A re-import of tasks.md or a new proposal can recreate a deleted title. "Blocked" is derived (`ready` + open blockers), not stored. User-facing errors are `Problem{Code,Text}` via `bad()` / `conflict()`; HTTP status comes from `Code`.
- **Three front doors, one rule set**: JSON API (`handler()`, `post[In]`, `reply`), MCP server (`mcpServer()`, `tool[In]`, mounted at `/mcp`, stateless streamable HTTP), web UI (`web/`, strict CSP: scripts, styles and fonts only from `self`, no inline script or style, no build step, no framework). New behavior goes in an `App` method; API and MCP call it.
- **Next issue**: `next.go`. `State.propose(NextQuery)` scores ready, unblocked issues with named weights (`wAnswered` … `wSizeMax`) and a reason per signal; `GET /api/next` and MCP `next_issue` share `App.nextIssues`. A new signal = a weight, a reason string and a test in `next_test.go`.
- **Agent limits**: agents cannot start blocked issues, accept own proposals, or mark done; those are the person's (`you` = "You").  Review steps (`steps` table, `review_steps` on `submit_for_review`) are the person's to tick, so there is no agent tool for it. Agents may reword an open issue (`update_issue`, `edit_check`: title, why, description, topic, checks that do not pass yet) but never its status, priority or milestone. Agents log tests with `record_test` (`tests` table, one row per suite, capped by `maxTests`). Keep this when adding MCP tools. `instructions` const is the prompt agents receive.
- **tasks.md**: `importMD` turns headings into milestones, checkboxes into issues, nested checkboxes into checks, `[x]` into done and `[?]` into "ready for review" (with `review step:` lines as steps). Other lines under an issue: `blocked by:`, `started:`, `finished:`, `priority:`. Re-importing matches by title and only adds what is missing, so it is safe to repeat. Dates are written as backdated log entries (`Started work.`, `Finished work.`), and `load()` derives `startedAt`/`finishedAt` from the log, so the Timeline tab works the same for imported history and for real agent work. The Chains tab (`pages/chains.js`) lays out `blocks` links in columns. `tasksMD` exports. Link owns that file; agents must not edit it. Descriptions are written under each issue as `- description:` plus an indented fenced `md` block (fence longer than any backtick run inside) and read back only into issues that have none. `taskfile.go` imports single task files: a field table, then sections; sections become the markdown `description`, "Done when" bullets checks).
- **Cost**: Claude Code posts OTLP logs; `otlpLogs` -> `addCosts`. Costs map to issues through the `sessions` table (`attach`).
- **Health**: `GET /api/health` pings the DB; `link -healthcheck` (Dockerfile `HEALTHCHECK`) calls it, so it works in the shell-less image.
- **Config**: `config.go`, `loadConfig` reads flags, then `LINK_*` env vars, then defaults. New setting: add it there, in the README table, and the Dockerfile comment. **Security**: listens on 127.0.0.1 by default, no login. `local()` middleware guards requests by `Host`, plus `-allowed-hosts` (`App.allowed`) (`TestOnlyThisComputer`, `TestAllowedHosts`).
- `ref/concepts.md`: Linear-style concept docs (issues, projects, milestones, cycles) kept as design reference. Not a spec for Link.

## Tracking work

This repo is tracked in Link itself, project `LNK` (http://localhost:4700/#/p/LNK). Every new task that comes up in a discussion becomes a new issue in that project: create it (`POST /api/issues`, or `propose_issue` from an agent so it waits in the Inbox) instead of only doing it or mentioning it in chat. Create the issue before starting the work, never afterwards. Put finished work under the milestone of its release.

## Tests

`main_test.go`: `setup(t)` builds an env on a temp DB; helpers `api()`, `tool()`, `issue()` drive real HTTP and MCP calls. Add tests in that style.

## Web UI

Design brief and reference: `ref/link-design/DESIGN.md` and `reference.html`. Rules that matter when editing `web/`:

- CSP forbids inline script and style. `h()` sets `style` through the CSSOM (`el.style.cssText`), which is allowed. Use classes, or custom properties like `--v`, for dynamic values.
- Colour values live only in `css/tokens.css`, in a dark block and a `:root[data-theme=light]` block. Use tokens (`--wash` for white/black overlays), never raw colours, so both schemes work. `js/theme-boot.js` sets the scheme before paint; `lib/theme.js` toggles it. Lime means "needs you", pale blue "next up", blue "running", green "done".
- One bright card (`.hero`) per screen at most. `ui/hero.js` builds it; it only plays its entrance when the issue shown changes (`store.heroSeen`).
- `render()` rebuilds the page on every live update. Field text lives in `store.drafts` and fields need a stable `id`; open add rows and edit forms live in `store.adding` and `store.editing`, never in the DOM.
- Pages return `{top, body, wide}`. Add a page in `pages/` and register it in `pages/index.js`.
- Icons are Lucide (see `web/LUCIDE-LICENSE.txt`) in the sprite in `index.html`; draw them with `icon(name)`.
- **Docs fixtures**: `e2e/fixtures/pantry.md` and `sync-api.md` (fake recipe app + its sync server) are imported by `e2e/helpers/seed.ts`, which then drives real MCP/API/hook/OTLP calls to make running, asking, review, blocked, proposed work and cost. Tests refer to issues through `ID` in `seed.ts`, not literals. Issue numbers follow file order, so adding lines in the middle renumbers: update `ID`.
- Windows: `go test` can be blocked by security software ("Access is denied" on `link.test.exe`). Build the test binary yourself: `go test -c -o lt.exe . && ./lt.exe`.
