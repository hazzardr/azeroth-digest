# Addon sync on Linux

How to keep the Azeroth Digest addon's data current on a Linux computer that
plays WoW: Forever through Proton or Wine. The game runs under Wine, but the
sync is an ordinary Linux program: a systemd user timer runs `azeroth-digest
addon sync` every hour, and it writes into the game's AddOns folder inside the
Wine prefix.

You need the bot's URL and your token: your name's entry in the bot's
`AZDG_ADDON_TOKENS`.

## 1. Install the program

Releases have a Linux build for x86-64 (any recent Intel or AMD desktop). The
same binary the server runs; `addon sync` is one of its commands.

```sh
version=0.12.0   # the newest release: https://code.brihome.me/brian/azeroth-digest/releases
base=https://code.brihome.me/brian/azeroth-digest/releases/download/v$version
cd "$(mktemp -d)"
curl -fsSLO "$base/azeroth-digest_Linux_x86_64.tar.gz"
curl -fsSLO "$base/azeroth-digest_${version}_checksums.txt"
grep ' azeroth-digest_Linux_x86_64.tar.gz$' "azeroth-digest_${version}_checksums.txt" | sha256sum -c -
tar -xzf azeroth-digest_Linux_x86_64.tar.gz azeroth-digest
install -Dm755 azeroth-digest ~/.local/bin/azeroth-digest
```

`sha256sum -c` must print `OK`. To upgrade later, run the same lines with the
new version; the timer picks up the new binary at its next run.

## 2. Find the AddOns folder

It's inside the Wine prefix the game runs in:

| Launcher | Usually |
|---|---|
| Lutris (Battle.net) | `~/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns` |
| Steam (Battle.net as a non-Steam game, run with Proton) | `~/.local/share/Steam/steamapps/compatdata/<app id>/pfx/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns` |

To find it wherever it is:

```sh
find ~ -type d -path '*_forever_/Interface/AddOns' 2>/dev/null
```

If that lists nothing, start the game once: the folder appears with the first
addon, or create `Interface/AddOns` under `_forever_` yourself.

## 3. Install the addon

The addon is two folders in the repo's `addon/`: `AzerothDigest` (the addon)
and `AzerothDigest_Data` (its data, which the sync replaces). Copy both into
the AddOns folder:

```sh
addons="$HOME/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns"
git clone https://code.brihome.me/brian/azeroth-digest.git ~/src/azeroth-digest
cd ~/src/azeroth-digest/addon && WOW_ADDONS_F="$addons" make dev
```

`make dev` replaces the addon's code and never overwrites a synced
`Data.lua`, so run it again after a `git pull` to update the addon.

## 4. Settings

Put the settings in a file only your user can read, since it holds your token:

```sh
mkdir -p ~/.config/azeroth-digest
install -m600 /dev/null ~/.config/azeroth-digest/addon-sync.env
${EDITOR:-nano} ~/.config/azeroth-digest/addon-sync.env
```

```sh
AZDG_ADDON_URL=https://azdg.bricloud.net
AZDG_ADDON_TOKEN=<your token>
# Quoted: the path has spaces. No ~ or $HOME here: systemd doesn't expand them.
AZDG_ADDONS_DIR="/home/<you>/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns"
```

To paste the token in without it showing on screen or landing in your shell
history, write it with `read -s` instead of the editor:

```sh
read -rsp 'Token: ' token && echo &&
  printf 'AZDG_ADDON_TOKEN=%s\n' "$token" >> ~/.config/azeroth-digest/addon-sync.env &&
  unset token
```

### The token in your shell

The timer reads this file itself: a systemd service doesn't see your shell's
variables, so an `export` in `~/.bashrc` wouldn't reach it. To run the sync by
hand as well (to test it, or after changing a setting), load the same file
into your shell rather than keeping a second copy of the token:

```sh
set -a; . ~/.config/azeroth-digest/addon-sync.env; set +a
azeroth-digest addon sync
```

`set -a` exports every variable the file sets, so the program sees them. To
have them in every terminal, add that first line to `~/.bashrc` (or
`~/.zshrc`). In fish, which doesn't read this format, add
`export (grep -v -e '^#' -e '^$' ~/.config/azeroth-digest/addon-sync.env | string replace -a '"' '')`
to `~/.config/fish/config.fish`.

Keep the token out of the command line itself (`AZDG_ADDON_TOKEN=... azeroth-digest ...`):
it ends up in your shell history, and other users on the computer can see a
running program's command line.

## 5. The timer

`~/.config/systemd/user/azdg-sync.service`:

```ini
[Unit]
Description=Azeroth Digest addon data sync
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
EnvironmentFile=%h/.config/azeroth-digest/addon-sync.env
ExecStart=%h/.local/bin/azeroth-digest addon sync
```

`~/.config/systemd/user/azdg-sync.timer`:

```ini
[Unit]
Description=Azeroth Digest addon data sync, hourly

[Timer]
# The bot rebuilds the file after its scrape at :20 past each hour.
OnCalendar=*-*-* *:40:00
RandomizedDelaySec=5min
# A run missed while the computer was off or asleep happens at the next start.
Persistent=true

[Install]
WantedBy=timers.target
```

Turn it on, and run it once now:

```sh
systemctl --user daemon-reload
systemctl --user enable --now azdg-sync.timer
systemctl --user start azdg-sync.service
journalctl --user -u azdg-sync -n 20
```

The log should end with `addon data updated: /reload in the game to read it`
(or `addon data already current` on later runs). In the game, `/reload` and
type `/azdg`: it names the market and how old the data is.

`systemctl --user list-timers azdg-sync.timer` shows the next run. User timers
run while you're logged in, which on a gaming desktop is whenever it matters;
`loginctl enable-linger` keeps them running after you log out too.

## When it fails

`journalctl --user -u azdg-sync` has each run's error:

| Error | What to do |
|---|---|
| `no AzerothDigest_Data folder in ...: install the addon first` | `AZDG_ADDONS_DIR` is wrong, or step 3 wasn't done |
| `the bot refused the token (401)` | Check `AZDG_ADDON_TOKEN` against your entry in the bot's `AZDG_ADDON_TOKENS` |
| `the bot has no data yet (503)` | The bot just restarted; the next run gets it |
| `download: 404 Not Found` | The bot has downloads off (`AZDG_ADDON_TOKENS` unset), or `AZDG_ADDON_URL` is wrong |
| `the answer isn't an addon data file` | Something other than the bot answered: a captive portal, or Cloudflare challenging the request. The old `Data.lua` is kept |
| `Failed to load environment files` | The settings file's path or permissions (step 4) |

The game only reads `Data.lua` at login or `/reload`: a sync while you play
shows up after the next one.
