# Agent Notes

## Build and run

Use [mise](https://mise.jdx.dev/): `mise install`, then `mise tasks` to list
the tasks. `mise run test`, `mise run lint` and `mise run fmt` are the checks;
lefthook runs them on commit.

## Code generation and database

- sqlc reads `migrations/` and `internal/db/queries.sql` and generates
  `internal/db/*.go` (`mise run generate`). Don't edit the generated files.
- `internal/gamedata/skills.csv` (recipe skill levels from Forever's client
  data on wago.tools) is written by `mise run gamedata:skills`. Don't edit it;
  rerun it after a Forever patch.
- goose migrations in `migrations/` are embedded and applied whenever the
  database opens. The DSN settings in `internal/db/open.go` (no WAL,
  `_time_format=sqlite`) are deliberate; read the comment before changing them.

## Deploy contract

The README's "Deploying" section is what the `hosted` repo's Ansible relies on:
release asset names, environment variables, the listen address, `/healthz`,
the data path and migrations. Update it in the same change as any of those.

## Changelog

`CHANGELOG.md` is curated by hand, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
format. Nothing generates it (release-please is gone), so keep it up to date:

- Every user-visible change adds a line under `## [Unreleased]` in the same
  commit: new or removed commands, flags and environment variables, behavior
  changes, fixes, and deploy-contract changes. Use the `Added`, `Changed`,
  `Removed` and `Fixed` headings.
- Start a breaking change's line with **Breaking:** and say what to do instead.
- Skip changes nobody running or deploying the bot would notice: refactors,
  tests, CI, dev tooling.
- Write each line for someone running the bot, not as a commit message.
- When releasing, rename `[Unreleased]` to `## [x.y.z] - YYYY-MM-DD`, add an
  empty `[Unreleased]` above it, and tag `vx.y.z` on main.
