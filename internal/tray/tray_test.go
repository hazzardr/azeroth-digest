package tray_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"azeroth-digest/internal/tray"
)

func TestReadSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.env")
	if s, err := tray.ReadSettings(path); err != nil || s != (tray.Settings{}) {
		t.Fatalf("no file: %+v, %v; want no settings and no error", s, err)
	}
	body := "# a comment\r\n\r\n" +
		"AZDG_ADDON_URL = https://first.example\r\n" +
		"AZDG_ADDON_URL=https://azdg.example\r\n" + // the last one wins
		"AZDG_ADDON_TOKEN=\"azdg_secret\"\r\n" +
		"AZDG_ADDONS_DIR=C:\\Program Files (x86)\\World of Warcraft\\_forever_\\Interface\\AddOns\r\n" +
		"SOMETHING_ELSE=x\r\nnot a setting\r\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := tray.ReadSettings(path)
	want := tray.Settings{URL: "https://azdg.example", Token: "azdg_secret", AddOns: tray.DefaultAddOns}
	if err != nil || s != want {
		t.Errorf("ReadSettings = %+v, %v; want %+v", s, err, want)
	}
	if err := s.Check(); err != nil {
		t.Errorf("Check on full settings = %v", err)
	}
	var missing tray.MissingSettingsError
	if err := (tray.Settings{AddOns: "x"}).Check(); !errors.As(err, &missing) ||
		strings.Join(missing.Names, ",") != "AZDG_ADDON_URL,AZDG_ADDON_TOKEN" {
		t.Errorf("Check with URL and token blank = %v", err)
	}
}

func TestWriteTemplate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "azeroth-digest", "sync.env")
	created, err := tray.WriteTemplate(path)
	if err != nil || !created {
		t.Fatalf("first WriteTemplate = %t, %v; want it created", created, err)
	}
	s, err := tray.ReadSettings(path)
	if err != nil || s != (tray.Settings{AddOns: tray.DefaultAddOns}) {
		t.Errorf("template reads as %+v, %v; want only the usual AddOns folder", s, err)
	}
	if err := os.WriteFile(path, []byte("AZDG_ADDON_TOKEN=mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if created, err := tray.WriteTemplate(path); err != nil || created {
		t.Errorf("WriteTemplate over a file = %t, %v; want it left alone", created, err)
	}
	if s, _ := tray.ReadSettings(path); s.Token != "mine" {
		t.Error("WriteTemplate replaced the user's settings")
	}
}

func TestStatusText(t *testing.T) {
	at := time.Date(2026, 12, 3, 12, 40, 0, 0, time.UTC)
	tests := []struct {
		s    tray.Status
		want string
	}{
		{tray.Status{}, "Starting…"},
		{tray.Status{At: at, Err: tray.MissingSettingsError{Names: []string{"AZDG_ADDON_TOKEN"}}},
			"Needs its settings: Edit settings…"},
		{tray.Status{At: at, Err: errors.New("the bot refused the token (401)")},
			"Sync failed at 12:40PM: the bot refused the token (401)"},
		{tray.Status{At: at, Changed: true}, "Updated at 12:40PM: /reload in the game"},
		{tray.Status{At: at}, "Up to date, checked at 12:40PM"},
	}
	for _, tt := range tests {
		if got := tt.s.Text(); got != tt.want {
			t.Errorf("Text() = %q, want %q", got, tt.want)
		}
	}
	long := tray.Status{At: at, Err: errors.New(strings.Repeat("é", 300))}
	if n := len([]rune(long.Text())); n != 100 {
		t.Errorf("a long error's status is %d characters, want 100", n)
	}
	if tip := long.Tooltip(); len([]rune(tip)) > 127 || !strings.HasPrefix(tip, "Azeroth Digest: Sync failed") {
		t.Errorf("a long error's tooltip is %q (%d characters), want at most Windows' 127", tip, len([]rune(tip)))
	}
}

func TestSyncOnce(t *testing.T) {
	addons := t.TempDir()
	if err := os.Mkdir(filepath.Join(addons, "AzerothDigest_Data"), 0o700); err != nil {
		t.Fatal(err)
	}
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer azdg_secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("-- Azeroth Digest price history.\n"))
	}))
	defer bot.Close()
	path := filepath.Join(t.TempDir(), "sync.env")

	var missing tray.MissingSettingsError
	if st := tray.SyncOnce(t.Context(), path); !errors.As(st.Err, &missing) || st.At.IsZero() {
		t.Errorf("no settings file: %+v, want a missing-settings status", st)
	}

	settings := "AZDG_ADDON_URL=" + bot.URL + "\nAZDG_ADDON_TOKEN=azdg_secret\nAZDG_ADDONS_DIR=" + addons + "\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := tray.SyncOnce(t.Context(), path); st.Err != nil || !st.Changed {
		t.Errorf("first sync: %+v, want Data.lua written", st)
	}
	if _, err := os.Stat(filepath.Join(addons, "AzerothDigest_Data", "Data.lua")); err != nil {
		t.Error(err)
	}

	// Settings are read for each sync, so an edit counts without a restart.
	if err := os.WriteFile(path, []byte(strings.Replace(settings, "azdg_secret", "azdg_wrong", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := tray.SyncOnce(t.Context(), path); st.Err == nil || !strings.Contains(st.Err.Error(), "401") {
		t.Errorf("after changing the token: %+v, want the bot's 401", st)
	}
}

func TestLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		kick := make(chan struct{}, 1)
		var syncs, shown atomic.Int32
		done := make(chan struct{})
		go func() {
			tray.Loop(ctx, 30*time.Minute, kick,
				func(context.Context) tray.Status { syncs.Add(1); return tray.Status{At: time.Now()} },
				func(tray.Status) { shown.Add(1) })
			close(done)
		}()
		expect := func(want int32, when string) {
			t.Helper()
			synctest.Wait()
			if n := syncs.Load(); n != want || shown.Load() != want {
				t.Errorf("%s: %d syncs, %d shown; want %d", when, n, shown.Load(), want)
			}
		}

		expect(1, "at start")
		time.Sleep(29 * time.Minute)
		expect(1, "before the interval")
		time.Sleep(time.Minute)
		expect(2, "after the interval")

		time.Sleep(10 * time.Minute)
		kick <- struct{}{}
		expect(3, "after a kick")
		time.Sleep(29 * time.Minute) // the kick restarted the interval
		expect(3, "29m after the kick")
		time.Sleep(time.Minute)
		expect(4, "30m after the kick")

		cancel()
		<-done
	})
}

func TestICO(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			if x < 32 {
				src.Set(x, y, color.NRGBA{R: 200, G: 10, B: 20, A: 255})
			} // the right half stays transparent
		}
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, src); err != nil {
		t.Fatal(err)
	}
	ico, err := tray.ICO(pngBytes.Bytes(), 64, 32, 16)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 || le.Uint16(ico[4:]) != 3 {
		t.Fatalf("header % x, want an icon with 3 images", ico[:6])
	}
	end := 6 + 16*3
	for i, size := range []int{64, 32, 16} {
		end = checkICOEntry(t, ico, i, size, end)
	}
	if end != len(ico) {
		t.Errorf("entries end at %d, file is %d bytes", end, len(ico))
	}
	if _, err := tray.ICO(pngBytes.Bytes(), 48); err == nil {
		t.Error("48 px from 64 px: want an error, it isn't a whole factor")
	}
}

// checkICOEntry checks the i'th directory entry and its bitmap, which should start at want, and returns where it
// ends. The image is opaque red on the left half and transparent on the right.
func checkICOEntry(t *testing.T, ico []byte, i, size, want int) int {
	t.Helper()
	le := binary.LittleEndian
	e := ico[6+16*i:]
	length, offset := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
	mask := (size + 31) / 32 * 4 * size
	if int(e[0]) != size || int(e[1]) != size || le.Uint16(e[6:]) != 32 || offset != want ||
		length != 40+size*size*4+mask {
		t.Errorf("entry %d: % x, want %d px, 32 bpp, at %d", i, e[:16], size, want)
	}
	bmp := ico[offset:]
	if le.Uint32(bmp) != 40 || int(int32(le.Uint32(bmp[4:]))) != size || int(int32(le.Uint32(bmp[8:]))) != 2*size {
		t.Errorf("entry %d's bitmap header % x", i, bmp[:12])
	}
	// Bottom row, first pixel (left, opaque) and last (right, transparent), as BGRA.
	px := bmp[40:]
	if !bytes.Equal(px[:4], []byte{20, 10, 200, 255}) || px[(size-1)*4+3] != 0 {
		t.Errorf("entry %d's pixels: left % x, right alpha %d", i, px[:4], px[(size-1)*4+3])
	}
	return offset + length
}
