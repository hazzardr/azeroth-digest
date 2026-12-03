# Commands and the digest

Everything the bot does, in full. The [README](../README.md) has the short
version and how to start.

The bot works only in DMs: you install it to your own Discord account, not to
a server, and run its commands in your DM with the bot. Installing doesn't
open that DM, so the bot sends a welcome DM with a **Link Battle.net**
button, and `/link` also works in any chat.

## Commands

All in the bot's DM except `/link`:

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
- `/addon` gives you a token for the game addon's data download, shown once
  in a message only you see; downloads with it carry your digest for the
  addon's Digest tab. Run it again to see when the token was made and last
  used; `do:New token` replaces it (the old one stops working) and
  `do:Turn off` deletes it. It needs `/link`. Setting the addon up:
  [Windows](addon-sync-windows.md), [Linux](addon-sync-linux.md).
- `/help` lists the commands, grouped by what they're for, with a line on
  each.

## The digest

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

## Sales estimates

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

## Links and limits

Each item in the lists links to its page on Wowhead's Forever database. A
digest that would go past Discord's 4,000-character limit drops the links,
then the item icons, with a ⚠️ note under the header saying so.
