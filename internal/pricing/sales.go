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

// Expiry. A listing gone from one publication to the next sold, was cancelled, or expired. The API gives only a
// bucket of time left, so each listing keeps the earliest it can expire (lastsUntil): its bucket's least time
// left, raised by what earlier publications said. Classic's shortest posting is 2 hours (2, 8 or 24), so a
// listing new since the publication before was posted after it and lasts until at least then + minPosting. In
// practice that means a 2-hour post, which shows MEDIUM from the start, still counts as sold when it goes in its
// first hour, and so does one that showed LONG the hour before; only one that's been MEDIUM since the
// publication before (or SHORT) may have expired.
const minPosting = 2 * time.Hour

// expirySlack is how far past its earliest expiry a listing can be gone and still count as sold: publications
// drift by seconds to minutes from the hour, and the bucket edges are the API's rounding, so a listing that
// showed LONG an hour before the one before would otherwise miss by seconds.
const expirySlack = 10 * time.Minute

// timeLeftAtLeast is the least time left in each of the API's buckets; an unknown bucket counts as none.
var timeLeftAtLeast = map[string]time.Duration{
	"SHORT": 0, "MEDIUM": 30 * time.Minute, "LONG": 2 * time.Hour, "VERY_LONG": 12 * time.Hour,
}

// unitListing is one listing, as the sweep needs it.
type unitListing struct {
	id, quantity, unitPrice int64
	// lastsUntil is the earliest the listing can expire (see minPosting).
	lastsUntil time.Time
}

// itemListings is one auction house's listings of one kind at a publication, each item's cheapest first.
type itemListings struct {
	at     time.Time
	byItem map[int64][]unitListing
	// reposts says to look for cancel-and-reposts: a gone listing with a new one of the same size at or below
	// its price was most likely undercut, pulled and posted again, not sold. Commodities only: gear is one per
	// auction, so the same size says nothing.
	reposts bool
}

func newListings(at time.Time) *itemListings {
	return &itemListings{at: at, byItem: map[int64][]unitListing{}}
}

// lasts is when a listing with this bucket of time left at the publication can expire, at the earliest.
func (l *itemListings) lasts(timeLeft string) time.Time {
	return l.at.Add(timeLeftAtLeast[timeLeft])
}

// boundExpiry raises each listing's lastsUntil with the publication before: what it said of a listing still
// there, or, for one new since, that it was posted after it. A listing of an item prev doesn't follow (gear
// whose recipe became known since) is taken as new too.
func (l *itemListings) boundExpiry(prev *itemListings) {
	seen := map[int64]time.Time{}
	for _, ls := range prev.byItem {
		for _, p := range ls {
			seen[p.id] = p.lastsUntil
		}
	}
	posted := prev.at.Add(minPosting)
	for _, ls := range l.byItem {
		for i := range ls {
			bound, ok := seen[ls[i].id]
			if !ok {
				bound = posted
			}
			if bound.After(ls[i].lastsUntil) {
				ls[i].lastsUntil = bound
			}
		}
	}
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
	l.reposts = true
	for _, c := range commodities {
		l.add(int64(c.Item.ID), unitListing{
			id: c.ID, quantity: int64(c.Quantity), unitPrice: c.UnitPrice, lastsUntil: l.lasts(c.TimeLeft),
		})
	}
	return l.sorted()
}

// listGear keeps the auctions the gear sweep follows: crafted gear's (the plain variant of items a recipe makes,
// what the digest prices crafts by) with a buyout. Bid-only auctions aren't bought outright, so they're left out.
func listGear(at time.Time, auctions []blizzard.Auction, crafted map[int64]bool) *itemListings {
	l := newListings(at)
	for _, a := range auctions {
		item := int64(a.Item.ID)
		if !crafted[item] || len(a.Item.BonusLists) > 0 || a.Buyout <= 0 {
			continue
		}
		q := int64(max(a.Quantity, 1))
		l.add(item, unitListing{id: a.ID, quantity: q, unitPrice: a.Buyout / q, lastsUntil: l.lasts(a.TimeLeft)})
	}
	return l.sorted()
}

// unitsSold estimates each item's units sold between two snapshots. A buyer always takes the cheapest units
// first, so for each item it counts the run of prev's cheapest listings gone from cur, plus the units taken off
// the listing that ends the run (a partial buy of a commodity: listings never grow or change price). Listings
// gone above the run were cancelled (sellers pull ones that were undercut) or expired, so they don't count. Gone
// listings in the run that may have expired (lastsUntil before cur, with expirySlack) or, for commodities, were
// most likely reposted (a new listing in cur of the same size at or below the price) are skipped: neither
// counted nor ending the run. Units posted and bought between the snapshots aren't seen, which makes it a lower
// bound.
func unitsSold(prev, cur *itemListings) map[int64]int64 {
	quantity := map[int64]int64{}
	for _, ls := range cur.byItem {
		for _, l := range ls {
			quantity[l.id] = l.quantity
		}
	}
	expiredBy := cur.at.Add(-expirySlack)
	sold := map[int64]int64{}
	for item, ls := range prev.byItem {
		var fresh []unitListing // cur's listings of the item new since prev, cheapest first, for reposts
		if cur.reposts {
			fresh = newSince(ls, cur.byItem[item])
		}
		if n := sweep(ls, quantity, fresh, expiredBy); n > 0 {
			sold[item] = n
		}
	}
	return sold
}

// sweep is one item's units sold: prev's listings ls, cheapest first, against quantity (each listing still up
// in cur, by ID) and fresh (cur's new listings of the item). See unitsSold.
func sweep(ls []unitListing, quantity map[int64]int64, fresh []unitListing, expiredBy time.Time) int64 {
	var n int64
	for _, l := range ls {
		if q, listed := quantity[l.id]; listed {
			if q < l.quantity {
				n += l.quantity - q
			}
			return n
		}
		if l.lastsUntil.Before(expiredBy) {
			continue // may have expired
		}
		if i := slices.IndexFunc(fresh, func(f unitListing) bool {
			return f.quantity == l.quantity && f.unitPrice <= l.unitPrice
		}); i >= 0 {
			fresh = slices.Delete(fresh, i, i+1) // each new listing explains one gone listing
			continue
		}
		n += l.quantity
	}
	return n
}

// newSince is cur's listings that prev doesn't have, in cur's order.
func newSince(prev, cur []unitListing) []unitListing {
	had := make(map[int64]bool, len(prev))
	for _, p := range prev {
		had[p.id] = true
	}
	var out []unitListing
	for _, c := range cur {
		if !had[c.id] {
			out = append(out, c)
		}
	}
	return out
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
	if prev != nil && cur.at.After(prev.at) {
		cur.boundExpiry(prev) // also for a gap past maxSalesGap: the bounds hold, and the next comparison uses them
	}
	s.listed[key] = cur
	if prev == nil || !cur.at.After(prev.at) || cur.at.Sub(prev.at) > maxSalesGap {
		return nil, false
	}
	return unitsSold(prev, cur), true
}
