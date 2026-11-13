package trends

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// A shopping list is the materials for a week of selling the user's top crafts, each bought when it's usually
// cheapest. Materials keep, so each can be bought at its own time and the crafting done whenever, unlike a plan,
// which buys them all at once. Crafted materials (cheaper to make than buy) are broken down into what they're
// made from.
const (
	// weekdayPattern is how far a weekday's usual price has to be from the week around it, on heldShare of its
	// weeks, to be a weekday's pattern: less than a part of the day's, since a whole day's prices move less.
	weekdayPattern = 0.05
	// shoppingWeekDays is how many days of selling a shopping list buys for.
	shoppingWeekDays = 7
	// ShoppingN is how many materials a shopping list shows; the rest are counted.
	ShoppingN = 15
)

// BestTime is when an item is usually cheapest (to buy) or most expensive (to sell): a part of the day and a
// weekday, each against its day or week, and each only when it's a pattern.
type BestTime struct {
	Part       pricing.Part
	PartChange float64
	PartOK     bool
	Day        time.Weekday
	DayChange  float64
	DayOK      bool
}

// OK is true when either the part of the day or the weekday is a pattern.
func (b BestTime) OK() bool { return b.PartOK || b.DayOK }

// weekdays is how each weekday's usual price compares with the week around it (weekRadius days either side):
// the median over that weekday's days, and how many were below and above.
func (t *Timing) weekdays() [7]PartStat {
	var samples [7][]partSample
	for d, dp := range t.ByDay {
		if week, ok := t.weekUsual(d, nil); ok && week > 0 {
			samples[weekday(d)] = append(samples[weekday(d)], partSample{change: dp.Usual/week - 1})
		}
	}
	var out [7]PartStat
	for i := range samples {
		out[i] = summarizePart(samples[i])
	}
	return out
}

// BestTime is when the item is usually cheapest (sell false) or most expensive (sell true). Weekdays need
// WeekPlanDays of history and weekPlanMinWeeks of each.
func (t *Timing) BestTime(sell bool) BestTime {
	var b BestTime
	side := t.Low(minPattern, heldShare)
	if sell {
		side = t.High(minPattern, heldShare)
	}
	b.Part, b.PartChange, b.PartOK = side.Part, side.Change, side.OK
	if t.Days < WeekPlanDays {
		return b
	}
	for d, s := range t.weekdays() {
		pattern := s.cheap(weekdayPattern, heldShare)
		if sell {
			pattern = s.dear(weekdayPattern, heldShare)
		}
		better := !b.DayOK || (sell && s.Change > b.DayChange) || (!sell && s.Change < b.DayChange)
		if s.Days >= weekPlanMinWeeks && pattern && better {
			b.Day, b.DayChange, b.DayOK = time.Weekday(d), s.Change, true
		}
	}
	return b
}

// ShoppingCraft is one craft on a shopping list: how many to make for a week of selling, and when to sell.
type ShoppingCraft struct {
	Craft
	// Crafts is how many to make: a week of selling MarketShare of the market's sales (at most MaxSoldPerDay a
	// day), or 1 without sales estimates (Estimated false).
	Crafts    int64
	Estimated bool
	Sell      BestTime
}

// ShoppingItem is one material on a shopping list.
type ShoppingItem struct {
	ItemID   int64
	Item     string
	Quantity int64
	// For names the crafts it's for.
	For []string
	// Vendor is what a vendor charges, when that's where it's bought; its time doesn't matter.
	Vendor int64
	// Usual is its usual price lately (as /now's), Now its price in the newest snapshot (NowOK) and Good a good
	// price: its usual price in its cheapest part of the day, when that's a pattern, and at most the lowest
	// break-even of the crafts that buy it (as /now's good price is for each). 0 without prices by part of day.
	Usual, Now, Good int64
	NowOK            bool
	Buy              BestTime
	// Saving is about how much buying it at its best time saves over its usual price, for Quantity, in copper:
	// the larger of the part of the day's and the weekday's.
	Saving int64
}

// ShoppingReport is /shopping: a week's materials for the user's top crafts.
type ShoppingReport struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	Crafts     []ShoppingCraft
	// Items are the auction house materials, biggest share of the cost first, at most ShoppingN; Vendor the
	// vendor ones; More counts auction house ones left out.
	Items, Vendor []ShoppingItem
	More          int
	// At is when the newest snapshot was published, zero when it's over NowMaxAge old.
	At time.Time
	// Days is the most history any item has by part of day.
	Days int
}

// Saving is about how much the list saves over buying everything at usual prices.
func (r ShoppingReport) Saving() int64 {
	var total int64
	for _, it := range r.Items {
		total += it.Saving
	}
	return total
}

// Shopping works out /shopping for the user's top crafts (the digest's).
func (a *Analyzer) Shopping(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	ShoppingReport, error,
) {
	md, err := a.load(ctx, discordUserID, chars, now)
	r := ShoppingReport{Market: md.report.Market, Followed: md.report.Followed, Unfollowed: md.report.Unfollowed}
	if err != nil || !r.Followed {
		return r, err
	}
	if md.latest != nil {
		r.At = md.latest.at
	}
	list := shoppingList{need: map[int64]float64{}, usedBy: map[int64][]string{}, good: map[int64]int64{}}
	for _, c := range md.pricer.topCrafts() {
		sc := md.shoppingCraft(c, list)
		if t := md.timings[c.ItemID]; t != nil {
			r.Days = max(r.Days, t.Days)
		}
		r.Crafts = append(r.Crafts, sc)
	}
	var items []ShoppingItem
	for id, q := range list.need {
		it := md.shoppingItem(id, int64(math.Ceil(q)), list)
		if it.Vendor > 0 {
			r.Vendor = append(r.Vendor, it)
			continue
		}
		if t := md.timings[id]; t != nil {
			r.Days = max(r.Days, t.Days)
		}
		items = append(items, it)
	}
	cost := func(it ShoppingItem) int64 { return it.Usual * it.Quantity }
	slices.SortFunc(items, func(x, y ShoppingItem) int {
		return cmp.Or(cmp.Compare(cost(y), cost(x)), cmp.Compare(x.Item, y.Item))
	})
	slices.SortFunc(r.Vendor, func(x, y ShoppingItem) int { return cmp.Compare(x.Item, y.Item) })
	r.Items, r.More = items[:min(len(items), ShoppingN)], max(0, len(items)-ShoppingN)
	return r, nil
}

// shoppingList is what the list's crafts need, by material: how many, the crafts' names, and the lowest of their
// good prices for it (/now's, each at most that craft's break-even), when a craft buys it on the auction house.
type shoppingList struct {
	need   map[int64]float64
	usedBy map[int64][]string
	good   map[int64]int64
}

// shoppingCraft is one of the user's top crafts on the list: how many to make and when to sell. It adds what
// they take to the list.
func (md *marketData) shoppingCraft(c Craft, list shoppingList) ShoppingCraft {
	md.enrich(&c)
	sc := ShoppingCraft{Craft: c, Crafts: 1}
	if crafts, ok := weekCrafts(c); ok {
		sc.Crafts, sc.Estimated = crafts, true
	}
	if t := md.timings[c.ItemID]; t != nil {
		sc.Sell = t.BestTime(true)
	}
	rc := md.byID[c.recipeID]
	if rc == nil {
		return sc
	}
	mats := map[int64]float64{}
	for _, rg := range rc.reagents {
		md.pricer.expand(rg.item, float64(sc.Crafts*rg.quantity), 0, map[int64]bool{rc.product: true}, mats)
	}
	for id, q := range mats {
		list.need[id] += q
		if !slices.Contains(list.usedBy[id], c.Item) {
			list.usedBy[id] = append(list.usedBy[id], c.Item)
		}
	}
	if c.Now != nil {
		for _, m := range c.Now.Materials {
			if prev, ok := list.good[m.ItemID]; !m.Fixed && (!ok || m.Good < prev) {
				list.good[m.ItemID] = m.Good
			}
		}
	}
	return sc
}

// shoppingItem is a material for the list: its prices now and usually, and when it's cheapest.
func (md *marketData) shoppingItem(id, quantity int64, list shoppingList) ShoppingItem {
	it := ShoppingItem{ItemID: id, Item: md.items[id].Name(id), Quantity: quantity, For: list.usedBy[id]}
	unit, how, _ := md.pricer.unitCost(id, Now, 0, map[int64]bool{})
	if how == routeVendor {
		it.Vendor = int64(math.Round(unit))
		return it
	}
	it.Usual = int64(math.Round(unit))
	t := md.timings[id]
	if t == nil {
		return it
	}
	usual, p25, ok := t.usualNow()
	if !ok {
		return it
	}
	it.Usual, it.Good = int64(math.Round(usual)), int64(math.Round(usual))
	if md.latest != nil {
		it.Now, _, it.NowOK = md.latest.price(id, p25)
	}
	it.Buy = t.BestTime(false)
	if it.Buy.PartOK {
		it.Good = int64(math.Round(usual * (1 + it.Buy.PartChange)))
	}
	if good, ok := list.good[id]; ok {
		it.Good = min(it.Good, good)
	}
	best := 0.0
	if it.Buy.PartOK {
		best = -it.Buy.PartChange
	}
	if it.Buy.DayOK {
		best = max(best, -it.Buy.DayChange)
	}
	it.Saving = int64(math.Round(best * usual * float64(quantity)))
	return it
}

// expand adds what quantity of an item takes to out: the item itself when it's bought (on the auction house or
// from a vendor), else what the cheapest of the user's recipes for it is made from, down to maxDepth.
func (p *pricer) expand(id int64, quantity float64, depth int, visiting map[int64]bool, out map[int64]float64) {
	if _, how, _ := p.unitCost(id, Now, depth, visiting); how != routeCraft || depth >= maxDepth {
		out[id] += quantity
		return
	}
	var best *recipe
	bestCost := math.Inf(1)
	visiting[id] = true
	defer delete(visiting, id)
	for _, rc := range p.byProduct[id] {
		if cost, ok := p.recipeCost(rc, Now, depth+1, visiting); ok && cost/rc.makes < bestCost {
			best, bestCost = rc, cost/rc.makes
		}
	}
	if best == nil {
		out[id] += quantity
		return
	}
	for _, rg := range best.reagents {
		p.expand(rg.item, quantity*float64(rg.quantity)/best.makes, depth+1, visiting, out)
	}
}
