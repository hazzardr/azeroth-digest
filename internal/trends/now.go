package trends

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// Right now compares the auction house's newest snapshot with the last few days' usual prices, for a craft's
// materials and product, to say whether now is a good time to buy or to sell. Both sides are the 25th percentile
// unit's price (the cheapest unit's on days from before that was recorded), as prices by time of day are, so they
// compare with the plans. A few days, not weeks, so a price that's moved to stay is soon usual again. Price
// targets say what's a good price at any time: the usual price in the item's best part of the day, and the
// break-even.
const (
	// NowMaxAge is how old the newest snapshot can be for its prices to count as now.
	NowMaxAge = 3 * time.Hour
	// NowSignal is how far from usual the materials or product have to be now to say buy or sell.
	NowSignal = 0.05
	// RecentDays is how many of an item's latest days with prices by time of day make its usual price lately,
	// which needs RecentMinDays of them, all priced the same way.
	RecentDays    = 3
	RecentMinDays = 2
)

// NowPrice is one item now against its usual price lately, in copper per unit.
type NowPrice struct {
	ItemID int64
	Item   string
	// Quantity is how many one craft uses, for a material.
	Quantity int64
	// Fixed is true when its price doesn't move with the auction house: a vendor sells it, or it's cheaper to
	// craft it or buy it some other way than its own listings say. Now and Usual are then the same.
	Fixed bool
	// Vendor is what a vendor charges, when that's how it's bought; Made is true when it's cheaper to craft.
	Vendor int64
	Made   bool
	// Now is the price in the newest snapshot (the 25th percentile unit's), Usual the median of its recent days'
	// usual prices, and Listed the units listed now. Priced is false when it isn't listed now, or (Stale) its
	// newest prices are older than NowMaxAge, from a scrape that's behind.
	Now, Usual int64
	Listed     int64
	Priced     bool
	Stale      bool
	// Good is a good price: for a material, its usual price in its cheapest part of the day when that's a
	// pattern (GoodPartOK), else its usual price, and at most its break-even; for the product, the same in its
	// most expensive part, and at least its break-even.
	Good       int64
	GoodPart   pricing.Part
	GoodPartOK bool
	// Limit is the break-even, when LimitOK: for a material, the most it can cost with the others at usual
	// prices; for the product, the least it can sell for with its materials at usual prices.
	Limit   int64
	LimitOK bool
}

// Change is how far the price now is from usual: -0.08 is 8% under.
func (p NowPrice) Change() float64 {
	if !p.Priced || p.Usual <= 0 {
		return 0
	}
	return float64(p.Now)/float64(p.Usual) - 1
}

// Thin is true for an auction house material with too few listed now to buy planMaterialCrafts crafts' worth.
func (p NowPrice) Thin() bool {
	return !p.Fixed && p.Listed < planMaterialCrafts*p.Quantity
}

// RightNow is a craft at the newest snapshot's prices.
type RightNow struct {
	// At is when the snapshot was published.
	At        time.Time
	Product   NowPrice
	Materials []NowPrice
	// Cost and UsualCost are one craft's materials now and usually lately; Sell and UsualSell what its products
	// fetch after the cut. Cost needs every material listed now (BuyOK), Sell the product (SellOK).
	Cost, UsualCost, Sell, UsualSell int64
	BuyOK, SellOK                    bool
}

// BuyChange is how far one craft's materials are from usual now.
func (r RightNow) BuyChange() (float64, bool) {
	if !r.BuyOK || r.UsualCost <= 0 {
		return 0, false
	}
	return float64(r.Cost)/float64(r.UsualCost) - 1, true
}

// SellChange is how far the product is from usual now.
func (r RightNow) SellChange() (float64, bool) {
	return r.Product.Change(), r.SellOK
}

// BuyNow is true when now is a good time to buy the materials: NowSignal or more under usual, with enough listed.
func (r RightNow) BuyNow() bool {
	ch, ok := r.BuyChange()
	return ok && ch <= -NowSignal && !slices.ContainsFunc(r.Materials, NowPrice.Thin)
}

// SellNow is true when now is a good time to sell: the product NowSignal or more over usual.
func (r RightNow) SellNow() bool {
	ch, ok := r.SellChange()
	return ok && ch >= NowSignal
}

// HoldNow is true when now is a bad time to sell: the product NowSignal or more under usual.
func (r RightNow) HoldNow() bool {
	ch, ok := r.SellChange()
	return ok && ch <= -NowSignal
}

// Profit is one craft's profit buying and selling now, and UsualProfit at usual prices lately, both in copper.
func (r RightNow) Profit() (int64, bool) {
	return r.Sell - r.Cost, r.BuyOK && r.SellOK
}

// UsualProfit is one craft's profit at the usual prices lately.
func (r RightNow) UsualProfit() int64 {
	return r.UsualSell - r.UsualCost
}

// Gain is how much better now is than usual for one craft, buying the materials now (when BuyNow) and selling now
// (when SellNow): the larger of the two, in copper; 0 when neither.
func (r RightNow) Gain() int64 {
	var gain int64
	if r.BuyNow() {
		gain = r.UsualCost - r.Cost
	}
	if r.SellNow() {
		gain = max(gain, r.Sell-r.UsualSell)
	}
	return gain
}

// latestPrices is the newest snapshot's prices: at when it was published, by item. stale has the items in a
// kind's newest snapshot when that's older than NowMaxAge, so they have no price now though they may be listed.
type latestPrices struct {
	at     time.Time
	prices map[int64]db.ListSnapshotItemPricesRow
	stale  map[int64]bool
}

// loadLatest reads the items' prices in the auction house's newest snapshots (one per kind; an item is in only
// one); false when the newest is older than NowMaxAge at now. A kind whose newest is older (its scrape is behind)
// has its items in stale instead.
func loadLatest(ctx context.Context, q *db.Queries, region string, ah int64, items []int64, now time.Time) (
	*latestPrices, bool, error,
) {
	snaps, err := q.LatestMarketSnapshots(ctx, db.LatestMarketSnapshotsParams{Region: region, AuctionHouseID: ah})
	if err != nil {
		return nil, false, fmt.Errorf("list newest snapshots: %w", err)
	}
	out := &latestPrices{prices: map[int64]db.ListSnapshotItemPricesRow{}, stale: map[int64]bool{}}
	for _, s := range snaps {
		if fresh := now.Sub(s.LastModified) <= NowMaxAge; fresh && s.LastModified.After(out.at) {
			out.at = s.LastModified
		}
	}
	if out.at.IsZero() || len(items) == 0 {
		return out, !out.at.IsZero(), nil
	}
	for _, s := range snaps {
		rows, err := q.ListSnapshotItemPrices(ctx, db.ListSnapshotItemPricesParams{SnapshotID: s.ID, ItemIds: items})
		if err != nil {
			return nil, false, fmt.Errorf("list newest prices: %w", err)
		}
		fresh := now.Sub(s.LastModified) <= NowMaxAge
		for _, r := range rows {
			if fresh {
				out.prices[r.ItemID] = r
			} else {
				out.stale[r.ItemID] = true
			}
		}
	}
	return out, true, nil
}

// price is an item's price now, the 25th percentile unit's with p25 (else the cheapest's), and units listed.
func (l *latestPrices) price(id int64, p25 bool) (int64, int64, bool) {
	r, ok := l.prices[id]
	switch {
	case !ok:
		return 0, 0, false
	case p25 && r.P25UnitBuyout.Valid:
		return r.P25UnitBuyout.Int64, r.Quantity, true
	case !p25 && r.MinUnitBuyout.Valid:
		return r.MinUnitBuyout.Int64, r.Quantity, true
	}
	return 0, r.Quantity, false
}

// usualNow is an item's usual price lately: the median of its usual prices on its latest RecentDays days, if it
// has RecentMinDays of them. Those are the 25th percentile unit's when the latest day's are (p25), else the
// cheapest unit's, and the days priced the other way are left out.
func (t *Timing) usualNow() (float64, bool, bool) {
	days := make([]string, 0, len(t.ByDay))
	for d := range t.ByDay {
		days = append(days, d)
	}
	if len(days) == 0 {
		return 0, false, false
	}
	slices.Sort(days)
	p25 := t.ByDay[days[len(days)-1]].P25
	var prices []float64
	for i := len(days) - 1; i >= 0 && len(prices) < RecentDays; i-- {
		if dp := t.ByDay[days[i]]; dp.P25 == p25 {
			prices = append(prices, dp.Usual)
		}
	}
	if len(prices) < RecentMinDays {
		return 0, false, false
	}
	return medianFloat(prices), p25, true
}

// rightNow works out a recipe at the newest snapshot's prices, or nil without them or without the product's
// recent usual price. A material is fixed (priced as the craft is, now and usually) when a vendor or crafting it
// is cheaper than its listings, or it has no recent usual price.
func (md *marketData) rightNow(rc *recipe) *RightNow {
	product := md.timings[rc.product]
	if md.latest == nil || product == nil || rc.makes <= 0 || len(rc.reagents) == 0 {
		return nil
	}
	usual, p25, ok := product.usualNow()
	if !ok {
		return nil
	}
	r := &RightNow{At: md.latest.at}
	r.Product = md.nowPrice(rc.product, 0, usual, p25)
	if high := product.High(minPattern, heldShare); high.OK {
		r.Product.Good, r.Product.GoodPart, r.Product.GoodPartOK = int64(math.Round(usual*(1+high.Change))),
			high.Part, true
	}
	value := rc.makes * (1 - AuctionCut)
	r.SellOK = r.Product.Priced
	r.Sell, r.UsualSell = int64(math.Round(float64(r.Product.Now)*value)), int64(math.Round(usual*value))

	r.BuyOK = true
	var cost, usualCost float64
	for _, rg := range rc.reagents {
		m := md.materialNow(rc, rg)
		r.BuyOK = r.BuyOK && m.Priced
		cost += float64(m.Now * m.Quantity)
		usualCost += float64(m.Usual * m.Quantity)
		r.Materials = append(r.Materials, m)
	}
	r.Cost, r.UsualCost = int64(math.Round(cost)), int64(math.Round(usualCost))
	if r.UsualCost > 0 {
		r.Product.Limit, r.Product.LimitOK = int64(math.Ceil(usualCost/value)), true
		r.Product.Good = max(r.Product.Good, r.Product.Limit)
	}
	for i := range r.Materials {
		m := &r.Materials[i]
		if m.Fixed {
			continue
		}
		others := usualCost - float64(m.Usual*m.Quantity)
		if limit := (float64(r.UsualSell) - others) / float64(m.Quantity); limit > 0 {
			m.Limit, m.LimitOK = int64(math.Floor(limit)), true
			m.Good = min(m.Good, m.Limit)
		}
	}
	return r
}

// materialNow is one of a recipe's materials now.
func (md *marketData) materialNow(rc *recipe, rg reagent) NowPrice {
	unit, how, ok := md.pricer.unitCost(rg.item, Now, 0, map[int64]bool{rc.product: true})
	t := md.timings[rg.item]
	if t != nil && how == routeBuy {
		if usual, p25, recent := t.usualNow(); recent {
			m := md.nowPrice(rg.item, rg.quantity, usual, p25)
			if low := t.Low(minPattern, heldShare); low.OK {
				m.Good, m.GoodPart, m.GoodPartOK = int64(math.Round(usual*(1+low.Change))), low.Part, true
			}
			return m
		}
	}
	// A vendor, crafting it, or no timing: priced as the craft is, the same now as usually.
	price := int64(math.Round(unit))
	m := NowPrice{
		ItemID: rg.item, Item: md.items[rg.item].Name(rg.item), Quantity: rg.quantity, Fixed: true,
		Now: price, Usual: price, Good: price, Priced: ok,
	}
	switch how {
	case routeVendor:
		m.Vendor = price
	case routeCraft:
		m.Made = true
	}
	return m
}

// nowPrice is an auction house item now against its usual price lately, priced the same way (p25).
func (md *marketData) nowPrice(id, quantity int64, usual float64, p25 bool) NowPrice {
	p := NowPrice{ItemID: id, Item: md.items[id].Name(id), Quantity: quantity, Usual: int64(math.Round(usual))}
	p.Good = p.Usual
	p.Now, p.Listed, p.Priced = md.latest.price(id, p25)
	p.Stale = !p.Priced && md.latest.stale[id]
	return p
}

// NowReport is /now: the user's crafts at the newest snapshot's prices.
type NowReport struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	// At is when the newest snapshot was published; zero when there's none within NowMaxAge.
	At time.Time
	// Crafts have a RightNow: ones where now is a good time to buy or sell first (by Gain), then the rest by
	// profit at usual prices. At most TimingN, one per item.
	Crafts []Craft
	// Unpriced counts the user's crafts with no recent usual price to compare with.
	Unpriced int
}

// Now works out /now: the user's crafts in their digest professions at the newest snapshot's prices, profitable
// now or at usual prices.
func (a *Analyzer) Now(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	NowReport, error,
) {
	md, err := a.load(ctx, discordUserID, chars, now)
	r := NowReport{Market: md.report.Market, Followed: md.report.Followed, Unfollowed: md.report.Unfollowed}
	if err == nil {
		// Without them there's no now to compare, and a missing one would read as prices too old.
		err = errors.Join(md.timingsErr, md.latestErr)
	}
	if err != nil || !r.Followed || md.latest == nil || md.timings == nil {
		return r, err
	}
	r.At = md.latest.at
	best, unpriced := md.nowCrafts()
	for id := range unpriced {
		if _, ok := best[id]; !ok {
			r.Unpriced++
		}
	}
	for _, c := range best {
		md.enrich(&c)
		r.Crafts = append(r.Crafts, c)
	}
	slices.SortFunc(r.Crafts, nowRank)
	r.Crafts = r.Crafts[:min(len(r.Crafts), TimingN)]
	return r, nil
}

// nowCrafts is the user's crafts at the newest snapshot's prices that are profitable now or at usual prices, the
// best per item (by nowRank), and the items with no recent usual price to compare with.
func (md *marketData) nowCrafts() (map[int64]Craft, map[int64]bool) {
	best := map[int64]Craft{}
	unpriced := map[int64]bool{}
	for i := range md.recipes {
		rc := &md.recipes[i]
		if !rc.selected {
			continue
		}
		c, ok := md.pricer.craft(rc)
		if !ok {
			continue
		}
		if c.Now = md.rightNow(rc); c.Now == nil {
			unpriced[c.ItemID] = true
			continue
		}
		// A material or the product not listed now leaves profit now unknown, not what the listed ones add up to.
		if profit, ok := c.Now.Profit(); (!ok || profit <= 0) && c.Now.UsualProfit() <= 0 {
			continue
		}
		if prev, seen := best[c.ItemID]; !seen || nowRank(c, prev) < 0 {
			best[c.ItemID] = c
		}
	}
	return best, unpriced
}

// nowRank orders crafts for /now: ones with a Gain first, most first, then by profit at usual prices.
func nowRank(x, y Craft) int {
	return cmp.Or(
		cmp.Compare(y.Now.Gain(), x.Now.Gain()),
		cmp.Compare(y.Now.UsualProfit(), x.Now.UsualProfit()),
		cmp.Compare(x.Item, y.Item),
	)
}
