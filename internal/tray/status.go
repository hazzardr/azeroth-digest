package tray

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf16"

	"azeroth-digest/internal/addon"
)

// Status is how the last sync went, for the tray's menu and tooltip.
type Status struct {
	At      time.Time // when it finished; zero before the first
	Changed bool      // it replaced Data.lua
	Err     error
}

// Text is the menu's status line: what happened and when.
func (s Status) Text() string {
	var missing MissingSettingsError
	switch {
	case s.At.IsZero():
		return "Starting…"
	case errors.As(s.Err, &missing):
		return "Needs its settings: Edit settings…"
	case s.Err != nil:
		return clip("Sync failed at "+s.At.Format(time.Kitchen)+": "+s.Err.Error(), 100)
	case s.Changed:
		return "Updated at " + s.At.Format(time.Kitchen) + ": /reload in the game"
	default:
		return "Up to date, checked at " + s.At.Format(time.Kitchen)
	}
}

// Tooltip is the text on hovering the icon. Windows holds at most 127 UTF-16 units of it.
func (s Status) Tooltip() string {
	return clip("Azeroth Digest: "+s.Text(), 127)
}

// clip shortens s to at most n UTF-16 units, the way Windows counts, ending it with … if it cut anything.
// Every rune counts as at least one, so it stays within n runes too.
func clip(s string, n int) string {
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
	}
	if units <= n {
		return s
	}
	units = 1 // the …
	var b strings.Builder
	for _, r := range s {
		if units+utf16.RuneLen(r) > n {
			break
		}
		units += utf16.RuneLen(r)
		b.WriteRune(r)
	}
	return b.String() + "…"
}

// SyncOnce reads the settings at path and runs one sync with them, logging how it went.
func SyncOnce(ctx context.Context, path string) Status {
	s, err := ReadSettings(path)
	if err == nil {
		err = s.Check()
	}
	if err != nil {
		slog.WarnContext(ctx, "addon sync not run", slog.Any("err", err))
		return Status{At: time.Now(), Err: err}
	}
	res, err := (&addon.Syncer{URL: s.URL, Token: s.Token, AddOns: s.AddOns}).Sync(ctx)
	switch {
	case err != nil:
		slog.WarnContext(ctx, "addon sync failed; trying again later", slog.Any("err", err))
	case res.Changed:
		slog.InfoContext(ctx, "addon data updated: /reload in the game to read it", slog.Int("bytes", res.Bytes))
	default:
		slog.InfoContext(ctx, "addon data already current")
	}
	return Status{At: time.Now(), Changed: res.Changed, Err: err}
}

// Loop syncs at once, then every interval and whenever kick fires, passing each result to show, until ctx ends.
// A kick restarts the interval. Kicks during a sync aren't lost: kick's buffer holds one for after it.
func Loop(ctx context.Context, every time.Duration, kick <-chan struct{}, sync func(context.Context) Status,
	show func(Status),
) {
	for {
		show(sync(ctx))
		timer := time.NewTimer(every)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-kick:
			timer.Stop()
		case <-timer.C:
		}
	}
}
