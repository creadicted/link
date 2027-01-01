# Changelog

All notable changes to Link. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), versions follow [Semantic Versioning](https://semver.org/). The current version is in `VERSION`.

## [Unreleased]

### Added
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
