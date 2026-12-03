# Azeroth Digest addon

The bot's price history in WoW: Forever: what an item usually costs, which
way it's going, how fast it sells and when in the day it's cheap, in item
tooltips and its own window. What it costs right now is the auction house window's job (Daylight
UI's), so this addon doesn't show it. Also item groups, which show up in
Daylight UI's bags.

Gear's tooltips also say about what disenchanting it is worth: for green,
blue and purple armor and weapons, what it can turn into by its quality and
item level, at the materials' 7-day medians. The chances are the vanilla
disenchanting tables that players measured (item levels up to 65, epics to
88), so it's an estimate, and none shows when a material has no price.

## Install

Download `AzerothDigest.zip` from the latest release, on
[Forgejo](https://code.brihome.me/brian/azeroth-digest/releases/latest) or
[GitHub](https://github.com/hazzardr/azeroth-digest/releases/latest), and
extract it into `Interface/AddOns`: it holds both folders, `AzerothDigest` and
`AzerothDigest_Data`. To update, replace only `AzerothDigest`. The zip's
`AzerothDigest_Data/Data.lua` is an empty placeholder, and extracting it
over a synced one empties the addon until the next sync.

From a clone, copy the two folders yourself, or set `WOW_ADDONS_F` to
`Interface/AddOns` and run `make dev` here. `make dev` never replaces a synced
`Data.lua`.

## Data

The game can't download anything, so `azeroth-digest addon sync` does, with
the token `/addon` gives you in the bot's DMs: it
downloads the bot's file into `AzerothDigest_Data/Data.lua` every hour. The
game reads it at login or `/reload`. The format is in
[docs/addon-data.md](../docs/addon-data.md); setting the sync up is in
[docs/addon-sync-linux.md](../docs/addon-sync-linux.md) on Linux (Proton or
Wine) and [docs/addon-sync-windows.md](../docs/addon-sync-windows.md) on
Windows.

## The window

`/azdg` opens it (and closes it again), on the tab it was left on. With
Daylight UI installed it wears Daylight UI's look: its window shell, your
font, accent color and window opacity, and its buttons and menus.

- **Digest**: what the bot's `/digest` would send you right now, from your
  download: when to buy or sell across the top, then your most profitable
  crafts, recipes worth learning and what's worth farming, each with its
  key number. Click one to see its figures and 30-day chart on the right;
  Chart on Trends opens it there. It needs a token from `/addon` (in the
  bot's DMs) for your sync.
- **Trends**: a chart of an item's price each day over the last 30, with
  its 30-day median as a line and the last 24 hours as the last point, so
  the gap between them is the 30-day trend. Hover a day for its price. The
  chart is scaled to the usual prices: a day more than 3 times above or
  below them sits at the edge with an arrow.
  Under it, every item with a 30- or 7-day median (or one group's, picked
  at the top left) in a table you can sort; click one to chart it. Search
  beside the table narrows it to items whose name has the words in it. A group's
  chart, with no item picked, shows how far its items were from their own
  30-day medians each day, averaged, so cheap and dear items count the same.
- **Groups**: your groups on the left, and the chosen one's items on the
  right with their 30- and 7-day medians and trends, sales a day and
  listings. Click a column's header to sort by it. New, Rename and Delete
  are under the list. To add an item, drag it from your bags onto the items,
  or onto a group in the list. Right-click an item to take it out;
  shift-click links it in chat, as in your bags.

  **Import** takes a pasted list of items into a new group, or into one you
  have (adding only what isn't in it). It reads item IDs, TSM's item lists
  (`i:2589,i:2592`), item links from chat and Wowhead item links, separated
  by commas, spaces or lines, and skips anything else, such as TSM's group
  names. It doesn't read TSM's compressed group export strings, only item
  lists. **Export** shows the chosen group as TSM's list, to
  copy into TSM or share. **Starter** makes a group from a list the bot
  offers (Cloth, Herbs, Metal & Stone, Potions and other kinds of trade
  goods and consumables, with only the items it has history for), or from
  your digest's crafts or materials. If you have a group of that name, it
  adds the items to it. **Operation**, above the buttons, picks the
  group's price rules (see the Operations tab).

- **Operations**: price and quantity rules that your groups share, for the post planner
  and Daylight UI's Sell tab. **Default** prices every group that doesn't
  pick another; New copies the chosen operation's rules, and deleting one
  puts its groups back on Default. Each operation has:

  - **Usual price**: the 7-day median, the 30-day median, or the last day's.
  - **Floor**: a % of the 30-day median, and a price it never goes under
    (typed like `1g 20s 5c`), for cheap materials.
  - **Floor at the materials**: for crafts, never under what the materials
    cost plus a % (**Materials plus**), after the auction house's 5% cut. The
    cost is from the bot's data: each material at its 7-day median (or a
    vendor's price), so it's what the materials would sell for, whether or
    not you'd craft them. Off in Default.
  - **Floor at what you paid**: for flips, never under what you paid for
    it on average over the last 30 days (your purchases in the ledger, every
    character's) plus a % (**Paid plus**), after the cut. Items you haven't
    bought keep the rest of the floor. Off in Default.
  - **Floor at disenchanting**: for gear, never under about what
    disenchanting it is worth, after the cut. Off in Default.
  - **Cap**: a % of the usual price.
  - **Undercut by**: how far under the cheapest listing to post. Daylight
    UI's Sell tab keeps its own undercut.
  - **Cheapest under the floor**: hold at the usual price, or post at the
    floor.
  - **No one else selling**: post at the usual price, or at the cap.
  - **Keep in your bags**: how many to leave unposted.
  - **At most up at once**: posting stops at this many of yours up (0 for
    no limit). Your auctions are read each time the auction house opens.

  Under the rules are the groups that use it and a few of their items
  priced by it, with what their materials cost and what you paid. An item in several groups uses the first of them, by name,
  whose operation isn't Default; the post planner's tooltip names the
  operation, and says so when another of its groups has a different one.

- **Ledger**: what you posted, cancelled, bought and sold at the auction
  house, and what expired, with the price each and in all and the
  character. Pick a period (all time, or the last 24 hours, 7 or 30 days)
  and a character, or search by name; the line under it adds up what's
  shown (sold after the auction house's cut, and bought). It shows two
  ways:

  - **Entries**: each entry, newest first, picked by kind too. Hover over
    one for its item's totals: what it sold and was bought for on average,
    and the margin between them.
  - **By item**: a row for each item, with what it sold and was bought
    for each, the margin, the profit (its sales after the cut, less what
    you paid for that many; all of it for an item you never bought) and
    how much of what sold or expired sold. It's sorted by profit, so your
    best flips come first; click a column to sort by it. The chart under
    it adds up gold in less gold out day by day over the last 30 days, for
    every item shown; click an item to chart it alone.

  Posts and cancels are kept as the auction house takes them, whichever
  window or addon you post with. Sales, purchases and expiries come from the
  auction house's mail, once you open your mailbox; each mail counts once.
  Gear you buy is kept by name only when the game hasn't loaded it.

- **Shuffles**: conversions that turn a profit at the usual prices: buy
  what goes in, convert it, sell what comes out. Two kinds:

  - **Craft, disenchant**: gear a recipe makes, crafted and disenchanted
    (the Black Mageweave kind). Your characters' recipes are read when you
    open a profession window (open it again after learning one), and shown
    as known, with who knows them. Their cost is the bot's or their
    materials', whichever is less. Other gear shows too when the bot's data
    has what its materials cost, which it has only for gear listed on at
    least 4 of the last 30 days.
  - **Essences**: 3 lesser combine into a greater, and a greater splits
    into 3 lesser.

  They're sorted by the column picked (profit to start), the ones you can
  do first among equals. **Cost** is what goes in at the 7-day medians (the 30-day's
  without one): for a craft, the bot's cost of its materials, which knows
  vendors' prices, else its materials at their medians. **Comes out** is
  what comes out at the same prices, after the auction house's 5% cut;
  for disenchanting, from the same tables as the tooltips, so it's an
  estimate. **Sells a day** is for what comes out (for disenchanting, what
  it's worth most for). Show the profitable ones, over a profit you type,
  or everything; every recipe, or the ones you know. Hover over one for
  its materials and what it disenchants into; click it to chart it on
  Trends.

  For what to do with the cloth or leather you have, pick **My
  materials**: only what your bags and bank can make, with **Can make**
  (how many times, by the materials you have, so thread you'd buy doesn't
  count, but none without its main material) and **In all** (the profit
  for that many); sort by In all for the most from what you have. The
  hover adds the profit for each of its main material.

  A material a recipe you know makes counts too: a Bolt of Mageweave from
  your Mageweave Cloth adds to Can make, and costs what its cloth does when
  that's less than buying the bolt (the hover says which). Only one step:
  cloth into bolts, not ore into bars into something else. Recipes on a
  cooldown (Mooncloth, transmutes) count as if they had none. Search finds a
  material's name too, so `mageweave` lists what uses it.

  **Forget** drops a character's profession, for a character gone. A
  profession a character drops is forgotten the next time it logs in.

## The post planner

When you open the auction house, a panel beside it lists what's in your
bags and in any of your groups (not bound items), with how many you have
and a price to post each at. **Scan** finds each one's cheapest listing
now, one search at a time as the auction house allows; click an item to
search it again. It only plans: you post by hand for now.

The price comes from the item's history, by its group's operation (the
Operations tab). Default's rules:

- **Usual**: the 7-day median, but never under the floor.
- **Floor**: 90% of the 30-day median.
- **Cap**: 150% of the usual price.
- **Post at**: 1c under the cheapest listing, kept between the floor and the
  cap. With none listed, it's the usual price. If the cheapest is yours,
  it's the same price. If the cheapest is under the floor, it's the usual
  price in orange: you may prefer to hold.

**To post** is how many: what you have, less what its operation keeps,
and no more than its limit less what you have up (`...` until your
auctions are read). Hover over an item for its usual price, floor and cap,
its operation (unless Default), when in the day it usually sells dearest,
and what cut how many to post. Close the panel and it stays closed; the Planner
button beside the auction house opens it again.

### With Daylight UI's auction house

If you sell through Daylight UI's own auction house window, its Sell tab
gets the same rules once an item's search is back. With no one else selling,
it uses the usual price from the bot's history. If the cheapest listing is
under the floor, it posts at the usual price in the warning color (you may
prefer to hold), and a price far above usual is capped. Otherwise Daylight
UI's own undercut stands. With **Keep in your bags** or **At most up at
once** set, its How many starts at what they leave. You still post with its
Post button. A price you type yourself is left alone.

The line under the price says in a word whether it's a good post, colored,
then the numbers behind it:

- `Good: 1c under 1g20s · usual 1g25s · floor 1g08s`
- `Hold: cheapest 95s < floor 1g08s · usual 1g25s · Herbs` (red), or
  `At floor: …` when the operation posts at the floor
- `Capped: cheapest 3g > cap 1g88s · usual 1g25s`
- `None listed: usual 1g25s · floor 1g08s`, or the cap when the operation
  posts at it

The floor is tagged when something other than the 30-day median set it:
`(mats)`, `(paid)`, `(DE)` or `(min)`. A group's operation other than
Default is named at the end, and then how many to post when a rule cut it
(`Post 20 of 30: keeping 10`).

Beside Daylight UI's window the planner starts closed, since the Sell tab
has the same prices; the Planner button opens it, and it remembers that.
This hooks a function inside Daylight UI, which its updates can change. If
one does, the Sell tab goes back to its own prices.

## Commands

- `/azdg`: open or close the window. `/azdg window <tab>` opens it on a tab.
- `/azdg status`: the market in use and how old the data is.
- `/azdg market [name]`: the markets in the data, or use another. By
  default it's the one for your faction.
- `/azdg groups`: your groups.
- `/azdg group new <name>`, `/azdg group delete <name>`.
- `/azdg group add <name> <items>`, `/azdg group remove <name> <items>`:
  shift-click the items into the chat line after the name.
- `/azdg group <name>`: a group's items with their 30-day median and trend.
- `/azdg op`: your operations and the groups on each. `/azdg op <name>`: an
  operation's rules. Change them on the window's Operations tab.
- `/azdg planner`: show or hide the post planner, with the auction house open.
- `/azdg ledger`: how many entries the ledger keeps, and the newest. The game
  saves them when you log out or `/reload`.
- `/azdg group import [name]`, `/azdg group export <name>`: the window's
  Import and Export.

## For other addons

`AzerothDigest.GetStats(item)` (an item ID or link) returns the item's
history or nil: `day`, `week`, `month`, `mean` (copper), `supply`,
`supplyMonth`, `sold`, `cheapPart`, `cheapChange`, `dearPart`, `dearChange`,
`days`, `trendWeek`, `trendMonth`. `AzerothDigest.GetPrice(item, field)`
returns one of them (`month` by default). `AzerothDigest.GetDailyPrices(item)`
returns its price each day over the 30 days before today, oldest first, as
`{ time = <Unix time the day starts>, price = <copper> }` for each day with a
price, or nil. `AzerothDigest.GetDigest()` returns your digest (the
`digest` table in [docs/addon-data.md](../docs/addon-data.md)) or nil.
`AzerothDigest.DataAge()` and
`AzerothDigest.MarketName()` say what the data is.

## Tests

`make test` (needs `lua` and `luac`).
