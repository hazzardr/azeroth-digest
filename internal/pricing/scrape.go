// Package pricing snapshots WoW: Forever auction house prices from the Battle.net API into SQLite.
package pricing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
)

const (
	kindAuctions    = "auctions"
	kindCommodities = "commodities"
)

// Scraper fetches auction houses and stores per-item price aggregates.
//
// Blizzard republishes each AH roughly hourly and reports when via Last-Modified. Each request carries the
// newest stored Last-Modified as If-Modified-Since, so an unchanged AH costs a 304 with no body instead of a
// multi-megabyte download, and the scraper can run as often as you like.
type Scraper struct {
	Client *blizzard.Client
	DB     *sql.DB
	// Now is the clock for fetched_at; nil means time.Now.
	Now func() time.Time
}

// Result describes what happened to one auction house. Each AH has two kinds of snapshot, auctions and
// commodities, fetched and stored independently.
type Result struct {
	AuctionHouse int
	Stored       int // kinds newly stored
	NotModified  int // kinds unchanged since the stored snapshot (304)
	Listings     int // listings in the kinds that were downloaded
	Items        int // distinct item IDs in the kinds that were downloaded
}

// Scrape stores the given auction houses in a ruleset. If ahIDs is empty, every auction house in the ruleset
// is scraped. It keeps going after a per-house failure and returns the joined errors.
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

// fetched is one downloaded snapshot, aggregated and ready to store.
type fetched struct {
	lastModified time.Time
	listings     int
	stats        []ItemStats
}

func (s *Scraper) scrapeOne(ctx context.Context, rulesetID, ahID int) (Result, error) {
	res := Result{AuctionHouse: ahID}
	items := map[int64]struct{}{}

	kinds := []struct {
		name  string
		fetch func(since time.Time) (fetched, error)
	}{
		{kindAuctions, func(since time.Time) (fetched, error) {
			snap, err := s.Client.Auctions(ctx, rulesetID, ahID, since)
			return fetched{snap.LastModified, len(snap.Auctions), AggregateAuctions(snap.Auctions)}, err
		}},
		{kindCommodities, func(since time.Time) (fetched, error) {
			snap, err := s.Client.Commodities(ctx, rulesetID, ahID, since)
			return fetched{snap.LastModified, len(snap.Commodities), AggregateCommodities(snap.Commodities)}, err
		}},
	}
	for _, kind := range kinds {
		key := db.LatestSnapshotTimeParams{
			Region:         string(s.Client.Region()),
			RulesetID:      int64(rulesetID),
			AuctionHouseID: int64(ahID),
			Kind:           kind.name,
		}
		since, err := db.New(s.DB).LatestSnapshotTime(ctx, key)
		if err != nil && !errors.Is(err, sql.ErrNoRows) { // ErrNoRows: nothing stored yet, fetch unconditionally
			return res, fmt.Errorf("latest %s snapshot: %w", kind.name, err)
		}

		f, err := kind.fetch(since)
		if errors.Is(err, blizzard.ErrNotModified) {
			res.NotModified++
			continue
		}
		if err != nil {
			return res, fmt.Errorf("%s: %w", kind.name, err)
		}
		res.Listings += f.listings
		for _, st := range f.stats {
			items[st.ItemID] = struct{}{}
		}

		stored, err := s.store(ctx, db.InsertSnapshotParams{
			Region:         key.Region,
			RulesetID:      key.RulesetID,
			AuctionHouseID: key.AuctionHouseID,
			Kind:           kind.name,
			LastModified:   s.publishedAt(f.lastModified, kind.name),
			FetchedAt:      s.now(),
			Listings:       int64(f.listings),
		}, f.stats)
		if err != nil {
			return res, fmt.Errorf("store %s: %w", kind.name, err)
		}
		if stored {
			res.Stored++
		}
	}
	res.Items = len(items)
	return res, nil
}

// store writes one snapshot and its item prices in a transaction. It returns false, writing nothing, when the
// publication is already stored. Empty snapshots are stored too, as a record that the AH was empty.
func (s *Scraper) store(ctx context.Context, snap db.InsertSnapshotParams, stats []ItemStats) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	q := db.New(tx)
	snapshotID, err := q.InsertSnapshot(ctx, snap)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // ON CONFLICT DO NOTHING: already have this publication
	}
	if err != nil {
		return false, fmt.Errorf("insert snapshot: %w", err)
	}
	for _, st := range stats {
		if err := q.InsertItemPrice(ctx, db.InsertItemPriceParams{
			SnapshotID:       snapshotID,
			ItemID:           st.ItemID,
			BonusLists:       st.BonusLists,
			MinUnitBuyout:    st.MinUnitBuyout,
			P10UnitBuyout:    st.P10UnitBuyout,
			P25UnitBuyout:    st.P25UnitBuyout,
			MedianUnitBuyout: st.MedianUnitBuyout,
			Quantity:         st.Quantity,
			Auctions:         st.Auctions,
		}); err != nil {
			return false, fmt.Errorf("insert item %d [%s]: %w", st.ItemID, st.BonusLists, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}

func (s *Scraper) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// publishedAt is the snapshot's identity in time. Blizzard has always sent Last-Modified; if it ever doesn't,
// fall back to the fetch time, which stores a new snapshot on every run instead of dropping data.
func (s *Scraper) publishedAt(lastModified time.Time, kind string) time.Time {
	if lastModified.IsZero() {
		slog.Warn("auction response missing Last-Modified, using fetch time", slog.String("kind", kind))
		return s.now()
	}
	return lastModified.UTC()
}
