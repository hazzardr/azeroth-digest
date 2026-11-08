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
format, and it drives releases: merging a PR that adds a new version heading
releases that version (`.forgejo/workflows/release.yml` tags the merged commit
and publishes it, with the section as the release notes). Nothing else cuts a
release, so keep it up to date:

- Every user-visible change goes in the changelog in the same PR: new or
  removed commands, flags and environment variables, behavior changes, fixes,
  and deploy-contract changes. Use the `Added`, `Changed`, `Removed` and
  `Fixed` headings.
- To release it on merge, put the lines under a new `## [x.y.z] - YYYY-MM-DD`
  heading below `## [Unreleased]`, and add its compare link at the bottom
  (`[x.y.z]: .../compare/vprev...vx.y.z`, with `[Unreleased]` comparing from
  it). Bump the minor version when the release adds, changes or removes
  anything, or breaks anything while we're on 0.x; bump the patch for fixes
  alone.
- Lines under `## [Unreleased]` wait: they ship with the next version heading,
  which moves them under it.
- If another PR releases that version first, rebase and take the next one.
  The release fails on a version that's already tagged elsewhere or isn't
  newer than the latest tag.
- Start a breaking change's line with **Breaking:** and say what to do instead.
- Skip changes nobody running or deploying the bot would notice: refactors,
  tests, CI, dev tooling. Those merge without a release.
- Write each line for someone running the bot, not as a commit message.
