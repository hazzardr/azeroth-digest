package addon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DataAddon is the folder, inside the game's AddOns folder, that holds the data file. It ships with the addon (its
// TOC never changes); a sync only replaces DataFile in it.
const (
	DataAddon = "AzerothDigest_Data"
	DataFile  = "Data.lua"
	etagFile  = ".etag"
	// maxDataSize stops a sync from writing whatever a misconfigured URL answers.
	maxDataSize = 64 << 20
)

// dataHeader is how a data file starts (trends.ExportLua), so an HTML error page never lands in the game.
var dataHeader = []byte("-- Azeroth Digest price history.")

// Syncer downloads the data file into an AddOns folder.
type Syncer struct {
	// URL is the bot's public URL; the file is at URL + DataPath.
	URL   string
	Token string
	// AddOns is the game's AddOns folder, e.g. C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns.
	AddOns string
	Client *http.Client
}

// Result says what a sync did.
type Result struct {
	Changed bool // the file was replaced; the game reads it at the next login or /reload
	Bytes   int
}

// Sync downloads the data file if it changed since the last sync, and writes it in place of the old one.
func (s *Syncer) Sync(ctx context.Context) (Result, error) {
	dir := filepath.Join(s.AddOns, DataAddon)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return Result{}, fmt.Errorf("no %s folder in %s: install the addon first", DataAddon, s.AddOns)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.URL, "/")+DataPath, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("User-Agent", "azeroth-digest-addon-sync")
	if etag, err := os.ReadFile(filepath.Join(dir, etagFile)); err == nil {
		if _, err := os.Stat(filepath.Join(dir, DataFile)); err == nil {
			req.Header.Set("If-None-Match", strings.TrimSpace(string(etag)))
		}
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return Result{}, nil
	case http.StatusUnauthorized:
		return Result{}, errors.New("the bot refused the token (401): check AZDG_ADDON_TOKEN")
	case http.StatusServiceUnavailable:
		return Result{}, errors.New("the bot has no data yet (503): it builds it after each hourly scrape")
	default:
		return Result{}, fmt.Errorf("download: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDataSize+1))
	if err != nil {
		return Result{}, fmt.Errorf("download: %w", err)
	}
	if len(body) > maxDataSize {
		return Result{}, fmt.Errorf("download: over %d MB, not an addon data file", maxDataSize>>20)
	}
	if !bytes.HasPrefix(body, dataHeader) {
		return Result{}, errors.New("download: the answer isn't an addon data file; check AZDG_ADDON_URL")
	}
	if err := writeFile(filepath.Join(dir, DataFile), body); err != nil {
		return Result{}, err
	}
	if etag := resp.Header.Get("ETag"); etag != "" {
		_ = writeFile(filepath.Join(dir, etagFile), []byte(etag+"\n")) // without it the next sync downloads again
	}
	return Result{Changed: true, Bytes: len(body)}, nil
}

// writeFile replaces path with data through a temporary file beside it, so the game never reads half a file.
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer os.Remove(tmp.Name()) // gone already after the rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
