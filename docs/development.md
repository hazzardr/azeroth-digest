# Running it yourself

How to run your own copy of the bot, locally or on a server. Deploying it for
good is [deploying.md](deploying.md); what it does is
[commands.md](commands.md).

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
server. In the Developer Portal:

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

Run `mise run sync` after adding or changing a command so Discord picks it up.

## Sending a digest by hand

To see a digest without waiting for 9 AM or 6 PM, `azeroth-digest digest send
--user <discord user ID>` sends one at once (REST only, so it doesn't
compete with a running `serve`, and it doesn't count as a delivery). Add
`--print` to print it instead of sending it.

## The game addon's data

`azeroth-digest addon export --out Data.lua` writes the addon's data file
from a local database, as `serve` builds it (`--digest-for <Discord user ID>`
adds that user's digest). The format is in [addon-data.md](addon-data.md).
