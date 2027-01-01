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

Open http://localhost:4700. Options: `-port 4700`, `-db path/to/link.db`. Without `-db`, the database lives in your user configuration folder; the path is printed at start.

Add an application under Projects. Paste its `tasks.md` to import it: headings become milestones, checkboxes become issues, nested checkboxes become checks. `[x]` is done, `[ ]` is ready, and `[?]` is "ready for review", with `review step: ...` lines under it for what only you can do. Under an issue, these lines carry more: `blocked by: A, B` (ids or titles), `started: 2026-12-27`, `finished: 2026-12-28 16:30`, `priority: High`. Importing again never duplicates: issues are matched by title and only get what they miss (checks, dates, links, priority, and the move to review for a `[?]` line). The reply lists what it could not use under `warnings`.

Each project has a Timeline tab (bars from start to finish, built from the dates above and from real agent work) and a Chains tab (who waits for whom).

## Connect Agent

### Jetbrains Air

Open "Connect agent" in Link. It shows both snippets with the right port, and when Link last heard from each.

1. `~/.jetbrains/mcp/mcp.json` gives agents the Link tools.
2. `~/.claude/settings.json` makes Claude Code report its cost, and which session works on which issue.

If you already have these files, merge the snippets into them.

## What agents can do

`next_issue`, `get_issue`, `start_issue`, `set_checks`, `add_note`, `ask_user`, `wait_for_answer`, `record_test`, `submit_for_review`, `propose_issue`, `link_issues`.

They cannot start blocked issues, accept their own proposals or mark an issue as done. Those steps are yours.

## Docs

Documentation is built from the app itself: Playwright tests in `e2e/` drive a real server with sample data and save screenshots, VitePress in `docs/` turns them into a site, and the `docs` workflow publishes it to GitHub Pages.

    cd e2e && npm ci && npx playwright install chromium && npx playwright test
    cd ../docs && npm ci && npm run dev

## Good to know

- Link listens on 127.0.0.1 only and has no login. Any program on this computer can use it.
- Cost is Claude Code's own estimate per request. Azure's bill has the final amount.
- Back up by stopping Link and copying `link.db`.
- Tests: `go test ./...`
