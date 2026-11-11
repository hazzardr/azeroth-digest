package pricing

import (
	"cmp"
	"database/sql"
	"slices"
	"strconv"
	"strings"

	"azeroth-digest/internal/blizzard"
)

// ItemStats is one item variant's aggregate over a snapshot's listings. Prices are copper per unit.
type ItemStats struct {
	ItemID int64
	// Variant: bonus IDs sorted ascending and joined with ':'; "" for none (and for every commodity).
	// Random-suffix gear differs only here.
	BonusLists string
	// Lowest unit buyout. Invalid when every listing of the item is bid-only.
	MinUnitBuyout sql.NullInt64
	// Unit buyouts of the 10th and 25th percentile units listed (weighted by quantity): about what buying a
	// normal amount costs, unlike the cheapest unit, which one stray listing or a sell-out moves. Invalid as above.
	P10UnitBuyout, P25UnitBuyout sql.NullInt64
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

// variant identifies an item variant: item ID plus its normalized bonus list.
type variant struct {
	itemID     int64
	bonusLists string
}

// AggregateAuctions summarizes non-commodity listings by item variant. A listing's unit price is
// buyout / quantity, rounded down; bid-only listings count toward Quantity and Auctions only.
func AggregateAuctions(auctions []blizzard.Auction) []ItemStats {
	acc := map[variant]*accumulator{}
	for _, a := range auctions {
		q := int64(max(a.Quantity, 1))
		get(acc, variant{int64(a.Item.ID), bonusKey(a.Item.BonusLists)}).add(q, a.Buyout/q, a.Buyout > 0)
	}
	return finish(acc)
}

// AggregateCommodities summarizes commodity listings by item. Commodities have no variants.
func AggregateCommodities(commodities []blizzard.Commodity) []ItemStats {
	acc := map[variant]*accumulator{}
	for _, c := range commodities {
		get(acc, variant{itemID: int64(c.Item.ID)}).add(int64(c.Quantity), c.UnitPrice, true)
	}
	return finish(acc)
}

// bonusKey normalizes bonus IDs to the stored form: sorted ascending, ':'-joined, "" for none. The API already
// sends them sorted, but the key mustn't depend on that.
func bonusKey(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	sorted := slices.Sorted(slices.Values(ids))
	parts := make([]string, len(sorted))
	for i, id := range sorted {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ":")
}

func get(acc map[variant]*accumulator, v variant) *accumulator {
	a, ok := acc[v]
	if !ok {
		a = &accumulator{}
		acc[v] = a
	}
	return a
}

// finish computes per-variant prices, sorted by item ID then variant for deterministic output.
func finish(acc map[variant]*accumulator) []ItemStats {
	out := make([]ItemStats, 0, len(acc))
	for v, a := range acc {
		s := ItemStats{ItemID: v.itemID, BonusLists: v.bonusLists, Quantity: a.quantity, Auctions: a.auctions}
		if len(a.priced) > 0 {
			slices.SortFunc(a.priced, func(x, y pricedUnits) int { return cmp.Compare(x.unitPrice, y.unitPrice) })
			s.MinUnitBuyout = sql.NullInt64{Int64: a.priced[0].unitPrice, Valid: true}
			s.P10UnitBuyout = sql.NullInt64{Int64: weightedPercentile(a.priced, 10), Valid: true}
			s.P25UnitBuyout = sql.NullInt64{Int64: weightedPercentile(a.priced, 25), Valid: true}
			s.MedianUnitBuyout = sql.NullInt64{Int64: weightedPercentile(a.priced, 50), Valid: true}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(x, y ItemStats) int {
		return cmp.Or(cmp.Compare(x.ItemID, y.ItemID), cmp.Compare(x.BonusLists, y.BonusLists))
	})
	return out
}

// weightedPercentile returns the unit price of the unit at the pct-th percentile by quantity: the unit at
// 1-based rank ceil(total × pct / 100), at least 1. At 50 that's the lower median. sorted must be ordered by
// unitPrice and non-empty.
func weightedPercentile(sorted []pricedUnits, pct int64) int64 {
	var total int64
	for _, p := range sorted {
		total += p.quantity
	}
	target := max((total*pct+99)/100, 1)
	var seen int64
	for _, p := range sorted {
		seen += p.quantity
		if seen >= target {
			return p.unitPrice
		}
	}
	return sorted[len(sorted)-1].unitPrice
}
