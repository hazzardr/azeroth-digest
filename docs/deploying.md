# Deploying

azeroth-digest is one static binary. Deployments install it from a release
and run `azeroth-digest serve`. They can rely on the following.

- **Releases:** merging a PR that adds a version heading to `CHANGELOG.md`
  tags the merged commit `v<version>`. Each `v*` tag publishes
  `azeroth-digest_Linux_x86_64.tar.gz`, with the `azeroth-digest` binary at
  the archive root, and `azeroth-digest_<version>_checksums.txt` (the tag
  without its `v`) holding its SHA-256 sum. The same release also has
  Windows (`azeroth-digest_Windows_x86_64.zip`, with `azeroth-digest.exe` and
  `azeroth-digest-sync.exe`, the tray app) and macOS
  (`azeroth-digest_Darwin_x86_64.tar.gz`, `azeroth-digest_Darwin_arm64.tar.gz`)
  builds, for `addon sync` on the computer that plays, and the game addon,
  `AzerothDigest.zip`; the checksums file lists them all.
- **Configuration** is environment variables only:

  | Variable | In production |
  |---|---|
  | `AZDG_DISC_TOKEN` | The Discord bot token |
  | `AZDG_BNET_CLIENT_ID`, `AZDG_BNET_CLIENT_SECRET` | The Battle.net API client |
  | `AZDG_DB` | An absolute path to the database file |
  | `AZDG_BASE_URL` | The public `https://` URL, with no path. Battle.net redirects to it after `/link` |
  | `AZDG_HOST` | Default `127.0.0.1`; keep it behind a reverse proxy or tunnel |
  | `PORT` | Default `8080` |
  | `AZDG_REGION` | Default `us` |
  | `AZDG_METRICS_ADDR` | Optional `host:port` for Prometheus `/metrics`, e.g. `127.0.0.1:8081`; empty (the default) serves none |
  | `AZDG_ADDON_TOKENS` | Optional `name=token,name=token`: addon data tokens besides the ones `/addon` makes, without a digest, while syncs move to `/addon`. Names are lowercase letters, digits, `_` and `-`; tokens at least 24 characters. A bad value stops startup, naming the entry but never its token |

- **Serving:** plain HTTP on `AZDG_HOST:PORT`; TLS ends in front of it.
  `GET /` is a public landing page with an **Add to Discord** button (the
  user-install link), for sharing the bot.
- **Discord events:** `POST /discord/events` receives Discord's webhook
  events, so it must be reachable at `AZDG_BASE_URL` + `/discord/events`.
  Discord signs each one; the app checks it with the application's public
  key, read from Discord at startup, and answers a bad signature with `401`.
  An install by a user (`APPLICATION_AUTHORIZED`) gets a welcome DM, sent
  after the `204`. The startup log line `http listening` shows the full
  URL as `discord_events`.
- **Battle.net login:** `/link` sends people to Battle.net, which redirects
  back to `AZDG_BASE_URL` + `/auth/battlenet/callback`. That exact URL must be
  registered on the Battle.net client, and `/auth/` is the path to rate-limit
  in front of the app. The callback trades the code for a token, reads the
  account's character list once and drops the token; no Battle.net token is
  stored. A callback can take a few seconds, since it reads each character's
  professions.
- **Health:** `GET /healthz` answers `application/health+json` in the
  [IETF health check draft](https://datatracker.ietf.org/doc/html/draft-inadarei-api-health-check)
  format, with an overall `status` and one entry per check under `checks`:
  `database`, `discord` (the gateway) and `battlenet` (one small
  authenticated request).

  | Status | Meaning | HTTP |
  |---|---|---|
  | `pass` | Every check passed | `200` |
  | `warn` | Discord or Battle.net is failing; the process is fine, and restarting it won't help | `200` |
  | `fail` | The database is failing | `503` |

  Restart or fail a deploy only on `503`; alert on `warn` if you like. Failure
  details go to the log, not the response. The checks run at most once every
  10 seconds: a request within that answers the last result again, each
  check's `time` saying when it ran. That way anyone calling the public
  `/healthz` can't spend the Battle.net API quota the scrape needs.
- **Startup:** the same checks run after the Discord login, and any failure,
  `warn` included, stops the process with status 1 before it serves or
  scrapes. A bad Discord token or Battle.net secret therefore fails the deploy
  instead of the first scrape.
- **Scraping:** once at startup, then at :20 past every hour, just after
  Blizzard republishes at about :17. An unchanged auction house costs one
  `304`, so restarts are cheap. Each run then re-reads the professions of
  characters with a profession in someone's digest, and checks linked
  characters that have none yet, since Blizzard publishes new and
  low-level characters late.
- **Game data:** after each scrape, `serve` caches what newly known recipes
  make and use, and what newly listed items are, from the static API, each
  fetched once, plus the full recipe list of every profession a linked
  character has (refreshed weekly) and each recipe in it. The first run on
  an empty database fetches a few thousand recipes and items, which takes a
  few minutes. Forever's static namespace is
  missing many items, so those come from Classic Era's (`static-classic1x`).
  `azeroth-digest gamedata sync` runs this step on its own. The API doesn't
  say what skill a recipe needs, so recipes' yellow and grey skill levels
  are built in, from Forever's game client data on
  [wago.tools](https://wago.tools) (`internal/gamedata/skills.csv`); refresh
  them with `mise run gamedata:skills` after a Forever patch.
- **Price history:** after each scrape, `serve` also summarizes every
  finished UTC day into a daily table, and every finished New York day's
  commodity prices (stackable materials, consumables and ammunition) and
  crafted gear prices by part of the day (night, morning, afternoon, evening)
  into another, both kept for good. The first run after upgrading to 0.8.0
  summarizes crafted gear back to the oldest gear snapshot still stored (14
  days), which takes seconds. Then it deletes hourly snapshots: gear and other single items after
  14 days, commodities after 42. Hourly rows for every auction house come to
  about 55 MB a day for gear and 7 MB for commodities (index included), so
  expect roughly 1.1 GB of them, plus the daily and part-of-day tables
  growing by about 8 MB a day together. The nightly backup doubles all of it.
  `azeroth-digest pricing rollup` runs this step on its own.
- **Sales estimates:** each commodity snapshot, and each auctions snapshot's
  crafted gear, is compared with the one before it from the same auction
  house, which `serve` keeps in memory (tens of MB for every auction house in
  a region). So the first snapshot after a start has no estimate, nor does one more than 2.5 hours after the last. The
  estimates (`item_sales`, about 1 MB a day) go with their hourly snapshot,
  and are summed into the daily and part-of-day tables, kept for good. The
  `pricing scrape` command, a process of its own, makes none.
- **Digests:** `serve` checks every minute for digest DMs due at 9 AM or
  6 PM New York time, and sends one up to an hour late after a restart. Each
  is recorded before it's sent, so it goes out at most once. A failed send
  is tried again 5 and then 10 minutes later; after the third failure the
  user gets a short DM saying their digest couldn't be put together (which
  also fails if they blocked DMs from apps). A send cut off by a restart is
  picked up again after it, unless the DM may already have gone out (it
  reached Discord but no answer came back), which is never tried again. The
  zone database is built into the binary.
- **Addon data:** `serve` builds the addon's data file
  ([docs/addon-data.md](addon-data.md)) after each hourly run and keeps
  it in memory; the `addon data built` log line gives its size.
  `GET /addon/data.lua` serves it to `Authorization: Bearer <token>`, a
  token from `/addon` (stored as its SHA-256) or `AZDG_ADDON_TOKENS`, with
  the token's user's digest added for an `/addon` one, an `ETag` and `304`
  for an unchanged file; `401` for a missing or unknown token, `503` before
  the first build or when the token can't be checked. It must be reachable
  at `AZDG_BASE_URL` + `/addon/data.lua`. Each request logs one line,
  `addon data request`, with the token's name (`unknown` for a refused one),
  the result, the client address (`CF-Connecting-IP`, else the first
  `X-Forwarded-For`, else the connection's) and the user agent; refusals log
  at warn.
- **Data:** one SQLite file at `AZDG_DB`. SQLite writes a rollback journal
  beside it, so the service user needs write access to the directory. Back it
  up with `sqlite3 -readonly <db> ".backup <file>"`, which is safe while the
  server runs; copying the file isn't. The database deliberately doesn't use
  WAL, so read-only opens work while the server is stopped.
- **Migrations** run on startup and only go forward. Roll back by restoring a
  backup taken before the upgrade, not by installing the old binary alone.
- **Metrics:** with `AZDG_METRICS_ADDR` set, `GET /metrics` on that
  address serves the Prometheus text format. It's a listener of its own, so
  keep it off whatever exposes `PORT`: the counts say how many people use the
  bot. Nothing is labelled per Discord user (who ran what is in the log)
  except the addon download's `client`: an `/addon` token's Discord username
  when it was made, or a name from `AZDG_ADDON_TOKENS`.

  | Metric | Type | What |
  |---|---|---|
  | `azdg_linked_users` | gauge | Discord users with a linked Battle.net account |
  | `azdg_linked_characters` | gauge | Characters on those accounts |
  | `azdg_digest_users{state}` | gauge | Users with a profession in their digest: `active`, `muted`, or `unscheduled` (no schedule saved) |
  | `azdg_auction_last_snapshot_timestamp_seconds` | gauge | When the newest stored auction house publication was fetched |
  | `azdg_database_stats_up` | gauge | 0 when the gauges above couldn't be read at this scrape |
  | `azdg_discord_interactions_total{kind,command,result}` | counter | `kind` is `command`, `autocomplete`, `component` or `modal`; `command` is empty for the last two; `result` is `ok` or `error` |
  | `azdg_battlenet_links_total{result}` | counter | Link callbacks: `linked`, `cancelled`, `expired`, `no_characters`, `incomplete`, `failed` |
  | `azdg_digests_total{result}` | counter | Digest sends: `sent`, `retrying`, `failed` (gave up), `maybe_sent` |
  | `azdg_commodity_snapshots_total{sales}` | counter | Commodity snapshots stored: `estimated` (sales worked out from the one before) or `none`. Only `none` past the first hour means estimates have stopped |
  | `azdg_estimated_units_sold_total` | counter | Estimated commodity units sold, over every auction house |
  | `azdg_gear_snapshots_total{sales}` | counter | Auctions (gear) snapshots stored: `estimated` (crafted gear's sales worked out from the one before) or `none` |
  | `azdg_estimated_gear_sold_total` | counter | Estimated crafted gear sold, over every auction house |
  | `azdg_addon_downloads_total{client,result}` | counter | Addon data requests: `client` is the token's name (an `/addon` token's Discord username, or an `AZDG_ADDON_TOKENS` name), or `unknown` for a refused token; `result` is `ok`, `not_modified` (`304`), `unauthorized` (`401`, only for `unknown`) or `unavailable` (`503`). Every known name starts at 0 |
  | `azdg_addon_last_pull_timestamp_seconds{client}` | gauge | When each token's name last pulled the file (`ok` or `not_modified`); absent until its first pull after a start |
  | `azdg_addon_exports_total{result}` | counter | Builds of the addon data file: `ok` or `failed` (the last good one is still served) |
  | `azdg_addon_export_timestamp_seconds` | gauge | When the addon data file being served was built; 0 before the first |
  | `azdg_addon_export_items` | gauge | Items in that file |

  The database gauges are read at each scrape. Counters start at 0 on every
  start. Go runtime and process metrics are included too.
- **Logs** go to stderr: one line per HTTP request (method, path and status,
  never the query) and per Discord command (command and user), plus app
  events.
- **Stopping:** on SIGTERM or SIGINT the scrape stops, HTTP requests in
  flight get up to 10 seconds, and the Discord gateway closes. Each snapshot
  is stored in one transaction, so a stop mid-scrape loses nothing already
  stored. Any startup or runtime failure exits with status 1.
