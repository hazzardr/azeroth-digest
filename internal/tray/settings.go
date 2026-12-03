// Package tray is azeroth-digest-sync.exe's Windows tray icon: it runs the addon sync every 30 minutes, shows how
// the last one went, and reads its settings from a file the user edits in Notepad. The tray itself is Windows-only
// (tray_windows.go); settings, status and the sync loop are here, for every platform, so they're tested anywhere.
package tray

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The settings file's names, the same as addon sync's environment variables.
const (
	KeyURL    = "AZDG_ADDON_URL"
	KeyToken  = "AZDG_ADDON_TOKEN" //nolint:gosec // a setting's name, not a credential
	KeyAddOns = "AZDG_ADDONS_DIR"
)

// DefaultAddOns is where WoW: Forever's AddOns folder usually is; the settings template starts with it.
const DefaultAddOns = `C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns`

// Settings are what one sync needs, from the settings file.
type Settings struct {
	URL, Token, AddOns string
}

// SettingsPath is %APPDATA%\azeroth-digest\sync.env, or the user config folder's equivalent elsewhere.
func SettingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "azeroth-digest", "sync.env"), nil
}

// ReadSettings reads NAME=value lines. Blank lines and # comments are skipped, as are names it doesn't know;
// spaces around the name and value, and quotes around the value, are dropped; a name set twice keeps the last.
// A missing file is no settings at all, not an error.
func ReadSettings(path string) (Settings, error) {
	var s Settings
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("read settings: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		switch strings.TrimSpace(name) {
		case KeyURL:
			s.URL = value
		case KeyToken:
			s.Token = value
		case KeyAddOns:
			s.AddOns = value
		}
	}
	if err := sc.Err(); err != nil {
		return s, fmt.Errorf("read settings: %w", err)
	}
	return s, nil
}

// MissingSettingsError is a sync that didn't run because the settings file leaves something blank.
type MissingSettingsError struct{ Names []string }

func (e MissingSettingsError) Error() string {
	return "settings missing: " + strings.Join(e.Names, ", ")
}

// Check is a MissingSettingsError naming every blank setting, or nil.
func (s Settings) Check() error {
	var missing []string
	for _, kv := range [][2]string{{KeyURL, s.URL}, {KeyToken, s.Token}, {KeyAddOns, s.AddOns}} {
		if kv[1] == "" {
			missing = append(missing, kv[0])
		}
	}
	if len(missing) > 0 {
		return MissingSettingsError{Names: missing}
	}
	return nil
}

const template = `# Azeroth Digest sync settings. Fill in the URL and token that /addon shows
# in your DMs with the bot, check the AddOns folder, then save and close
# Notepad: the tray syncs as soon as you do. No quotes needed.

# The bot's URL, e.g. https://azdg.bricloud.net
` + KeyURL + `=
# Your token from /addon (it starts with azdg_)
` + KeyToken + `=
# WoW: Forever's Interface\AddOns folder. In the Battle.net app: WoW: Forever,
# the gear next to Play, Show in Explorer, then _forever_\Interface\AddOns.
` + KeyAddOns + `=%s
`

// WriteTemplate creates path, readable only by this user, with the settings blank but the AddOns folder, which
// it fills in with DefaultAddOns. It reports whether it created the file: an existing one is left as it is.
func WriteTemplate(path string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, fmt.Errorf("settings folder: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create settings: %w", err)
	}
	// CRLF, so Notepad versions before 2018's show it as lines.
	body := strings.ReplaceAll(fmt.Sprintf(template, DefaultAddOns), "\n", "\r\n")
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return false, fmt.Errorf("write settings: %w", err)
	}
	return true, f.Close()
}
