package trends

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// A craft plan times a craft: buy every material in the part of the day the whole set is usually cheapest, and
// sell the product in the part it's usually most expensive. Each candidate plan (a buy part and a sell part) is
// backtested on every past day both have prices for, against buying and selling that day at usual prices; the
// plan is the one with the best median gain, if it held on most days.
const (
	// planMinGain is how much a plan has to gain over usual prices, as a share of what one craft's products
	// usually sell for, and at least planMinGainCopper, to be worth the trouble.
	planMinGain       = 0.05
	planMinGainCopper = 100
	// planMaterialCrafts is how many crafts' worth of each auction house material should usually be listed in
	// the buy part, so the plan's prices are there to buy at.
	planMaterialCrafts = 5

	// WeekPlanDays is how many days of prices by time of day a craft's product needs before it gets a plan by
	// day of the week: two of each weekday.
	WeekPlanDays = 14
	// weekPlanMinWeeks is how many weeks a plan by day of the week has to be tested on.
	weekPlanMinWeeks = 2
	// weekRadius is how many days either side of a buy day make its week, for the week's usual prices, which
	// need weekMinDays of them.
	weekRadius  = 3
	weekMinDays = 4
)

// PlanMaterial is one material in a craft plan.
type PlanMaterial struct {
	ItemID   int64
	Item     string
	Quantity int64
	// Vendor is what a vendor charges for it, when that's how it's bought; its time of day doesn't matter.
	Vendor int64
	// Change is how far its price in the buy part usually is from its day's usual price, and Listed how many
	// are usually listed then, for auction house materials.
	Change, Listed float64
	// Share is its part of the materials' usual cost.
	Share float64
}

// CraftPlan is a timed way to make a craft.
type CraftPlan struct {
	Buy, Sell pricing.Part
	// NextDay is true when the sell part comes before the buy part, so the products sell the next day.
	NextDay bool
	// Profit is the median profit of one craft on the plan, Usual at usual prices, and Gain the median of the
	// difference (not Profit minus Usual: each is a median of its own), in copper.
	Profit, Usual, Gain int64
	// Held is how many of Days the plan beat usual prices.
	Held, Days int
	// SoldWhenSelling is how many of the product usually sell in the sell part, when SalesOK.
	SoldWhenSelling float64
	SalesOK         bool
	Materials       []PlanMaterial
}

// WeekPlan is a craft timed by day of the week: buy every material on one weekday and sell on the same or a
// later one, within the week.
type WeekPlan struct {
	Buy, Sell time.Weekday
	// Profit is the median profit of one craft on the plan, Usual at the week's usual prices (each item's median
	// day around the buy day), and Gain the median of the difference, in copper.
	Profit, Usual, Gain int64
	// Held is how many of Weeks the plan beat the week's usual prices.
	Held, Weeks int
}

// SameDay is true when the plan buys and sells on the same weekday.
func (p WeekPlan) SameDay() bool {
	return p.Buy == p.Sell
}

// planMaterial is a material as the backtest prices it.
type planMaterial struct {
	PlanMaterial
	timing *Timing // nil when a vendor sells it
}

// cost is the material's unit cost on a day in part p (or at the day's usual price, with usual): the cheaper of
// the auction house and a vendor.
func (m planMaterial) cost(day string, p pricing.Part, usual bool) (float64, bool) {
	if m.timing == nil {
		return float64(m.Vendor), true
	}
	dp, ok := m.timing.ByDay[day]
	price := dp.Usual
	if !usual {
		price, ok = dp.Price[p], ok && dp.Has[p]
	}
	if m.Vendor > 0 && (!ok || float64(m.Vendor) < price) {
		return float64(m.Vendor), true
	}
	return price, ok
}

// weekCost is the material's unit cost at its usual price over the week around day d (weekRadius days either
// side, reading only the days seen accepts), or a vendor's if that's cheaper.
func (m planMaterial) weekCost(d string, seen func(string) bool) (float64, bool) {
	if m.timing == nil {
		return float64(m.Vendor), true
	}
	price, ok := m.timing.weekUsual(d, seen)
	if m.Vendor > 0 && (!ok || float64(m.Vendor) < price) {
		return float64(m.Vendor), true
	}
	return price, ok
}

// weekUsual is the median of the item's daily usual prices over the days within weekRadius of d, if it has
// weekMinDays of them. It reads only the days seen accepts; nil reads all.
func (t *Timing) weekUsual(d string, seen func(string) bool) (float64, bool) {
	var prices []float64
	for i := -weekRadius; i <= weekRadius; i++ {
		day := addDays(d, i)
		if dp, ok := t.ByDay[day]; ok && (seen == nil || seen(day)) {
			prices = append(prices, dp.Usual)
		}
	}
	if len(prices) < weekMinDays {
		return 0, false
	}
	return medianFloat(prices), true
}

// planFor works out the plan for a recipe from its product's and materials' timings, or nil if there isn't a
// good one: the product isn't a commodity, a material has neither a vendor nor timings, too few days have every
// price, or no candidate beat usual prices often and by enough.
func planFor(rc *recipe, items map[int64]item, timings map[int64]*Timing) *CraftPlan {
	return planForDays(rc, items, timings, nil)
}

// planForDays is planFor, backtested only on the days keep accepts (buying and selling then); nil keeps all.
func planForDays(rc *recipe, items map[int64]item, timings map[int64]*Timing, keep func(string) bool,
) *CraftPlan {
	product := timings[rc.product]
	if product == nil || len(rc.reagents) == 0 || rc.makes <= 0 {
		return nil
	}
	mats, ok := planMaterials(rc, items, timings)
	if !ok {
		return nil
	}
	days := make([]string, 0, len(product.ByDay))
	for d := range product.ByDay {
		days = append(days, d)
	}
	slices.Sort(days)

	var best *CraftPlan
	for b := pricing.Night; b <= pricing.Evening; b++ {
		for s := pricing.Night; s <= pricing.Evening; s++ {
			plan := backtest(rc, product, mats, days, b, s, keep)
			if plan == nil || !planWorks(plan, rc, product, mats) {
				continue
			}
			if best == nil || plan.Gain > best.Gain {
				best = plan
			}
		}
	}
	if best != nil {
		best.Materials = materialShares(mats, best.Buy)
		best.SoldWhenSelling = product.Parts[best.Sell].Sold
		_, best.SalesOK = product.Sales()
	}
	return best
}

// planMaterials is a recipe's materials for the backtest: each from the auction house (with its timing) or a
// vendor, whichever is usually cheaper. false if one has neither.
func planMaterials(rc *recipe, items map[int64]item, timings map[int64]*Timing) ([]planMaterial, bool) {
	mats := make([]planMaterial, 0, len(rc.reagents))
	for _, rg := range rc.reagents {
		m := planMaterial{PlanMaterial: PlanMaterial{
			ItemID: rg.item, Item: items[rg.item].Name(rg.item), Quantity: rg.quantity, Vendor: items[rg.item].vendor,
		}}
		if t := timings[rg.item]; t != nil && (m.Vendor == 0 || float64(m.Vendor) > float64(t.Price)) {
			m.timing = t
		} else if m.Vendor == 0 {
			return nil, false
		}
		mats = append(mats, m)
	}
	return mats, true
}

// backtest runs one candidate plan over the days: buy in part b, sell in part s (the next day if s comes before
// b). nil if fewer than MinTimingDays days have every price. keep, if not nil, says which days it may buy and sell
// on.
func backtest(rc *recipe, product *Timing, mats []planMaterial, days []string, b, s pricing.Part,
	keep func(string) bool,
) *CraftPlan {
	gains := planGains(rc, product, mats, days, b, s, keep)
	if len(gains.gain) < MinTimingDays {
		return nil
	}
	return &CraftPlan{
		Buy: b, Sell: s, NextDay: s < b,
		Profit: int64(math.Round(medianFloat(gains.timed))), Usual: int64(math.Round(medianFloat(gains.usual))),
		Gain: int64(math.Round(medianFloat(gains.gain))), Held: gains.held, Days: len(gains.gain),
	}
}

// dayGains is a backtest's days: each one's profit on the plan, at usual prices, and the difference, and how many
// the plan beat usual prices.
type dayGains struct {
	timed, usual, gain []float64
	held               int
}

// planGains runs a plan by part of the day over the days keep accepts (all with nil).
func planGains(rc *recipe, product *Timing, mats []planMaterial, days []string, b, s pricing.Part,
	keep func(string) bool,
) dayGains {
	var g dayGains
	for _, d := range days {
		sellDay := d
		if s < b {
			sellDay = nextDay(d)
		}
		if keep != nil && (!keep(d) || !keep(sellDay)) {
			continue
		}
		sold, ok := product.ByDay[sellDay]
		today := product.ByDay[d]
		if !ok || !sold.Has[s] {
			continue
		}
		cost, usualCost, priced := 0.0, 0.0, true
		for _, m := range mats {
			c, ok1 := m.cost(d, b, false)
			u, ok2 := m.cost(d, b, true)
			if !ok1 || !ok2 {
				priced = false
				break
			}
			cost += c * float64(m.Quantity)
			usualCost += u * float64(m.Quantity)
		}
		if !priced {
			continue
		}
		g.add(sold.Price[s]*rc.makes*(1-AuctionCut)-cost, today.Usual*rc.makes*(1-AuctionCut)-usualCost)
	}
	return g
}

func (g *dayGains) add(timed, usual float64) {
	g.timed, g.usual, g.gain = append(g.timed, timed), append(g.usual, usual), append(g.gain, timed-usual)
	if timed > usual {
		g.held++
	}
}

// planWorks reports whether a backtested plan is worth showing: it beat usual prices on heldShare of its days,
// by at least planMinGain of the products' usual value, at a profit; the product usually sells in the sell part
// (once there are sales estimates); and enough of each auction house material is listed in the buy part.
func planWorks(plan *CraftPlan, rc *recipe, product *Timing, mats []planMaterial) bool {
	value := float64(product.Price) * rc.makes * (1 - AuctionCut)
	if plan.Profit <= 0 || plan.Gain < planMinGainCopper || float64(plan.Gain) < planMinGain*value ||
		float64(plan.Held) < heldShare*float64(plan.Days) {
		return false
	}
	if _, ok := product.Sales(); ok && product.Parts[plan.Sell].Sold < 1 {
		return false
	}
	for _, m := range mats {
		if m.timing != nil && m.timing.Parts[plan.Buy].Listed < planMaterialCrafts*float64(m.Quantity) {
			return false
		}
	}
	return true
}

// materialShares fills in each material's buy-part details and share of the usual cost.
func materialShares(mats []planMaterial, b pricing.Part) []PlanMaterial {
	out := make([]PlanMaterial, len(mats))
	total := 0.0
	usual := make([]float64, len(mats))
	for i, m := range mats {
		unit := float64(m.Vendor)
		if m.timing != nil {
			unit = float64(m.timing.Price)
			m.Change, m.Listed = m.timing.Parts[b].Change, m.timing.Parts[b].Listed
			m.Vendor = 0
		}
		usual[i] = unit * float64(m.Quantity)
		total += usual[i]
		out[i] = m.PlanMaterial
	}
	for i := range out {
		if total > 0 {
			out[i].Share = usual[i] / total
		}
	}
	return out
}

// weekPlanFor works out the plan by day of the week for a recipe, or nil if there isn't a good one: as planFor,
// with WeekPlanDays of the product's prices by time of day, against the week's usual prices.
func weekPlanFor(rc *recipe, items map[int64]item, timings map[int64]*Timing) *WeekPlan {
	return weekPlanForDays(rc, items, timings, nil)
}

// weekPlanForDays is weekPlanFor, backtested only on the weeks whose buy and sell days keep accepts; nil keeps
// all. Its history is the days keep accepts, the weeks' usual prices included.
func weekPlanForDays(rc *recipe, items map[int64]item, timings map[int64]*Timing, keep func(string) bool,
) *WeekPlan {
	product := timings[rc.product]
	if product == nil || len(rc.reagents) == 0 || rc.makes <= 0 {
		return nil
	}
	mats, ok := planMaterials(rc, items, timings)
	if !ok {
		return nil
	}
	days := make([]string, 0, len(product.ByDay))
	for d := range product.ByDay {
		if keep == nil || keep(d) {
			days = append(days, d)
		}
	}
	if len(days) < WeekPlanDays {
		return nil
	}
	slices.Sort(days)

	var best *WeekPlan
	for b := time.Sunday; b <= time.Saturday; b++ {
		for s := time.Sunday; s <= time.Saturday; s++ {
			plan := weekBacktest(rc, product, mats, days, b, s, keep)
			if plan == nil || !weekPlanWorks(plan, rc, product, mats) {
				continue
			}
			if best == nil || plan.Gain > best.Gain {
				best = plan
			}
		}
	}
	return best
}

// weekBacktest runs one candidate plan by day of the week over the days: buy on each day d that's a b, at that
// day's usual prices, and sell on the next s from d on (d itself when s is b). It's measured against buying and
// selling at the week's usual prices around d. nil if fewer than weekPlanMinWeeks weeks have every price. keep,
// if not nil, says which days it may buy and sell on, and read for the weeks' usual prices.
func weekBacktest(rc *recipe, product *Timing, mats []planMaterial, days []string, b, s time.Weekday,
	keep func(string) bool,
) *WeekPlan {
	g := weekGains(rc, product, mats, days, b, s, keep, keep)
	if len(g.gain) < weekPlanMinWeeks {
		return nil
	}
	return &WeekPlan{
		Buy: b, Sell: s,
		Profit: int64(math.Round(medianFloat(g.timed))), Usual: int64(math.Round(medianFloat(g.usual))),
		Gain: int64(math.Round(medianFloat(g.gain))), Held: g.held, Weeks: len(g.gain),
	}
}

// weekGains runs a plan by day of the week over the weeks whose buy and sell days keep accepts (all with nil),
// against the weeks' usual prices from the days seen accepts (all with nil).
func weekGains(rc *recipe, product *Timing, mats []planMaterial, days []string, b, s time.Weekday,
	keep, seen func(string) bool,
) dayGains {
	var g dayGains
	for _, d := range days {
		sellDay := addDays(d, int(s-b+7)%7)
		if weekday(d) != b || (keep != nil && (!keep(d) || !keep(sellDay))) {
			continue
		}
		sold, ok := product.ByDay[sellDay]
		weekPrice, weekOK := product.weekUsual(d, seen)
		if !ok || !weekOK {
			continue
		}
		cost, usualCost, priced := 0.0, 0.0, true
		for _, m := range mats {
			c, ok1 := m.cost(d, 0, true)
			u, ok2 := m.weekCost(d, seen)
			if !ok1 || !ok2 {
				priced = false
				break
			}
			cost += c * float64(m.Quantity)
			usualCost += u * float64(m.Quantity)
		}
		if !priced {
			continue
		}
		g.add(sold.Usual*rc.makes*(1-AuctionCut)-cost, weekPrice*rc.makes*(1-AuctionCut)-usualCost)
	}
	return g
}

// weekPlanWorks is planWorks for a plan by day of the week: it beat the week's usual prices on heldShare of its
// weeks, by at least planMinGain of the products' usual value, at a profit; the product sells at least one a
// day (once there are sales estimates); and enough of each auction house material is usually listed.
func weekPlanWorks(plan *WeekPlan, rc *recipe, product *Timing, mats []planMaterial) bool {
	value := float64(product.Price) * rc.makes * (1 - AuctionCut)
	if plan.Profit <= 0 || plan.Gain < planMinGainCopper || float64(plan.Gain) < planMinGain*value ||
		float64(plan.Held) < heldShare*float64(plan.Weeks) {
		return false
	}
	if perDay, ok := product.Sales(); ok && perDay < 1 {
		return false
	}
	for _, m := range mats {
		if m.timing != nil && m.timing.Listed < planMaterialCrafts*float64(m.Quantity) {
			return false
		}
	}
	return true
}

// nextDay is the New York date after d (YYYY-MM-DD).
func nextDay(d string) string {
	return addDays(d, 1)
}

// addDays is the New York date n days after d (YYYY-MM-DD); "" if d isn't a date.
func addDays(d string, n int) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// weekday is d's day of the week (Sunday for a bad date, which ByDay never has).
func weekday(d string) time.Weekday {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return time.Sunday
	}
	return t.Weekday()
}

// PlanReport is /plan without an item: the user's crafts with a plan, best gain first.
type PlanReport struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	// Crafts have a Plan or a WeekPlan, at most TimingN; Unplanned counts the user's priced crafts with neither.
	Crafts    []Craft
	Unplanned int
	// Days is the most history any product has by part of day.
	Days int
	// Score is how the user's crafts' plans by part of the day did on the last ScoreDays, picked without them:
	// every craft's, with a plan now or not.
	Score Scorecard
}

// keepBestPlan keeps the craft as its item's in best if it's the first, or its plans gain more than the kept one's
// (a craft with a plan beats one without).
func keepBestPlan(best map[int64]Craft, c Craft) {
	prev, seen := best[c.ItemID]
	if !seen {
		best[c.ItemID] = c
		return
	}
	gain, planned := c.bestGain()
	prevGain, prevPlanned := prev.bestGain()
	if planned && (!prevPlanned || gain > prevGain) {
		best[c.ItemID] = c
	}
}

// bestGain is the larger gain of a craft's plans, by time of day and by day of the week; false with neither.
func (c Craft) bestGain() (int64, bool) {
	var gain int64
	ok := false
	if c.Plan != nil {
		gain, ok = c.Plan.Gain, true
	}
	if c.WeekPlan != nil && (!ok || c.WeekPlan.Gain > gain) {
		gain, ok = c.WeekPlan.Gain, true
	}
	return gain, ok
}

// Plans works out the plans for the user's crafts in their digest professions. Crafts that lose money at usual
// prices count too: timing can turn them around.
func (a *Analyzer) Plans(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	PlanReport, error,
) {
	md, err := a.load(ctx, discordUserID, chars, now)
	r := PlanReport{Market: md.report.Market, Followed: md.report.Followed, Unfollowed: md.report.Unfollowed}
	if err == nil {
		err = md.timingsErr // plans are from them
	}
	if err != nil || !r.Followed || md.timings == nil {
		return r, err
	}
	best := map[int64]Craft{}
	for i := range md.recipes {
		rc := &md.recipes[i]
		if !rc.selected {
			continue
		}
		if t := md.timings[rc.product]; t != nil {
			r.Days = max(r.Days, t.Days)
		}
		c, ok := md.pricer.craft(rc)
		if !ok {
			continue
		}
		md.enrich(&c)
		keepBestPlan(best, c)
	}
	all := make([]Craft, 0, len(best))
	for _, c := range best {
		all = append(all, c)
	}
	r.Score = scorecard(all)
	for _, c := range best {
		if _, planned := c.bestGain(); !planned {
			r.Unplanned++
			continue
		}
		r.Crafts = append(r.Crafts, c)
	}
	slices.SortFunc(r.Crafts, func(x, y Craft) int {
		xg, _ := x.bestGain()
		yg, _ := y.bestGain()
		return cmp.Or(cmp.Compare(yg, xg), cmp.Compare(x.Item, y.Item))
	})
	r.Crafts = r.Crafts[:min(len(r.Crafts), TimingN)]
	return r, nil
}

// CraftDetail is /plan for one craft.
type CraftDetail struct {
	Market   Market
	Followed bool
	// Found is false when none of the user's recipes (known, or learnable in their digest professions) makes
	// the item. Priced is false when it can't be priced now.
	Found, Priced bool
	// Learnable is true for a recipe the user doesn't know yet.
	Learnable bool
	Craft     Craft
	// Timing is the product's prices by part of day, nil without them: an item that's hardly listed.
	Timing *Timing
	Name   string
}

// CraftDetail works out one craft: the user's most profitable recipe for the item, else a learnable one.
func (a *Analyzer) CraftDetail(ctx context.Context, discordUserID int64, chars []link.Character, itemID int64,
	now time.Time,
) (CraftDetail, error) {
	md, err := a.load(ctx, discordUserID, chars, now)
	d := CraftDetail{Market: md.report.Market, Followed: md.report.Followed}
	if err != nil || !d.Followed {
		return d, err
	}
	d.Name = md.items[itemID].Name(itemID)
	d.Timing = md.timings[itemID]
	pick := func(list []recipe, learnable bool) {
		for i := range list {
			rc := &list[i]
			if rc.product != itemID || !rc.selected {
				continue
			}
			d.Found = true
			if c, ok := md.pricer.craft(rc); ok && (!d.Priced || c.Profit[Now] > d.Craft.Profit[Now]) {
				d.Craft, d.Priced, d.Learnable = c, true, learnable
			}
		}
	}
	pick(md.recipes, false)
	if !d.Found {
		pick(md.unknown, true)
	}
	if d.Priced && md.timings != nil {
		md.enrich(&d.Craft)
	}
	return d, nil
}

// SearchCrafts finds what the user can craft (their recipes in digest professions, then learnable ones) whose
// name contains query, names starting with it first, at most 25.
func (a *Analyzer) SearchCrafts(ctx context.Context, discordUserID int64, chars []link.Character, query string) (
	[]FoundItem, error,
) {
	var r Report
	onMarket := r.pickMarket(chars)
	if !r.Followed {
		return nil, nil
	}
	q := db.New(a.DB)
	recipes, err := a.recipes(ctx, q, discordUserID, onMarket)
	if err != nil {
		return nil, err
	}
	unknown, err := a.unknownRecipes(ctx, q, discordUserID, chars, onMarket)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, rc := range slices.Concat(recipes, unknown) {
		if rc.selected && rc.product != 0 && !seen[rc.product] {
			seen[rc.product] = true
			ids = append(ids, rc.product)
		}
	}
	items, err := listItems(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	var found []FoundItem
	for _, id := range ids {
		name := items[id].Name(id)
		if strings.Contains(strings.ToLower(name), needle) {
			found = append(found, FoundItem{id, name})
		}
	}
	slices.SortFunc(found, func(x, y FoundItem) int {
		xs, ys := strings.HasPrefix(strings.ToLower(x.Name), needle), strings.HasPrefix(strings.ToLower(y.Name), needle)
		if xs != ys {
			if xs {
				return -1
			}
			return 1
		}
		return cmp.Compare(x.Name, y.Name)
	})
	return found[:min(len(found), 25)], nil
}
