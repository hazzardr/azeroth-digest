package pricing

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"azeroth-digest/internal/db"
)

const (
	// HourlyRetention is how long hourly snapshots of gear and other non-stackables (auctions) are kept, and
	// CommodityRetention those of materials and consumables (commodities). Older ones are pruned once their day
	// is summarized in item_prices_daily and item_prices_parts, which are kept for good. Auctions are about 55 MB
	// a day for every auction house in a region and only the last two days are read hourly; commodities are about
	// 7 MB a day, and six weeks of them (six of each weekday) leave room to look at the time of day more finely
	// than item_prices_parts does.
	HourlyRetention    = 14 * 24 * time.Hour
	CommodityRetention = 42 * 24 * time.Hour
	// pruneBatch is how many snapshots one prune statement deletes: about an hour's worth.
	pruneBatch = 30
	dayLayout  = time.DateOnly
)

// RollupResult says what RollUp did.
type RollupResult struct {
	Days         int   // UTC days summarized
	PartDays     int   // New York days of commodities summarized by part of day
	GearPartDays int   // New York days of crafted gear summarized by part of day
	Pruned       int64 // hourly snapshots deleted
}

// RollUp summarizes every finished UTC day that hasn't been summarized yet into item_prices_daily, and every
// finished New York day into item_prices_parts (commodities and crafted gear by part of day), then prunes hourly
// snapshots older than their kind's retention (HourlyRetention, CommodityRetention). It's cheap when there's
// nothing to do, so it can run after every scrape; a day is only summarized once it's over, since the scrape
// can't fetch past publications.
func (s *Scraper) RollUp(ctx context.Context) (RollupResult, error) {
	var res RollupResult
	region := string(s.Client.Region())
	now := s.now()
	today := now.Truncate(24 * time.Hour) // UTC midnight

	days, err := db.New(s.DB).ListDaysToRollUp(ctx, db.ListDaysToRollUpParams{Region: region, Before: today})
	if err != nil {
		return res, fmt.Errorf("list days to roll up: %w", err)
	}
	for _, d := range days {
		day, err := time.Parse(dayLayout, d)
		if err != nil {
			return res, fmt.Errorf("stored day %q: %w", d, err)
		}
		if err := s.rollUpDay(ctx, region, day); err != nil {
			return res, fmt.Errorf("roll up %s: %w", d, err)
		}
		res.Days++
	}
	// Before pruning, so every day's hourly rows are summarized by part first.
	if res.PartDays, err = s.rollUpParts(ctx, region, kindCommodities, now); err != nil {
		return res, err
	}
	if res.GearPartDays, err = s.rollUpParts(ctx, region, kindAuctions, now); err != nil {
		return res, err
	}

	for _, k := range []struct {
		kind string
		keep time.Duration
	}{{kindAuctions, HourlyRetention}, {kindCommodities, CommodityRetention}} {
		for {
			n, err := db.New(s.DB).DeleteSnapshotsBefore(ctx, db.DeleteSnapshotsBeforeParams{
				Region: region, Kind: k.kind, Before: now.Add(-k.keep), Batch: pruneBatch,
			})
			if err != nil {
				return res, fmt.Errorf("prune hourly %s snapshots: %w", k.kind, err)
			}
			res.Pruned += n
			if n < pruneBatch {
				break
			}
		}
	}
	return res, nil
}

// dayVariant is one item variant on one auction house and kind, through a day.
type dayVariant struct {
	ah      int64
	kind    string
	item    int64
	bonuses string
}

// dayStats gathers one variant's hourly rows over a stretch of time: a UTC day, or part of a New York day.
type dayStats struct {
	mins, p10s, p25s, medians []int64
	quantity                  int64
	snapshots                 int64
	sold                      int64 // estimated units sold, over the snapshots with an estimate
}

// addSales adds a snapshot's estimated sales to its items' stats, which get finds or creates: an item that sold
// out has sales but no prices.
func addSales(ctx context.Context, q *db.Queries, snapshotID int64, get func(item int64) *dayStats) error {
	sales, err := q.ListSnapshotSales(ctx, snapshotID)
	if err != nil {
		return fmt.Errorf("snapshot %d sales: %w", snapshotID, err)
	}
	for _, sale := range sales {
		get(sale.ItemID).sold += sale.UnitsSold
	}
	return nil
}

func (st *dayStats) add(p db.ListSnapshotPricesRow) {
	st.snapshots++
	st.quantity += p.Quantity
	for _, v := range []struct {
		price sql.NullInt64
		into  *[]int64
	}{{p.MinUnitBuyout, &st.mins}, {p.P10UnitBuyout, &st.p10s}, {p.P25UnitBuyout, &st.p25s},
		{p.MedianUnitBuyout, &st.medians}} {
		if v.price.Valid {
			*v.into = append(*v.into, v.price.Int64)
		}
	}
}

type house struct {
	ah   int64
	kind string
}

// rollUpDay summarizes one UTC day's snapshots one auction house at a time, then marks the day done. Holding a
// whole region's day at once (about 290,000 variants, each with its hourly prices) took over 600 MB, which got
// the process OOM-killed on a 1 GiB VM; one house is a small fraction of that.
//
// Each house is stored in its own transaction. That's safe because every reader of item_prices_daily asks for one
// auction house at a time, so none sees a house half stored, and because UpsertDailyPrice overwrites: a day
// interrupted partway isn't marked done, and the next run redoes it whole.
func (s *Scraper) rollUpDay(ctx context.Context, region string, day time.Time) error {
	q := db.New(s.DB)
	snaps, err := q.ListDaySnapshots(ctx, db.ListDaySnapshotsParams{
		Region: region, FromTime: day, ToTime: day.AddDate(0, 0, 1),
	})
	if err != nil {
		return fmt.Errorf("list snapshots: %w", err)
	}
	dayText := day.Format(dayLayout)
	variants := 0
	// ListDaySnapshots orders by auction house first, so each house's snapshots are one run.
	for start := 0; start < len(snaps); {
		end := start + 1
		for end < len(snaps) && snaps[end].AuctionHouseID == snaps[start].AuctionHouseID {
			end++
		}
		n, err := s.rollUpHouse(ctx, region, dayText, snaps[start:end])
		if err != nil {
			return fmt.Errorf("auction house %d: %w", snaps[start].AuctionHouseID, err)
		}
		variants += n
		start = end
	}
	if err := q.InsertRollup(ctx, db.InsertRollupParams{Region: region, Day: dayText, RolledUpAt: s.now()}); err != nil {
		return fmt.Errorf("mark day rolled up: %w", err)
	}
	slog.InfoContext(ctx, "prices rolled up", slog.String("region", region), slog.String("day", dayText),
		slog.Int("snapshots", len(snaps)), slog.Int("variants", variants))
	return nil
}

// rollUpHouse summarizes one auction house's snapshots of a day (both kinds) into item_prices_daily, in one
// transaction, and returns how many variants it stored.
func (s *Scraper) rollUpHouse(ctx context.Context, region, dayText string, snaps []db.ListDaySnapshotsRow) (
	int, error,
) {
	perHouse, salesHouse, stats, err := readDay(ctx, db.New(s.DB), snaps)
	if err != nil {
		return 0, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	qtx := db.New(tx)
	for _, v := range sortedVariants(stats) {
		st := stats[v]
		h := house{v.ah, v.kind}
		total := perHouse[h]
		if err := qtx.UpsertDailyPrice(ctx, db.UpsertDailyPriceParams{
			Region: region, AuctionHouseID: v.ah, Kind: v.kind, ItemID: v.item, BonusLists: v.bonuses, Day: dayText,
			MinUnitBuyout: median(st.mins), P10UnitBuyout: median(st.p10s), P25UnitBuyout: median(st.p25s),
			MedianUnitBuyout: median(st.medians),
			Quantity:         float64(st.quantity) / float64(total), // absent snapshots count as nothing listed
			Snapshots:        st.snapshots, DaySnapshots: total,
			UnitsSold: st.sold, SalesSnapshots: salesHouse[h],
		}); err != nil {
			return 0, fmt.Errorf("store item %d: %w", v.item, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return len(stats), nil
}

// readDay gathers a day's hourly prices and estimated sales per variant, and counts each auction house's
// snapshots, and those with a sales estimate.
func readDay(ctx context.Context, q *db.Queries, snaps []db.ListDaySnapshotsRow) (
	map[house]int64, map[house]int64, map[dayVariant]*dayStats, error,
) {
	perHouse, salesHouse := map[house]int64{}, map[house]int64{}
	stats := map[dayVariant]*dayStats{}
	get := func(v dayVariant) *dayStats {
		st, ok := stats[v]
		if !ok {
			st = &dayStats{}
			stats[v] = st
		}
		return st
	}
	for _, snap := range snaps {
		h := house{snap.AuctionHouseID, snap.Kind}
		perHouse[h]++
		prices, err := q.ListSnapshotPrices(ctx, snap.ID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("snapshot %d prices: %w", snap.ID, err)
		}
		for _, p := range prices {
			get(dayVariant{snap.AuctionHouseID, snap.Kind, p.ItemID, p.BonusLists}).add(p)
		}
		if snap.SalesEstimated == 0 {
			continue
		}
		salesHouse[h]++
		if err := addSales(ctx, q, snap.ID, func(item int64) *dayStats {
			return get(dayVariant{snap.AuctionHouseID, snap.Kind, item, ""})
		}); err != nil {
			return nil, nil, nil, err
		}
	}
	return perHouse, salesHouse, stats, nil
}

// sortedVariants orders the day's variants so writes go in primary key order.
func sortedVariants(stats map[dayVariant]*dayStats) []dayVariant {
	out := make([]dayVariant, 0, len(stats))
	for v := range stats {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b dayVariant) int {
		return cmp.Or(cmp.Compare(a.ah, b.ah), cmp.Compare(a.item, b.item), cmp.Compare(a.bonuses, b.bonuses),
			cmp.Compare(a.kind, b.kind))
	})
	return out
}

// median is the lower median, or invalid for no values. It sorts values in place.
func median(values []int64) sql.NullInt64 {
	if len(values) == 0 {
		return sql.NullInt64{}
	}
	slices.Sort(values)
	return sql.NullInt64{Int64: values[(len(values)-1)/2], Valid: true}
}
