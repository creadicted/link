<img src="web/favicon.svg" alt="" width="56" align="right">

# Link

A small issue tracker for one person and their coding agents. Agents claim work, ask when stuck and hand in for review. You decide.

**[Read the documentation](https://creadicted.github.io/link/)** · [Install](https://creadicted.github.io/link/install) · [Getting started](https://creadicted.github.io/link/getting-started) · [Connect an agent](https://creadicted.github.io/link/agents)

<a href="https://creadicted.github.io/link/">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme-light.png">
    <img src="docs/assets/readme-dark.png" alt="Link: the catch-up screen shows what needs you, what is running and the decisions agents wait on">
  </picture>
</a>

`main.go` holds the database, the web UI, the API and the MCP server.

## Run

    go build -o link .        (Windows: go build -o link.exe .)
    ./link

Open http://localhost:4700. Settings are flags or environment variables; a flag beats a variable, a variable beats the default. `-h` lists them.

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `-port` | `LINK_PORT` | `4700` | Port to listen on. |
| `-host` | `LINK_HOST` | `127.0.0.1` | Address to listen on. `0.0.0.0` makes Link reachable from other computers. |
| `-db` | `LINK_DB` | user configuration folder, `link/link.db` | Database file. The path is printed at start. |
| `-allowed-hosts` | `LINK_ALLOWED_HOSTS` | none | Comma-separated names or IPs you open Link with, besides localhost, such as `nas.local,192.168.1.20`. Link refuses any other `Host`. |
| `-web` | `LINK_WEB` | built-in | Serve the UI from a folder, for editing it. |
| `-version` | | | Print the version and exit. |
| `-healthcheck` | | | Ask a running Link if it is well and exit 0 or 1. The Docker image uses it for its health check. |

Add an application under Projects. Paste its `tasks.md` to import it: headings become milestones, checkboxes become issues, nested checkboxes become checks. `[x]` is done, `[ ]` is ready, and `[?]` is "ready for review", with `review step: ...` lines under it for what only you can do. Under an issue, these lines carry more: `blocked by: A, B` (ids or titles), `started: 2026-12-27`, `finished: 2026-12-28 16:30`, `priority: High`. Importing again never duplicates: issues are matched by title and only get what they miss (checks, dates, links, priority, and the move to review for a `[?]` line). The reply lists what it could not use under `warnings`.

Each project has a Timeline tab (bars from start to finish, built from the dates above and from real agent work) and a Chains tab (who waits for whom).

## Connect Agent

### Jetbrains Air

Open "Connect agent" in Link. It shows both snippets with the right port, and when Link last heard from each.

1. `~/.jetbrains/mcp/mcp.json` gives agents the Link tools.
2. `~/.claude/settings.json` makes Claude Code report its cost, and which session works on which issue.

If you already have these files, merge the snippets into them.

## What agents can do

`next_issue`, `list_milestones`, `get_issue`, `start_issue`, `set_checks`, `update_issue`, `edit_check`, `add_note`, `ask_user`, `wait_for_answer`, `record_test`, `submit_for_review`, `propose_issue`, `link_issues`.

`next_issue` lists what is ready, best first, with a score and the reasons: a question you answered, planned this week, priority, how many issues it unblocks, how near its milestone is, how close it is to the issue the agent just finished, and age. Optional parameters: `project`, `milestone`, `week`, `min_priority`, `max_checks` (for a quick task), `refined` (`false` lists issues that lack a description or "done when" checks, `true` only finished specs; each result names what is `missing`), `after` (the issue just finished), `exclude` and `limit`. Scripts can call `GET /api/next` with the same names as a query string.

They cannot start blocked issues, accept their own proposals or mark an issue as done. Those steps are yours.

## Docs

Documentation is built from the app itself: Playwright tests in `e2e/` drive a real server with sample data and save screenshots, VitePress in `docs/` turns them into a site, and the `docs` workflow publishes it to GitHub Pages.

    cd e2e && npm ci && npx playwright install chromium && npx playwright test
    cd ../docs && npm ci && npm run dev

## Good to know

- Link listens on 127.0.0.1 only and has no login. Any program on this computer can use it.
- Cost is Claude Code's own estimate per request. Azure's bill has the final amount.
- Back up by stopping Link and copying `link.db`.
- Upgrades keep your data. On start, Link applies any pending schema changes to your existing database. Before that it saves a copy next to it as `link.db.bak-v<old version>`. A database from a newer Link is refused, not changed: to go back to an older image, stop Link, copy the `.bak-v<n>` file over `link.db` (and delete `link.db-wal` and `link.db-shm`).
- Running as a service (TrueNAS, Docker): keep the database on a persistent volume mounted at `/data` (the image sets `LINK_DB=/data/link.db` and `LINK_HOST=0.0.0.0`). Set `LINK_ALLOWED_HOSTS` to the name or address you open Link with, and publish the port you like (`LINK_PORT` changes it inside the container). Link has no login, so keep it on a trusted network. Stop with SIGTERM; Link shuts down cleanly.
- Tests: `go test ./...` (or `make check` for tests, vet and lint, as CI runs them).
