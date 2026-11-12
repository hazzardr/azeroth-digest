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
// sell the product in the part it's usually dearest. Each candidate plan (a buy part and a sell part) is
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

// planFor works out the plan for a recipe from its product's and materials' timings, or nil if there isn't a
// good one: the product isn't a commodity, a material has neither a vendor nor timings, too few days have every
// price, or no candidate beat usual prices often and by enough.
func planFor(rc *recipe, items map[int64]item, timings map[int64]*Timing) *CraftPlan {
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
			plan := backtest(rc, product, mats, days, b, s)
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
// b). nil if fewer than MinTimingDays days have every price.
func backtest(rc *recipe, product *Timing, mats []planMaterial, days []string, b, s pricing.Part) *CraftPlan {
	var timed, usual, gains []float64
	held := 0
	for _, d := range days {
		sellDay := d
		if s < b {
			sellDay = nextDay(d)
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
		t := sold.Price[s]*rc.makes*(1-AuctionCut) - cost
		u := today.Usual*rc.makes*(1-AuctionCut) - usualCost
		timed, usual, gains = append(timed, t), append(usual, u), append(gains, t-u)
		if t > u {
			held++
		}
	}
	if len(gains) < MinTimingDays {
		return nil
	}
	return &CraftPlan{
		Buy: b, Sell: s, NextDay: s < b,
		Profit: int64(math.Round(medianFloat(timed))), Usual: int64(math.Round(medianFloat(usual))),
		Gain: int64(math.Round(medianFloat(gains))), Held: held, Days: len(gains),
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

// nextDay is the New York date after d (YYYY-MM-DD).
func nextDay(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, 1).Format(time.DateOnly)
}

// PlanReport is /plan without an item: the user's crafts with a plan, best gain first.
type PlanReport struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	// Crafts have a Plan, at most TimingN; Unplanned counts the user's priced crafts without one.
	Crafts    []Craft
	Unplanned int
	// Days is the most history any product has by part of day.
	Days int
}

// Plans works out the plans for the user's crafts in their digest professions. Crafts that lose money at usual
// prices count too: timing can turn them around.
func (a *Analyzer) Plans(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	PlanReport, error,
) {
	md, err := a.load(ctx, discordUserID, chars, now)
	r := PlanReport{Market: md.report.Market, Followed: md.report.Followed, Unfollowed: md.report.Unfollowed}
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
		if c.Plan == nil {
			if _, seen := best[c.ItemID]; !seen {
				best[c.ItemID] = c
			}
			continue
		}
		if prev, seen := best[c.ItemID]; !seen || prev.Plan == nil || c.Plan.Gain > prev.Plan.Gain {
			best[c.ItemID] = c
		}
	}
	for _, c := range best {
		if c.Plan == nil {
			r.Unplanned++
			continue
		}
		r.Crafts = append(r.Crafts, c)
	}
	slices.SortFunc(r.Crafts, func(x, y Craft) int {
		return cmp.Or(cmp.Compare(y.Plan.Gain, x.Plan.Gain), cmp.Compare(x.Item, y.Item))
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
	// Timing is the product's prices by part of day, nil without them (gear, for now).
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
