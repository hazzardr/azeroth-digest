# Azeroth Digest addon

The bot's price history in WoW: Forever: what an item usually costs, which
way it's going, how fast it sells and when in the day it's cheap, in item
tooltips. What it costs right now is the auction house window's job (Daylight
UI's), so this addon doesn't show it. Also item groups, which show up in
Daylight UI's bags.

## Install

Copy `AzerothDigest` and `AzerothDigest_Data` into `Interface/AddOns`, or set
`WOW_ADDONS_F` to that folder and run `make dev` here. `make dev` never
replaces a synced `Data.lua`.

## Data

The game can't download anything, so `azeroth-digest addon sync` does: it
downloads the bot's file into `AzerothDigest_Data/Data.lua` every hour. The
game reads it at login or `/reload`. The format is in
[docs/addon-data.md](../docs/addon-data.md); setting the sync up on Linux
(Proton or Wine) is in [docs/addon-sync-linux.md](../docs/addon-sync-linux.md).

## Commands

- `/azdg`: the market in use and how old the data is.
- `/azdg market [name]`: the markets in the data, or use another. By
  default it's the one for your faction.
- `/azdg groups`: your groups.
- `/azdg group new <name>`, `/azdg group delete <name>`.
- `/azdg group add <name> <items>`, `/azdg group remove <name> <items>`:
  shift-click the items into the chat line after the name.
- `/azdg group <name>`: a group's items with their 30-day median and trend.

## For other addons

`AzerothDigest.GetStats(item)` (an item ID or link) returns the item's
history or nil: `day`, `week`, `month`, `mean` (copper), `supply`,
`supplyMonth`, `sold`, `cheapPart`, `cheapChange`, `dearPart`, `dearChange`,
`days`, `trendWeek`, `trendMonth`. `AzerothDigest.GetPrice(item, field)`
returns one of them (`month` by default). `AzerothDigest.DataAge()` and
`AzerothDigest.MarketName()` say what the data is.

## Tests

`make test` (needs `lua` and `luac`).
