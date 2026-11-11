package pricing

import (
	"cmp"
	"slices"
	"time"

	"azeroth-digest/internal/blizzard"
)

// maxSalesGap is how far apart two commodity snapshots of an auction house can be and still be compared: about
// two publications. Past it, a sale estimate would mean little, so the snapshot gets none.
const maxSalesGap = 150 * time.Minute

// unitListing is one commodity listing, as the sweep needs it.
type unitListing struct {
	id, quantity, unitPrice int64
}

// commodityListings is one auction house's commodity listings at a publication, each item's cheapest first.
type commodityListings struct {
	at     time.Time
	byItem map[int64][]unitListing
}

func listCommodities(at time.Time, commodities []blizzard.Commodity) *commodityListings {
	l := &commodityListings{at: at, byItem: map[int64][]unitListing{}}
	for _, c := range commodities {
		item := int64(c.Item.ID)
		l.byItem[item] = append(l.byItem[item], unitListing{c.ID, int64(c.Quantity), c.UnitPrice})
	}
	for _, ls := range l.byItem {
		slices.SortFunc(ls, func(a, b unitListing) int {
			return cmp.Or(cmp.Compare(a.unitPrice, b.unitPrice), cmp.Compare(a.id, b.id))
		})
	}
	return l
}

// unitsSold estimates each item's units sold between two snapshots. A buyer always takes the cheapest units
// first, so for each item it counts the run of prev's cheapest listings gone from cur, plus the units taken off
// the listing that ends the run (a partial buy: listings never grow or change price). Listings gone above the
// run were cancelled (sellers pull ones that were undercut) or expired, so they don't count. Units posted and
// bought between the snapshots aren't seen, which makes it a lower bound.
func unitsSold(prev, cur *commodityListings) map[int64]int64 {
	quantity := map[int64]int64{}
	for _, ls := range cur.byItem {
		for _, l := range ls {
			quantity[l.id] = l.quantity
		}
	}
	sold := map[int64]int64{}
	for item, ls := range prev.byItem {
		var n int64
		for _, l := range ls {
			q, listed := quantity[l.id]
			if !listed {
				n += l.quantity
				continue
			}
			if q < l.quantity {
				n += l.quantity - q
			}
			break
		}
		if n > 0 {
			sold[item] = n
		}
	}
	return sold
}

// houseKey is one auction house in one ruleset.
type houseKey struct {
	ruleset, ah int
}

// compareCommodities keeps an auction house's newest commodity listings, published at at, and estimates what
// sold since the ones it kept before. false means there's no estimate: no earlier listings (the first scrape
// since starting), or ones too far apart (maxSalesGap) or out of order.
func (s *Scraper) compareCommodities(ruleset, ah int, at time.Time, commodities []blizzard.Commodity) (
	map[int64]int64, bool,
) {
	cur := listCommodities(at, commodities)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listed == nil {
		s.listed = map[houseKey]*commodityListings{}
	}
	key := houseKey{ruleset, ah}
	prev := s.listed[key]
	s.listed[key] = cur
	if prev == nil || !cur.at.After(prev.at) || cur.at.Sub(prev.at) > maxSalesGap {
		return nil, false
	}
	return unitsSold(prev, cur), true
}
