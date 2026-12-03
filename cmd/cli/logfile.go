package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
)

// LogFileMax is the size past which a LogFile starts afresh, keeping the previous log beside it as .old.
const LogFileMax = 1 << 20

// LogPath is where the Windows tray and azeroth-digest-sync.exe log: %LOCALAPPDATA%\azeroth-digest\sync.log, or
// the user cache folder's equivalent elsewhere.
func LogPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "azeroth-digest", "sync.log"), nil
}

// LogFile appends to a log file for a program with no console. Past LogFileMax it moves the log to path.old
// (replacing an older one) and starts afresh, checking as it writes, so a tray left running for months keeps at
// most about 2 MiB. The Go runtime's crash traces go to it too. Safe for several loggers at once.
type LogFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// OpenLogFile opens path to append to, creating it and its folder, and starts afresh if it's already too big.
func OpenLogFile(path string) (*LogFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("log folder: %w", err)
	}
	l := &LogFile{path: path}
	if err := l.open(); err != nil {
		return nil, err
	}
	if l.size > LogFileMax {
		l.rotate()
	}
	return l, nil
}

func (l *LogFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("open log: %w", err)
	}
	l.f, l.size = f, st.Size()
	_ = debug.SetCrashOutput(f, debug.CrashOptions{}) // best effort: logging works without it
	return nil
}

// rotate moves the log to .old, replacing an older one, and opens a new one. Windows won't rename a file that's
// open, so it closes every handle of its own first, the runtime's crash copy included. If the rename still fails
// (another copy of the program has the log open), the old .old is kept, and it carries on appending and tries
// again another LogFileMax later.
func (l *LogFile) rotate() {
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{}) // closes the runtime's copy of the handle
	_ = l.f.Close()
	// One step, so .old goes only if the log takes its place: os.Rename replaces the target on Windows too.
	renamed := os.Rename(l.path, l.path+".old") == nil
	if err := l.open(); err != nil {
		l.f = nil // nowhere left to log; Write reports it
		return
	}
	if !renamed {
		l.size = 0
	}
}

// Write appends p, starting afresh first if p would take the log past LogFileMax.
func (l *LogFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil && l.size > 0 && l.size+int64(len(p)) > LogFileMax {
		l.rotate()
	}
	if l.f == nil {
		return 0, errors.New("log file closed")
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

// Close closes the log.
func (l *LogFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	err := l.f.Close()
	l.f = nil
	return err
}
