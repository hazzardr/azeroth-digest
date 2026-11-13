package trends

import (
	"cmp"
	"math"
	"slices"

	"azeroth-digest/internal/gamedata"
)

// AuctionCut is the share of a sale the auction house keeps.
const AuctionCut = 0.05

// maxDepth bounds how many crafting steps deep a material's cost is worked out (an ingot into a part into a
// tool), and stops recipe cycles.
const maxDepth = 4

// Craft is one of the user's recipes, priced from scratch.
type Craft struct {
	Recipe, Profession string
	ItemID             int64
	Item               string
	Makes              float64
	// Sell is what one craft's items fetch after the auction house cut; Cost is the cheapest way to get its
	// materials. Both are for the Now window, in copper.
	Sell, Cost int64
	// Profit per craft in each window, comparable with Profit[Now]; ProfitOK says which windows have the prices.
	Profit   [Month + 1]int64
	ProfitOK [Month + 1]bool
	// Made names the materials it's cheaper to craft yourself than to buy.
	Made []string
	// SoldPerDay is about how many of the item sell a day on the market, when SoldOK (MinSoldDays of estimates).
	SoldPerDay float64
	SoldOK     bool
	// Listed is how many of the item are usually listed now (the Now window's average).
	Listed float64
	// ProfitableDays is how many of PricedDays (the last ConsistencyDays with prices) the craft made a profit.
	ProfitableDays, PricedDays int
	// Plan is a way to make it timed by part of the day that beats usual prices, or nil, and WeekPlan one timed
	// by day of the week.
	Plan     *CraftPlan
	WeekPlan *WeekPlan
	// Now is the craft at the newest snapshot's prices, nil without them.
	Now *RightNow
	// PlanScore and WeekPlanScore are how plans picked without the last ScoreDays did on them, nil when there
	// was none to pick or nothing to score it on.
	PlanScore, WeekPlanScore *PlanScore
	// Batch is how many to make and how long they'd take to sell, nil without sales estimates or prices now.
	Batch *Batch

	recipeID int64
}

// What a user can count on selling of a craft's product: MarketShare of what the market sells a day, at most
// MaxSoldPerDay.
const (
	MarketShare   = 0.1
	MaxSoldPerDay = 20
	// ConsistencyDays is how far back consistency looks, and MinConsistencyDays how many priced days it needs.
	ConsistencyDays    = 14
	MinConsistencyDays = 5
)

// ProfitPerDay is about what the craft makes a day selling MarketShare of the market's daily sales (at most
// MaxSoldPerDay), once there are sales estimates.
func (c Craft) ProfitPerDay() (int64, bool) {
	if !c.SoldOK || c.Makes <= 0 {
		return 0, false
	}
	units := min(MarketShare*c.SoldPerDay, MaxSoldPerDay)
	return int64(math.Round(float64(c.Profit[Now]) * units / c.Makes)), true
}

// DaysOfStock is how long what's listed would last at the market's sales a day; false without sales estimates
// or when it hardly sells.
func (c Craft) DaysOfStock() (float64, bool) {
	return daysOfStock(c.Listed, c.SoldPerDay, c.SoldOK)
}

// Consistent reports how many of the priced days the craft was profitable, once there are MinConsistencyDays.
func (c Craft) Consistent() (int, int, bool) {
	return c.ProfitableDays, c.PricedDays, c.PricedDays >= MinConsistencyDays
}

func daysOfStock(listed, soldPerDay float64, soldOK bool) (float64, bool) {
	if !soldOK || soldPerDay < 0.5 {
		return 0, false
	}
	return listed / soldPerDay, true
}

// ProfitChange is the change in profit per craft from window w to now, in copper.
func (c Craft) ProfitChange(w Window) (int64, bool) {
	if !c.ProfitOK[Now] || !c.ProfitOK[w] {
		return 0, false
	}
	return c.Profit[Now] - c.Profit[w], true
}

// pricer prices crafts and their materials from a user's recipes and the market's prices.
type pricer struct {
	recipes   []recipe
	byProduct map[int64][]*recipe
	items     map[int64]item
	series    map[int64]Series
}

func newPricer(recipes []recipe, items map[int64]item, series map[int64]Series) *pricer {
	p := &pricer{recipes: recipes, byProduct: map[int64][]*recipe{}, items: items, series: series}
	for i := range p.recipes {
		rc := &p.recipes[i]
		p.byProduct[rc.product] = append(p.byProduct[rc.product], rc)
	}
	return p
}

// route is how a material is cheapest to get.
type route int

const (
	routeNone route = iota
	routeBuy
	routeVendor
	routeCraft
)

// unitCost is the cheapest way to get one of an item in window w: buying it on the auction house, buying it
// from a vendor, or crafting it with one of the user's recipes. ok is false if there's no way with known prices.
func (p *pricer) unitCost(id int64, w Window, depth int, visiting map[int64]bool) (float64, route, bool) {
	best, how := math.Inf(1), routeNone
	if st := p.series[id][w]; st.OK {
		best, how = float64(st.Price), routeBuy
	}
	// A vendor's price doesn't change, so it stands in every window.
	if v := p.items[id].vendor; v > 0 && float64(v) < best {
		best, how = float64(v), routeVendor
	}
	if depth < maxDepth && !visiting[id] {
		visiting[id] = true
		for _, rc := range p.byProduct[id] {
			if cost, ok := p.recipeCost(rc, w, depth+1, visiting); ok && cost/rc.makes < best {
				best, how = cost/rc.makes, routeCraft
			}
		}
		delete(visiting, id)
	}
	return best, how, how != routeNone
}

// recipeCost is the cheapest cost of one craft's materials in window w.
func (p *pricer) recipeCost(rc *recipe, w Window, depth int, visiting map[int64]bool) (float64, bool) {
	var total float64
	for _, rg := range rc.reagents {
		unit, _, ok := p.unitCost(rg.item, w, depth, visiting)
		if !ok {
			return 0, false
		}
		total += unit * float64(rg.quantity)
	}
	return total, len(rc.reagents) > 0
}

// craft prices one recipe in every window, or ok is false if it can't be sold or priced now.
func (p *pricer) craft(rc *recipe) (Craft, bool) {
	it := p.items[rc.product]
	if it.binding == "ON_ACQUIRE" { // soulbound when made: it can't be sold
		return Craft{}, false
	}
	c := Craft{
		Recipe: rc.name, Profession: rc.profession, ItemID: rc.product, Item: it.Name(rc.product), Makes: rc.makes,
		Listed: p.series[rc.product][Now].Supply, recipeID: rc.id,
	}
	for w := Now; w <= Month; w++ {
		st := p.series[rc.product][w]
		cost, ok := p.recipeCost(rc, w, 0, map[int64]bool{rc.product: true})
		if !st.OK || !ok {
			continue
		}
		sell := float64(st.Price) * rc.makes * (1 - AuctionCut)
		c.Profit[w], c.ProfitOK[w] = int64(math.Round(sell-cost)), true
		if w == Now {
			c.Sell, c.Cost = int64(math.Round(sell)), int64(math.Round(cost))
		}
	}
	if !c.ProfitOK[Now] {
		return Craft{}, false
	}
	for _, rg := range rc.reagents {
		if _, how, _ := p.unitCost(rg.item, Now, 0, map[int64]bool{rc.product: true}); how == routeCraft {
			c.Made = append(c.Made, p.items[rg.item].Name(rg.item))
		}
	}
	return c, true
}

// LearnAbove is how far above a character's skill a recipe's yellow level can be for it to be within reach:
// trainers and patterns teach a recipe 25 to 35 points below where it turns yellow.
const LearnAbove = 30

// topLearnable is the most profitable of the recipes the user doesn't know, within reach of their skill, at
// most LearnTopN, one per item. Their materials are priced the same way, crafting only with known recipes.
// Recipes the game client has no skill levels for are left out: they aren't learnable in Forever.
func (p *pricer) topLearnable(unknown []recipe) []Craft {
	var reachable []recipe
	for _, rc := range unknown {
		if s, ok := gamedata.RecipeSkill(rc.id); ok && s.Yellow <= rc.reach+LearnAbove {
			reachable = append(reachable, rc)
		}
	}
	return p.top(reachable, LearnTopN)
}

// topCrafts is the most profitable crafts from the user's digest professions, at most TopN, one per item.
func (p *pricer) topCrafts() []Craft {
	return p.top(p.recipes, TopN)
}

// top prices the selected recipes and returns the n most profitable, one per item.
func (p *pricer) top(recipes []recipe, n int) []Craft {
	best := map[int64]Craft{}
	for i := range recipes {
		rc := &recipes[i]
		if !rc.selected {
			continue
		}
		c, ok := p.craft(rc)
		if !ok || c.Profit[Now] <= 0 {
			continue
		}
		if prev, seen := best[c.ItemID]; !seen || c.Profit[Now] > prev.Profit[Now] {
			best[c.ItemID] = c
		}
	}
	out := make([]Craft, 0, len(best))
	for _, c := range best {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Craft) int {
		return cmp.Or(cmp.Compare(b.Profit[Now], a.Profit[Now]), cmp.Compare(a.Item, b.Item))
	})
	return out[:min(len(out), n)]
}
