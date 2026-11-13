package trends

import "math"

// Batch is how many of a craft to make and about how long they'd take to sell, at the product's good price.
type Batch struct {
	// Crafts is how many to make for a week of selling MarketShare of the market's sales (at most MaxSoldPerDay a
	// day), and Units what they make.
	Crafts int64
	Units  float64
	// ListAt is the price they're listed at: the product's good price right now.
	ListAt int64
	// Ahead is about how many are listed under ListAt now, estimated from the snapshot's price points (the
	// cheapest, 10th and 25th percentile, and median unit). Past the median there's no telling how many more, so
	// it's half the listing and AheadMore is true.
	Ahead     float64
	AheadMore bool
	// Days is about how many days the market takes to buy Ahead and then Units, at its sales a day: a lower
	// bound, since others list too.
	Days float64
}

// weekCrafts is how many crafts make a week of selling MarketShare of the market's sales, at most MaxSoldPerDay
// a day; false without sales estimates.
func weekCrafts(c Craft) (int64, bool) {
	if !c.SoldOK || c.Makes <= 0 {
		return 0, false
	}
	perDay := min(MarketShare*c.SoldPerDay, MaxSoldPerDay)
	return max(1, int64(math.Ceil(perDay*shoppingWeekDays/c.Makes))), true
}

// batch works out a craft's batch, nil without sales estimates, prices right now, or sales of at least one a
// day to time it by.
func (md *marketData) batch(c Craft) *Batch {
	crafts, ok := weekCrafts(c)
	if !ok || c.Now == nil || c.SoldPerDay < 1 {
		return nil
	}
	b := &Batch{Crafts: crafts, Units: float64(crafts) * c.Makes, ListAt: c.Now.Product.Good}
	b.Ahead, b.AheadMore = md.latest.ahead(c.ItemID, b.ListAt)
	b.Days = (b.Ahead + b.Units) / c.SoldPerDay
	return b
}

// ahead is about how many units of the item are listed under price in the newest snapshot, interpolating
// between its price points; past the median it's half the listing, and more is true.
func (l *latestPrices) ahead(id, price int64) (float64, bool) {
	r, ok := l.prices[id]
	if !ok || !r.MinUnitBuyout.Valid {
		return 0, false
	}
	type point struct{ price, share float64 }
	points := []point{{float64(r.MinUnitBuyout.Int64), 0}}
	for _, p := range []struct {
		v     int64
		valid bool
		share float64
	}{{r.P10UnitBuyout.Int64, r.P10UnitBuyout.Valid, 0.1}, {r.P25UnitBuyout.Int64, r.P25UnitBuyout.Valid, 0.25},
		{r.MedianUnitBuyout.Int64, r.MedianUnitBuyout.Valid, 0.5}} {
		if p.valid && float64(p.v) >= points[len(points)-1].price {
			points = append(points, point{float64(p.v), p.share})
		}
	}
	q, x := float64(r.Quantity), float64(price)
	if x <= points[0].price {
		return 0, false
	}
	for i := 1; i < len(points); i++ {
		lo, hi := points[i-1], points[i]
		if x <= hi.price {
			if hi.price == lo.price {
				return lo.share * q, false
			}
			return (lo.share + (hi.share-lo.share)*(x-lo.price)/(hi.price-lo.price)) * q, false
		}
	}
	return points[len(points)-1].share * q, true
}
