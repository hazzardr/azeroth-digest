package pricing

import (
	"cmp"
	"slices"
	"time"

	"azeroth-digest/internal/blizzard"
)

// maxSalesGap is how far apart two snapshots of an auction house can be and still be compared: about two
// publications. Past it, a sale estimate would mean little, so the snapshot gets none.
const maxSalesGap = 150 * time.Minute

// unitListing is one listing, as the sweep needs it.
type unitListing struct {
	id, quantity, unitPrice int64
	// mayExpire is true for an auction with too little time left to be sure it's still up at the next
	// publication: one gone then may have expired rather than sold.
	mayExpire bool
}

// itemListings is one auction house's listings of one kind at a publication, each item's cheapest first.
type itemListings struct {
	at     time.Time
	byItem map[int64][]unitListing
}

func newListings(at time.Time) *itemListings {
	return &itemListings{at: at, byItem: map[int64][]unitListing{}}
}

func (l *itemListings) add(item int64, u unitListing) {
	l.byItem[item] = append(l.byItem[item], u)
}

// sorted orders each item's listings cheapest first.
func (l *itemListings) sorted() *itemListings {
	for _, ls := range l.byItem {
		slices.SortFunc(ls, func(a, b unitListing) int {
			return cmp.Or(cmp.Compare(a.unitPrice, b.unitPrice), cmp.Compare(a.id, b.id))
		})
	}
	return l
}

func listCommodities(at time.Time, commodities []blizzard.Commodity) *itemListings {
	l := newListings(at)
	for _, c := range commodities {
		l.add(int64(c.Item.ID), unitListing{id: c.ID, quantity: int64(c.Quantity), unitPrice: c.UnitPrice})
	}
	return l.sorted()
}

// listGear keeps the auctions the gear sweep follows: crafted gear's (the plain variant of items a recipe makes,
// what the digest prices crafts by) with a buyout. Bid-only auctions aren't bought outright, so they're left out.
// An auction with a short or medium time left (under 30 minutes, or 2 hours) may expire before the next
// publication.
func listGear(at time.Time, auctions []blizzard.Auction, crafted map[int64]bool) *itemListings {
	l := newListings(at)
	for _, a := range auctions {
		item := int64(a.Item.ID)
		if !crafted[item] || len(a.Item.BonusLists) > 0 || a.Buyout <= 0 {
			continue
		}
		q := int64(max(a.Quantity, 1))
		l.add(item, unitListing{
			id: a.ID, quantity: q, unitPrice: a.Buyout / q, mayExpire: a.TimeLeft == "SHORT" || a.TimeLeft == "MEDIUM",
		})
	}
	return l.sorted()
}

// unitsSold estimates each item's units sold between two snapshots. A buyer always takes the cheapest units
// first, so for each item it counts the run of prev's cheapest listings gone from cur, plus the units taken off
// the listing that ends the run (a partial buy of a commodity: listings never grow or change price). Listings
// gone above the run were cancelled (sellers pull ones that were undercut) or expired, so they don't count, and
// gone auctions that may have expired are skipped: neither counted nor ending the run. Units posted and bought
// between the snapshots aren't seen, which makes it a lower bound.
func unitsSold(prev, cur *itemListings) map[int64]int64 {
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
			if !listed && l.mayExpire {
				continue
			}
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

// houseKey is one kind of listing on one auction house in one ruleset.
type houseKey struct {
	ruleset, ah int
	kind        string
}

// compare keeps an auction house's newest listings of a kind and estimates what sold since the ones it kept
// before. false means there's no estimate: no earlier listings (the first scrape since starting), or ones too
// far apart (maxSalesGap) or out of order.
func (s *Scraper) compare(ruleset, ah int, kind string, cur *itemListings) (map[int64]int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listed == nil {
		s.listed = map[houseKey]*itemListings{}
	}
	key := houseKey{ruleset, ah, kind}
	prev := s.listed[key]
	s.listed[key] = cur
	if prev == nil || !cur.at.After(prev.at) || cur.at.Sub(prev.at) > maxSalesGap {
		return nil, false
	}
	return unitsSold(prev, cur), true
}
