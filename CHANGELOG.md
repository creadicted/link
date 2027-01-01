# Changelog

All notable changes to Link. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), versions follow [Semantic Versioning](https://semver.org/). The current version is in `VERSION`.

## [Unreleased]

## [0.4.0] - 2027-01-01

### Added
- Agents can work through one milestone: `next_issue`, `GET /api/next` and `propose_issue` take a milestone name or its code (`PAN-M1`), and the new read-only tool `list_milestones` lists codes, names, due dates and issue counts. The error for an unknown milestone lists codes and names.
- Milestone page at `#/m/LNK-M1`: name, goal, date, progress, cost, edit and delete, issues grouped by status, and an Add issue row. Reached from the milestone name on Overview and List, and from the issue page. Milestones have a per-project number and a code (`KEY-M<n>`, in `num` and `code` on `GET /api/state`); numbers are not handed out again. Database migration 3 adds `num` and numbers existing milestones in creation order.
- Issues have a markdown `description` (up to 20000 characters) next to the short `why`, and a `topic` label. The issue page renders the description (headings, lists, task boxes, code, links); the edit form and the Add issue modal have a field for it. `PATCH /api/issues/{id}`, `POST /api/issues` and `propose_issue` take `description`. An issue that has a description counts as refined. Database migration 2 adds the columns.
- Agent tools `update_issue` (title, why, description, topic of an open issue) and `edit_check` (reword or remove a check that does not pass yet), plus `PATCH /api/issues/{id}/checks/{check}`. Status, priority and milestone stay the person's.
- tasks.md export carries each description in an indented fenced `md` block; importing fills it only into issues without one.
- Task files import: `POST /api/import` accepts a file that starts with a table (`| id | E3 |`, `title`, `topic`, `status`, `needs`, `milestone`) followed by sections. Sections become the description, "Done when" bullets (or sentences) become checks, `needs` becomes blocked-by links. The id and an optional `source` path are kept, importing again fills what is missing and never replaces a description you edited.

### Changed
- You can drop a ready issue or one waiting for you, not only one from the Inbox: there is a Drop button on the issue page (`POST /api/issues/{id}/drop`). A running or done issue still cannot be dropped. Drop first, then delete.

## [0.3.5] - 2027-01-01

### Added
- Project header stays in view while you scroll. Its right side has an "Add issue" button that opens a modal: title, description, project, milestone, priority and "done when" checks, plus an "Open it after creating" option.
- Search in the project header: finds any issue of the project, in any status, by id, title or description. Enter opens the first match, Escape clears.

## [0.3.4] - 2027-01-01

### Added
- "Needs refinement" view in the web UI (`#/v/refine`, in the side rail and under More on small screens). It lists ready issues nothing blocks that have no description or no "done when" checks, says which is missing, and shows a count in the rail. Same rule as the `refined` filter of `next_issue`.

## [0.3.2] - 2027-01-01

### Fixed
- CI: lint findings, the Windows test run, and vulnerability checks (newest Go 1.26 patch). No change to the app.

## [0.3.1] - 2027-01-01

### Added
- `refined` filter for `next_issue` and `GET /api/next`: `false` lists ready issues that are not refined yet (no description, or no "done when" checks), `true` only the refined ones. Every result that is not refined says what is `missing` (`description`, `checks`).

## [0.3.0] - 2027-01-01

### Added
- `next_issue` ranks ready issues by more than priority and says why. Each result has a `score` and `reasons`: a decision you answered, planned this week, priority, how many issues it unblocks, how close its milestone is (or how overdue), closeness to the issue the agent just finished, and how long it has been ready. The answer also counts what was skipped (`blocked`, `filtered`).
- New optional parameters for `next_issue`: `milestone`, `week`, `min_priority`, `max_checks`, `after`, `exclude`, `limit`.
- `GET /api/next` with the same parameters as a query string (`exclude` is comma-separated).
- Issues carry `createdAt` in the API.
- New icon: two linked chain rings in lime and blue. Used as favicon (`/favicon.svg`), in the rail, in the docs and in the README. The page CSP now allows images from `self`.

### Changed
- Without parameters the order is still: answered first, then this week, then priority, but issues that unblock others or sit in a milestone that is due now move up within that.
- Documentation screenshots use a fuller fake project: two projects (Pantry and Pantry Sync) with done, running, blocked, in-review and proposed work, decisions waiting, two agents, tests, links, milestones with dates, a shared goal and a month of agent cost. New screenshot of an issue in progress.

## [0.2.1] - 2027-01-01

### Added
- Docker `HEALTHCHECK`. `link -healthcheck` asks `GET /api/health` (checks the database) on the configured port and exits non-zero if it fails. Works in the shell-less image and follows `LINK_PORT`.
- `GET /api/health`.

## [0.2.0] - 2027-01-01

### Changed
- Settings can come from environment variables (`LINK_HOST`, `LINK_PORT`, `LINK_DB`, `LINK_ALLOWED_HOSTS`, `LINK_WEB`), so an installer such as TrueNAS can set them. A flag beats a variable, a variable beats the default. Bad values stop Link at start with a message naming the setting.
- The Docker image sets its settings with `ENV` instead of fixed flags, so they can be changed at install time.

### Added
- `-allowed-hosts` / `LINK_ALLOWED_HOSTS`: host names or IP addresses besides localhost that Link answers to. Needed to open Link by its NAS name or address.
- `-version` flag.
- Versioned database migrations (`migrate.go`): an existing database is upgraded in place, with a backup copy (`link.db.bak-v<n>`) first. A database from a newer Link is refused.
- Link stops cleanly on SIGTERM.
- CI: gofmt, vet, golangci-lint, tests on Linux and Windows, race detector, migration tests, govulncheck.
- README header screenshot (dark and light) and links to the documentation.
- Light scheme. Follows the system, with a toggle in the rail; the pick is kept in the browser.
- Playwright tests (`e2e/`) that tour the app and save screenshots.
- Docs screenshots exist in dark and light; the site shows the one that matches its colour switch.
- VitePress documentation (`docs/`) published to GitHub Pages by the `docs` workflow.

## [0.1.0] - 2027-01-01

### Added
- Issue tracker with JSON API, MCP server and web UI.
- `-host` flag (default `127.0.0.1`) for running in a container.
- Dockerfile and GitHub Action that builds and pushes the image to `ghcr.io/creadicted/link`.
- `VERSION` file as the single source of the version number.
