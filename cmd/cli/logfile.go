package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// LogFileMax is the size past which OpenLogFile starts the log afresh, keeping the old one beside it as .old.
const LogFileMax = 1 << 20

// LogPath is where the Windows build with no console window (azeroth-digest-sync.exe) logs:
// %LOCALAPPDATA%\azeroth-digest\sync.log, or the user cache folder's equivalent elsewhere.
func LogPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "azeroth-digest", "sync.log"), nil
}

// OpenLogFile opens path to append to, creating it and its folder. A log over LogFileMax is moved to path.old
// first (replacing an older one), so a sync left running for years keeps at most about 2 MiB of logs.
func OpenLogFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("log folder: %w", err)
	}
	if st, err := os.Stat(path); err == nil && st.Size() > LogFileMax {
		old := path + ".old"
		if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("remove old log: %w", err)
		}
		if err := os.Rename(path, old); err != nil {
			return nil, fmt.Errorf("move log aside: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	return f, nil
}
