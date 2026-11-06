# Changelog

Notable changes to azeroth-digest. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `/link` links your Battle.net account from the bot's DM and stores your WoW:
  Forever characters with their professions and known recipes. The login
  button works once, for 10 minutes, and only for the person who ran `/link`.
  No Battle.net token is stored. The bot DMs a summary when it's done.
- After `/link`, the bot DMs a card of your characters, with portraits and
  skills, and a **Choose professions** button that opens a checklist of each
  character's professions for your digest. Your choices survive re-linking.
- `/characters` shows the same card, to change your choices later.
- A landing page at `/` explains the bot (a personal profession digest with
  auction house trends for your characters' recipes) and has an **Add to
  Discord** button that installs it to your account.
- The page after logging in to Battle.net lists your linked characters with
  their portraits, marking the ones with no professions yet.
- The hourly scrape also refreshes the professions and recipes of every
  character with a profession in someone's digest, and checks linked
  characters with no professions yet, so they become choosable without
  linking again once Blizzard publishes them.
- Only characters with a profession can go in your digest.
- The web pages use the bot's Discord profile picture as their favicon.
- `/unlink` deletes your link, characters and professions.
- `serve` logs one line per HTTP request: method, path and status, never the
  query.
- `AZDG_BASE_URL` sets the public URL Battle.net redirects to after login
  (default `http://localhost:$PORT`). Register `AZDG_BASE_URL` +
  `/auth/battlenet/callback` on the Battle.net client.
- `azeroth-digest serve` runs everything in one long-running process: the
  Discord bot, an HTTP server with `GET /healthz`, and an auction house scrape
  at startup and at :20 past every hour. It's configured by `AZDG_HOST`,
  `PORT` and `AZDG_REGION` alongside the existing variables.
- `serve` checks the database, Discord and Battle.net at startup and exits
  with status 1 if any fails, so a bad token stops it straight away.
  `GET /healthz` runs the same checks and answers `application/health+json`:
  `pass`, `warn` (Discord or Battle.net failing, still `200`) or `fail`
  (database failing, `503`).
- Auction prices are stored in SQLite (`AZDG_DB`, default `data/azdg.db`) as
  hourly per-item aggregates: lowest and median unit buyout, units listed and
  listing count. Migrations run on startup.
- Random-suffix variants of an item ("of the Bear", "of the Eagle") are priced
  separately.
- Scrapes skip auction houses that haven't been republished, at the cost of
  one `304` each, so running a scrape more often than hourly is cheap.
- Releases publish `azeroth-digest_Linux_x86_64.tar.gz` and a checksums file
  to Forgejo.

### Changed

- **Breaking:** auction prices come from the Battle.net API for WoW: Forever
  instead of TradeSkillMaster. `pricing scrape` takes `--region`, `--ruleset`
  and `--ah`, and reads `AZDG_BNET_CLIENT_ID` and `AZDG_BNET_CLIENT_SECRET`.
- **Breaking:** `bot serve` is replaced by `serve`. `bot sync` is unchanged.
- A failed command now exits with status 1 instead of 0.
- **Breaking:** the bot is DM-only. Its commands are installed to a user's
  account and work only in the DM with the bot, not in servers. Enable User
  Install in the Developer Portal (see the README), then run `bot sync`.
- The bot asks Discord for no gateway intents, so Message Content no longer
  needs to be enabled in the Developer Portal.

### Fixed

- The bot no longer writes each Discord interaction's token to the log; it
  logs the command and user instead.

### Removed

- **Breaking:** TradeSkillMaster scraping, with `pricing scrape --token` and
  `AZDG_TSM_TOKEN`.

## [1.0.0] - 2026-01-10

### Added

- Discord connection with a `/ping` command.
- Pricing data scraped from TradeSkillMaster.

[Unreleased]: https://code.brihome.me/brian/azeroth-digest/compare/v1.0.0...HEAD
[1.0.0]: https://code.brihome.me/brian/azeroth-digest/releases/tag/v1.0.0
