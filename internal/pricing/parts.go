package pricing

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	_ "time/tzdata" // embed the zone database: parts follow New York's daylight saving

	"azeroth-digest/internal/db"
)

// Part is a quarter of a New York day, the unit item_prices_parts summarizes commodity and crafted gear prices
// by.
type Part int

const (
	Night     Part = iota // 00:00-06:00 New York
	Morning               // 06:00-12:00
	Afternoon             // 12:00-18:00
	Evening               // 18:00-24:00
)

// PartLocation is where parts' wall-clock hours hold, through daylight saving: the digest's time zone, and
// prime time for the auction houses it follows.
var PartLocation = mustLoad("America/New_York")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("load %s: %v", name, err)) // embedded by time/tzdata, so this can't fail at runtime
	}
	return loc
}

// PartOf is the New York day (its midnight) and the part of it a time falls in.
func PartOf(t time.Time) (time.Time, Part) {
	l := t.In(PartLocation)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, PartLocation), Part(l.Hour() / 6)
}

// PartStart is when a part of a New York day (as PartOf gives it) starts: its wall-clock hour, which on a
// daylight saving day isn't day plus a multiple of 6 hours.
func PartStart(day time.Time, part Part) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), int(part)*6, 0, 0, 0, PartLocation)
}

// rollUpParts summarizes every finished New York day of a kind (commodities, or auctions for crafted gear) after
// the last one summarized into item_prices_parts, starting from the oldest snapshot of the kind still stored.
// RollUp runs it before pruning, so no day's hourly rows go before its parts are summarized. It returns how many
// days it summarized.
func (s *Scraper) rollUpParts(ctx context.Context, region, kind string, now time.Time) (int, error) {
	q := db.New(s.DB)
	last, err := q.LatestPartRollup(ctx, db.LatestPartRollupParams{Region: region, Kind: kind})
	if err != nil {
		return 0, fmt.Errorf("last part rollup: %w", err)
	}
	var day time.Time
	if last != "" {
		d, err := time.ParseInLocation(dayLayout, last, PartLocation)
		if err != nil {
			return 0, fmt.Errorf("stored part day %q: %w", last, err)
		}
		day = d.AddDate(0, 0, 1)
	} else {
		first, err := q.FirstSnapshot(ctx, db.FirstSnapshotParams{Region: region, Kind: kind})
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		if err != nil {
			return 0, fmt.Errorf("first %s snapshot: %w", kind, err)
		}
		day, _ = PartOf(first)
	}
	n := 0
	// AddDate on New York midnight keeps whole days through daylight saving (23- and 25-hour days).
	for ; !day.AddDate(0, 0, 1).After(now); day = day.AddDate(0, 0, 1) {
		if err := s.rollUpPartDay(ctx, region, kind, day); err != nil {
			return n, fmt.Errorf("roll up %s parts of %s: %w", kind, day.Format(dayLayout), err)
		}
		n++
	}
	return n, nil
}

// partVariant is one commodity or crafted gear item on one auction house through one part of a day.
type partVariant struct {
	ah   int64
	item int64
	part Part
}

type housePart struct {
	ah   int64
	part Part
}

// rollUpPartDay summarizes one New York day's snapshots of a kind by part, in a single transaction, and marks
// the day done for the kind. Of auctions, only crafted gear is summarized (the plain variant of items a recipe
// makes): what plans and /timing read, and a sliver of the rest. A day with no snapshots (an outage) is marked
// done with no rows.
func (s *Scraper) rollUpPartDay(ctx context.Context, region, kind string, day time.Time) error {
	q := db.New(s.DB)
	snaps, err := q.ListKindSnapshots(ctx, db.ListKindSnapshotsParams{
		Region: region, Kind: kind, FromTime: day.UTC(), ToTime: day.AddDate(0, 0, 1).UTC(),
	})
	if err != nil {
		return fmt.Errorf("list snapshots: %w", err)
	}
	perPart, salesPart := map[housePart]int64{}, map[housePart]int64{}
	stats := map[partVariant]*dayStats{}
	get := func(v partVariant) *dayStats {
		st, ok := stats[v]
		if !ok {
			st = &dayStats{}
			stats[v] = st
		}
		return st
	}
	for _, snap := range snaps {
		_, part := PartOf(snap.LastModified)
		hp := housePart{snap.AuctionHouseID, part}
		perPart[hp]++
		prices, err := partPrices(ctx, q, kind, snap.ID)
		if err != nil {
			return err
		}
		for _, p := range prices {
			get(partVariant{snap.AuctionHouseID, p.ItemID, part}).add(p)
		}
		if snap.SalesEstimated == 0 {
			continue
		}
		salesPart[hp]++
		if err := addSales(ctx, q, snap.ID, func(item int64) *dayStats {
			return get(partVariant{snap.AuctionHouseID, item, part})
		}); err != nil {
			return err
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	qtx := db.New(tx)
	dayText := day.Format(dayLayout)
	for _, v := range sortedPartVariants(stats) {
		st := stats[v]
		hp := housePart{v.ah, v.part}
		total := perPart[hp]
		if err := qtx.UpsertPartPrice(ctx, db.UpsertPartPriceParams{
			Region: region, AuctionHouseID: v.ah, ItemID: v.item, Day: dayText, Part: int64(v.part),
			MinUnitBuyout: median(st.mins), P10UnitBuyout: median(st.p10s), P25UnitBuyout: median(st.p25s),
			MedianUnitBuyout: median(st.medians),
			Quantity:         float64(st.quantity) / float64(total), // absent snapshots count as nothing listed
			Snapshots:        st.snapshots, PartSnapshots: total,
			UnitsSold: st.sold, SalesSnapshots: salesPart[hp],
		}); err != nil {
			return fmt.Errorf("store item %d: %w", v.item, err)
		}
	}
	if err := qtx.InsertPartRollup(ctx, db.InsertPartRollupParams{
		Region: region, Kind: kind, Day: dayText, RolledUpAt: s.now(),
	}); err != nil {
		return fmt.Errorf("mark day rolled up: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	slog.InfoContext(ctx, "prices rolled up by part of day", slog.String("region", region),
		slog.String("kind", kind), slog.String("day", dayText), slog.Int("snapshots", len(snaps)),
		slog.Int("rows", len(stats)))
	return nil
}

// partPrices is a snapshot's prices to summarize by part: every commodity's, or crafted gear's of auctions.
func partPrices(ctx context.Context, q *db.Queries, kind string, snapshotID int64) ([]db.ListSnapshotPricesRow, error) {
	if kind == kindCommodities {
		prices, err := q.ListSnapshotPrices(ctx, snapshotID)
		if err != nil {
			return nil, fmt.Errorf("snapshot %d prices: %w", snapshotID, err)
		}
		return prices, nil
	}
	rows, err := q.ListSnapshotCraftedPrices(ctx, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("snapshot %d crafted gear prices: %w", snapshotID, err)
	}
	prices := make([]db.ListSnapshotPricesRow, len(rows))
	for i, r := range rows {
		prices[i] = db.ListSnapshotPricesRow(r)
	}
	return prices, nil
}

// sortedPartVariants orders the rows so writes go in primary key order.
func sortedPartVariants(stats map[partVariant]*dayStats) []partVariant {
	out := make([]partVariant, 0, len(stats))
	for v := range stats {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b partVariant) int {
		return cmp.Or(cmp.Compare(a.ah, b.ah), cmp.Compare(a.item, b.item), cmp.Compare(a.part, b.part))
	})
	return out
}
