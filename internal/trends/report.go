package trends

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/link"
)

// TopN is how many crafts and materials the digest lists, and LearnTopN how many recipes worth learning.
const (
	TopN      = 5
	LearnTopN = 3
)

// Report is what one digest says.
type Report struct {
	// Market is the auction house the trends follow; Followed is false when none of the user's digest characters
	// trade on a market the digest follows yet.
	Market   Market
	Followed bool
	// Unfollowed names the markets of digest characters left out, e.g. "Normal Alliance".
	Unfollowed []string

	// History is false while the auction house has too little recent price history for any trend: the first
	// hours after the bot starts following it.
	History bool
	// Crafting and Gathering say whether the user chose any crafting or gathering profession on the market, so
	// an empty list can say why.
	Crafting, Gathering bool
	// Pending is true while some recipes the user's digest crafting professions know haven't been fetched from the
	// static API yet (the hourly game data sync does it, so for up to an hour after /link). They're left out
	// until then.
	Pending   bool
	Crafts    []Craft
	Materials []Material
	// Learnable are the most profitable recipes in the user's digest crafting professions that none of their
	// characters know yet, within reach of their skill.
	Learnable []Craft
	// Tip is one of the user's items with a strong time-of-day pattern coming up, for the digest's ⏰ line; nil
	// most days.
	Tip *Tip
}

// Analyzer builds reports from the database.
type Analyzer struct {
	DB     *sql.DB
	Region string
}

// Report works out the digest for a user from their characters (as link.Characters returns them) at now.
func (a *Analyzer) Report(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	Report, error,
) {
	md, err := a.load(ctx, discordUserID, chars, now)
	if err != nil || !md.report.Followed {
		return md.report, err
	}
	r := md.report
	r.Crafts = md.pricer.topCrafts()
	r.Learnable = md.pricer.topLearnable(md.unknown)
	r.Materials = topMaterials(md.gathered, md.items, md.series)
	if md.timings == nil { // the extras below didn't load; the digest goes without them
		return r, nil
	}
	r.Tip = tipFor(userItems(md.recipes, md.gathered), md.timings, md.items, now)
	for _, crafts := range [][]Craft{r.Crafts, r.Learnable} {
		for i := range crafts {
			md.enrich(&crafts[i])
		}
	}
	for i := range r.Materials {
		r.Materials[i].SoldPerDay, r.Materials[i].SoldOK = md.sales(r.Materials[i].ItemID)
	}
	return r, nil
}

// marketData is what a user's digest and craft plans are worked out from.
type marketData struct {
	// report has the market and what the user follows on it, before any lists.
	report           Report
	recipes, unknown []recipe
	byID             map[int64]*recipe // both, by recipe ID
	gathered         []gatheredItem
	items            map[int64]item
	series           map[int64]Series
	daily            dailyPrices
	pricer           *pricer
	// timings are every item's prices by part of day, with sales; nil if they failed to load, which only
	// drops what they add (the tip, units sold, plans).
	timings map[int64]*Timing
	// latest is the newest snapshot's prices, nil when there's none within NowMaxAge or they failed to load.
	latest *latestPrices
	// timingsErr and latestErr are why timings or latest failed to load, for the commands that can't do without
	// them.
	timingsErr, latestErr error
	dayPricers            map[string]*pricer // per day of daily, for consistency; built on first use
}

// load reads everything about the user's recipes and their market. Only the report is set when no character
// is on a followed market.
func (a *Analyzer) load(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	*marketData, error,
) {
	md := &marketData{}
	r := &md.report
	onMarket := r.pickMarket(chars)
	if !r.Followed {
		return md, nil
	}
	q := db.New(a.DB)
	var err error
	if md.recipes, err = a.recipes(ctx, q, discordUserID, onMarket); err != nil {
		return md, err
	}
	if md.unknown, err = a.unknownRecipes(ctx, q, discordUserID, chars, onMarket); err != nil {
		return md, err
	}
	if r.Pending, err = a.pending(ctx, q, discordUserID, onMarket); err != nil {
		return md, err
	}
	md.gathered = gatherable(chars, onMarket)
	for _, rc := range md.recipes {
		r.Crafting = r.Crafting || rc.selected
	}
	r.Gathering = len(md.gathered) > 0
	md.byID = map[int64]*recipe{}
	for _, list := range [][]recipe{md.recipes, md.unknown} {
		for i := range list {
			md.byID[list[i].id] = &list[i]
		}
	}

	ids := itemIDs(slices.Concat(md.recipes, md.unknown), md.gathered)
	if md.items, err = listItems(ctx, q, ids); err != nil {
		return md, err
	}
	if md.series, md.daily, _, r.History, err = loadSeries(ctx, q, a.Region, r.Market.AuctionHouse, ids, now); err != nil {
		return md, err
	}
	md.pricer = newPricer(md.recipes, md.items, md.series)
	// Timings are extras: failing to read them drops what they add, not the digest.
	if md.timings, err = loadTimings(ctx, q, a.Region, r.Market.AuctionHouse, now, ids); err != nil {
		slog.WarnContext(ctx, "read prices by part of day", slog.Any("err", err))
		md.timings, md.timingsErr = nil, err
	}
	latest, fresh, err := loadLatest(ctx, q, a.Region, r.Market.AuctionHouse, ids, now)
	if err != nil {
		slog.WarnContext(ctx, "read the newest prices", slog.Any("err", err))
		md.latestErr = err
	}
	if fresh {
		md.latest = latest
	}
	return md, nil
}

// sales is an item's units sold a day, once it has MinSoldDays of estimates.
func (md *marketData) sales(item int64) (float64, bool) {
	if t, ok := md.timings[item]; ok {
		return t.Sales()
	}
	return 0, false
}

// enrich adds a craft's sales, consistency, plans and their scores, prices right now and its batch.
func (md *marketData) enrich(c *Craft) {
	c.SoldPerDay, c.SoldOK = md.sales(c.ItemID)
	rc := md.byID[c.recipeID]
	if rc == nil {
		return
	}
	c.ProfitableDays, c.PricedDays = md.consistency(rc)
	c.Plan = planFor(rc, md.items, md.timings)
	c.WeekPlan = weekPlanFor(rc, md.items, md.timings)
	c.PlanScore, c.WeekPlanScore = md.scorePlan(rc, c.Plan), md.scoreWeekPlan(rc, c.WeekPlan)
	c.Now = md.rightNow(rc)
	c.Batch = md.batch(*c)
}

// consistency counts the days in daily the recipe was profitable, priced the digest's way that day, out of the
// days it could be priced.
func (md *marketData) consistency(rc *recipe) (int, int) {
	if md.dayPricers == nil {
		md.dayPricers = make(map[string]*pricer, len(md.daily))
		for day, prices := range md.daily {
			series := make(map[int64]Series, len(prices))
			for id, price := range prices {
				var s Series
				s[Now] = Stat{Price: price, OK: true}
				series[id] = s
			}
			md.dayPricers[day] = newPricer(md.recipes, md.items, series)
		}
	}
	profitable, days := 0, 0
	for _, p := range md.dayPricers {
		c, ok := p.craft(rc)
		if !ok {
			continue
		}
		days++
		if c.Profit[Now] > 0 {
			profitable++
		}
	}
	return profitable, days
}

// pickMarket chooses the market the report follows: the first followed market among the characters with a
// profession in the digest. It returns those characters' IDs and notes the markets left out.
func (r *Report) pickMarket(chars []link.Character) map[int64]bool {
	on := map[int64]bool{}
	for _, c := range chars {
		if !hasSelected(c) {
			continue
		}
		m, ok := MarketFor(c.Ruleset, c.Faction)
		switch {
		case ok && (!r.Followed || m == r.Market):
			r.Market, r.Followed = m, true
			on[c.ID] = true
		case !ok && c.Ruleset != 0: // 0: the ruleset hasn't been read yet, and the hourly refresh will
			if name := marketName(c.Ruleset, c.Faction); !slices.Contains(r.Unfollowed, name) {
				r.Unfollowed = append(r.Unfollowed, name)
			}
		}
	}
	return on
}

func hasSelected(c link.Character) bool {
	return slices.ContainsFunc(c.Professions, func(p link.Profession) bool { return p.Selected })
}

// recipe is one recipe a user's character on the market knows.
type recipe struct {
	id         int64
	name       string
	product    int64
	makes      float64
	profession string
	selected   bool // its profession is in the digest, so it can be listed; others only supply intermediates
	reagents   []reagent
	// reach, for a recipe the user doesn't know, is their best skill in its profession.
	reach int
}

type reagent struct {
	item     int64
	quantity int64
}

func (a *Analyzer) recipes(ctx context.Context, q *db.Queries, discordUserID int64, onMarket map[int64]bool) (
	[]recipe, error,
) {
	rows, err := q.ListUserRecipes(ctx, db.ListUserRecipesParams{DiscordUserID: discordUserID, Region: a.Region})
	if err != nil {
		return nil, fmt.Errorf("list recipes: %w", err)
	}
	byID := map[int64]*recipe{}
	var order []int64
	for _, row := range rows {
		if !onMarket[row.CharacterID] {
			continue
		}
		rc, ok := byID[row.RecipeID]
		if !ok {
			rc = &recipe{
				id: row.RecipeID, name: row.Name, product: row.CraftedItemID, makes: row.CraftedQuantity,
				profession: row.Profession,
			}
			byID[row.RecipeID] = rc
			order = append(order, row.RecipeID)
		}
		rc.selected = rc.selected || row.Selected == 1
	}
	return withReagents(ctx, q, byID, order)
}

// pending reports whether a digest crafting profession of a character on the market knows recipes the game data
// sync hasn't fetched yet. Gathering professions are left out: their recipes aren't what the digest lists.
func (a *Analyzer) pending(ctx context.Context, q *db.Queries, discordUserID int64, onMarket map[int64]bool) (
	bool, error,
) {
	rows, err := q.ListUnfetchedDigestRecipes(ctx, db.ListUnfetchedDigestRecipesParams{
		DiscordUserID: discordUserID, Region: a.Region,
	})
	if err != nil {
		return false, fmt.Errorf("list unfetched recipes: %w", err)
	}
	return slices.ContainsFunc(rows, func(r db.ListUnfetchedDigestRecipesRow) bool {
		_, gathering := gamedata.Gathers[int(r.ProfessionID)]
		return onMarket[r.CharacterID] && !gathering
	}), nil
}

// unknownRecipes lists the recipes in the user's digest crafting professions that none of their characters
// know, each with the user's best skill in the profession.
func (a *Analyzer) unknownRecipes(ctx context.Context, q *db.Queries, discordUserID int64, chars []link.Character,
	onMarket map[int64]bool,
) ([]recipe, error) {
	type prof struct {
		name  string
		skill int
	}
	profs := map[int]prof{}
	for _, c := range chars {
		if !onMarket[c.ID] {
			continue
		}
		for _, p := range c.Professions {
			if _, gathering := gamedata.Gathers[p.ID]; p.Selected && !gathering && p.Skill >= profs[p.ID].skill {
				profs[p.ID] = prof{p.Name, p.Skill}
			}
		}
	}
	if len(profs) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(profs))
	for id := range profs {
		ids = append(ids, int64(id))
	}
	rows, err := q.ListUnknownProfessionRecipes(ctx, db.ListUnknownProfessionRecipesParams{
		ProfessionIds: ids, DiscordUserID: discordUserID,
	})
	if err != nil {
		return nil, fmt.Errorf("list unknown recipes: %w", err)
	}
	byID := map[int64]*recipe{}
	order := make([]int64, 0, len(rows))
	for _, row := range rows {
		if _, dup := byID[row.RecipeID]; dup {
			continue
		}
		p := profs[int(row.ProfessionID)]
		byID[row.RecipeID] = &recipe{
			id: row.RecipeID, name: row.Name, product: row.CraftedItemID, makes: row.CraftedQuantity,
			profession: p.name, selected: true, reach: p.skill,
		}
		order = append(order, row.RecipeID)
	}
	return withReagents(ctx, q, byID, order)
}

// withReagents fills in the recipes' reagents and returns them in order.
func withReagents(ctx context.Context, q *db.Queries, byID map[int64]*recipe, order []int64) ([]recipe, error) {
	if len(order) == 0 {
		return nil, nil
	}
	reagents, err := q.ListRecipeReagents(ctx, order)
	if err != nil {
		return nil, fmt.Errorf("list reagents: %w", err)
	}
	for _, rg := range reagents {
		if rc := byID[rg.RecipeID]; rc != nil {
			rc.reagents = append(rc.reagents, reagent{rg.ItemID, rg.Quantity})
		}
	}
	out := make([]recipe, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, nil
}

// gatheredItem is a material one of the user's gathering professions can collect.
type gatheredItem struct {
	item       int64
	profession string
}

// gatherable lists the materials the user's chosen gathering professions collect at their skill: up to item
// level skill/5 + 10, what they gather now and what's just ahead.
func gatherable(chars []link.Character, onMarket map[int64]bool) []gatheredItem {
	type prof struct {
		id   int
		name string
	}
	maxLevel := map[prof]int{}
	for _, c := range chars {
		if !onMarket[c.ID] {
			continue
		}
		for _, p := range c.Professions {
			if _, ok := gamedata.Gathers[p.ID]; ok && p.Selected {
				k := prof{p.ID, p.Name}
				maxLevel[k] = max(maxLevel[k], p.Skill/5+10)
			}
		}
	}
	var out []gatheredItem
	seen := map[int64]bool{}
	for k, level := range maxLevel {
		for _, g := range gamedata.Gathers[k.id] {
			if g.Level <= level && !seen[g.ID] {
				seen[g.ID] = true
				out = append(out, gatheredItem{g.ID, k.name})
			}
		}
	}
	slices.SortFunc(out, func(a, b gatheredItem) int { return cmp.Compare(a.item, b.item) })
	return out
}

func itemIDs(recipes []recipe, gathered []gatheredItem) []int64 {
	seen := map[int64]bool{}
	var ids []int64
	add := func(id int64) {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, rc := range recipes {
		add(rc.product)
		for _, rg := range rc.reagents {
			add(rg.item)
		}
	}
	for _, g := range gathered {
		add(g.item)
	}
	return ids
}

// item is what the report needs to know about an item.
type item struct {
	name    string
	binding string
	vendor  int64 // what a vendor charges, for VendorItems; 0 if no vendor sells it
	class   int64 // the item class: 0 Consumable, 5 Reagent, 7 Trade Goods, 12 Quest, ...; -1 unknown
}

func listItems(ctx context.Context, q *db.Queries, ids []int64) (map[int64]item, error) {
	out := make(map[int64]item, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	for _, r := range rows {
		it := item{name: r.Name, binding: r.Binding, class: r.ItemClassID}
		if _, ok := gamedata.VendorItems[r.ItemID]; ok {
			it.vendor = r.PurchasePrice
		}
		out[r.ItemID] = it
	}
	return out, nil
}

// Name is the item's name, or a placeholder for one the API doesn't know.
func (it item) Name(id int64) string {
	if it.name == "" {
		return fmt.Sprintf("Item %d", id)
	}
	return it.name
}
