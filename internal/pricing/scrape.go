// Package pricing snapshots WoW: Forever auction house data from the Battle.net API.
package pricing

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"azeroth-digest/internal/blizzard"
)

// Scraper writes auction house snapshots to disk.
//
// Layout: {OutDir}/{region}/ruleset-{id}/ah-{id}/{last-modified}-{auctions|commodities}.json
// The API refreshes roughly hourly and reports when via Last-Modified, so a snapshot that is already on
// disk is skipped instead of rewritten.
type Scraper struct {
	Client *blizzard.Client
	OutDir string
}

// Result describes what happened to one auction house.
type Result struct {
	AuctionHouse int
	Files        []string // newly written files
	Skipped      bool     // snapshot already on disk
	Empty        bool     // auction house has no listings
}

// Scrape snapshots the given auction houses in a ruleset. If ahIDs is empty, every auction house in the
// ruleset is scraped. It keeps going after a per-house failure and returns the joined errors.
func (s *Scraper) Scrape(ctx context.Context, rulesetID int, ahIDs []int) ([]Result, error) {
	if len(ahIDs) == 0 {
		houses, err := s.Client.AuctionHouses(ctx, rulesetID)
		if err != nil {
			return nil, fmt.Errorf("list auction houses for ruleset %d: %w", rulesetID, err)
		}
		for _, h := range houses {
			ahIDs = append(ahIDs, h.ID)
		}
	}

	var (
		results []Result
		errs    []error
	)
	for _, ahID := range ahIDs {
		res, err := s.scrapeOne(ctx, rulesetID, ahID)
		if err != nil {
			errs = append(errs, fmt.Errorf("ruleset %d ah %d: %w", rulesetID, ahID, err))
			continue
		}
		results = append(results, res)
	}
	return results, errors.Join(errs...)
}

func (s *Scraper) scrapeOne(ctx context.Context, rulesetID, ahID int) (Result, error) {
	res := Result{AuctionHouse: ahID}

	auctions, err := s.Client.Auctions(ctx, rulesetID, ahID)
	if err != nil {
		return res, fmt.Errorf("auctions: %w", err)
	}
	commodities, err := s.Client.Commodities(ctx, rulesetID, ahID)
	if err != nil {
		return res, fmt.Errorf("commodities: %w", err)
	}
	if len(auctions.Auctions) == 0 && len(commodities.Commodities) == 0 {
		res.Empty = true
		return res, nil
	}

	dir := filepath.Join(s.OutDir, string(s.Client.Region()),
		fmt.Sprintf("ruleset-%d", rulesetID), fmt.Sprintf("ah-%d", ahID))
	for _, snap := range []struct {
		kind string
		at   time.Time
		data any
	}{
		{"auctions", auctions.LastModified, auctions},
		{"commodities", commodities.LastModified, commodities},
	} {
		path := filepath.Join(dir, snapshotName(snap.at, snap.kind))
		wrote, err := writeIfAbsent(path, snap.data)
		if err != nil {
			return res, err
		}
		if wrote {
			res.Files = append(res.Files, path)
		}
	}
	res.Skipped = len(res.Files) == 0
	return res, nil
}

func snapshotName(lastModified time.Time, kind string) string {
	if lastModified.IsZero() {
		// No Last-Modified header: fall back to fetch time so we never overwrite.
		slog.Warn("auction response missing Last-Modified, using fetch time", slog.String("kind", kind))
		lastModified = time.Now()
	}
	return lastModified.UTC().Format("20060102T150405Z") + "-" + kind + ".json"
}

// writeIfAbsent writes v as JSON to path unless the file exists. It writes to a temp file and renames, so a
// crash never leaves a partial snapshot behind.
func writeIfAbsent(path string, v any) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return false, fmt.Errorf("create dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*")
	if err != nil {
		return false, fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op once renamed

	if err := json.MarshalWrite(tmp, v); err != nil {
		tmp.Close()
		return false, fmt.Errorf("encode %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return false, fmt.Errorf("close %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, fmt.Errorf("rename to %s: %w", path, err)
	}
	return true, nil
}
