package pricing

import (
	"cmp"
	"database/sql"
	"slices"

	"azeroth-digest/internal/blizzard"
)

// ItemStats is one item's aggregate over a snapshot's listings. Prices are copper per unit.
type ItemStats struct {
	ItemID int64
	// Lowest unit buyout. Invalid when every listing of the item is bid-only.
	MinUnitBuyout sql.NullInt64
	// Unit buyout of the median unit listed (weighted by quantity, lower median). Invalid as above.
	MedianUnitBuyout sql.NullInt64
	// Units listed, including bid-only listings.
	Quantity int64
	// Listings, including bid-only listings.
	Auctions int64
}

// pricedUnits is a run of identical-priced units from one listing.
type pricedUnits struct {
	unitPrice int64
	quantity  int64
}

type accumulator struct {
	quantity, auctions int64
	priced             []pricedUnits
}

func (a *accumulator) add(quantity, unitPrice int64, hasPrice bool) {
	a.auctions++
	a.quantity += quantity
	if hasPrice {
		a.priced = append(a.priced, pricedUnits{unitPrice: unitPrice, quantity: quantity})
	}
}

// AggregateAuctions summarizes non-commodity listings by item. A listing's unit price is buyout / quantity,
// rounded down; bid-only listings count toward Quantity and Auctions only.
func AggregateAuctions(auctions []blizzard.Auction) []ItemStats {
	acc := map[int64]*accumulator{}
	for _, a := range auctions {
		q := int64(max(a.Quantity, 1))
		get(acc, int64(a.Item.ID)).add(q, a.Buyout/q, a.Buyout > 0)
	}
	return finish(acc)
}

// AggregateCommodities summarizes commodity listings by item.
func AggregateCommodities(commodities []blizzard.Commodity) []ItemStats {
	acc := map[int64]*accumulator{}
	for _, c := range commodities {
		get(acc, int64(c.Item.ID)).add(int64(c.Quantity), c.UnitPrice, true)
	}
	return finish(acc)
}

func get(acc map[int64]*accumulator, itemID int64) *accumulator {
	a, ok := acc[itemID]
	if !ok {
		a = &accumulator{}
		acc[itemID] = a
	}
	return a
}

// finish computes per-item prices, sorted by item ID for deterministic output.
func finish(acc map[int64]*accumulator) []ItemStats {
	out := make([]ItemStats, 0, len(acc))
	for itemID, a := range acc {
		s := ItemStats{ItemID: itemID, Quantity: a.quantity, Auctions: a.auctions}
		if len(a.priced) > 0 {
			slices.SortFunc(a.priced, func(x, y pricedUnits) int { return cmp.Compare(x.unitPrice, y.unitPrice) })
			s.MinUnitBuyout = sql.NullInt64{Int64: a.priced[0].unitPrice, Valid: true}
			s.MedianUnitBuyout = sql.NullInt64{Int64: weightedMedian(a.priced), Valid: true}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(x, y ItemStats) int { return cmp.Compare(x.ItemID, y.ItemID) })
	return out
}

// weightedMedian returns the unit price of the lower-median unit. sorted must be ordered by unitPrice and
// non-empty.
func weightedMedian(sorted []pricedUnits) int64 {
	var total int64
	for _, p := range sorted {
		total += p.quantity
	}
	target := (total + 1) / 2 // 1-based rank of the lower median unit
	var seen int64
	for _, p := range sorted {
		seen += p.quantity
		if seen >= target {
			return p.unitPrice
		}
	}
	return sorted[len(sorted)-1].unitPrice
}
