// Package pricing snapshots WoW: Forever auction house prices from the Battle.net API into SQLite.
package pricing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/metrics"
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

	mu sync.Mutex
	// listed is each auction house's latest commodity and crafted gear listings, to estimate sales from the next
	// snapshot.
	listed map[houseKey]*itemListings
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
	// sales is units sold per item since the previous snapshot, when there's an estimate (salesOK): of every
	// commodity, or of crafted gear.
	sales   map[int64]int64
	salesOK bool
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
			f := fetched{lastModified: snap.LastModified, listings: len(snap.Auctions),
				stats: AggregateAuctions(snap.Auctions)}
			if err != nil {
				return f, err
			}
			// The sales estimate is an extra: without the crafted items, the prices are still stored.
			crafted, err := s.craftedItems(ctx)
			if err != nil {
				slog.WarnContext(ctx, "no gear sales estimate", slog.Int("ah", ahID), slog.Any("err", err))
				return f, nil
			}
			f.sales, f.salesOK = s.compare(rulesetID, ahID, kindAuctions,
				listGear(s.publishedAt(snap.LastModified, kindAuctions), snap.Auctions, crafted))
			return f, nil
		}},
		{kindCommodities, func(since time.Time) (fetched, error) {
			snap, err := s.Client.Commodities(ctx, rulesetID, ahID, since)
			f := fetched{lastModified: snap.LastModified, listings: len(snap.Commodities),
				stats: AggregateCommodities(snap.Commodities)}
			if err == nil {
				f.sales, f.salesOK = s.compare(rulesetID, ahID, kindCommodities,
					listCommodities(s.publishedAt(snap.LastModified, kindCommodities), snap.Commodities))
			}
			return f, err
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
			SalesEstimated: boolInt(f.salesOK),
		}, f.stats, f.sales)
		if err != nil {
			return res, fmt.Errorf("store %s: %w", kind.name, err)
		}
		if stored {
			res.Stored++
			countSales(kind.name, f)
		}
	}
	res.Items = len(items)
	return res, nil
}

// store writes one snapshot, its item prices and its estimated sales in a transaction. It returns false, writing
// nothing, when the publication is already stored. Empty snapshots are stored too, as a record that the AH was
// empty.
func (s *Scraper) store(ctx context.Context, snap db.InsertSnapshotParams, stats []ItemStats, sales map[int64]int64,
) (bool, error) {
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
	for _, item := range slices.Sorted(maps.Keys(sales)) {
		if err := q.InsertItemSale(ctx, db.InsertItemSaleParams{
			SnapshotID: snapshotID, ItemID: item, UnitsSold: sales[item],
		}); err != nil {
			return false, fmt.Errorf("insert sales of item %d: %w", item, err)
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

// craftedItems is every item a recipe makes, the gear the sales sweep follows.
func (s *Scraper) craftedItems(ctx context.Context) (map[int64]bool, error) {
	ids, err := db.New(s.DB).ListCraftedItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list crafted items: %w", err)
	}
	crafted := make(map[int64]bool, len(ids))
	for _, id := range ids {
		crafted[id] = true
	}
	return crafted, nil
}

// countSales updates the sales metrics for a stored snapshot.
func countSales(kind string, f fetched) {
	snapshots, sold := metrics.CommoditySnapshots, metrics.UnitsSold
	if kind == kindAuctions {
		snapshots, sold = metrics.GearSnapshots, metrics.GearSold
	}
	if !f.salesOK {
		snapshots.WithLabelValues(metrics.SalesNone).Inc()
		return
	}
	snapshots.WithLabelValues(metrics.SalesEstimated).Inc()
	var units int64
	for _, n := range f.sales {
		units += n
	}
	sold.Add(float64(units))
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
