# azeroth-digest

A Discord bot for WoW: Forever. It snapshots auction house prices from the
Battle.net API every hour into SQLite.

## Running locally

Install the tools with `mise install`, copy `.env.example` to `.env` and fill
it in, then:

- `mise run serve` runs the bot, the HTTP server and the hourly scrape.
- `mise run scrape` stores one snapshot of the auction houses and exits.
- `mise run sync` registers slash commands with Discord, after adding one.

`mise tasks` lists the rest.

## Discord setup

The bot works only in DMs: people install it to their own account, not to a
server, and run its commands in their DM with the bot. In the Developer
Portal:

- **Installation:** under Installation Contexts, enable User Install (Guild
  Install isn't needed), and give User Install the `applications.commands`
  scope. People add the bot with the install link on that page.
- **Bot:** no privileged gateway intents are needed.

Run `mise run sync` after changing a command so Discord picks it up.

## Deploying

azeroth-digest is one static binary. Deployments install it from a release
and run `azeroth-digest serve`. They can rely on the following.

- **Releases:** each `v*` tag publishes `azeroth-digest_Linux_x86_64.tar.gz`,
  with the `azeroth-digest` binary at the archive root, and
  `azeroth-digest_<version>_checksums.txt` (the tag without its `v`) holding
  its SHA-256 sum.
- **Configuration** is environment variables only:

  | Variable | In production |
  |---|---|
  | `AZDG_DISC_TOKEN` | The Discord bot token |
  | `AZDG_BNET_CLIENT_ID`, `AZDG_BNET_CLIENT_SECRET` | The Battle.net API client |
  | `AZDG_DB` | An absolute path to the database file |
  | `AZDG_HOST` | Default `127.0.0.1`; keep it behind a reverse proxy or tunnel |
  | `PORT` | Default `8080` |
  | `AZDG_REGION` | Default `us` |

- **Serving:** plain HTTP on `AZDG_HOST:PORT`; TLS ends in front of it.
- **Health:** `GET /healthz` checks the database, the Discord gateway and the
  Battle.net API (one small authenticated request), and answers one line per
  check, such as `discord: ok` or `battlenet: failed`. It answers `200` when
  every check passes and `503` otherwise, and logs the failure details. The
  same checks run at startup, after the Discord login, and any failure stops
  the process with status 1 before it serves or scrapes. A bad Discord token
  or Battle.net secret therefore fails the deploy instead of the first scrape.
- **Scraping:** once at startup, then at :20 past every hour, just after
  Blizzard republishes at about :17. An unchanged auction house costs one
  `304`, so restarts are cheap.
- **Data:** one SQLite file at `AZDG_DB`. SQLite writes a rollback journal
  beside it, so the service user needs write access to the directory. Back it
  up with `sqlite3 -readonly <db> ".backup <file>"`, which is safe while the
  server runs; copying the file isn't. The database deliberately doesn't use
  WAL, so read-only opens work while the server is stopped.
- **Migrations** run on startup and only go forward. Roll back by restoring a
  backup taken before the upgrade, not by installing the old binary alone.
- **Logs** go to stderr.
- **Stopping:** on SIGTERM or SIGINT the scrape stops, HTTP requests in
  flight get up to 10 seconds, and the Discord gateway closes. Each snapshot
  is stored in one transaction, so a stop mid-scrape loses nothing already
  stored. Any startup or runtime failure exits with status 1.
