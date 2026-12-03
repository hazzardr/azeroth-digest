# Addon sync on Windows

How to keep the Azeroth Digest addon's data current on a Windows computer
that plays WoW: Forever. `azeroth-digest-sync.exe` sits in the notification
area (the tray, by the clock) and every 30 minutes downloads the bot's file
into the game's AddOns folder. Its menu shows how the last sync went, and
syncs now, opens its settings or its log, or quits.

You need the bot's URL and your token: run `/addon` in your DMs with the bot.
It shows both, once, in a message only you can see; your downloads then
carry your digest for the addon's Digest tab.

## 1. Download

From the latest release, on
[GitHub](https://github.com/hazzardr/azeroth-digest/releases/latest) or
[Forgejo](https://code.brihome.me/brian/azeroth-digest/releases) (the
project's home), download:

- `azeroth-digest_Windows_x86_64.zip`: the program.
- `AzerothDigest.zip`: the addon.

Extract `azeroth-digest_Windows_x86_64.zip` into a folder of its own that
stays put, such as `%LOCALAPPDATA%\Programs\azeroth-digest` (paste that into
Explorer's address bar; create the folder if it isn't there). It holds two
programs: `azeroth-digest-sync.exe`, the tray, and `azeroth-digest.exe`, the
same program for a terminal.

To check the download first, compare
`Get-FileHash .\azeroth-digest_Windows_x86_64.zip` in PowerShell with its
line in the release's `azeroth-digest_<version>_checksums.txt`.

## 2. Install the addon

Find the game's AddOns folder: in the Battle.net app, pick WoW: Forever, then
the gear next to Play, then **Show in Explorer**, and open
`_forever_\Interface\AddOns` (create `Interface\AddOns` if it isn't there).
Usually that's:

```
C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns
```

Extract `AzerothDigest.zip` into it: it holds two folders, `AzerothDigest`
(the addon) and `AzerothDigest_Data` (its data, which the sync replaces).

To update the addon later, replace only `AzerothDigest`. The zip's
`AzerothDigest_Data\Data.lua` is an empty placeholder, and extracting it over
a synced one empties the addon until the next sync.

## 3. Start the tray and add your settings

Double-click `azeroth-digest-sync.exe`. The first time, it:

- puts its icon in the tray (Windows may tuck it under the **^** by the
  clock: drag it out to keep it in sight),
- turns **Start at sign-in** on, so it starts again whenever you sign in,
- opens its settings in Notepad.

Fill in the URL and token from `/addon`, and check the AddOns folder is the
one from step 2:

```
AZDG_ADDON_URL=https://azdg.bricloud.net
AZDG_ADDON_TOKEN=azdg_...
AZDG_ADDONS_DIR=C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns
```

Save (Ctrl+S): within a couple of seconds the tray syncs. Click its icon: the top
line should say `Updated at ...: /reload in the game`. In the game, `/reload`
and type `/azdg`: it names the market and how old the data is. If the addon
doesn't load at all, check it's ticked in the AddOns list on the character
screen.

The settings are in `%APPDATA%\azeroth-digest\sync.env`, which only your user
can read. **Edit settings…** opens them again; each sync reads them afresh, so
there's nothing to restart.

## The menu

| Item | What it does |
|---|---|
| The top line | How the last sync went, and when |
| Sync now | Download the bot's file now, if it changed |
| Edit settings… | Open the settings in Notepad; saving them syncs |
| Open log | `%LOCALAPPDATA%\azeroth-digest\sync.log`: every sync, and errors in full |
| Start at sign-in | Start the tray when you sign in to Windows. Task Manager's Startup apps lists it as "Azeroth Digest sync" |
| Quit | Stop syncing until you start it again |

Every 30 minutes asks the bot whether its file changed (it rebuilds it once
an hour), so most syncs download nothing. Starting it a second time does
nothing: one tray at a time. The log starts afresh past 1 MiB, keeping the
previous one as `sync.log.old`.

## Upgrading

Quit the tray, extract the new `azeroth-digest_Windows_x86_64.zip` over the
old one in the same folder, and double-click `azeroth-digest-sync.exe` again.
Start at sign-in points at the program where it is; if you moved the folder,
untick it and tick it again.

## When it fails

The top line shows the error, and **Open log** has it in full:

| Error | What to do |
|---|---|
| `Needs its settings` | A setting is blank: **Edit settings…** |
| `settings saved as UTF-16` | Notepad saved the file as UTF-16 ("Unicode"). **File > Save As**, set **Encoding** to UTF-8, and save over it |
| `no AzerothDigest_Data folder in ...: install the addon first` | `AZDG_ADDONS_DIR` is wrong, or step 2 wasn't done |
| `the bot refused the token (401)` | The token is wrong, was replaced or was deleted (`/addon do:Turn off`, or unlinking). `/addon do:New token` makes a new one; paste it in with **Edit settings…** |
| `the bot has no data yet (503)` | The bot just restarted; the next sync gets it |
| `download: 404 Not Found` | `AZDG_ADDON_URL` is wrong, or the bot is older than 0.13.0 with downloads off |
| `the answer isn't an addon data file` | Something other than the bot answered: a captive portal, or Cloudflare challenging the request. The old `Data.lua` is kept |
| `Access is denied` | Your user can't write in `AzerothDigest_Data`. In an administrator PowerShell: `icacls "<AddOns folder>\AzerothDigest_Data" /grant "${env:USERNAME}:(OI)(CI)M"` |

If double-clicking shows no icon, and Task Manager has no
`azeroth-digest-sync.exe`, Windows Security may have stopped it: the programs
aren't code-signed, and antivirus sometimes mistakes a small unsigned program
that downloads files for malware. Look under **Windows Security > Virus &
threat protection > Protection history**; if it's there, check the download
against the checksums file and allow it. When Windows shows "Windows protected
your PC" on the first start instead, **More info** then **Run anyway** starts
it.

The game only reads `Data.lua` at login or `/reload`: a sync while you play
shows up after the next one.

## Without the tray

`azeroth-digest.exe addon sync` syncs once in a terminal, reading the same
settings from environment variables instead (`AZDG_ADDON_URL`,
`AZDG_ADDON_TOKEN`, `AZDG_ADDONS_DIR`), and `--every 30m` keeps it going. The
tray is easier for anything that runs all the time.

## Removing it

Untick **Start at sign-in**, then **Quit**. Delete the program's folder,
`%APPDATA%\azeroth-digest` (the settings) and `%LOCALAPPDATA%\azeroth-digest`
(the log), and `AzerothDigest` and `AzerothDigest_Data` from the AddOns
folder. Turn the token off with `/addon do:Turn off`.
