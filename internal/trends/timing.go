package trends

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// Timing patterns read item_prices_parts: commodity and crafted gear prices by part of the New York day. Each day,
// an item's price in each part is compared with that day's usual price (the median of its parts), so a steady
// rise or fall over the weeks doesn't read as a time of day. A pattern is the median of that comparison across
// days, and how many days it held.
const (
	// TimingDays is how far back patterns look, in New York days before today.
	TimingDays = 28
	// MinTimingDays is how many days an item needs before its time-of-day pattern counts.
	MinTimingDays = 5
	// MinWeekdayDays is how many of each weekday an item needs before its week grid shows that day: two weeks,
	// as plans by day of the week need (WeekPlanDays).
	MinWeekdayDays = 2
	// FlipEarlyDays is how much history flips want before they're more than early data.
	FlipEarlyDays = 21
	// MinSoldDays is how many days with sales estimates an item needs before its units sold a day show.
	MinSoldDays = 2

	// A pattern is a part at least minPattern away from the day's usual price, on at least heldShare of days.
	minPattern = 0.10
	heldShare  = 0.7
	// The digest's tip wants a stronger one.
	tipPattern = 0.20
	tipHeld    = 0.8
	// A flip clears flipMinMargin after the auction house cut, on an item worth flipMinPrice or more with
	// flipMinListed or more usually listed when it's cheap.
	flipMinMargin = 0.10
	flipMinPrice  = 50
	flipMinListed = 20
	// ahCut is the auction house's share of a sale.
	ahCut = 0.05

	// TimingN is how many items /timing lists, and FlipsN how many flips /flips lists.
	TimingN = 10
	FlipsN  = 10
)

// PartStat is an item over one part of the day (or one part of one weekday), across days.
type PartStat struct {
	// Change is the median over days of the part's price against that day's usual price, minus 1: -0.37 is 37%
	// cheaper than usual.
	Change float64
	// Supply is the same for units listed.
	Supply float64
	// Listed is the median of units listed in the part.
	Listed float64
	// Below and Above count the days the part was below or above the day's usual price, out of Days.
	Below, Above, Days int
	// Sold is the median of units sold in the part, over the item's days with sales estimates (Timing.SoldDays).
	Sold float64
}

// Signal is -1 when the part is a cheap pattern (minPattern below usual on heldShare of its days), 1 when it's
// an expensive one, and 0 otherwise or with fewer than minDays days.
func (s PartStat) Signal(minDays int) int {
	switch {
	case s.Days < minDays:
		return 0
	case s.cheap(minPattern, heldShare):
		return -1
	case s.dear(minPattern, heldShare):
		return 1
	}
	return 0
}

// cheap reports whether the part is at least minChange below the day's usual price on at least share of its
// days; dear, at least minChange above. The one rule behind Signal, Low and High.
func (s PartStat) cheap(minChange, share float64) bool {
	return -s.Change >= minChange && float64(s.Below) >= share*float64(s.Days)
}

func (s PartStat) dear(minChange, share float64) bool {
	return s.Change >= minChange && float64(s.Above) >= share*float64(s.Days)
}

// Timing is how one item's price moves through the day on one auction house.
type Timing struct {
	ItemID int64
	Item   string
	// Days is how many days had enough data to compare the item's parts of the day.
	Days int
	// Price is the item's usual price (the median of its days' usual prices), in copper, and Listed the median
	// of its days' usual units listed.
	Price  int64
	Listed float64
	Parts  [4]PartStat    // by pricing.Part
	Week   [7][4]PartStat // by time.Weekday, then pricing.Part
	// SoldPerDay is the median of the item's estimated units sold a day, over SoldDays days with estimates.
	SoldPerDay float64
	SoldDays   int
	// ByDay is each counted day's prices by part, by New York date (YYYY-MM-DD), for backtesting craft plans.
	ByDay map[string]DayPrices
}

// DayPrices is an item's prices on one day, in copper: each part's (Has says which parts listed it enough to
// count), and Usual, the median of them. P25 is true when they're the 25th percentile unit's, false when the
// cheapest unit's.
type DayPrices struct {
	Usual float64
	Price [4]float64
	Has   [4]bool
	P25   bool
}

// Sales is the item's usual units sold a day, once it has MinSoldDays days of sales estimates.
func (t Timing) Sales() (float64, bool) {
	return t.SoldPerDay, t.SoldDays >= MinSoldDays
}

// Side is one side of an item's day: its cheapest or most expensive part, and whether that's a pattern.
type Side struct {
	Part pricing.Part
	PartStat
	OK bool
}

// Low is the item's cheapest part of the day; OK when it's a pattern: at least minChange below the usual price
// on at least share of its days, with MinTimingDays or more.
func (t Timing) Low(minChange, share float64) Side {
	p := t.extreme(-1)
	s := t.Parts[p]
	return Side{p, s, s.Days >= MinTimingDays && s.cheap(minChange, share)}
}

// High is the most expensive part of the day, like Low.
func (t Timing) High(minChange, share float64) Side {
	p := t.extreme(1)
	s := t.Parts[p]
	return Side{p, s, s.Days >= MinTimingDays && s.dear(minChange, share)}
}

// Pattern is the item's cheapest and most expensive parts at the standard thresholds.
func (t Timing) Pattern() (Side, Side) {
	return t.Low(minPattern, heldShare), t.High(minPattern, heldShare)
}

// spread is how far apart the item's patterns are: its most expensive part's change minus its cheapest's, counting
// only the sides that are patterns.
func (t Timing) spread() float64 {
	lo, hi := t.Pattern()
	d := 0.0
	if lo.OK {
		d -= lo.Change
	}
	if hi.OK {
		d += hi.Change
	}
	return d
}

// extreme is the part with the lowest (sign -1) or highest (1) Change among parts with data.
func (t Timing) extreme(sign float64) pricing.Part {
	best, found := pricing.Night, false
	for p := pricing.Night; p <= pricing.Evening; p++ {
		if t.Parts[p].Days == 0 {
			continue
		}
		if !found || sign*t.Parts[p].Change > sign*t.Parts[best].Change {
			best, found = p, true
		}
	}
	return best
}

// partSample is one part of one day for one item, compared with the day.
type partSample struct {
	change, supply, listed float64
}

// timingBuilder gathers an item's days.
type timingBuilder struct {
	byDay            map[string]DayPrices
	parts            [4][]partSample
	week             [7][4][]partSample
	dayPrice, dayQty []float64
	// soldParts and soldDays are units sold per part and per day, on days with sales estimates.
	soldParts [4][]float64
	soldDays  []float64
}

// addSales adds a day's estimated sales: each part's units sold scaled up to all its snapshots, a part the item
// has no row in counting as none sold (nothing listed, nothing sold). The day counts only when every part with a
// row had an estimate for at least half its snapshots: not days before sales were estimated.
func (b *timingBuilder) addSales(day []db.ListPartPricesRow) {
	var parts [4]float64
	for _, r := range day {
		if r.Part < 0 || r.Part > 3 {
			continue
		}
		if r.SalesSnapshots == 0 || r.SalesSnapshots*2 < r.PartSnapshots {
			return
		}
		parts[r.Part] = float64(r.UnitsSold) * float64(r.PartSnapshots) / float64(r.SalesSnapshots)
	}
	total := 0.0
	for p, n := range parts {
		b.soldParts[p] = append(b.soldParts[p], n)
		total += n
	}
	b.soldDays = append(b.soldDays, total)
}

// buildTimings works out every item's timing from its part rows, which must be ordered by item, day and part.
// A day counts when at least 3 of its parts listed the item in half or more of their snapshots. Each day uses
// the 25th percentile price if all its parts have it (recorded since 0.5.0), else the cheapest unit's.
func buildTimings(rows []db.ListPartPricesRow) map[int64]*Timing {
	builders := map[int64]*timingBuilder{}
	for i := 0; i < len(rows); {
		j := i
		for j < len(rows) && rows[j].ItemID == rows[i].ItemID && rows[j].Day == rows[i].Day {
			j++
		}
		b, ok := builders[rows[i].ItemID]
		if !ok {
			b = &timingBuilder{}
			builders[rows[i].ItemID] = b
		}
		b.addDay(rows[i:j])
		i = j
	}
	out := make(map[int64]*Timing, len(builders))
	for id, b := range builders {
		if t := b.finish(id); t.Days > 0 {
			out[id] = t
		}
	}
	return out
}

func (b *timingBuilder) addDay(day []db.ListPartPricesRow) {
	b.addSales(day)
	var usable []db.ListPartPricesRow
	allP25 := true
	for _, r := range day {
		if r.Part < 0 || r.Part > 3 || r.Snapshots*2 < r.PartSnapshots || !r.MinUnitBuyout.Valid {
			continue
		}
		usable = append(usable, r)
		allP25 = allP25 && r.P25UnitBuyout.Valid
	}
	if len(usable) < 3 {
		return
	}
	date, err := time.Parse(time.DateOnly, day[0].Day)
	if err != nil {
		return
	}
	price := func(r db.ListPartPricesRow) float64 {
		if allP25 {
			return float64(r.P25UnitBuyout.Int64)
		}
		return float64(r.MinUnitBuyout.Int64)
	}
	prices := make([]float64, len(usable))
	qtys := make([]float64, len(usable))
	for i, r := range usable {
		prices[i], qtys[i] = price(r), r.Quantity
	}
	ref, qref := medianFloat(prices), medianFloat(qtys)
	if ref <= 0 {
		return
	}
	b.dayPrice = append(b.dayPrice, ref)
	b.dayQty = append(b.dayQty, qref)
	dayPrices := DayPrices{Usual: ref, P25: allP25}
	for _, r := range usable {
		dayPrices.Price[r.Part], dayPrices.Has[r.Part] = price(r), true
	}
	if b.byDay == nil {
		b.byDay = map[string]DayPrices{}
	}
	b.byDay[day[0].Day] = dayPrices
	for _, r := range usable {
		s := partSample{change: price(r)/ref - 1, listed: r.Quantity}
		if qref > 0 {
			s.supply = r.Quantity/qref - 1
		}
		b.parts[r.Part] = append(b.parts[r.Part], s)
		b.week[date.Weekday()][r.Part] = append(b.week[date.Weekday()][r.Part], s)
	}
}

func (b *timingBuilder) finish(id int64) *Timing {
	t := &Timing{ItemID: id, Days: len(b.dayPrice), ByDay: b.byDay}
	if t.Days == 0 {
		return t
	}
	t.Price = int64(medianFloat(b.dayPrice))
	t.Listed = medianFloat(b.dayQty)
	for p := range b.parts {
		t.Parts[p] = summarizePart(b.parts[p])
	}
	for d := range b.week {
		for p := range b.week[d] {
			t.Week[d][p] = summarizePart(b.week[d][p])
		}
	}
	t.SoldDays = len(b.soldDays)
	t.SoldPerDay = medianFloat(b.soldDays)
	for p := range b.soldParts {
		t.Parts[p].Sold = medianFloat(b.soldParts[p])
	}
	return t
}

func summarizePart(samples []partSample) PartStat {
	if len(samples) == 0 {
		return PartStat{}
	}
	s := PartStat{Days: len(samples)}
	changes := make([]float64, len(samples))
	supplies := make([]float64, len(samples))
	listed := make([]float64, len(samples))
	for i, x := range samples {
		changes[i], supplies[i], listed[i] = x.change, x.supply, x.listed
		switch {
		case x.change < 0:
			s.Below++
		case x.change > 0:
			s.Above++
		}
	}
	s.Change, s.Supply, s.Listed = medianFloat(changes), medianFloat(supplies), medianFloat(listed)
	return s
}

// medianFloat is the median, averaging the middle two of an even count; 0 for none. It sorts values in place.
func medianFloat(values []float64) float64 {
	n := len(values)
	if n == 0 {
		return 0
	}
	slices.Sort(values)
	if n%2 == 1 {
		return values[n/2]
	}
	return (values[n/2-1] + values[n/2]) / 2
}

// loadTimings reads the items' timings on the auction house over the TimingDays New York days before now's; nil
// items reads every commodity's.
func loadTimings(ctx context.Context, q *db.Queries, region string, ah int64, now time.Time, items []int64) (
	map[int64]*Timing, error,
) {
	today, _ := pricing.PartOf(now)
	from, to := today.AddDate(0, 0, -TimingDays).Format(time.DateOnly), today.Format(time.DateOnly)
	if items == nil { // the whole market, for /flips
		rows, err := q.ListPartPrices(ctx, db.ListPartPricesParams{
			Region: region, AuctionHouseID: ah, FromDay: from, ToDay: to,
		})
		if err != nil {
			return nil, fmt.Errorf("list prices by part of day: %w", err)
		}
		return buildTimings(rows), nil
	}
	if len(items) == 0 {
		return map[int64]*Timing{}, nil
	}
	rows, err := q.ListItemPartPrices(ctx, db.ListItemPartPricesParams{
		Region: region, AuctionHouseID: ah, FromDay: from, ToDay: to, ItemIds: items,
	})
	if err != nil {
		return nil, fmt.Errorf("list prices by part of day: %w", err)
	}
	converted := make([]db.ListPartPricesRow, len(rows))
	for i, r := range rows {
		converted[i] = db.ListPartPricesRow(r)
	}
	return buildTimings(converted), nil
}

// TimedItem is one of the user's items with a time-of-day pattern.
type TimedItem struct {
	Timing
	// Label says how the item is the user's: a profession that crafts or gathers it, or "for <profession>"
	// for a material their recipes use.
	Label string
	// Sell is true for items the user makes or gathers (so sells), false for materials they buy.
	Sell bool
}

// TimingReport is /timing for a user's own items.
type TimingReport struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	// Items are the user's items with a pattern, widest spread first, at most TimingN.
	Items []TimedItem
	// Unclear counts the user's items with enough history but no pattern, and Young those with too little.
	Unclear, Young int
	// Days is the most history any of the user's items has, in days.
	Days int
}

// userItem is an item behind the user's digest professions.
type userItem struct {
	id    int64
	label string
	sell  bool
}

// userItems lists what the user's digest professions make, use and gather: products and gathered materials
// (sold) first, then materials their recipes use (bought).
func userItems(recipes []recipe, gathered []gatheredItem) []userItem {
	seen := map[int64]bool{}
	var out []userItem
	add := func(id int64, label string, sell bool) {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, userItem{id, label, sell})
		}
	}
	for _, rc := range recipes {
		if rc.selected {
			add(rc.product, rc.profession, true)
		}
	}
	for _, g := range gathered {
		add(g.item, g.profession, true)
	}
	for _, rc := range recipes {
		if rc.selected {
			for _, rg := range rc.reagents {
				add(rg.item, "for "+rc.profession, false)
			}
		}
	}
	return out
}

// Timings works out /timing for the user's own items: what their digest professions make, use and gather.
func (a *Analyzer) Timings(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	TimingReport, error,
) {
	var r TimingReport
	var rep Report
	onMarket := rep.pickMarket(chars)
	r.Market, r.Followed, r.Unfollowed = rep.Market, rep.Followed, rep.Unfollowed
	if !r.Followed {
		return r, nil
	}
	q := db.New(a.DB)
	recipes, err := a.recipes(ctx, q, discordUserID, onMarket)
	if err != nil {
		return r, err
	}
	mine := userItems(recipes, gatherable(chars, onMarket))
	ids := make([]int64, len(mine))
	for i, it := range mine {
		ids[i] = it.id
	}
	timings, err := loadTimings(ctx, q, a.Region, r.Market.AuctionHouse, now, ids)
	if err != nil {
		return r, err
	}
	items, err := listItems(ctx, q, ids)
	if err != nil {
		return r, err
	}
	for _, it := range mine {
		t, ok := timings[it.id]
		if !ok || items[it.id].vendor > 0 { // a vendor's fixed price beats any time of day
			continue
		}
		r.Days = max(r.Days, t.Days)
		if t.Days < MinTimingDays {
			r.Young++
			continue
		}
		if t.spread() == 0 {
			r.Unclear++
			continue
		}
		t.Item = items[it.id].Name(it.id)
		r.Items = append(r.Items, TimedItem{Timing: *t, Label: it.label, Sell: it.sell})
	}
	slices.SortStableFunc(r.Items, func(x, y TimedItem) int { return cmp.Compare(y.spread(), x.spread()) })
	r.Items = r.Items[:min(len(r.Items), TimingN)]
	return r, nil
}

// ItemTiming is /timing for one item.
type ItemTiming struct {
	Market Market
	// Followed is false when the user has no character on a followed market, so Market is the first one.
	Followed bool
	Timing   Timing // zero Days when the item has no history by part of day
	Name     string
}

// MarketOf is the market the user's commands follow: their digest characters' (as Report picks it), or the
// first followed market for a user with none there.
func MarketOf(chars []link.Character) (Market, bool) {
	var r Report
	r.pickMarket(chars)
	if !r.Followed {
		return Markets[0], false
	}
	return r.Market, true
}

// ItemTiming works out one item's timing on the user's market.
func (a *Analyzer) ItemTiming(ctx context.Context, chars []link.Character, itemID int64, now time.Time) (
	ItemTiming, error,
) {
	var r ItemTiming
	r.Market, r.Followed = MarketOf(chars)
	q := db.New(a.DB)
	items, err := listItems(ctx, q, []int64{itemID})
	if err != nil {
		return r, err
	}
	r.Name = items[itemID].Name(itemID)
	timings, err := loadTimings(ctx, q, a.Region, r.Market.AuctionHouse, now, []int64{itemID})
	if err != nil {
		return r, err
	}
	if t, ok := timings[itemID]; ok {
		r.Timing = *t
		r.Timing.Item = r.Name
	}
	return r, nil
}

// FoundItem is an item a search matched.
type FoundItem struct {
	ID   int64
	Name string
}

// SearchItems finds items with prices by part of day on the user's market whose names contain query, names
// starting with it first, at most 25 (Discord's limit for autocomplete).
func (a *Analyzer) SearchItems(ctx context.Context, chars []link.Character, query string) ([]FoundItem, error) {
	m, _ := MarketOf(chars)
	rows, err := db.New(a.DB).SearchPartItems(ctx, db.SearchPartItemsParams{
		Query: sql.NullString{String: query, Valid: true}, Region: a.Region, AuctionHouseID: m.AuctionHouse,
	})
	if err != nil {
		return nil, fmt.Errorf("search items: %w", err)
	}
	out := make([]FoundItem, len(rows))
	for i, r := range rows {
		out[i] = FoundItem{r.ItemID, r.Name}
	}
	return out, nil
}

// Flip is an item that usually sells for more later in the day than it costs earlier.
type Flip struct {
	ItemID    int64
	Item      string
	Buy, Sell pricing.Part
	// BuyPrice and SellPrice are its usual prices in those parts, and Profit what one unit makes after the
	// auction house cut, in copper. Margin is Profit against BuyPrice.
	BuyPrice, SellPrice, Profit int64
	Margin                      float64
	// Listed is how many are usually listed when it's cheap.
	Listed float64
	// Held is the fewer of the days the cheap and the dear part held, out of Days.
	Held, Days int
	// With SalesOK, SoldPerDay is about how many sell a day, and SoldWhenDear how many in the Sell part.
	SoldPerDay, SoldWhenDear float64
	SalesOK                  bool
}

// resellable is how many units a flip can be counted on for: no more than are listed when it's cheap, nor than
// usually sell when it's dear (once there are sales estimates), and at most 20.
func (f Flip) resellable() float64 {
	n := min(f.Listed, 20)
	if f.SalesOK {
		n = min(n, f.SoldWhenDear)
	}
	return n
}

// FlipReport is /flips.
type FlipReport struct {
	Market   Market
	Followed bool
	// Days is the most history any item on the market has; under FlipEarlyDays, flips are early data.
	Days  int
	Flips []Flip
}

// flipClasses are the item classes flips come from: consumables (0), reagents (5), projectiles (6, arrows and
// shot), trade goods (7) and miscellaneous (15, where Classic files many crafting materials, such as Light
// Feather and Fish Oil). Quest items, keys and gear trade too thinly for their swings to mean much; flipMinListed
// keeps out the thin ones left in these classes.
var flipClasses = map[int64]bool{0: true, 5: true, 6: true, 7: true, 15: true}

// Flips finds the market's best flips: materials, consumables and ammunition (flipClasses) whose cheap part
// comes before their dear part with a margin after the cut, worth flipMinPrice or more, with flipMinListed or
// more listed when cheap, and not sold by vendors. They're ranked by what flipping up to 20 units makes.
func (a *Analyzer) Flips(ctx context.Context, chars []link.Character, now time.Time) (FlipReport, error) {
	var r FlipReport
	r.Market, r.Followed = MarketOf(chars)
	q := db.New(a.DB)
	timings, err := loadTimings(ctx, q, a.Region, r.Market.AuctionHouse, now, nil)
	if err != nil {
		return r, err
	}
	var ids []int64
	for id, t := range timings {
		r.Days = max(r.Days, t.Days)
		if f, ok := flipOf(t); ok {
			r.Flips = append(r.Flips, f)
			ids = append(ids, id)
		}
	}
	items, err := listItems(ctx, q, ids)
	if err != nil {
		return r, err
	}
	r.Flips = slices.DeleteFunc(r.Flips, func(f Flip) bool {
		it, known := items[f.ItemID]
		return !known || it.vendor > 0 || !flipClasses[it.class]
	})
	for i := range r.Flips {
		r.Flips[i].Item = items[r.Flips[i].ItemID].Name(r.Flips[i].ItemID)
	}
	worth := func(f Flip) float64 { return float64(f.Profit) * f.resellable() }
	slices.SortFunc(r.Flips, func(x, y Flip) int {
		return cmp.Or(cmp.Compare(worth(y), worth(x)), cmp.Compare(x.ItemID, y.ItemID))
	})
	r.Flips = r.Flips[:min(len(r.Flips), FlipsN)]
	return r, nil
}

// flipOf is the item's flip, if its patterns make one.
func flipOf(t *Timing) (Flip, bool) {
	lo, hi := t.Pattern()
	if !lo.OK || !hi.OK || t.Price < flipMinPrice || lo.Listed < flipMinListed {
		return Flip{}, false
	}
	f := Flip{
		ItemID: t.ItemID, Buy: lo.Part, Sell: hi.Part,
		BuyPrice:  int64(float64(t.Price) * (1 + lo.Change)),
		SellPrice: int64(float64(t.Price) * (1 + hi.Change)),
		Listed:    lo.Listed, Held: min(lo.Below, hi.Above), Days: min(lo.Days, hi.Days),
	}
	f.SoldPerDay, f.SalesOK = t.Sales()
	f.SoldWhenDear = hi.Sold
	if f.SalesOK && f.SoldWhenDear < 1 { // hardly anything sells when it's dear: nobody to resell to
		return Flip{}, false
	}
	f.Profit = int64(float64(f.SellPrice)*(1-ahCut)) - f.BuyPrice
	if f.BuyPrice <= 0 {
		return Flip{}, false
	}
	f.Margin = float64(f.Profit) / float64(f.BuyPrice)
	return f, f.Margin >= flipMinMargin
}

// Tip is the digest's one timing line: one of the user's items that's usually much cheaper (to buy) or dearer
// (to sell) in a part of the day coming up.
type Tip struct {
	ItemID int64
	Item   string
	Part   pricing.Part
	// Tomorrow is true when Part is after midnight.
	Tomorrow bool
	// Change is against the day's usual price: negative is cheaper (a material to buy then), positive dearer
	// (an item to sell then).
	Change float64
}

// tipFor picks the digest's tip: among the user's items, the strongest pattern (tipPattern, tipHeld) in the
// part of the day now is in or the next two, cheap parts for materials they buy and dear parts for what they
// sell. Nil if none qualifies.
func tipFor(mine []userItem, timings map[int64]*Timing, items map[int64]item, now time.Time) *Tip {
	_, cur := pricing.PartOf(now)
	upcoming := map[pricing.Part]bool{}
	for i := range 3 {
		upcoming[(cur+pricing.Part(i))%4] = true
	}
	var best *Tip
	for _, it := range mine {
		t, ok := timings[it.id]
		if !ok || items[it.id].vendor > 0 { // a vendor's fixed price beats any time of day
			continue
		}
		side := t.Low(tipPattern, tipHeld)
		if it.sell {
			side = t.High(tipPattern, tipHeld)
		}
		if !side.OK || !upcoming[side.Part] {
			continue
		}
		if best == nil || math.Abs(side.Change) > math.Abs(best.Change) {
			best = &Tip{
				ItemID: it.id, Item: items[it.id].Name(it.id), Part: side.Part, Tomorrow: side.Part < cur,
				Change: side.Change,
			}
		}
	}
	return best
}
