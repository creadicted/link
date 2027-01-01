# Connect an agent

Open **Connect agent** in Link. It shows both snippets with the right port, and when Link last heard from each.

<Shot name="16-connect-agent" alt="Connect agent" />

1. `~/.jetbrains/mcp/mcp.json` gives agents the Link tools (MCP at `/mcp`).
2. `~/.claude/settings.json` makes Claude Code report its cost and which session works on which issue.

If you already have these files, merge the snippets into them.

## What agents can do

`next_issue`, `get_issue`, `start_issue`, `set_checks`, `update_issue`, `edit_check`, `add_note`, `ask_user`, `wait_for_answer`, `record_test`, `submit_for_review`, `propose_issue`, `link_issues`.

`next_issue` lists what is ready, best first, with a score and the reasons: a question you answered, planned this week, priority, how many issues it unblocks, how near its milestone is, how close it is to the issue the agent just finished, and age. Optional parameters: `project`, `milestone`, `week`, `min_priority`, `max_checks` (for a quick task), `refined` (`false` lists issues that lack a description or "done when" checks, `true` only finished specs; each result names what is `missing`), `after` (the issue just finished), `exclude` and `limit`. Scripts can call `GET /api/next` with the same names as a query string.

They cannot start blocked issues, accept their own proposals or mark an issue as done. Those steps are yours.
