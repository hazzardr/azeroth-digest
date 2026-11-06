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
// Blizzard republishes each AH roughly hourly and reports when via Last-Modified. A publication that is
// already stored is skipped, so the scraper can run as often as you like.
type Scraper struct {
	Client *blizzard.Client
	DB     *sql.DB
	// Now is the clock for fetched_at; nil means time.Now.
	Now func() time.Time
}

// Result describes what happened to one auction house.
type Result struct {
	AuctionHouse int
	Listings     int // auctions + commodities in this publication
	Items        int // distinct items across both kinds
	Stored       int // snapshots newly stored: 0 (unchanged), 1 or 2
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
	res.Listings = len(auctions.Auctions) + len(commodities.Commodities)

	auctionStats := AggregateAuctions(auctions.Auctions)
	commodityStats := AggregateCommodities(commodities.Commodities)
	res.Items = countDistinct(auctionStats, commodityStats)

	for _, snap := range []struct {
		kind     string
		at       time.Time
		listings int
		stats    []ItemStats
	}{
		{kindAuctions, auctions.LastModified, len(auctions.Auctions), auctionStats},
		{kindCommodities, commodities.LastModified, len(commodities.Commodities), commodityStats},
	} {
		stored, err := s.store(ctx, db.InsertSnapshotParams{
			Region:         string(s.Client.Region()),
			RulesetID:      int64(rulesetID),
			AuctionHouseID: int64(ahID),
			Kind:           snap.kind,
			LastModified:   s.publishedAt(snap.at, snap.kind),
			FetchedAt:      s.now(),
			Listings:       int64(snap.listings),
		}, snap.stats)
		if err != nil {
			return res, fmt.Errorf("store %s: %w", snap.kind, err)
		}
		if stored {
			res.Stored++
		}
	}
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
			MinUnitBuyout:    st.MinUnitBuyout,
			MedianUnitBuyout: st.MedianUnitBuyout,
			Quantity:         st.Quantity,
			Auctions:         st.Auctions,
		}); err != nil {
			return false, fmt.Errorf("insert item %d: %w", st.ItemID, err)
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

func countDistinct(lists ...[]ItemStats) int {
	seen := map[int64]struct{}{}
	for _, l := range lists {
		for _, st := range l {
			seen[st.ItemID] = struct{}{}
		}
	}
	return len(seen)
}
