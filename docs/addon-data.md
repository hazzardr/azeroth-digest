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
`Authorization: Bearer <token>`.

Tokens come from `/addon` in the bot's DMs: anyone with a linked Battle.net
account can make one, one each, and running it again with `do:New token`
replaces it. The bot keeps only each token's SHA-256, and the name it logs
and labels metrics with is the user's Discord username when the token was
made. Unlinking deletes the token. `AZDG_ADDON_TOKENS` (`name=token,...`)
still works alongside them while syncs move over, but its files carry no
digest: those tokens belong to no Discord user.

| Answer | When |
|---|---|
| `200` with the file, `Content-Type: text/x-lua; charset=utf-8` and an `ETag` | A good token |
| `304` | The `If-None-Match` ETag is the file being served |
| `401` | No token, or one that isn't known |
| `503` | No file yet (the bot has just started and the first export failed), or the token couldn't be checked |

The bot builds the file after each hourly scrape and serves it from memory.
The markets are the same for everyone; a `/addon` token's file also has its
user's digest, worked out at their first download of each build, so each
user's file (and `ETag`) is their own.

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
                 "cheapPart", "cheapChange", "dearPart", "dearChange", "days", "daily", "cost" },
      items = {
        [2589] = "112,118,121,124,3402,3150,840.5,0,-14,3,11,27,;;;118;120;;...;121,",
        [2592] = ",412,430,441,,820,,,,,,0,,",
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
| `cost` | Copper: what the materials for one cost, for an item a recipe makes: each material at its `week` price, or a vendor's when one sells it for less, divided by how many the recipe makes; the cheapest recipe when several make it. It doesn't work out whether crafting a material would be cheaper, so it's what the materials are worth, the same for everyone. Empty when no recipe makes the item or a material has no 7-day price |

These are the same numbers `/digest`, `/timing` and `/flips` use; the windows
and their minimums are in `internal/trends`. Items are every commodity and
crafted item with time-of-day history on the market, and every other item
sold as single auctions (gear no recipe makes, recipes, librams; not grey
items) with a price on at least 4 of the 30 days before today. Those have
prices, listings and `daily`, but no `sold`, time of day or `days` (0).
Gear is the plain variant: no random suffixes.

A market is one auction house, a ruleset and faction. The addon picks the one
for the player's faction.

## Starter groups

After `markets`, `groups`: ready-made item groups the addon's Groups tab
offers under Starter, each a kind of trade good or consumable, in the order
the addon lists them.

```lua
  groups = {
    { name = "Cloth", items = {2589, 2592, 2996} },
    { name = "Herbs", items = {765, 785, 2447} },
  },
```

Each group's `items` are item IDs, smallest first: the items of that kind
(by the game's item class and subclass) with history on any market in the
file, so none that Forever doesn't have. A group with no such items is left
out, and so is the field when there are none. The groups are the same in
every file.

## The digest

A `/addon` token's file has one more field after `markets`: `digest`, what
`/digest` would send that user at the file's `generated` time.

```lua
  digest = {
    state = "ok",
    market = "PvP Horde",
    characters = {
      { name = "Shuggie", professions = { "Tailoring", "Skinning" } },
    },
    crafting = true,
    gathering = true,
    pending = false,
    crafts = {
      { item = 2578, name = "Barbaric Linen Vest", recipe = "Barbaric Linen Vest", profession = "Tailoring",
        makes = 1, profit = 90, sell = 400, cost = 310, perDay = 315, sold = 35,
        made = { "Bolt of Linen Cloth" }, vsYesterday = 95, vsWeek = 20 },
    },
    learnable = {
    },
    materials = {
      { item = 2318, name = "Light Leather", profession = "Skinning", price = 30, listed = 40,
        vsMonth = 0.2, supplyVs = -0.2, supplyWindow = "30 days", sold = 48, stockDays = 0.8 },
    },
    tip = { item = 2318, name = "Light Leather", part = 3, tomorrow = false, change = -0.4 },
  },
```

`state` says whether there are lists: `ok`; `unlinked` (no linked
characters); `noprofessions` (no digest professions chosen with `/link`);
`unfollowed` (no digest character on a market the bot follows; `unfollowed`
lists theirs, e.g. `"Normal Alliance"`); `nohistory` (the market's first
hours); `failed` (the bot couldn't work it out for this build, and the
user's next download tries again). Only `ok` has the lists. An addon shows a state it doesn't know as
needing an update. `characters` are the digest's characters and their chosen
professions.

| Field | Meaning |
|---|---|
| `crafting`, `gathering` | The user chose a crafting or a gathering profession |
| `pending` | Some recipes are still being fetched from Battle.net (up to an hour after `/link`), and are left out |
| `crafts` | Their most profitable crafts, best first; `learnable` the same for recipes none of their characters know, within reach of their skill |
| `materials` | Gathered materials worth farming, best first |
| `tip` | An item with a time-of-day pattern coming up, or none |

A craft: `item` and `name` are what it makes, `recipe` and `profession` what
makes it, `makes` how many a craft makes. `profit` is copper a craft at the
last 24 hours' prices, `sell` what its items fetch after the auction house
cut, `cost` its materials the cheapest way, with `made` naming the ones it's
cheaper to craft yourself. `perDay` is about what it makes a day selling a
tenth of the market's sales (at most 20), and `sold` units sold a day, both
once there are sales estimates. `vsYesterday`, `vsWeek` and `vsMonth` are
the change in `profit` in copper against the 24 hours before, the 7 days and
the 30 days.

A material: `price` is copper (the last 24 hours), `listed` units listed.
`vsYesterday`, `vsWeek` and `vsMonth` are the price's change as a fraction
(0.2 is 20% up); `supplyVs` is the listings' change against the longest of
those with data, named by `supplyWindow` (`"30 days"`, `"7 days"` or
`"yesterday"`). `sold` is units sold a day; `stockDays` how long what's
listed would last at that.

The tip: `part` is the part of the New York day (0 night to 3 evening, as in
`cheapPart`), `tomorrow` whether it's after midnight, and `change` the price
against the day's usual: negative is cheaper, a time to buy; positive is
dearer, a time to sell.

A field without data is left out, and every string is quoted for Lua 5.1:
UTF-8 as it is, other bytes as decimal escapes.
