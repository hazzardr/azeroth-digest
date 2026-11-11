package trends

import (
	"database/sql"
	"math"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// partRows makes item's rows for days days from 2 November 2026 (a Monday), with the given cheapest-unit price
// per part (night, morning, afternoon, evening), each part listing quantity units in all 6 of its snapshots.
func partRows(item int64, days int, prices [4]int64, quantity float64) []db.ListPartPricesRow {
	var rows []db.ListPartPricesRow
	start := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for d := range days {
		for p, price := range prices {
			rows = append(rows, db.ListPartPricesRow{
				ItemID: item, Day: start.AddDate(0, 0, d).Format(time.DateOnly), Part: int64(p),
				MinUnitBuyout: sql.NullInt64{Int64: price, Valid: true}, Quantity: quantity,
				Snapshots: 6, PartSnapshots: 6,
			})
		}
	}
	return rows
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestBuildTimingsFindsPatterns(t *testing.T) {
	// Cheap evenings, dear mornings: the day's usual price is the median of 100, 125, 100, 60, which is 100.
	rows := partRows(1, 10, [4]int64{100, 125, 100, 60}, 30)
	timings := buildTimings(rows)
	tm := timings[1]
	if tm == nil || tm.Days != 10 || tm.Price != 100 || tm.Listed != 30 {
		t.Fatalf("timing = %+v, want 10 days at a usual 100c with 30 listed", tm)
	}
	lo, hi := tm.Pattern()
	if lo.Part != pricing.Evening || !near(lo.Change, -0.4) || lo.Below != 10 || !lo.OK {
		t.Errorf("low = %+v, want evenings 40%% below on 10 of 10 days", lo)
	}
	if hi.Part != pricing.Morning || !near(hi.Change, 0.25) || hi.Above != 10 || !hi.OK {
		t.Errorf("high = %+v, want mornings 25%% above on 10 of 10 days", hi)
	}
	// 2 November is a Monday: 10 days from it hold two Mondays, Tuesdays and Wednesdays.
	if mon := tm.Week[time.Monday][pricing.Evening]; mon.Days != 2 || !near(mon.Change, -0.4) {
		t.Errorf("Monday evenings = %+v, want 2 days 40%% below", mon)
	}
}

func TestBuildTimingsCountsOnlyUsableDays(t *testing.T) {
	rows := partRows(1, 6, [4]int64{100, 125, 100, 60}, 30)
	// Day 1: only the evening and night: too few parts to compare, so the day doesn't count.
	rows[1].MinUnitBuyout.Valid, rows[2].MinUnitBuyout.Valid = false, false
	// Day 2: the morning listed it in 2 of 6 snapshots: left out, leaving 3 parts, which is enough.
	rows[5].Snapshots = 2
	tm := buildTimings(rows)[1]
	if tm.Days != 5 || tm.Parts[pricing.Morning].Days != 4 || tm.Parts[pricing.Evening].Days != 5 {
		t.Errorf("days = %d, morning %d, evening %d; want 5, 4, 5", tm.Days, tm.Parts[pricing.Morning].Days,
			tm.Parts[pricing.Evening].Days)
	}
}

func TestBuildTimingsPrefersP25(t *testing.T) {
	rows := partRows(1, 1, [4]int64{100, 100, 100, 100}, 30)
	// The cheapest unit is flat, but the 25th percentile shows the evening 50% cheaper.
	for i, p := range []int64{200, 200, 200, 100} {
		rows[i].P25UnitBuyout = sql.NullInt64{Int64: p, Valid: true}
	}
	if c := buildTimings(rows)[1].Parts[pricing.Evening].Change; !near(c, -0.5) {
		t.Errorf("evening change = %v, want -0.5 from the 25th percentile", c)
	}
	// With one part missing it, the day falls back to the cheapest unit for all parts.
	rows[0].P25UnitBuyout.Valid = false
	if c := buildTimings(rows)[1].Parts[pricing.Evening].Change; !near(c, 0) {
		t.Errorf("evening change = %v, want 0 from the cheapest unit", c)
	}
}

func TestPatternThresholds(t *testing.T) {
	tests := []struct {
		name   string
		days   int
		prices [4]int64
		lowOK  bool
		highOK bool
	}{
		{"strong", 10, [4]int64{100, 125, 100, 60}, true, true},
		{"too young", MinTimingDays - 1, [4]int64{100, 125, 100, 60}, false, false},
		{"too small: 5%", 10, [4]int64{100, 105, 100, 95}, false, false},
	}
	for _, tt := range tests {
		tm := buildTimings(partRows(1, tt.days, tt.prices, 30))[1]
		lo, hi := tm.Pattern()
		if lo.OK != tt.lowOK || hi.OK != tt.highOK {
			t.Errorf("%s: low %v, high %v; want %v, %v", tt.name, lo.OK, hi.OK, tt.lowOK, tt.highOK)
		}
	}
	// Evenings 40% below on 6 days and 10% above on 4: held on 6 of 10, under heldShare.
	rows := partRows(1, 10, [4]int64{100, 125, 100, 60}, 30)
	for d := 6; d < 10; d++ {
		rows[d*4+3].MinUnitBuyout.Int64 = 110
	}
	if lo := buildTimings(rows)[1].Low(minPattern, heldShare); lo.OK {
		t.Errorf("evenings held on %d of %d days: not a pattern", lo.Below, lo.Days)
	}
}

func TestFlipOf(t *testing.T) {
	tm := buildTimings(partRows(1, 10, [4]int64{100, 125, 100, 60}, 30))[1]
	f, ok := flipOf(tm)
	// Buy evenings at 60, post mornings at 125: 118 after the 5% cut, so 58 profit, 97% of 60.
	if !ok || f.Buy != pricing.Evening || f.Sell != pricing.Morning || f.BuyPrice != 60 || f.SellPrice != 125 ||
		f.Profit != 58 || f.Held != 10 || f.Days != 10 || f.Listed != 30 {
		t.Errorf("flipOf = %+v, %v", f, ok)
	}
	for name, tm := range map[string]*Timing{
		"too cheap":    buildTimings(partRows(1, 10, [4]int64{40, 50, 40, 24}, 30))[1],
		"too few":      buildTimings(partRows(1, 10, [4]int64{100, 125, 100, 60}, 5))[1],
		"no dear part": buildTimings(partRows(1, 10, [4]int64{100, 100, 100, 60}, 30))[1],
	} {
		if f, ok := flipOf(tm); ok {
			t.Errorf("%s: flipOf = %+v, want none", name, f)
		}
	}
}

func TestTipFor(t *testing.T) {
	// Item 1, a material the user buys, is cheap in the evening; item 2, something they sell, dear in the
	// morning.
	timings := buildTimings(append(partRows(1, 10, [4]int64{100, 125, 100, 60}, 30),
		partRows(2, 10, [4]int64{100, 130, 100, 90}, 30)...))
	mine := []userItem{{1, "for Tailoring", false}, {2, "Tailoring", true}}
	items := map[int64]item{1: {name: "Wildvine"}, 2: {name: "Bolt of Linen Cloth"}}
	ny := func(h int) time.Time { return time.Date(2026, 11, 12, h, 0, 0, 0, pricing.PartLocation) }

	// 9 AM: the morning, afternoon and evening are coming. Wildvine's evenings (-40%) beat the cloth's
	// mornings (+30%).
	if tip := tipFor(mine, timings, items, ny(9)); tip == nil || tip.ItemID != 1 || tip.Part != pricing.Evening ||
		tip.Tomorrow || !near(tip.Change, -0.4) {
		t.Errorf("9 AM tip = %+v, want Wildvine this evening", tip)
	}
	// 6 PM, with only the cloth: its mornings are tomorrow.
	if tip := tipFor(mine[1:], timings, items, ny(18)); tip == nil || tip.Part != pricing.Morning || !tip.Tomorrow {
		t.Errorf("6 PM tip = %+v, want the cloth tomorrow morning", tip)
	}
	// 1 PM, with only the cloth: its mornings are behind, and tomorrow's is past the next two parts.
	if tip := tipFor(mine[1:], timings, items, ny(13)); tip != nil {
		t.Errorf("1 PM tip = %+v, want none", tip)
	}
	// A material vendors sell isn't tipped, however cheap it gets: the vendor's price beats it.
	vendored := buildTimings(partRows(3, 10, [4]int64{100, 100, 100, 40}, 30))
	if tip := tipFor([]userItem{{3, "for Tailoring", false}}, vendored,
		map[int64]item{3: {name: "Coarse Thread", vendor: 10}}, ny(9)); tip != nil {
		t.Errorf("tip for a vendor's thread = %+v, want none", tip)
	}
	// Something the user sells is tipped for its dear part, not its cheap one: Wildvine gathered to sell gets
	// its +25% mornings, though its -40% evenings are stronger.
	if tip := tipFor([]userItem{{1, "Herbalism", true}}, timings, items, ny(9)); tip == nil ||
		tip.Part != pricing.Morning || !near(tip.Change, 0.25) {
		t.Errorf("tip for selling Wildvine = %+v, want this morning, 25%% dearer", tip)
	}
}

func TestUserItems(t *testing.T) {
	recipes := []recipe{
		{product: 10, profession: "Tailoring", selected: true, reagents: []reagent{{20, 2}, {10, 1}}},
		{product: 30, profession: "Cooking", selected: false, reagents: []reagent{{40, 1}}}, // not in the digest
	}
	got := userItems(recipes, []gatheredItem{{20, "Herbalism"}, {50, "Herbalism"}})
	want := []userItem{{10, "Tailoring", true}, {20, "Herbalism", true}, {50, "Herbalism", true}}
	if len(got) != len(want) {
		t.Fatalf("userItems = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("userItems[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// withSales gives rows units sold, estimated from sales of their part's snapshots (6 each in partRows).
func withSales(rows []db.ListPartPricesRow, sold, sales int64) []db.ListPartPricesRow {
	for i := range rows {
		rows[i].UnitsSold, rows[i].SalesSnapshots = sold, sales
	}
	return rows
}

func TestBuildTimingsEstimatesUnitsSold(t *testing.T) {
	// 10 sold a part from 5 of its 6 snapshots: 12 a part, 48 a day.
	rows := withSales(partRows(1, 3, [4]int64{100, 125, 100, 60}, 30), 10, 5)
	tm := buildTimings(rows)[1]
	if perDay, ok := tm.Sales(); !ok || !near(perDay, 48) || tm.SoldDays != 3 ||
		!near(tm.Parts[pricing.Evening].Sold, 12) {
		t.Errorf("Sales = %v, %v over %d days, evening %v; want 48 a day over 3, 12 in the evening", perDay, ok,
			tm.SoldDays, tm.Parts[pricing.Evening].Sold)
	}

	// Day 1 has no estimates (before sales were recorded), so it's left out, though its prices count; on day
	// 2 the item had no evening row: none listed, none sold then.
	rows = withSales(partRows(1, 3, [4]int64{100, 125, 100, 60}, 30), 10, 5)
	for i := range 4 {
		rows[i].SalesSnapshots = 0
	}
	rows = append(rows[:7], rows[8:]...)
	tm = buildTimings(rows)[1]
	if tm.Days != 3 || tm.SoldDays != 2 || !near(tm.SoldPerDay, (48+36)/2.0) {
		t.Errorf("%d price days, %d sales days, %v a day; want 3, 2 and the median of 48 and 36", tm.Days,
			tm.SoldDays, tm.SoldPerDay)
	}
	// Half a part's snapshots estimated is enough; fewer and the day doesn't count.
	rows = withSales(partRows(1, 2, [4]int64{100, 125, 100, 60}, 30), 10, 3)
	rows[0].SalesSnapshots = 2
	if tm := buildTimings(rows)[1]; tm.SoldDays != 1 {
		t.Errorf("%d sales days, want 1: day 1's night had 2 of 6 snapshots estimated", tm.SoldDays)
	}
	// One day of estimates isn't enough to show.
	if _, ok := buildTimings(withSales(partRows(1, 1, [4]int64{100, 125, 100, 60}, 30), 10, 6))[1].Sales(); ok {
		t.Errorf("one day of sales estimates shouldn't show; MinSoldDays is %d", MinSoldDays)
	}
}

func TestFlipOfUsesSales(t *testing.T) {
	// 10 a part (3 in the dear morning): the flip resells at most the 3 a morning sells, not 20.
	rows := withSales(partRows(1, 10, [4]int64{100, 125, 100, 60}, 30), 10, 6)
	for i := range rows {
		if pricing.Part(rows[i].Part) == pricing.Morning {
			rows[i].UnitsSold = 3
		}
	}
	f, ok := flipOf(buildTimings(rows)[1])
	if !ok || !f.SalesOK || !near(f.SoldPerDay, 33) || !near(f.SoldWhenDear, 3) || !near(f.resellable(), 3) {
		t.Errorf("flipOf = %+v, %v; want 33 sold a day, 3 in the morning, so 3 resellable", f, ok)
	}
	// Nothing sells when it's dear: no flip.
	for i := range rows {
		if pricing.Part(rows[i].Part) == pricing.Morning {
			rows[i].UnitsSold = 0
		}
	}
	if f, ok := flipOf(buildTimings(rows)[1]); ok {
		t.Errorf("flipOf = %+v; nothing sells in the morning, so there's nobody to resell to", f)
	}
	// Without estimates yet, a flip goes by what's listed, as before.
	f, ok = flipOf(buildTimings(partRows(1, 10, [4]int64{100, 125, 100, 60}, 30))[1])
	if !ok || f.SalesOK || !near(f.resellable(), 20) {
		t.Errorf("flipOf without sales = %+v, %v; want 20 resellable from 30 listed", f, ok)
	}
}
