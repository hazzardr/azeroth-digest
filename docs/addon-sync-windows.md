# Addon sync on Windows

How to keep the Azeroth Digest addon's data current on a Windows computer
that plays WoW: Forever. `azeroth-digest-sync.exe` starts when you sign in,
with no window, and every 30 minutes downloads the bot's file into the game's
AddOns folder. It logs to `%LOCALAPPDATA%\azeroth-digest\sync.log`.

You need the bot's URL and your token: run `/addon` in your DMs with the bot.
It shows both, once, in a message only you can see; your downloads then
carry your digest for the addon's Digest tab.

**The commands below are for PowerShell**, as your own user (not as
administrator unless a step says so). They work in Windows PowerShell 5.1,
the one Windows comes with, and in PowerShell 7. Run them in the same window
from step 1 to step 5: later steps use variables earlier ones set.

To check the bot is answering before you start:

```powershell
try { Invoke-WebRequest https://azdg.bricloud.net/addon/data.lua -UseBasicParsing | Out-Null }
catch { $_.Exception.Response.StatusCode.value__ }
```

`401` means it is (it wants your token); `404` means the URL is wrong, or the
bot is older than 0.13.0 and has downloads off.

## 1. Install the program

Releases have a Windows build for x86-64: `azeroth-digest.exe`, to run in a
terminal, and `azeroth-digest-sync.exe`, the same program with no window,
for the sync that starts at sign-in. This looks up the newest release on the
[GitHub mirror](https://github.com/hazzardr/azeroth-digest/releases), checks
the download against the release's checksums and installs both in
`%LOCALAPPDATA%\Programs\azeroth-digest`:

```powershell
$ProgressPreference = 'SilentlyContinue' # Windows PowerShell downloads slowly with it on
$dir = "$env:LOCALAPPDATA\Programs\azeroth-digest"
$version = (Invoke-RestMethod https://api.github.com/repos/hazzardr/azeroth-digest/releases/latest).tag_name.TrimStart('v')
$version
$base = "https://github.com/hazzardr/azeroth-digest/releases/download/v$version"
$zip = "$env:TEMP\azeroth-digest_Windows_x86_64.zip"
Invoke-WebRequest "$base/azeroth-digest_Windows_x86_64.zip" -OutFile $zip -UseBasicParsing
$sums = "$env:TEMP\azeroth-digest_checksums.txt"
Invoke-WebRequest "$base/azeroth-digest_${version}_checksums.txt" -OutFile $sums -UseBasicParsing
$want = (Get-Content $sums | Where-Object { $_ -match ' azeroth-digest_Windows_x86_64\.zip$' }).Split(' ')[0]
Remove-Item $sums
if (-not $want -or (Get-FileHash $zip -Algorithm SHA256).Hash -ne $want) { throw 'Checksum mismatch: delete the zip and try again' }
Stop-Process -Name azeroth-digest-sync -ErrorAction SilentlyContinue # an upgrade: let go of the old one
Expand-Archive $zip -DestinationPath $dir -Force
Remove-Item $zip
& "$dir\azeroth-digest.exe" addon sync --help
```

`$version` must print a version such as `0.21.0` (if it's empty, the lookup
failed: set `$version = '...'` by hand from the releases page), and the last
line prints the sync's help. A `Checksum mismatch` stops it before anything
is installed. To upgrade later, run the same lines again, then start the sync
again (step 5's `Start-Process` line).

The same files are on
[Forgejo](https://code.brihome.me/brian/azeroth-digest/releases), the
project's home, if GitHub is out of reach.

## 2. Find the AddOns folder

In the Battle.net app, pick WoW: Forever, then the gear next to Play, then
**Show in Explorer**. The AddOns folder is `_forever_\Interface\AddOns` in
there, usually:

```
C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns
```

If `Interface\AddOns` isn't there, create it. Then set `$addons` to it for
the next steps:

```powershell
$addons = 'C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns'
Test-Path $addons
```

`Test-Path` must print `True`.

## 3. Install the addon

The addon is `AzerothDigest.zip` in the same release: two folders,
`AzerothDigest` (the addon) and `AzerothDigest_Data` (its data, which the sync
replaces).

```powershell
$addonZip = "$env:TEMP\AzerothDigest.zip"
Invoke-WebRequest "$base/AzerothDigest.zip" -OutFile $addonZip -UseBasicParsing
Expand-Archive $addonZip -DestinationPath $addons -Force
Remove-Item $addonZip
```

To update the addon later, replace only `AzerothDigest`: the zip's
`AzerothDigest_Data\Data.lua` is an empty placeholder, and extracting it over
a synced one empties the addon until the next sync:

```powershell
Expand-Archive $addonZip -DestinationPath "$env:TEMP\AzerothDigest" -Force
Copy-Item "$env:TEMP\AzerothDigest\AzerothDigest" $addons -Recurse -Force
Remove-Item "$env:TEMP\AzerothDigest", $addonZip -Recurse
```

If `Expand-Archive` says access is denied, the game folder doesn't let your
user write to it: run PowerShell as administrator for this step only. The
sync then needs to write in `AzerothDigest_Data` as you; see [When it
fails](#when-it-fails).

## 4. Settings

The sync reads its settings from your user's environment variables, which
only you (and administrators) can read. Paste the token at the prompt: it
doesn't show on screen or land in PowerShell's history.

```powershell
[Environment]::SetEnvironmentVariable('AZDG_ADDON_URL', 'https://azdg.bricloud.net', 'User')
[Environment]::SetEnvironmentVariable('AZDG_ADDONS_DIR', $addons, 'User')
$token = Read-Host 'Token' -AsSecureString
[Environment]::SetEnvironmentVariable('AZDG_ADDON_TOKEN', [Net.NetworkCredential]::new('', $token).Password, 'User')
Remove-Variable token
```

Programs started from now on see them; this PowerShell window doesn't yet, so
load them into it:

```powershell
foreach ($name in 'AZDG_ADDON_URL', 'AZDG_ADDONS_DIR', 'AZDG_ADDON_TOKEN') {
  Set-Item "env:$name" ([Environment]::GetEnvironmentVariable($name, 'User'))
}
```

Then sync once, in the window:

```powershell
& "$dir\azeroth-digest.exe" addon sync
```

It should end with `addon data updated: /reload in the game to read it`. If
it fails, the error is in [When it fails](#when-it-fails); fix it before
step 5, which has no window to show errors in.

To change a setting later, run its `SetEnvironmentVariable` line again, then
restart the sync (step 5's `Stop-Process` and `Start-Process` lines): a running
sync keeps the settings it started with.

## 5. Start it at sign-in

A shortcut in your Startup folder starts the sync each time you sign in,
with no window, needing no administrator. It also shows under Startup apps in
Task Manager, where you can turn it off.

```powershell
$shortcut = (New-Object -ComObject WScript.Shell).CreateShortcut("$([Environment]::GetFolderPath('Startup'))\Azeroth Digest sync.lnk")
$shortcut.TargetPath = "$dir\azeroth-digest-sync.exe"
$shortcut.Arguments = 'addon sync --every 30m'
$shortcut.WorkingDirectory = $dir
$shortcut.Save()
Stop-Process -Name azeroth-digest-sync -ErrorAction SilentlyContinue
Start-Process "$dir\azeroth-digest-sync.exe" -ArgumentList 'addon sync --every 30m'
```

The last line starts it now, so you don't have to sign out. To see that it's
running, and its log:

```powershell
Get-Process azeroth-digest-sync
Get-Content "$env:LOCALAPPDATA\azeroth-digest\sync.log" -Tail 20
```

The log should show `addon data already current` (step 4 just synced) and,
after the bot's next hourly build, `addon data updated`. In the game,
`/reload` and type `/azdg`: it names the market and how old the data is. If
the addon doesn't load at all, check it's ticked in the AddOns list on the
character screen.

Every 30 minutes asks the bot whether its file changed (it rebuilds it once
an hour), so most runs download nothing. The log starts afresh past 1 MiB,
keeping the previous one as `sync.log.old`.

## When it fails

`%LOCALAPPDATA%\azeroth-digest\sync.log` has each run's error:

| Error | What to do |
|---|---|
| `missing flags: --add-ons=STRING, --token=STRING, --url=STRING` | The sync started without the settings: step 4 wasn't done, or the sync was started before it. Restart it (step 5's last two lines) |
| `no AzerothDigest_Data folder in ...: install the addon first` | `AZDG_ADDONS_DIR` is wrong, or step 3 wasn't done |
| `the bot refused the token (401)` | The token is wrong, was replaced or was deleted (`/addon do:Turn off`, or unlinking). `/addon do:New token` makes a new one; set it with step 4's token lines and restart the sync |
| `the bot has no data yet (503)` | The bot just restarted; the next run gets it |
| `download: 404 Not Found` | `AZDG_ADDON_URL` is wrong, or the bot is older than 0.13.0 with downloads off |
| `the answer isn't an addon data file` | Something other than the bot answered: a captive portal, or Cloudflare challenging the request. The old `Data.lua` is kept |
| `Access is denied` | Your user can't write in `AzerothDigest_Data`. In an administrator PowerShell: `icacls "<AddOns folder>\AzerothDigest_Data" /grant "${env:USERNAME}:(OI)(CI)M"` |

If there's no log at all and `Get-Process azeroth-digest-sync` finds nothing,
Windows Security may have stopped the program: the builds aren't code-signed,
and antivirus sometimes mistakes a small unsigned program that downloads
files for malware. Look under **Windows Security > Virus & threat protection
> Protection history**; if it's there, allow it, or check the download
against the release's checksums file again first.

The game only reads `Data.lua` at login or `/reload`: a sync while you play
shows up after the next one.

## Removing it

```powershell
Stop-Process -Name azeroth-digest-sync -ErrorAction SilentlyContinue
Remove-Item "$([Environment]::GetFolderPath('Startup'))\Azeroth Digest sync.lnk"
Remove-Item "$env:LOCALAPPDATA\Programs\azeroth-digest", "$env:LOCALAPPDATA\azeroth-digest" -Recurse
foreach ($name in 'AZDG_ADDON_URL', 'AZDG_ADDONS_DIR', 'AZDG_ADDON_TOKEN') {
  [Environment]::SetEnvironmentVariable($name, $null, 'User')
}
```

Then delete `AzerothDigest` and `AzerothDigest_Data` from the AddOns folder,
and turn the token off with `/addon do:Turn off`.
