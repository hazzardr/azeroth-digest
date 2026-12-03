# Addon sync on Linux

How to keep the Azeroth Digest addon's data current on a Linux computer that
plays WoW: Forever through Proton or Wine. The game runs under Wine, but the
sync is an ordinary Linux program: a systemd user timer runs `azeroth-digest
addon sync` every hour, and it writes into the game's AddOns folder inside the
Wine prefix.

You need the bot's URL and your token: run `/addon` in your DMs with the bot.
It shows both, once, in a message only you can see; your downloads then
carry your digest for the addon's Digest tab. To check the bot is answering
before you start:

```sh
curl -s -o /dev/null -w '%{http_code}\n' https://azdg.bricloud.net/addon/data.lua
```

`401` means it is (it wants your token); `404` means the URL is wrong, or the
bot is older than 0.13.0 and has downloads off.

**The commands below are for bash or zsh.** If your shell is fish, type `bash`
first and run them there (`exit` takes you back): fish doesn't accept
`name=value` assignments, `${VAR:-default}`, `read -rsp` or `set -a`. The one
step with a fish version of its own is [the token in your
shell](#the-token-in-your-shell).

## 1. Install the program

Releases have a Linux build for x86-64 (any recent Intel or AMD desktop). The
same binary the server runs; `addon sync` is one of its commands. This looks
up the newest release, checks the download against the release's checksums
and installs it in `~/.local/bin`:

```sh
version=$(curl -fsS https://code.brihome.me/api/v1/repos/brian/azeroth-digest/releases/latest |
  sed -n 's/.*"tag_name":"v\([^"]*\)".*/\1/p')
echo "$version"
base=https://code.brihome.me/brian/azeroth-digest/releases/download/v$version
cd "$(mktemp -d)"
curl -fsSLO "$base/azeroth-digest_Linux_x86_64.tar.gz"
curl -fsSLO "$base/azeroth-digest_${version}_checksums.txt"
grep ' azeroth-digest_Linux_x86_64.tar.gz$' "azeroth-digest_${version}_checksums.txt" | sha256sum -c -
tar -xzf azeroth-digest_Linux_x86_64.tar.gz azeroth-digest
install -Dm755 azeroth-digest ~/.local/bin/azeroth-digest
```

`echo` must print a version such as `0.12.1` (if it's empty, the lookup
failed: set `version=` by hand from the [releases
page](https://code.brihome.me/brian/azeroth-digest/releases)), and
`sha256sum -c` must print `OK`. To upgrade later, run the same lines again;
the timer picks up the new binary at its next run.

## 2. Find the AddOns folder

It's inside the Wine prefix the game runs in:

| Launcher | Usually |
|---|---|
| Lutris (Battle.net) | `~/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns` |
| Steam (Battle.net as a non-Steam game, run with Proton) | `~/.local/share/Steam/steamapps/compatdata/<app id>/pfx/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns` |

If you've installed another addon with `make dev`, you've already set
`WOW_ADDONS_F` to this folder, and `echo "$WOW_ADDONS_F"` prints it. Otherwise,
to find it wherever it is:

```sh
find ~ -type d -path '*_forever_/Interface/AddOns' 2>/dev/null
```

If that lists nothing, start the game once: the folder appears with the first
addon, or create `Interface/AddOns` under `_forever_` yourself. Steam's
`<app id>` is a long number of its own for each non-Steam game, so the `find`
is quicker than guessing it.

Then set `WOW_ADDONS_F` to it for the next step, if it isn't set already, with
the path in quotes since it has spaces:

```sh
export WOW_ADDONS_F="$HOME/.local/share/Steam/steamapps/compatdata/<app id>/pfx/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns"
```

To keep it in every terminal, add that line to `~/.bashrc`, or in fish run
`set -Ux WOW_ADDONS_F "<the path>"` once.

## 3. Install the addon

The addon is `AzerothDigest.zip` in the same release: two folders,
`AzerothDigest` (the addon) and `AzerothDigest_Data` (its data, which the
sync replaces). In the same terminal as steps 1 and 2 (it uses `$base`,
`$version` and `$WOW_ADDONS_F`), this checks it and extracts both:

```sh
curl -fsSLO "$base/AzerothDigest.zip"
grep ' AzerothDigest.zip$' "azeroth-digest_${version}_checksums.txt" | sha256sum -c -
unzip -o AzerothDigest.zip -d "$WOW_ADDONS_F"
```

To update the addon later, extract only `AzerothDigest`: the zip's
`AzerothDigest_Data/Data.lua` is an empty placeholder, and extracting it over
a synced one empties the addon until the next sync:

```sh
unzip -o AzerothDigest.zip 'AzerothDigest/*' -d "$WOW_ADDONS_F"
```

From a clone of the repo, `make dev` in its `addon/` does the same, and never
overwrites a synced `Data.lua`. The sync in step 5 fails until the addon is
installed: it won't create the data folder itself.

## 4. Settings

Put the settings in a file only your user can read, since it holds your token:

```sh
mkdir -p ~/.config/azeroth-digest
install -m600 /dev/null ~/.config/azeroth-digest/addon-sync.env
${EDITOR:-nano} ~/.config/azeroth-digest/addon-sync.env
```

```sh
AZDG_ADDON_URL=https://azdg.bricloud.net
# Quoted: the path has spaces. No ~, $HOME or $WOW_ADDONS_F here: systemd
# expands none of them, so write the whole path out.
AZDG_ADDONS_DIR="/home/<you>/.local/share/Steam/steamapps/compatdata/<app id>/pfx/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns"
```

It's systemd's environment-file format, not a shell script, so it's the same
whatever your shell: plain `NAME=value` lines, with no `set` or `export` in
front.

With `WOW_ADDONS_F` set, this writes that line for you instead, path and all:

```sh
printf 'AZDG_ADDONS_DIR="%s"\n' "${WOW_ADDONS_F%/}" >> ~/.config/azeroth-digest/addon-sync.env
```

Then add the token. To paste it in without it showing on screen or landing in
your shell history, write it with `read -s` rather than the editor:

```sh
read -rsp 'Token: ' token && echo &&
  printf 'AZDG_ADDON_TOKEN=%s\n' "$token" >> ~/.config/azeroth-digest/addon-sync.env &&
  unset token
```

The file should end up with exactly one each of `AZDG_ADDON_URL`,
`AZDG_ADDON_TOKEN` and `AZDG_ADDONS_DIR`. If a setting is there twice, the
last one wins, so a leftover `AZDG_ADDON_TOKEN=<your token>` placeholder
after the real one breaks the sync with a 401. To check the file without
printing the token:

```sh
sed 's/^\(AZDG_ADDON_TOKEN=\).*/\1(hidden)/' ~/.config/azeroth-digest/addon-sync.env
```

### The token in your shell

The timer reads this file itself: a systemd service doesn't see your shell's
variables, so an `export` in `~/.bashrc` (or a fish universal variable)
wouldn't reach it. To run the sync by hand as well (to test it, or after
changing a setting), load the same file into your shell rather than keeping a
second copy of the token. In bash or zsh:

```sh
set -a; . ~/.config/azeroth-digest/addon-sync.env; set +a
azeroth-digest addon sync
```

`set -a` exports every variable the file sets, so the program sees them. To
have them in every terminal, add that first line to `~/.bashrc` (or
`~/.zshrc`).

In fish, which can't read this format, run it in bash for one sync:

```fish
bash -c 'set -a; . ~/.config/azeroth-digest/addon-sync.env; set +a; exec azeroth-digest addon sync'
```

or, to have the settings in every fish terminal, add this to
`~/.config/fish/config.fish`:

```fish
export (grep -v -e '^#' -e '^$' ~/.config/azeroth-digest/addon-sync.env | string replace -a '"' '')
```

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

The directory may not exist yet: `mkdir -p ~/.config/systemd/user` first.
`%h` is systemd's own name for your home directory, so leave it as it is.
Turn the timer on, and run it once now:

```sh
systemctl --user daemon-reload
systemctl --user enable --now azdg-sync.timer
systemctl --user start azdg-sync.service
journalctl --user -u azdg-sync -n 20
```

The log should end with `addon data updated: /reload in the game to read it`
(or `addon data already current` on later runs). In the game, `/reload` and
type `/azdg`: it names the market and how old the data is. If the addon
doesn't load at all, check it's ticked in the AddOns list on the character
screen.

`systemctl --user list-timers azdg-sync.timer` shows the next run. User timers
run while you're logged in, which on a gaming desktop is whenever it matters;
`loginctl enable-linger` keeps them running after you log out too. After
editing either unit file, run `systemctl --user daemon-reload` again; after
editing the settings file, nothing: each run reads it afresh.

## When it fails

`journalctl --user -u azdg-sync` has each run's error:

| Error | What to do |
|---|---|
| `no AzerothDigest_Data folder in ...: install the addon first` | `AZDG_ADDONS_DIR` is wrong, or step 3 wasn't done |
| `the bot refused the token (401)` | The token is wrong, was replaced or was deleted (`/addon do:Turn off`, or unlinking), or the settings file sets it twice (step 4). `/addon do:New token` makes a new one |
| `the bot has no data yet (503)` | The bot just restarted; the next run gets it |
| `download: 404 Not Found` | `AZDG_ADDON_URL` is wrong, or the bot is older than 0.13.0 with downloads off |
| `the answer isn't an addon data file` | Something other than the bot answered: a captive portal, or Cloudflare challenging the request. The old `Data.lua` is kept |
| `Failed to load environment files` | The settings file's path or permissions (step 4) |
| `status=203/EXEC` | systemd can't run the program: step 1 didn't install `~/.local/bin/azeroth-digest` |
| `Unit azdg-sync.service not found` | The unit files aren't in `~/.config/systemd/user`, or `daemon-reload` hasn't run since |

The game only reads `Data.lua` at login or `/reload`: a sync while you play
shows up after the next one.
