# Azeroth Digest

Azeroth Digest helps you make gold on the auction house in World of Warcraft:
Forever. It records auction house prices every hour, and in a Discord DM tells
you which of your crafts make a profit, when to buy their materials and sell
what they make, and what's worth farming. A game addon puts the same price
history in your item tooltips.

It follows the US PvP Horde auction house for now.

## What you get

- **A digest by DM**, daily or twice a day: your most profitable crafts,
  recipes worth learning and what's worth farming, compared with the last day,
  week and month.
- **Commands** in your DM with the bot:

  | Command | What it does |
  |---|---|
  | `/digest` | Your digest right now |
  | `/now` | Whether now is a good time to buy your crafts' materials or sell what they make |
  | `/plan` | When to buy each craft's materials and when to sell it |
  | `/shopping` | A week's materials for your top crafts, each with when it's usually cheapest |
  | `/timing` | When your crafts and materials are usually cheapest and most expensive |
  | `/flips` | Items to buy when they're usually cheap and resell when they're usually expensive |
  | `/remind` | A DM when it's time to buy or sell one of your crafts |
  | `/crates` | The cheapest Merchant's Favor right now: which Waylaid Crate to buy and fill |
  | `/writs` | The cheapest supply camp reputation right now: which Craftsman's Writs to buy and fill |
  | `/link`, `/schedule`, `/mute` | Your Battle.net characters and professions, and when your digest arrives |
  | `/addon`, `/help` | A token for the game addon; the list of commands |

- **The addon** (optional): each item's usual price, trend, sales a day and
  cheapest time of day in its tooltip, and a window (`/azdg`) with your
  digest, price charts and item groups.

[docs/commands.md](docs/commands.md) has every command in full, and how the
numbers are worked out.

## Getting started

1. **Add the bot** to your Discord account: open
   [azdg.bricloud.net](https://azdg.bricloud.net) and click **Add to
   Discord**. It installs to your account, not a server, and sends you a
   welcome DM.
2. **Link Battle.net:** click **Link Battle.net** in that DM (or run
   `/link`), log in, then choose the professions your digest follows.
   Characters show up once you've logged in to the game with them.
3. **Get your digest:** `/digest` shows it now, and `/schedule` sends it at
   9 AM, 6 PM or both (Eastern), on the days you pick.

### The addon

The game can't download anything, so a small program on your computer brings
the bot's data into the addon every half hour.

1. Run `/addon` in the bot's DM for your token.
2. Set it up with the guide for your computer:
   - **Windows:** [docs/addon-sync-windows.md](docs/addon-sync-windows.md), a
     tray app you double-click.
   - **Linux** (Proton or Wine): [docs/addon-sync-linux.md](docs/addon-sync-linux.md),
     a systemd timer.
   - **macOS:** run `azeroth-digest addon sync --every 30m` with
     `AZDG_ADDON_URL`, `AZDG_ADDON_TOKEN` and `AZDG_ADDONS_DIR` set, as in the
     Linux guide's step 4.
3. In the game, `/reload`, then `/azdg` opens the window. More in
   [addon/README.md](addon/README.md).

## Downloads

Each release, on [GitHub](https://github.com/hazzardr/azeroth-digest/releases/latest)
or [Forgejo](https://code.brihome.me/brian/azeroth-digest/releases), has:

| File | What |
|---|---|
| `AzerothDigest.zip` | The game addon |
| `azeroth-digest_Windows_x86_64.zip` | The Windows tray app and command line |
| `azeroth-digest_Linux_x86_64.tar.gz` | The program for Linux (and the bot itself) |
| `azeroth-digest_Darwin_arm64.tar.gz`, `..._Darwin_x86_64.tar.gz` | The program for macOS (Apple silicon, Intel) |
| `azeroth-digest_<version>_checksums.txt` | SHA-256 sums of them all |

## Running your own

[docs/development.md](docs/development.md) runs a copy locally and sets up the
Discord app; [docs/deploying.md](docs/deploying.md) is what a deployment can
rely on. What's changed in each release is in [CHANGELOG.md](CHANGELOG.md).

## The project

Azeroth Digest is developed at
[code.brihome.me/brian/azeroth-digest](https://code.brihome.me/brian/azeroth-digest).
[github.com/hazzardr/azeroth-digest](https://github.com/hazzardr/azeroth-digest)
is a read-only mirror of `main` and the releases: open issues there if you
like, but it takes no pull requests. Licensed under the
[Apache License 2.0](LICENSE).
