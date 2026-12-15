# Repository Guidelines

## Project Structure & Module Organization

`Tracker project 2027.html` is the current application. It contains the Indonesian interface, inline CSS, JavaScript, fictional seed projects, Plane import handling, and weekly reports. There are no separate source, asset, or test directories yet.

`PLAN.md` describes the proposed Go backend and PostgreSQL schema. Its directories and endpoints are planned, not implemented. Keep implementation deferred until the user requests it after reviewing the plan.

## Build, Test, and Development Commands

No build system, package manifest, Go module, or automated test runner currently exists.

- `open "Tracker project 2027.html"`: open the standalone page on macOS.
- `python3 -m http.server 8000 --bind 127.0.0.1`: serve the repository locally; open `http://127.0.0.1:8000/Tracker%20project%202027.html`.

Browser storage is origin-specific, so direct-file and HTTP sessions may show different datasets. Add backend commands here when the tooling exists.

## Coding Style & Naming Conventions

Follow the surrounding HTML, compact CSS, and JavaScript style; avoid unrelated reformatting. Preserve Indonesian UI text and existing JSON fields such as `nama`, `tahapan`, `bobot`, and `doneAt`. Keep IDs and `data-*` attributes consistent with their event handlers. Use the existing `esc` helper when inserting user-controlled strings into HTML.

For future Go code, use `gofmt`, lowercase package names, and descriptive exported identifiers. Keep HTTP handling, business rules, and database queries in their planned packages.

## Testing Guidelines

Use fictional data in a separate browser profile. Manually verify project creation/editing/deletion, search and filters, all four views, weighted progress, stage ordering, profiles, RACI, Plane imports, and weekly reports. Reload to verify persistence and check the console for errors. No coverage threshold is configured.

Future Go tests should use the standard `testing` package, `*_test.go` filenames, and `TestBehavior` names. Run database integration tests against a dedicated test database.

## Commit & Pull Request Guidelines

This directory has no Git history, so no existing commit convention can be inferred. Use short imperative subjects, for example `Add stage validation`. PRs should describe behavior changes, validation performed, migration effects, and linked issues when applicable. Include screenshots for visible UI changes.

## Data & Configuration

Preserve the `px-tracker-v2`, `px-stakeholder-v1`, and `px-people-v1` storage formats during integration. Export JSON before migration experiments. Never commit real client data, credentials, or personal development notes.
