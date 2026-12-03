//go:build windows

package tray

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed icon.png
var iconPNG []byte

const (
	// Every is how often the tray syncs. The bot rebuilds its file once an hour, so most runs get a 304.
	Every = 30 * time.Minute
	// watchEvery is how often the tray looks for a saved settings file, to sync with it straight away.
	watchEvery = 2 * time.Second
	// runKey's runValue starts the tray at sign-in: per user, so no administrator, and Task Manager's Startup
	// apps lists it.
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Azeroth Digest sync"
	// mutexName keeps one tray per signed-in user: a second copy, from a double-click while one runs, exits.
	mutexName = `Local\AzerothDigestSync`
)

// Run shows the tray icon and syncs until Quit is clicked. logPath is the log file Open log shows. The first run,
// with no settings file yet, writes one, opens it in Notepad and turns Start at sign-in on.
func Run(logPath string) error {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(mutex) // exiting anyway
		slog.Info("the tray is already running")
		return nil
	}
	if err != nil {
		return fmt.Errorf("single-instance mutex: %w", err)
	}
	defer func() { _ = windows.CloseHandle(mutex) }() // held until exit; Windows frees it then regardless

	path, err := SettingsPath()
	if err != nil {
		return err
	}
	first, err := WriteTemplate(path)
	if err != nil {
		return err
	}
	if first {
		if err := setStartAtSignIn(true); err != nil {
			slog.Warn("start at sign-in", slog.Any("err", err))
		}
	}
	icon, err := ICO(iconPNG, 64, 32, 16)
	if err != nil {
		return err
	}
	slog.Info("tray started", slog.String("settings", path))
	systray.Run(func() { ready(icon, path, logPath, first) }, func() { slog.Info("tray stopped") })
	return nil
}

// menu is the tray's menu items.
type menu struct {
	status, syncNow, settings, openLog, signIn, quit *systray.MenuItem
}

// ready builds the menu and starts the sync loop, on systray's thread.
func ready(icon []byte, path, logPath string, first bool) {
	systray.SetIcon(icon)
	systray.SetTooltip("Azeroth Digest")
	var m menu
	m.status = systray.AddMenuItem(Status{}.Text(), "")
	m.status.Disable()
	systray.AddSeparator()
	m.syncNow = systray.AddMenuItem("Sync now", "Download the bot's file now if it changed")
	m.settings = systray.AddMenuItem("Edit settings…", "Open the settings in Notepad; it syncs when you save them")
	m.openLog = systray.AddMenuItem("Open log", "Each sync's result, and errors in full")
	systray.AddSeparator()
	m.signIn = systray.AddMenuItemCheckbox("Start at sign-in", "Start this when you sign in to Windows",
		startsAtSignIn())
	systray.AddSeparator()
	m.quit = systray.AddMenuItem("Quit", "Stop syncing until you start it again")

	ctx, cancel := context.WithCancel(context.Background())
	kick := make(chan struct{}, 1)
	syncSoon := func() {
		select {
		case kick <- struct{}{}:
		default: // one is already waiting
		}
	}
	go Loop(ctx, Every, kick, func(ctx context.Context) Status { return SyncOnce(ctx, path) }, func(s Status) {
		m.status.SetTitle(s.Text())
		systray.SetTooltip(s.Tooltip())
	})
	// Saving the settings, in Notepad or anything else, syncs with them.
	go Watch(ctx, path, watchEvery, syncSoon)
	// Notepad isn't tied to ctx: quitting the tray mustn't close settings someone is still editing. Nor does the
	// tray wait for it: Windows 11's Notepad may hand the file to an open window and exit at once.
	notepad := context.WithoutCancel(ctx)
	open := func(file string) {
		cmd := exec.CommandContext(notepad, "notepad.exe", file)
		if err := cmd.Start(); err != nil {
			slog.Warn("open in Notepad", slog.String("file", file), slog.Any("err", err))
			return
		}
		_ = cmd.Wait() // only to release the process; how Notepad exits says nothing
	}
	edit := func() {
		if _, err := WriteTemplate(path); err != nil { // deleted since: start again from the template
			slog.Warn("settings template", slog.Any("err", err))
		}
		open(path)
	}
	showLog := func() { open(logPath) }
	if first {
		go edit()
	}
	go m.clicks(syncSoon, edit, showLog, cancel)
}

// clicks answers the menu until Quit.
func (m menu) clicks(syncSoon, edit, showLog func(), stop context.CancelFunc) {
	for {
		select {
		case <-m.syncNow.ClickedCh:
			syncSoon()
		case <-m.settings.ClickedCh:
			go edit()
		case <-m.openLog.ClickedCh:
			go showLog()
		case <-m.signIn.ClickedCh:
			m.toggleSignIn()
		case <-m.quit.ClickedCh:
			stop()
			systray.Quit()
			return
		}
	}
}

func (m menu) toggleSignIn() {
	on := !m.signIn.Checked()
	if err := setStartAtSignIn(on); err != nil {
		slog.Warn("start at sign-in", slog.Any("err", err))
		return
	}
	if on {
		m.signIn.Check()
	} else {
		m.signIn.Uncheck()
	}
}

func startsAtSignIn() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

// setStartAtSignIn adds or removes the Run value. It names this exe as it is now, so after moving it, turn it
// off and on again.
func setStartAtSignIn(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValue, `"`+exe+`"`)
}
