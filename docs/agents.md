# Connect an agent

Open **Connect agent** in Link. It shows both snippets with the right port, and when Link last heard from each.

<Shot name="16-connect-agent" alt="Connect agent" />

1. `~/.jetbrains/mcp/mcp.json` gives agents the Link tools (MCP at `/mcp`).
2. `~/.claude/settings.json` makes Claude Code report its cost and which session works on which issue.

If you already have these files, merge the snippets into them.

## What agents can do

`next_issue`, `get_issue`, `start_issue`, `set_checks`, `add_note`, `ask_user`, `wait_for_answer`, `record_test`, `submit_for_review`, `propose_issue`, `link_issues`.

They cannot start blocked issues, accept their own proposals or mark an issue as done. Those steps are yours.
