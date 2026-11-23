# The addon's data file

The Azeroth Digest addon (`addon/`) shows the bot's price history in the
game. A game addon can't reach the network, so the bot writes its history as a
Lua file, `azeroth-digest addon sync` downloads it into the addon's data folder
on the computer that plays, and the game reads it at login or `/reload`.

The addon is about history and trends: what an item usually costs, which way
it's going, how fast it sells, and when in the day it's cheap. What it costs
right now is the auction house window's job (Daylight UI's).

## Files

```
AddOns/
  AzerothDigest/          the addon
  AzerothDigest_Data/     its data, a separate addon so a sync never touches the code
    AzerothDigest_Data.toc  shipped with the addon, never rewritten
    Data.lua                written by `azeroth-digest addon sync`
```

The addon ships a `Data.lua` that sets nothing, so it loads before the first
sync and says there's no data yet.

## Download

`GET /addon/data.lua` on the bot's public URL, with
`Authorization: Bearer <token>`. Tokens are named, in `AZDG_ADDON_TOKENS`
(`name=token,name=token`); the name is who's pulling, in the log and the
metrics.

| Answer | When |
|---|---|
| `200` with the file, `Content-Type: text/x-lua; charset=utf-8` and an `ETag` | A good token |
| `304` | The `If-None-Match` ETag is the file being served |
| `401` | No token, or one that isn't in `AZDG_ADDON_TOKENS` |
| `503` | No file yet (the bot has just started and the first export failed) |
| `404` | `AZDG_ADDON_TOKENS` is empty: downloads are off |

The bot builds the file after each hourly scrape and serves it from memory.

## Format 1

```lua
-- Azeroth Digest price history. Don't edit: `azeroth-digest addon sync` replaces it.
AzerothDigestData = {
  format = 1,
  generated = 1763820000, -- Unix time the bot built it
  region = "us",
  markets = {
    {
      name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113,
      latest = 1763817420, -- Unix time of the newest snapshot in it
      dailyFrom = 1761004800, -- Unix time of the first day in each item's daily
      fields = { "day", "week", "month", "mean", "supply", "supplyMonth", "sold",
                 "cheapPart", "cheapChange", "dearPart", "dearChange", "days", "daily" },
      items = {
        [2589] = "112,118,121,124,3402,3150,840.5,0,-14,3,11,27,;;;118;120;;...;121",
        [2592] = ",412,430,441,,820,,,,,,0,",
      },
    },
  },
}
```

The first line is always that one: `addon sync` refuses an answer that
doesn't start with it. `format` changes only when a reader written for the old
one would misread the new one. New fields go on the end of `fields`, which a
reader looks up by name, so adding one doesn't change `format`.

Each item is a string of comma-separated values, in `fields` order; an empty
value is unknown (too little history). The addon splits an item's string the
first time it's asked about that item. Every number is plain decimal. All
fields but `daily` are one number.

| Field | Meaning |
|---|---|
| `day` | Copper: the median over the last 24 hours of each hour's cheapest unit (the digest's "now") |
| `week` | Copper: the median over the 7 days before today (UTC) of each day's price |
| `month` | Copper: the same over 30 days |
| `mean` | Copper: the mean of those 30 daily prices |
| `supply` | Units listed, the average over the last 24 hours |
| `supplyMonth` | Units listed, the average over 30 days |
| `sold` | Estimated units sold a day (a lower bound), once there are 2 days of estimates |
| `cheapPart`, `dearPart` | The part of the New York day the item is usually cheapest or dearest in, when that's a pattern: 0 night (00:00-06:00), 1 morning, 2 afternoon, 3 evening |
| `cheapChange`, `dearChange` | Whole percent against the day's usual price: -14 is 14% below |
| `days` | Days of time-of-day history behind the patterns; always set, 0 for none |
| `daily` | Copper: the item's price each day (UTC) over the 30 days before today, the daily prices `week` and `month` are the medians of. 30 values separated by `;`, oldest first: the first is the day starting at the market's `dailyFrom`, each next one a day later. A day without a price is empty; the field is empty when no day has one |

These are the same numbers `/digest`, `/timing` and `/flips` use; the windows
and their minimums are in `internal/trends`. Items are every commodity and
crafted item with time-of-day history on the market (the plain variant: no
random suffixes).

A market is one auction house, a ruleset and faction. The addon picks the one
for the player's faction.
