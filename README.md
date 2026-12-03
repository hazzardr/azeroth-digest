# azeroth-digest

A Discord bot for WoW: Forever. It snapshots auction house prices from the
Battle.net API every hour into SQLite.

It's developed at
[code.brihome.me/brian/azeroth-digest](https://code.brihome.me/brian/azeroth-digest).
[github.com/hazzardr/azeroth-digest](https://github.com/hazzardr/azeroth-digest)
is a read-only mirror of `main` and the releases: download from either, and
open issues on GitHub if you like, but it takes no pull requests.

## Running locally

Install the tools with `mise install`, copy `.env.example` to `.env` and fill
it in, then register `http://localhost:8080/auth/battlenet/callback` as a
redirect URL on your Battle.net client. Then:

- `mise run serve` runs the bot, the HTTP server and the hourly scrape.
- `mise run scrape` stores one snapshot of the auction houses and exits.
- `mise run sync` registers slash commands with Discord, after adding one.

`mise tasks` lists the rest.

## Discord setup

The bot works only in DMs: people install it to their own account, not to a
server, and run its commands in their DM with the bot. Installing doesn't
open that DM, so the bot sends a welcome DM with a **Link Battle.net**
button, and `/link` also works in any chat. In the Developer Portal:

- **Installation:** under Installation Contexts, enable User Install (Guild
  Install isn't needed), and give User Install the `applications.commands`
  scope. People add the bot with the install link on that page.
- **Bot:** no privileged gateway intents are needed.
- **Webhooks:** set the Endpoint URL to `AZDG_BASE_URL` +
  `/discord/events`, turn on Events, and select `APPLICATION_AUTHORIZED`
  (the welcome DM). `APPLICATION_DEAUTHORIZED` is optional and only logged.
  Discord tests the URL when you save it, so deploy first.
- **Emojis:** the bot shows each item's icon next to it in the digest, as
  one of its own application emoji (named `item_<item ID>`, on the Emojis
  page). It uploads an item's icon the first time the item is in a digest,
  up to Discord's 2,000 per app. Don't rename them; delete one to have it
  uploaded again.

Commands, all in the bot's DM except `/link`:

- `/link` links a Battle.net account and stores its WoW: Forever characters
  and professions. The bot then DMs a card of the characters with a **Choose
  professions** button, which opens a checklist of each character's
  professions (up to 5 characters, Discord's limit for one form). Once
  linked, `/link` shows that card again, with **Relink** (to pick up new
  characters) and **Unlink** (deletes the link, characters, choices and
  schedule, after a confirmation). `/link` also runs in other DMs and
  servers, where only the person who ran it sees the reply.
- `/schedule` sets when the digest DM arrives: once a day at 9 AM or 6 PM,
  or twice a day, Eastern time (New York, so it holds through daylight
  saving), on the days you pick. There's no digest until you set one.
- `/mute` pauses the digest, keeping the schedule; run it again (or save
  `/schedule`) to turn it back on.
- `/digest` replies with your digest right away, with the latest trends. It
  works without a schedule, even when muted, and the next scheduled digest
  still arrives.
- `/timing` shows when your crafts and materials are usually cheapest and
  most expensive: the part of the day (night, morning, afternoon, evening,
  Eastern time) at least 10% off that day's usual price on most of the last 28
  days, for materials, consumables and crafted gear. `/timing item:<name>`
  (with autocomplete) shows one item's whole day, and its week once there are
  2 weeks of history, like plans by day of the week. Patterns need 5 days of
  history.
- `/flips` lists materials, consumables and ammunition that are usually
  cheap in one part of the day and expensive enough in another to clear the
  5% auction house cut by 10% or more, with enough listed to buy and, once
  there are sales estimates, enough selling when it's expensive to resell.
  It flags early data under 21 days.
- `/plan` lists your crafts with a plan: when to buy all of a craft's
  materials and when to sell what it makes, from the time-of-day prices, if
  that beats buying and selling at usual prices. A plan is by part of the day
  (⏰) or by day of the week (📅), once there are 2 weeks of prices by time
  of day; until then it says how many days are left. `/plan item:<craft>`
  (with autocomplete) shows one craft's plans, its materials (when the plan
  buys them, how many are listed then, their share of the cost) and how it
  sells. Crafted gear gets plans too. Plans are **scored** (📊) on days they
  didn't see: each is picked again, the same way, from the history before the
  last 7 days and run on those days (weeks, for a plan by day of the week),
  saying on how many it beat usual prices and its median gain, and whether
  it's the plan shown today. `/plan` sums that up across your crafts,
  whether they have a plan today or not. It ends with the craft **right now**
  (🎯, as in `/now`): each material's price now, its good price and its
  break-even. Once there are sales estimates (and at least one sells a day),
  its selling says how many to make for a week of selling (📦, as
  `/shopping` counts it) and about how long they'd take to sell at the good
  price: what's listed under that price now (estimated from the snapshot's
  cheapest, 10th and 25th percentile, and median unit), then the batch, at
  the market's sales a day. It's a lower bound, since others list too.
- `/now` says, for your crafts, whether now is a good time to buy the
  materials or sell what they make: the newest hourly snapshot against the
  median of each item's last 3 days of prices by time of day (25th
  percentile units on both sides; the cheapest unit on days from before that
  was recorded). Materials are a good buy 5% or more under usual with 5
  crafts' worth listed, and the product a good sell 5% or more over. Each
  craft also gets **price targets**: a good price for each auction house
  material (its usual price in its cheapest part of the day, when that's a
  pattern, at most its break-even) and the least to sell for (break-even
  with materials at usual prices). Crafts profitable now or at usual prices
  are listed, good times to buy or sell first. Prices over 3 hours old don't
  count as now.
- `/shopping` is a week's shopping list for the digest's top 5 crafts. Each
  craft is made for a week of selling a tenth of the market's daily sales
  (at most 20 a day; 1 craft without sales estimates), with when it usually
  sells best. Materials are summed across the crafts, crafted ones broken
  down into what you make them from, and each says when it's usually
  cheapest: its part of the day (as `/timing`) and, from 2 weeks of history,
  its weekday (5% or more under the week around it on 70% of weeks), with
  its price now against a good price (✅ when it's at or under): as in
  `/now`, at most the break-even of every craft that buys it. Materials
  keep, so unlike a plan each is bought at its own time. The 15 costliest
  auction house materials are listed, then the vendor ones. Each craft also
  says about how long its batch takes to sell.
- `/remind` turns on reminders: a DM at the start of a part of the day
  (6 AM, noon and 6 PM Eastern, and midnight with `when:Day and night`) when
  it's time to buy or sell one of your crafts, sent from 30 minutes in (once
  that part's first hourly prices are in) up to 2 hours in. A craft is named
  when its plan buys or sells then (unless prices right now are 5% or more
  the wrong way), when its plan by day of the week does that day (in the
  day's first reminder), or when prices right now are 10% or more off usual
  in its favor (buying only for crafts profitable at usual prices). At most 5
  to buy and 5 to sell; no DM when there's nothing. `/remind` alone shows
  the setting, and `when:Off` stops them. Unlinking deletes it.
- `/crates` finds the cheapest Merchant's Favor right now, for when you have
  no Waylaid Crates: which crate to buy on the auction house and which of its
  options to fill it with. Each crate's cost is the crate plus its cheapest
  option (bought, with enough listed, or crafted with your characters'
  recipes) less the silver the turn-in pays, over the Favor it gives, at the
  newest hourly snapshot's prices (25th percentile unit, as `/now`). It lists
  the 5 cheapest, for crates your highest character on the market can fill
  (level 10, or 20 for Expert), and needs `/link` but no professions chosen.
  What fills each crate and what it pays are from beta datamining
  (`gamedata.Crates`); Artisan crates are left out until their rewards are
  known.
- `/writs` finds the cheapest supply camp reputation right now (Durotar
  Supply and Logistics, or the Azeroth Commerce Authority): which
  Craftsman's Writs to buy on the auction house and fill. Each writ's cost
  is the writ plus its item (bought, with enough listed, or crafted with
  your characters' recipes) over the reputation it gives (75, 125 or 200 by
  tier), at the same prices as `/crates`. The Coin Pouch a delivery pays is
  left out: the reputation is the point. Each order can be delivered once a day, so it lists the 10
  cheapest, with a total for doing them all, and who takes each delivery
  when it's known. It needs `/link` and a level 10 character, but no
  professions chosen. The 150 orders, what they ask for and who takes them
  are from fan sites' lists (`gamedata.Writs`). Sealed writs, which open
  into a random order, are left out.
- `/help` lists the commands, grouped by what they're for, with a line on
  each.

The digest follows the auction house your characters trade on. Only PvP
Horde for now; `trends.Markets` maps a ruleset and faction to an auction
house, so adding one is one entry. It has two top-5 lists, each comparing
the last 24 hours with the day before, the past 7 days and the past 30 days
(each comparison appears once there's enough history):

- **Your crafts:** recipes from your digest professions, ranked by profit
  per craft: the sale price after the 5% auction house cut, minus the
  cheapest way to get the materials. Each material is bought on the auction
  house, bought from a vendor, or crafted with a recipe one of your
  characters knows, whichever is cheapest. Soulbound items are left out.
- **Recipes worth learning** (top 3): the same, for recipes in your digest
  crafting professions that none of your characters know yet, within reach
  of your skill: turning yellow at most 30 points above it. Shown only when
  one turns a profit.
- **Worth farming:** materials your digest gathering professions collect
  (Skinning, Mining, Herbalism), up to a little above your skill, ranked by
  price and weighted toward rising prices and falling supply.

When one of your items is usually much cheaper (a material you buy) or more
expensive (something you make or gather) in the next part of the day or two,
the digest ends with one ⏰ line saying so, at most one a digest, and none on
most days. When now is a good time to buy one of the digest's crafts'
materials or sell it (as `/now` works out), a 🛒 line names the best one.

Each craft in the digest also shows, once there's the history for it:

- **Profit a day:** profit per craft times what you could sell, taken as a
  tenth of the market's daily sales and at most 20 a day. It sits beside the
  profit per craft, which still orders the list, so a slow seller with a big
  margin shows as such.
- **Days of stock:** what's listed now against what sells a day. 🐇 under a
  day, 🐢 over a week.
- **Consistency:** on how many of the last 14 days the craft made a profit,
  priced the same way.
- **A plan** (⏰), when there's a good one: buy every material in one part
  of the day and sell in another. Each candidate plan is tested on every past
  day against buying and selling at usual prices; one shows only if it won on
  70% of days, by at least 5% of the product's value and 1s, with the
  product selling then and enough of each material listed to buy.
- Else **a plan by day of the week** (📅): buy every material on one weekday
  at that day's usual prices and sell on the same or a later one. It's
  tested week by week against the week's usual prices (each item's median day
  from 3 days before the buy day to 3 after), with the same thresholds, and
  needs 2 weeks of prices by time of day.

The digest ends with a **Details** dropdown of its items: a craft opens its
`/plan`, anything else its `/timing item:`. A digest that would pass
Discord's limit drops these details (after the item links and icons) before
anything else.

Crafts, materials, `/timing` and `/flips` say about how many of an item sell
a day, once there are two days of estimates. The API lists only what's for
sale, so sales are estimated hourly: buyers take the cheapest units first,
so the run of an item's cheapest listings that disappeared since the last
snapshot, plus the units taken off the listing that ends the run, is what
sold. Two kinds of listing in that run are skipped. One that may have expired
instead: it had under 30 minutes left, or under 2 hours both then and the hour
before (a 2-hour post, Classic's shortest, still counts in its first hour).
And, for commodities, one that was most likely undercut and posted again: a
new listing of the same size turned up at or below its price. Units posted
and bought within the same hour aren't seen, so it's a lower bound. Crafted
gear (the plain variant of anything a recipe makes, not random-suffix items)
is estimated the same way, without the repost check, since gear is one per
auction.

Each item in the lists links to its page on Wowhead's Forever database. A
digest that would go past Discord's 4,000-character limit drops the links,
then the item icons, with a ⚠️ note under the header saying so.

To see one without waiting for 9 AM or 6 PM, `azeroth-digest digest send
--user <discord user ID>` sends one at once (REST only, so it doesn't
compete with a running `serve`, and it doesn't count as a delivery). Add
`--print` to print it instead of sending it.

Run `mise run sync` after changing a command so Discord picks it up.

## The game addon

`addon/` is an addon for WoW: Forever that shows the bot's price history in
item tooltips (the usual price over 7 and 30 days, its trend, sales a day and
the cheapest and dearest times of day) and in a window (`/azdg`) with your
digest, charts of each item's daily prices, and item groups, which also show
in Daylight UI's bags. See [addon/README.md](addon/README.md).

The game can't download anything, so the computer that plays runs
`azeroth-digest addon sync`, which downloads the bot's file into the addon
folder:

```
AZDG_ADDON_URL=https://<the bot> AZDG_ADDON_TOKEN=<your token> \
AZDG_ADDONS_DIR="<WoW>/_forever_/Interface/AddOns" azeroth-digest addon sync --every 1h
```

`--every` keeps it running; without it, it syncs once. Get the token with
`/addon` in the bot's DMs; its downloads carry your digest. On Linux (Proton or Wine), a systemd
user timer is tidier: [docs/addon-sync-linux.md](docs/addon-sync-linux.md). On Windows,
`azeroth-digest-sync.exe` runs it at sign-in with no window:
[docs/addon-sync-windows.md](docs/addon-sync-windows.md). The game reads a new file at login
or `/reload`. `azeroth-digest addon export --out Data.lua` writes the same
file from a local database (`--digest-for <Discord user ID>` adds that
user's digest).

## Deploying

azeroth-digest is one static binary. Deployments install it from a release
and run `azeroth-digest serve`. They can rely on the following.

- **Releases:** merging a PR that adds a version heading to `CHANGELOG.md`
  tags the merged commit `v<version>`. Each `v*` tag publishes
  `azeroth-digest_Linux_x86_64.tar.gz`, with the `azeroth-digest` binary at
  the archive root, and `azeroth-digest_<version>_checksums.txt` (the tag
  without its `v`) holding its SHA-256 sum. The same release also has
  Windows (`azeroth-digest_Windows_x86_64.zip`, with `azeroth-digest.exe` and
  `azeroth-digest-sync.exe`, the same program with no console window) and macOS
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
  ([docs/addon-data.md](docs/addon-data.md)) after each hourly run and keeps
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
