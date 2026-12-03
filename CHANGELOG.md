# Changelog

Notable changes to azeroth-digest. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Releases include the game addon as `AzerothDigest.zip`: its two folders,
  to extract into `Interface/AddOns`.
- Releases are also published on the read-only GitHub mirror,
  [hazzardr/azeroth-digest](https://github.com/hazzardr/azeroth-digest).
- A Windows tray app for the addon sync: `azeroth-digest-sync.exe`, in the
  Windows zip beside `azeroth-digest.exe`. Double-click it and it sits by the
  clock, syncs every 30 minutes and starts at sign-in; its menu shows the
  last sync and syncs now, edits its settings (a file it opens in Notepad),
  opens its log or quits. `addon tray` is the command it runs. Setting it up:
  [docs/addon-sync-windows.md](docs/addon-sync-windows.md).
- `/writs`: the cheapest supply camp reputation right now, buying a
  Craftsman's Writ and the item it asks for: the 10 writs whose reputation
  costs least, each with its item bought or made with your recipes, and who
  takes the delivery. Writs pay reputation, not
  Merchant's Favor. Run `mise run sync` after deploying to register it.

### Changed

- The deploy contract moved from the README's Deploying section to
  [docs/deploying.md](docs/deploying.md), unchanged but for this release's
  additions. The README is now a short introduction; the full command
  reference is [docs/commands.md](docs/commands.md), and running a copy is
  [docs/development.md](docs/development.md).
- The line under Daylight UI's Sell tab price is short now: a colored
  verdict (Good, Hold, At floor, Capped, None listed), then the numbers,
  as in `Hold: cheapest 95s < floor 1g08s · usual 1g25s · Herbs`. The
  floor says what set it when it isn't the 30-day median (mats, paid, DE,
  min). Ordinary posts show it too, instead of Daylight UI's sentence.

### Fixed

- Builds with golang.org/x/net v0.63.0 and golang.org/x/crypto v0.59.0,
  past [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860),
  [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866) and
  [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932). Our code doesn't
  call the affected functions, but released binaries contained them.
- `/healthz` runs its checks at most once every 10 seconds and answers with
  the last result in between, so calling it again and again can't use up the
  Battle.net API quota the hourly scrape needs.

## [0.20.0] - 2026-11-29

### Changed

- The addon's Shuffles tab counts materials your recipes make from what
  you have: a Bolt of Mageweave you could weave from your Mageweave Cloth
  adds to **Can make**, and a known recipe costs what its cloth does when
  that's less than buying the bolts (the hover says which). One step only.
  Open your professions once after updating so their trade-good recipes are
  read.
- The addon no longer adds its usual price to the line under Daylight UI's
  Sell tab price when Daylight's own undercut stands. It explains the price
  only when it changed it: under the floor, far above usual, or no one else
  selling.

### Fixed

- The Shuffles tab sorts by the column you pick. Recipes you know only
  break ties, so a known recipe at 69c no longer sorts above an unknown
  one at 22s.

## [0.19.1] - 2026-11-28

### Fixed

- The nightly price rollup no longer holds a whole region's day in memory.
  It summarizes one auction house at a time, so its peak memory follows
  the largest auction house instead of growing with every item variant the
  region lists. It had reached about 630 MB and got the process OOM-killed
  on a 1 GiB host.

## [0.19.0] - 2026-11-26

### Added

- A Shuffles tab in the addon: conversions that turn a profit at the usual
  prices, best first. Crafting gear to disenchant, from the recipes your
  characters know (read when you open a profession window) and other gear
  the bot's data has a materials cost for, and combining or splitting
  essences. Each shows its cost, what comes out after the auction house's
  cut, the profit and margin, and how fast what comes out sells; hover for
  the materials and what it disenchants into. **My materials** shows what
  you can make from your bags and bank, how many times, and the profit in
  all, and search finds crafts by a material's name too. **Forget** drops a
  character's profession; one a character drops is forgotten when it logs
  in.

## [0.18.0] - 2026-11-25

### Added

- Quantity rules for addon operations: **Keep in your bags** and **At most
  up at once**. The post planner has a To post column with how many to
  post, from what you have and what you already have up, and Daylight UI's
  Sell tab starts its How many there. Both are off in Default.
- A floor at what you paid for addon operations (**Floor at what you
  paid**, with **Paid plus**), for flips: never post under your average
  purchase price over the last 30 days, from the ledger, plus a %, after
  the auction house's cut. Off in Default.
- Disenchant value in the addon: gear's tooltips show about what
  disenchanting it is worth, from the vanilla disenchanting tables and the
  materials' 7-day medians, and operations get **Floor at disenchanting**
  (off in Default).

## [0.17.0] - 2026-11-24

### Added

- Operations in the addon: price rules that groups share, for the post
  planner and Daylight UI's Sell tab. Each sets the usual price (7-day,
  30-day or last day's median), the floor (a % of the 30-day median and a
  minimum), the cap, the undercut, and what to do when the cheapest is under
  the floor or no one else is selling. A new Operations tab edits them, the
  Groups tab picks a group's, the planner's tooltip names it, and
  `/azdg op` lists them. Default has the rules the addon had, so prices stay the same until
  you change them.
- A floor at the materials for operations: never post a craft under what
  its materials cost plus a %, after the auction house's cut. The addon data
  file has a new `cost` field for that, for each item a recipe makes: its
  materials at their 7-day median (or a vendor's price), from the cheapest
  recipe. Item tooltips show it as Materials.

### Changed

- The post planner's tooltip is shorter: the usual price, floor and cap,
  without the sentence on how the price was picked (an orange price still
  means you may prefer to hold).

### Fixed

- The addon's Trends tab search of all items no longer flips between its
  matches and other results while item names load.
- The post planner no longer cuts off prices: its Cheapest now and Post at
  columns are wider.

## [0.16.0] - 2026-11-24

### Added

- The addon data file has gear and other items that sell as single
  auctions besides crafted gear: drops, BoEs, recipes, librams, with a
  price on at least 4 of the last 30 days (not grey items, and not random
  suffixes). They get prices, listings and the daily chart in the addon,
  but no time of day or sales a day. The file is about three times the
  size it was.

### Changed

- The addon's Trends tab lists items with a 7-day median too, not only
  those with a 30-day median.

## [0.15.0] - 2026-11-24

### Added

- A By item view on the addon's Ledger tab: each item's sales and purchases,
  what it sold and was bought for each, the margin, the profit and how much
  of what was put up sold, sorted by profit to put your best flips first.
  A chart under it shows gold in less gold out over the last 30 days, for
  every item or the one you click.
- The Ledger tab picks by period (the last 24 hours, 7 or 30 days) and by
  character.

## [0.14.1] - 2026-11-24

### Fixed

- The Discord gateway connection masks the frames it sends with a
  cryptographically secure random key, instead of a predictable one
  ([GO-2026-6278](https://pkg.go.dev/vuln/GO-2026-6278)).

## [0.14.0] - 2026-11-23

### Added

- With Daylight UI installed, the addon window wears its look: Daylight
  UI's window shell, your font, accent color and window opacity, its
  buttons and menus, and the tabs along the title as in its character
  window. Changing your look in Daylight UI repaints the window.
- A search box on the addon's Trends tab, left of its list, finds items by
  name, with a count of how many match.
- Import and Export on the addon's Groups tab: paste a list of items (item
  IDs, TSM's `i:2589,i:2592` lists, item links or Wowhead links) into a new
  or existing group, or copy a group out as TSM's list. `/azdg group import`
  and `/azdg group export <name>` open them too.
- Starter groups on the addon's Groups tab: Cloth, Herbs, Metal & Stone,
  Potions and other kinds of trade goods and consumables, made from the
  items the bot has history for, and your digest's crafts and materials.
  The addon data file has them in a new `groups` field; the format stays 1.
- A post planner beside the auction house window: the items in your bags
  that are in your groups, the cheapest listing of each now, and a price to
  post at from its 7- and 30-day medians (1c under the cheapest, kept
  between a floor and a cap). It plans only; posting is still by hand.
  `/azdg planner` shows or hides it.
- With Daylight UI's auction house, its Sell tab posts at the same prices:
  Azeroth Digest's usual price when no one else is selling, the usual price
  (to hold) when the cheapest is under the floor, and a cap when it's far
  above. The planner docks beside its window, closed until you open it.
- A Ledger tab in the addon: what you posted, cancelled, bought, sold and
  had expire at the auction house, at what price, with each item's average
  sale and purchase price and the margin between them. Sales and purchases
  come from the auction house's mail when you open your mailbox.
  `/azdg ledger` says how many entries it keeps.

### Changed

- The addon's Digest tab is a list and a detail pane: the time-of-day tip
  across the top, your crafts, recipes and materials on the left with each
  one's key number, and the picked item's figures and 30-day chart on the
  right.
- The addon shows no trend for an item whose 7-day or 30-day median is
  under 1 silver: on a price of a few copper, a copper or two is hundreds of
  percent. Those items sort last by trend.
- An item's chart on the addon's Trends tab is scaled to its usual prices:
  a day more than 3 times above or below the median of the days shown (a
  thin market's one listing, say) sits at the chart's edge with an arrow,
  and its price shows on hover.

### Fixed

- Items in the addon's Trends and Groups tables could stay "item 1234"
  instead of their name, for any item the game hadn't loaded yet.
- The addon took a group name of up to 40 letters with accents or other
  non-English letters as too long: it counted bytes, not letters.

## [0.13.0] - 2026-11-22

### Added

- `/addon` makes you a token for the addon's sync, shown once in a message
  only you see: anyone with a linked Battle.net account can have one.
  Running it again shows when the token was made and last used;
  `do:New token` replaces it and `do:Turn off` deletes it, as does
  unlinking. The bot keeps only each token's SHA-256, and labels its
  downloads in the log and metrics with your Discord username.
- An `/addon` token's download carries your digest (what `/digest` would
  send you), worked out at your first download of each hourly build, for
  the addon's new Digest tab: your crafts, recipes worth learning, what's
  worth farming and the time-of-day tip. If the bot can't work it out,
  the tab says so and your next sync tries again. `addon export
  --digest-for <Discord user ID>` adds a user's digest to the file it
  writes.
- An addon window, opened with `/azdg`, with a Digest tab (your digest; click
  an item to chart it) and a Groups tab: make, rename and delete groups,
  drag items from your bags onto a group to add them, and see each item's
  medians, trends, sales and listings in a table you can sort.
- The addon window's Trends tab: a chart of an item's price each day over
  the last 30 days against its 30-day median, or of a group's items
  against theirs, and a sortable list of every item (or a group's) to pick
  from.
- The addon's data has each item's price every day over the last 30 days
  (`daily`, with the market's `dailyFrom`), for charts in the addon.
  Addons read it with `AzerothDigest.GetDailyPrices(item)`. The data file
  is still format 1: an older addon ignores the new field.

### Changed

- The addon data download is always on: `AZDG_ADDON_TOKENS` is optional,
  its tokens keep working alongside `/addon`'s (without a digest, as they
  belong to no Discord user) while syncs move over, and it no longer turns
  downloads off when empty.
- `/azdg` on its own opens the addon's window; what it printed (the market
  and how old the data is) is now `/azdg status`.
- The addon's tooltip shows the trend against 30 days and against 7 days on
  lines of their own ("30-day trend", "7-day trend"), below the medians,
  instead of both on one "Trend" line.

## [0.12.1] - 2026-11-22

### Fixed

- Units sold a day (in the digest, `/timing`, `/flips`, `/plan` and the
  addon) counted commodity listings that weren't sold: ones that expired
  near the cheap end of the market, and ones an undercut seller pulled and
  posted again lower. A listing that may have expired (under 30 minutes
  left, or under 2 hours both then and the hour before) and, for
  commodities, one with a new listing of the same size at or below its price
  no longer count. Crafted gear's estimate uses the same expiry rule, which
  now counts a 2-hour auction that sells in its first hour. Over four hours
  of PvP Horde commodities this lowered the estimate by about a quarter.
  Days already summarized keep their counts, so the 28-day figures settle
  over the next few weeks. The first comparison after a restart can't tell
  how long a listing has been near its end, so it skips every one with
  under 2 hours left.

## [0.12.0] - 2026-11-22

### Added

- An addon for WoW: Forever, in `addon/`: the bot's price history in item
  tooltips (7- and 30-day usual prices, trend, sales a day, cheapest and
  dearest times of day) and item groups, which also show in Daylight UI's
  bags.
- `azeroth-digest addon sync` downloads the addon's data into the game's
  AddOns folder, once or `--every 1h`. Releases now include Windows and macOS
  builds for it.
- `azeroth-digest addon export` writes the addon's data file from a local
  database.
- `serve` builds the addon's data after each hourly run and serves it at
  `GET /addon/data.lua` to the tokens in the new `AZDG_ADDON_TOKENS`
  (`name=token,...`). Unset, there's no download. Each request logs the
  token's name and the client address, and the new
  `azdg_addon_downloads_total{client,result}`,
  `azdg_addon_last_pull_timestamp_seconds{client}`,
  `azdg_addon_exports_total{result}`,
  `azdg_addon_export_timestamp_seconds` and `azdg_addon_export_items`
  metrics count downloads and builds. Your proxy must pass `/addon/`
  through.

## [0.11.0] - 2026-11-18

### Added

- New users get a welcome DM when they add Azeroth Digest to their account,
  with a **Link Battle.net** button. Adding the app doesn't open a DM with
  it, so people had nowhere to run `/link`. To turn it on, deploy, then in
  the Developer Portal's Webhooks page set the Endpoint URL to
  `AZDG_BASE_URL` + `/discord/events`, turn on Events and select
  `APPLICATION_AUTHORIZED`. The server answers Discord's webhook events at
  `POST /discord/events`, which your proxy must pass through.

### Changed

- `/link` works in any chat, not just the bot's DM. Outside the DM only you
  see its replies. Run `mise run sync` (or `azeroth-digest bot sync`) after
  deploying so Discord offers it there.
- The landing page says to look for the welcome DM, or to run `/link` in any
  chat, instead of running `/link` in a DM that doesn't exist yet.

## [0.10.1] - 2026-11-17

### Fixed

- The digest is sent again when one item is both a craft you know and a
  recipe worth learning. Discord rejected its Details dropdown for listing
  the item twice, so `/digest` didn't answer and scheduled digests failed.
- `/timing`'s item suggestions no longer fail when the list would include an
  item Battle.net doesn't know: those have no name, which Discord rejects.

## [0.10.0] - 2026-11-17

### Added

- `/crates`: the cheapest Merchant's Favor right now, buying a Waylaid Crate
  and what fills it: the 5 crates whose Favor costs least after the turn-in's
  silver, each with its cheapest option (bought, or made with your recipes),
  for crates your highest character can fill. Artisan crates are left out
  until their rewards are known.
- `/help`: what each command does, grouped by what it's for.

### Changed

- Run `mise run sync` after deploying, to register `/crates` and `/help`.
- `/shopping`'s good price for a material is at most the break-even of every
  craft that buys it, as in `/now`.

### Fixed

- Reminders start on the clock hour on daylight saving days.
- Plan scores no longer read the scored days' prices for their usual prices.
- `/now` counts a craft's profit now only when every price it needs is listed.
- `/now` and `/plan` say when an item has no prices from the last 3 hours,
  instead of using old ones as prices now.
- `/remind` says when you have no digest professions to remind about.
- `/now`, `/plan` and reminders say when they fail to read prices, instead
  of answering as if there were none.

## [0.9.0] - 2026-11-12

### Added

- `/now`: whether now is a good time to buy your crafts' materials or sell
  what they make, from the newest hourly prices against each item's last 3
  days, with price targets: a good price for each material and the least to
  sell for.
- `/plan item:<craft>` ends with the craft right now: each material's price
  now, its good price and its break-even.
- The digest has a 🛒 line when now is a good time to buy or sell one of its
  crafts.
- Plans are scored on days they didn't see: picked again from the history
  before the last 7 days and run on them. `/plan item:<craft>` shows each
  plan's score, and `/plan` how many of your crafts' plans beat usual prices.
- `/shopping`: a week's materials for your top crafts, summed across them,
  each with when it's usually cheapest (part of the day and weekday) and its
  price now, and how many of each craft to make.
- `/plan item:<craft>` says how many to make for a week of selling and about
  how long they'd take to sell, counting what's listed under your price now.
- `/remind`: opt-in DMs at the start of a part of the day when it's time to
  buy or sell one of your crafts, by its plans or prices right now; daytime,
  or day and night. A new migration adds its tables.

### Changed

- Run `mise run sync` after deploying, to register `/now`, `/shopping` and
  `/remind`.

## [0.8.0] - 2026-11-12

### Added

- Plans by day of the week (📅): when to buy a craft's materials and when to
  sell what it makes in the week, tested week by week against the week's
  usual prices. They start once a craft has 2 weeks of prices by time of day;
  until then `/plan` says how many days are left. `/plan` lists them beside
  plans by part of the day (⏰), and the digest shows one when a craft has no
  plan by part of the day.
- Crafted gear by time of day: prices by part of the day for the plain
  variant of anything a recipe makes, so gear crafts get plans, `/timing` and
  the digest's tip. The first rollup after upgrading fills in the last 14
  days from the stored hourly snapshots.
- Sales estimates for crafted gear, from its auctions: units sold a day, days
  of stock and profit a day on gear crafts. Auctions that went with under 2
  hours left aren't counted, since they may have expired.
- Metrics `azdg_gear_snapshots_total{sales}` and
  `azdg_estimated_gear_sold_total`.

### Changed

- `/timing item:` shows its week grid from 2 weeks of history (2 of each
  weekday), not 3, like plans by day of the week.
- `/timing`, `/flips` and their command descriptions say "most expensive"
  and "expensive" instead of "dearest" and "dear". Run `mise run sync` (or
  `azeroth-digest bot sync`) after deploying so Discord shows the new
  descriptions.

## [0.7.0] - 2026-11-12

### Added

- `/plan`: when to buy a craft's materials and when to sell what it makes,
  from the time-of-day prices, for each of your crafts where that beats usual
  prices. Each plan is tested day by day on the history and shows only if it
  won on most days. `/plan item:<craft>` shows one craft's plan, materials and
  selling. Run `mise run sync` (or `azeroth-digest bot sync`) after deploying
  so Discord shows it.
- Crafts in the digest show profit a day (selling a tenth of the market's
  daily sales, at most 20), days of stock (🐇 fast, 🐢 slow), on how many of
  the last 14 days they made a profit, and their plan when there's a good
  one. Materials show days of stock.
- The digest ends with a Details dropdown: pick a craft for its plan, or
  anything else for its prices by time of day.

## [0.6.0] - 2026-11-11

### Added

- `AZDG_METRICS_ADDR` (for example `127.0.0.1:8081`) serves Prometheus
  metrics at `/metrics` on a listener of its own, off by default. It reports
  linked users and characters, digest users (active, muted or with no
  schedule), when the newest auction data was fetched, and counts of Discord
  commands and other interactions, Battle.net link results and digest sends.
  Keep it off the public port: the counts say how many people use the bot.
- Estimated sales: crafts, materials, `/timing` and `/flips` say about how
  many of an item sell a day (and `/timing item:` how many in each part of
  the day), once there are two days of estimates. The API doesn't report
  sales, so they're worked out each hour from which of the cheapest listings
  disappeared, a lower bound. `/flips` now counts only what usually sells
  when it's dear, and drops items that don't.
- Metrics for the estimates: `azdg_commodity_snapshots_total{sales}` and
  `azdg_estimated_units_sold_total`.
- The database grows by about 1 MB more a day (kept with the hourly
  snapshots), and `serve` holds each auction house's latest commodity listings
  in memory, tens of MB.

## [0.5.0] - 2026-11-11

### Added

- `/timing` shows when your crafts and materials are usually cheapest and
  dearest on the auction house, by part of the day in Eastern time, from the
  last four weeks. `/timing item:<name>` shows any item's whole day, and its
  week once there are three of each weekday. Run `mise run sync` (or
  `azeroth-digest bot sync`) after deploying so Discord shows the new
  commands.
- `/flips` lists materials, consumables and ammunition that are usually
  cheap at one time of day and dear enough at another to clear the auction
  house cut, flagged as early data until there are three weeks of history.
- The digest can end with one ⏰ line when one of your items is usually much
  cheaper or dearer later that day.
- The hourly scrape also records each item's 10th and 25th percentile
  prices, closer to what buying a normal amount costs than the cheapest
  listing, and materials' and consumables' prices are kept by part of the
  day for good. On its first start, this release summarizes the hourly
  history already stored (up to two weeks), so patterns can show within days.
  The database grows by about 2 MB more a day.

### Fixed

- A scheduled digest whose DM may have reached Discord without an answer
  coming back (a timeout, or a restart mid-send) was tried again, which could
  send it twice. It's now left as sent; only a send Discord refused is tried
  again.

### Changed

- Hourly prices of materials and consumables are kept for six weeks instead
  of two (gear stays at two), so the database holds about 200 MB more, plus
  the same again in the nightly backup.

## [0.4.0] - 2026-11-11

### Added

- Item names in the digest link to the item on Wowhead's Forever database.

### Fixed

- A scheduled digest that failed to build or send was lost for that slot.
  It's now tried again 5 and 10 minutes later, and if it still fails you get
  a short DM saying so. A digest cut off by a restart or deploy is sent after
  it, within the hour.

## [0.3.0] - 2026-11-11

### Added

- The digest shows each item's icon next to its name. The bot looks up an
  item's icon on Battle.net once and uploads it as one of its own Discord
  emoji the first time the item is in a digest, so the first digests after
  this release can take a few seconds longer to arrive.

### Changed

- Trends in the digest show 📈 when a price, profit or supply went up and 📉
  when it went down, instead of ▲ and ▼.

### Fixed

- Built with Go 1.27.4, which fixes a crash in Go's HTTP/1 server
  ([GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859)) that could take
  down the bot's web server.

## [0.2.1] - 2026-11-08

### Fixed

- In the hour after `/link`, before the hourly game data sync has looked up
  your recipes, the digest said none of your professions crafts or gathers
  anything and to choose others. It now says your recipes are still being
  looked up, and notes when only some of them are.

## [0.2.0] - 2026-11-08

Digest DMs: on a schedule or on demand with `/digest`, with auction house
trends for your crafts, recipes worth learning and materials worth farming.

### Added

- **Digest DMs on a schedule:** `/schedule` picks once a day at 9 AM or 6 PM,
  or twice a day, Eastern time (New York, through daylight saving), and the
  days of the week. `/mute` pauses the digest and keeps the schedule; run it
  again, or save `/schedule`, to turn it back on.
- **Auction house trends in the digest:** two top-5 lists for the PvP Horde
  auction house, each compared with yesterday, the past 7 days and the past
  30 days. **Your crafts** ranks your digest professions' recipes by profit
  from scratch: the sale after the auction house cut, minus the cheapest
  materials, bought, from a vendor or crafted yourself. **Worth farming**
  ranks the materials your gathering professions collect at your skill,
  favoring rising prices and falling supply. **Recipes worth learning** lists
  up to 3 profitable recipes in your crafting professions that none of your
  characters know yet, within reach of your skill (using Forever's recipe
  skill levels from the game client, built in). Characters on other
  auction houses are named in the digest until those are followed too.
- `/digest` replies with your digest right away, with the latest auction
  house trends, outside your schedule (and even when muted).
- `azeroth-digest digest send --user <id>` sends one digest at once, to see
  how it looks without waiting for a slot; `--print` prints it instead.
- **Recipe and item data:** every hour `serve` caches what your characters'
  recipes make and use, every recipe in their professions, and what each
  listed item is, from the Battle.net static API. It falls back to Classic
  Era's data for the many items Forever's is missing. `azeroth-digest
  gamedata sync` runs it once. The first run fetches a few thousand recipes
  and items and takes a few minutes.
- **Daily price history:** finished days are summarized into a daily table
  that's kept for good, and hourly snapshots older than 14 days are deleted,
  which caps them at about 500 MB. `azeroth-digest pricing rollup` runs it
  once.
- Each linked character's ruleset (PvP, Normal, ...) is stored, for working
  out which auction house it trades on. Characters linked before this are
  filled in by the next hourly refresh.

### Changed

- **`/link` does more, and `/characters` and `/unlink` are gone:** once you're
  linked, `/link` shows your characters with buttons to choose professions,
  relink (to pick up a new character) and unlink (after a confirmation).
  Run `mise run sync` after upgrading to remove the old commands.

## [0.1.0] - 2026-11-06

The first release: a Discord bot for WoW: Forever that tracks auction house
prices and links each user's characters and professions.

### Added

- **Auction house prices:** `azeroth-digest serve` scrapes the WoW: Forever
  auction houses from the Battle.net API at startup and at :20 past every
  hour, and stores hourly per-item aggregates in SQLite (`AZDG_DB`, default
  `data/azdg.db`): lowest and median unit buyout, units listed and listing
  count. Random-suffix variants ("of the Bear", "of the Eagle") are priced
  separately, and an auction house that hasn't been republished costs one
  `304`. `pricing scrape` runs a single scrape.
- **DM-only bot:** the bot is installed to your own Discord account, not to a
  server, and its commands work in your DM with it.
- **`/link`** links your Battle.net account and stores your WoW: Forever
  characters with their professions and known recipes. The login button works
  once, for 10 minutes, and only for the person who ran `/link`. No
  Battle.net token is stored.
- **Choosing professions:** after `/link` the bot DMs a card of your
  characters, with portraits and skills, and a **Choose professions** button
  that opens a checklist of each character's professions for your digest.
  Only characters with a profession can be chosen. `/characters` shows the
  card again, and your choices survive re-linking.
- **`/unlink`** deletes your link, characters, professions and choices.
- **Character refresh:** the hourly run re-reads the professions of every
  character in someone's digest, and checks linked characters with no
  professions yet, so they become choosable once Blizzard publishes them.
- **Web pages:** a landing page at `/` with an **Add to Discord** button, the
  Battle.net login callback at `/auth/battlenet/callback` (which lists your
  linked characters), and the bot's profile picture as the favicon.
- **Health:** `serve` checks the database, Discord and Battle.net at startup
  and exits with status 1 if any fails. `GET /healthz` runs the same checks
  and answers `application/health+json`: `pass`, `warn` (Discord or
  Battle.net failing, still `200`) or `fail` (database failing, `503`).
- **Configuration** is environment variables: `AZDG_DISC_TOKEN`,
  `AZDG_BNET_CLIENT_ID`, `AZDG_BNET_CLIENT_SECRET`, `AZDG_DB`,
  `AZDG_BASE_URL`, `AZDG_HOST`, `PORT` and `AZDG_REGION` (the README's
  "Deploying" section).
- **Logs:** one line per HTTP request (method, path and status, never the
  query) and per Discord command (command and user).
- **Releases** publish `azeroth-digest_Linux_x86_64.tar.gz` and a checksums
  file to Forgejo.

[Unreleased]: https://code.brihome.me/brian/azeroth-digest/compare/v0.20.0...HEAD
[0.20.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.19.1...v0.20.0
[0.19.1]: https://code.brihome.me/brian/azeroth-digest/compare/v0.19.0...v0.19.1
[0.19.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.18.0...v0.19.0
[0.18.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.17.0...v0.18.0
[0.17.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.16.0...v0.17.0
[0.16.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.15.0...v0.16.0
[0.15.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.14.1...v0.15.0
[0.14.1]: https://code.brihome.me/brian/azeroth-digest/compare/v0.14.0...v0.14.1
[0.14.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.13.0...v0.14.0
[0.13.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.12.1...v0.13.0
[0.12.1]: https://code.brihome.me/brian/azeroth-digest/compare/v0.12.0...v0.12.1
[0.12.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.11.0...v0.12.0
[0.11.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.10.1...v0.11.0
[0.10.1]: https://code.brihome.me/brian/azeroth-digest/compare/v0.10.0...v0.10.1
[0.10.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.9.0...v0.10.0
[0.9.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.8.0...v0.9.0
[0.8.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.7.0...v0.8.0
[0.7.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.6.0...v0.7.0
[0.6.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.5.0...v0.6.0
[0.5.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.4.0...v0.5.0
[0.4.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.3.0...v0.4.0
[0.3.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.2.1...v0.3.0
[0.2.1]: https://code.brihome.me/brian/azeroth-digest/compare/v0.2.0...v0.2.1
[0.2.0]: https://code.brihome.me/brian/azeroth-digest/compare/v0.1.0...v0.2.0
[0.1.0]: https://code.brihome.me/brian/azeroth-digest/releases/tag/v0.1.0
