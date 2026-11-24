package trends_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

// partsFixture is fixture plus 10 days of prices by part of day before now's (09:30 Eastern on 20 November).
func partsFixture(t *testing.T) *trends.Analyzer {
	t.Helper()
	sqlDB := fixture(t)
	tx := begin(t, sqlDB)
	exec(t, tx,
		`INSERT INTO items (item_id, name, quality, item_class_id, item_subclass_id, purchase_price, sell_price,
			binding, fetched_at) VALUES
			(2728, 'Green Hills of Stranglethorn - Page 4', 'COMMON', 12, 0, 0, 0, '', '2026-11-07 00:00:00+00:00'),
			(2320, 'Coarse Thread', 'COMMON', 7, 5, 10, 2, '', '2026-11-07 00:00:00+00:00'),
			(17056, 'Light Feather', 'COMMON', 15, 0, 10, 2, '', '2026-11-07 00:00:00+00:00'),
			(2512, 'Rough Arrow', 'COMMON', 6, 2, 10, 2, '', '2026-11-07 00:00:00+00:00'),
			(777, '', '', -1, -1, 0, 0, '', '2026-11-07 00:00:00+00:00')`)
	parts := map[int64][4]int64{
		2589:  {100, 125, 100, 60}, // Linen Cloth, which the bolt recipe uses: cheap evenings
		2996:  {100, 130, 100, 95}, // Bolt of Linen Cloth, which Tailoring makes: dear mornings
		2728:  {100, 125, 100, 60}, // a quest item: no flip
		17056: {100, 125, 100, 60}, // a crafting material Classic files under Miscellaneous: a flip
		2512:  {100, 125, 100, 60}, // ammunition: a flip
		2320:  {100, 125, 100, 60}, // sold by vendors: no flip
		777:   {100, 125, 100, 60}, // unknown to the static API: no flip
	}
	for item, prices := range parts {
		for d := 1; d <= 10; d++ {
			day := time.Date(2026, 11, 20-d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			for p, price := range prices {
				// 10 sold each part, estimated from 5 of its 6 snapshots: 12 a part, 48 a day.
				exec(t, tx, fmt.Sprintf(`INSERT INTO item_prices_parts VALUES ('us', 113, %d, '%s', %d, %d, NULL,
					NULL, %d, 30, 6, 6, 10, 5)`, item, day, p, price, price))
			}
		}
	}
	// Today's rows aren't summarized yet; one here would be ignored.
	exec(t, tx, `INSERT INTO item_prices_parts VALUES ('us', 113, 2589, '2026-11-20', 0, 1, NULL, NULL, 1, 30, 6, 6,
		0, 6)`)
	commit(t, tx)
	return &trends.Analyzer{DB: sqlDB, Region: "us"}
}

func TestTimingsFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	tr, err := a.Timings(t.Context(), 1001, characters(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Items) != 2 || tr.Days != 10 {
		t.Fatalf("Timings = %+v, want the cloth and the bolt over 10 days", tr)
	}
	if it := tr.Items[0]; it.ItemID != 2589 || it.Label != "for Tailoring" || it.Sell || it.Item != "Linen Cloth" {
		t.Errorf("first item = %+v, want Linen Cloth, bought for Tailoring (the widest spread)", it)
	}
	if it := tr.Items[1]; it.ItemID != 2996 || it.Label != "Tailoring" || !it.Sell {
		t.Errorf("second item = %+v, want the bolt, made by Tailoring", it)
	}
}

func TestFlipsFromTheDatabase(t *testing.T) {
	fr, err := partsFixture(t).Flips(t.Context(), characters(), now)
	if err != nil {
		t.Fatal(err)
	}
	// Equally good flips go by item ID: the arrows, the cloth, the feather. Not the quest item, the vendor's
	// thread or the unknown item.
	var got []int64
	for _, f := range fr.Flips {
		got = append(got, f.ItemID)
	}
	if !slices.Equal(got, []int64{2512, 2589, 17056}) || fr.Days != 10 || fr.Market.AuctionHouse != 113 {
		t.Errorf("Flips = %v (%+v), want Rough Arrow, Linen Cloth and Light Feather", got, fr)
	}
	if f := fr.Flips[0]; !f.SalesOK || f.SoldPerDay != 48 || f.SoldWhenDear != 12 {
		t.Errorf("first flip's sales = %v a day, %v when dear (%v); want 48 and 12", f.SoldPerDay, f.SoldWhenDear,
			f.SalesOK)
	}
}

func TestReportTipFromTheDatabase(t *testing.T) {
	r, err := partsFixture(t).Report(t.Context(), 1001, characters(), now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tip == nil || r.Tip.ItemID != 2589 || r.Tip.Part != pricing.Evening || r.Tip.Tomorrow {
		t.Errorf("digest tip = %+v, want Linen Cloth this evening", r.Tip)
	}
	// The bolt has prices by part, with sales: its craft shows them. The vest has none.
	bolt := false
	for _, c := range r.Crafts {
		want := c.ItemID == 2996
		bolt = bolt || want
		if c.SoldOK != want || (want && c.SoldPerDay != 48) {
			t.Errorf("craft %s: sold %v a day (%v), want 48 only for the bolt", c.Item, c.SoldPerDay, c.SoldOK)
		}
	}
	if !bolt {
		t.Errorf("crafts = %+v, want the bolt among them", r.Crafts)
	}
}

func TestItemTimingAndSearchFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	it, err := a.ItemTiming(t.Context(), nil, 2996, now)
	if err != nil {
		t.Fatal(err)
	}
	if it.Followed || it.Name != "Bolt of Linen Cloth" || it.Timing.Days != 10 {
		t.Errorf("ItemTiming without characters = %+v, want the bolt on the first market, 10 days", it)
	}
	// Items with prices by part only, names starting with the query (in any case) first.
	found, err := a.SearchItems(t.Context(), nil, "linen")
	if err != nil || len(found) != 2 || found[0].Name != "Linen Cloth" || found[1].Name != "Bolt of Linen Cloth" {
		t.Errorf("SearchItems(linen) = %+v, %v; want the cloth, then the bolt", found, err)
	}
	if found, _ := a.SearchItems(t.Context(), nil, "vest"); len(found) != 0 {
		t.Errorf("SearchItems(vest) = %+v: the vest has no prices by part", found)
	}
	// An empty query (the autocomplete opening) lists everything with prices by part, except item 777: the static
	// API doesn't know it, so it has no name, and Discord rejects a choice with an empty name.
	found, err = a.SearchItems(t.Context(), nil, "")
	if err != nil || len(found) == 0 {
		t.Fatalf("SearchItems('') = %+v, %v; want the items with prices by part", found, err)
	}
	for _, f := range found {
		if f.Name == "" || f.ID == 777 {
			t.Errorf("SearchItems('') = %+v, want no unnamed items", found)
			break
		}
	}
}

func TestPlansFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	// The bolt: 2 linen bought in the evening (60 each), sold the next morning (130 × 0.95).
	pr, err := a.Plans(t.Context(), 1001, characters(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(pr.Crafts) != 1 || pr.Unplanned != 1 || pr.Days != 10 {
		t.Fatalf("Plans = %+v, want the bolt planned and the vest (no prices by part) not", pr)
	}
	if c := pr.Crafts[0]; c.ItemID != 2996 || c.Plan.Buy != pricing.Evening || c.Plan.Sell != pricing.Morning ||
		!c.Plan.NextDay || !c.Plan.SalesOK || c.Plan.SoldWhenSelling != 12 {
		t.Errorf("planned craft = %+v, plan %+v", c, c.Plan)
	}
}

func TestCraftDetailFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	d, err := a.CraftDetail(t.Context(), 1001, characters(), 2996, now)
	if err != nil || !d.Found || !d.Priced || d.Learnable || d.Craft.Plan == nil || d.Timing == nil {
		t.Errorf("CraftDetail(bolt) = %+v, %v", d, err)
	}
	if p, n, ok := d.Craft.Consistent(); !ok || p != 5 || n != 5 {
		t.Errorf("bolt consistency = %d of %d (%v), want profitable on all 5 summarized days", p, n, ok)
	}
	d, err = a.CraftDetail(t.Context(), 1001, characters(), 9000, now)
	if err != nil || !d.Found || !d.Learnable || d.Name != "Red Linen Robe" {
		t.Errorf("CraftDetail(a learnable robe) = %+v, %v", d, err)
	}
	if d, _ := a.CraftDetail(t.Context(), 1001, characters(), 2589, now); d.Found {
		t.Errorf("CraftDetail(linen) = %+v: no recipe makes it", d)
	}
}

func TestSearchCraftsFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	found, err := a.SearchCrafts(t.Context(), 1001, characters(), "linen")
	var names []string
	for _, f := range found {
		names = append(names, f.Name)
	}
	if err != nil || !slices.Equal(names, []string{"Barbaric Linen Vest", "Bolt of Linen Cloth", "Red Linen Robe"}) {
		t.Errorf("SearchCrafts(linen) = %v, %v", names, err)
	}
	if found, _ := a.SearchCrafts(t.Context(), 1001, characters(), "bolt"); len(found) != 1 || found[0].ID != 2996 {
		t.Errorf("SearchCrafts(bolt) = %+v", found)
	}
}

func TestNowFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	// The newest snapshot, 43 minutes ago: linen at 20 against its usual 100, the bolt at 60 against 100.
	r, err := a.Now(t.Context(), 1001, characters(), now)
	if err != nil || !r.At.Equal(now.Add(-43*time.Minute)) || len(r.Crafts) != 1 || r.Unpriced != 1 {
		t.Fatalf("Now = %+v, %v; want the bolt, and the vest (no prices by part) unpriced", r, err)
	}
	c := r.Crafts[0]
	if c.ItemID != 2996 || c.Now == nil || !c.Now.BuyNow() || !c.Now.HoldNow() || c.Plan == nil {
		t.Fatalf("craft = %+v, now %+v: want linen to buy and the bolt to hold", c, c.Now)
	}
	// At usual prices the bolt loses money: it's most expensive in the morning, at 130, but breaks even at
	// 2 × 100 / 0.95 = 211. Linen is usually cheapest in the evening at 60, but breaks even at 100 × 0.95 / 2.
	p, m := c.Now.Product, c.Now.Materials[0]
	got := fmt.Sprint(p.Good, p.GoodPart, p.Limit, m.Good, m.Limit, m.Now, m.Listed)
	if want := fmt.Sprint(211, pricing.Morning, 211, 47, 47, 20, 40); got != want {
		t.Errorf("bolt and linen = %s, want %s", got, want)
	}
}

func TestNowWithoutNewPrices(t *testing.T) {
	// Hours after the newest snapshot, there's no right now.
	r, err := partsFixture(t).Now(t.Context(), 1001, characters(), now.Add(4*time.Hour))
	if err != nil || !r.At.IsZero() || len(r.Crafts) != 0 {
		t.Errorf("Now 4 hours on = %+v, %v; want nothing", r, err)
	}
}

// A material not listed now leaves profit now unknown: the bolt, which loses money at usual prices, isn't
// listed on its own price now (60 × 0.95 against no linen at all).
func TestNowNeedsEveryPriceForProfitNow(t *testing.T) {
	a := partsFixture(t)
	exec(t, a.DB, `DELETE FROM item_prices WHERE item_id = 2589 AND snapshot_id = (SELECT id FROM snapshots
		ORDER BY last_modified DESC LIMIT 1)`)
	r, err := a.Now(t.Context(), 1001, characters(), now)
	if err != nil || len(r.Crafts) != 0 {
		t.Errorf("Now without linen listed = %+v, %v; want no crafts", r.Crafts, err)
	}
}

// When one kind's scrape is behind, its items have no prices now and say so, rather than reading as not listed.
func TestNowWithAScrapeBehind(t *testing.T) {
	a := partsFixture(t)
	later := now.Add(4 * time.Hour) // the auctions snapshots, with the bolt, are 4h43m old
	published := later.Add(-30 * time.Minute)
	id, err := db.New(a.DB).InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: "commodities", LastModified: published,
		FetchedAt: published, Listings: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, a.DB, fmt.Sprintf(`INSERT INTO item_prices (snapshot_id, item_id, bonus_lists, min_unit_buyout,
		median_unit_buyout, quantity, auctions) VALUES (%d, 2589, '', 20, 20, 40, 4)`, id))
	d, err := a.CraftDetail(t.Context(), 1001, characters(), 2996, later)
	if err != nil || d.Craft.Now == nil {
		t.Fatalf("CraftDetail(bolt) = %+v, %v", d, err)
	}
	p, linen := d.Craft.Now.Product, d.Craft.Now.Materials[0]
	if p.Priced || !p.Stale || !linen.Priced || linen.Stale || linen.Now != 20 ||
		!d.Craft.Now.At.Equal(published) {
		t.Errorf("bolt %+v, linen %+v at %v: want the bolt stale and linen from the commodities snapshot", p, linen,
			d.Craft.Now.At)
	}
}

// /now and /plan can't do without prices by part of day: failing to read them is an error, not an empty answer.
func TestNowAndPlansWithoutPricesByPart(t *testing.T) {
	a := partsFixture(t)
	exec(t, a.DB, `DROP TABLE item_prices_parts`)
	if _, err := a.Now(t.Context(), 1001, characters(), now); err == nil {
		t.Error("Now: no error")
	}
	if _, err := a.Plans(t.Context(), 1001, characters(), now); err == nil {
		t.Error("Plans: no error")
	}
	if _, err := a.Report(t.Context(), 1001, characters(), now); err != nil {
		t.Errorf("Report: %v; the digest goes without them", err)
	}
}

func TestShoppingCraftsFromTheDatabase(t *testing.T) {
	r, err := partsFixture(t).Shopping(t.Context(), 1001, characters(), now)
	if err != nil || len(r.Crafts) != 2 || r.At.IsZero() || r.Days != 10 {
		t.Fatalf("Shopping = %+v, %v; want the vest and the bolt", r, err)
	}
	want := map[int64]string{
		2996: "34 true true 1",  // 48 sold a day: a tenth for 7 days; sells best in the morning
		2578: "1 false false 0", // no sales estimates, no prices by part of day
	}
	for _, c := range r.Crafts {
		if got := fmt.Sprint(c.Crafts, c.Estimated, c.Sell.PartOK, int(c.Sell.Part)); got != want[c.ItemID] {
			t.Errorf("craft %d = %s, want %s", c.ItemID, got, want[c.ItemID])
		}
	}
}

func TestShoppingItemsFromTheDatabase(t *testing.T) {
	r, err := partsFixture(t).Shopping(t.Context(), 1001, characters(), now)
	if err != nil || len(r.Items) == 0 || r.Items[0].ItemID != 2589 {
		t.Fatalf("Shopping = %+v, %v; want linen first", r, err)
	}
	// Linen for 34 bolts and the vest's 4: 76, cheapest in the evening (60, 40% under its usual 100). Its good
	// price is the bolt's break-even, 47 (as /now has it), under the evening's 60: at 60 the bolt loses money.
	linen := r.Items[0]
	got := fmt.Sprint(linen.Quantity, len(linen.For), linen.Buy.PartOK, linen.Buy.Part, linen.Good, linen.NowOK,
		linen.Now, linen.Saving)
	if want := fmt.Sprint(76, 2, true, pricing.Evening, 47, true, 20, 3040); got != want {
		t.Errorf("linen = %s, want %s", got, want)
	}
}

func TestReminderFromTheDatabase(t *testing.T) {
	a := partsFixture(t)
	// 9:30 in the morning: the bolt's plan buys in the evening and sells in the morning, but the bolt is 40% under
	// usual right now, so it isn't named to sell; linen is 80% under, so it's named to buy, for right now.
	r, err := a.Reminder(t.Context(), 1001, characters(), now, true)
	if err != nil || r.Part != pricing.Morning || len(r.Sell) != 0 || len(r.Buy) != 1 {
		t.Fatalf("Reminder = %+v, %v", r, err)
	}
	if it := r.Buy[0]; it.ItemID != 2996 || it.Reason != trends.RemindNow {
		t.Errorf("buy = %+v, want the bolt, for prices right now", it)
	}
}
