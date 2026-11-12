package trends

import (
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// planFixture: a potion (10) from 2 herbs (20, cheap in the evening) and a vendor's thread (30, 10s), most expensive
// in the morning. At usual prices it loses money: 1g × 0.95 − (2 × 50s + 10s) = −15s.
func planFixture(herbListed float64) (*recipe, map[int64]item, map[int64]*Timing) {
	rc := &recipe{id: 1, product: 10, makes: 1, reagents: []reagent{{20, 2}, {30, 1}}}
	items := map[int64]item{10: {name: "Potion"}, 20: {name: "Herb"}, 30: {name: "Thread", vendor: 1000}}
	timings := buildTimings(append(partRows(10, 10, [4]int64{10000, 15000, 10000, 10000}, 30),
		partRows(20, 10, [4]int64{5000, 5000, 5000, 3000}, herbListed)...))
	return rc, items, timings
}

func TestPlanForTimesBuyingAndSelling(t *testing.T) {
	rc, items, timings := planFixture(30)
	plan := planFor(rc, items, timings)
	if plan == nil {
		t.Fatal("no plan")
	}
	// Buy herbs in the evening (2 × 30s + 10s = 70s), sell the next morning (1g 50s × 0.95 = 1g 42.5s):
	// 72.5s a craft, 87.5s over usual, on each of the 9 days with a next morning.
	if plan.Buy != pricing.Evening || plan.Sell != pricing.Morning || !plan.NextDay || plan.Profit != 7250 ||
		plan.Usual != -1500 || plan.Gain != 8750 || plan.Held != 9 || plan.Days != 9 {
		t.Errorf("plan = %+v", plan)
	}
	if len(plan.Materials) != 2 {
		t.Fatalf("materials = %+v", plan.Materials)
	}
	herb, thread := plan.Materials[0], plan.Materials[1]
	if herb.Item != "Herb" || herb.Vendor != 0 || !near(herb.Change, -0.4) || herb.Listed != 30 ||
		!near(herb.Share, 100.0/110) {
		t.Errorf("herb = %+v", herb)
	}
	if thread.Vendor != 1000 || !near(thread.Share, 10.0/110) {
		t.Errorf("thread = %+v", thread)
	}
}

func TestPlanForGuardrails(t *testing.T) {
	// Too few herbs listed in the evening to buy 5 crafts' worth (10).
	if rc, items, timings := planFixture(8); planFor(rc, items, timings) != nil {
		t.Error("a plan needs its materials listed in the buy part")
	}
	// The product has no prices by part of day (gear, say).
	rc, items, timings := planFixture(30)
	delete(timings, 10)
	if planFor(rc, items, timings) != nil {
		t.Error("no product timing, no plan")
	}
	// A material with neither prices nor a vendor.
	rc, items, timings = planFixture(30)
	delete(timings, 20)
	if planFor(rc, items, timings) != nil {
		t.Error("an unpriced material, no plan")
	}
	// Sales estimates say nothing sells in the morning.
	rc, items, _ = planFixture(30)
	timings = buildTimings(append(withSales(partRows(10, 10, [4]int64{10000, 15000, 10000, 10000}, 30), 0, 6),
		partRows(20, 10, [4]int64{5000, 5000, 5000, 3000}, 30)...))
	if plan := planFor(rc, items, timings); plan != nil && plan.Sell == pricing.Morning {
		t.Errorf("plan = %+v: nothing sells in the morning", plan)
	}
	// The gain doesn't hold: on half the days the evening herbs cost more than usual.
	rows := partRows(20, 10, [4]int64{5000, 5000, 5000, 3000}, 30)
	for d := 0; d < 10; d += 2 {
		rows[d*4+3].MinUnitBuyout.Int64 = 9000
	}
	timings = buildTimings(append(partRows(10, 10, [4]int64{10000, 10000, 10000, 10000}, 30), rows...))
	if plan := planFor(rc, items, timings); plan != nil {
		t.Errorf("plan = %+v: it beat usual prices on only half the days", plan)
	}
	// A plan worth only coppers isn't worth showing: the same potion at a hundredth of the prices.
	timings = buildTimings(append(partRows(10, 10, [4]int64{100, 150, 100, 100}, 30),
		partRows(20, 10, [4]int64{50, 50, 50, 30}, 30)...))
	items[30] = item{name: "Thread", vendor: 10}
	if plan := planFor(rc, items, timings); plan != nil {
		t.Errorf("plan = %+v: +88c a craft is under planMinGainCopper", plan)
	}
}

func TestCraftLiquidity(t *testing.T) {
	c := Craft{Makes: 2, Listed: 600, SoldPerDay: 300, SoldOK: true}
	c.Profit[Now] = 100
	// A tenth of 300 is 30, capped at 20 units: 10 crafts at 100.
	if perDay, ok := c.ProfitPerDay(); !ok || perDay != 1000 {
		t.Errorf("ProfitPerDay = %d, %v; want 1000", perDay, ok)
	}
	if days, ok := c.DaysOfStock(); !ok || !near(days, 2) {
		t.Errorf("DaysOfStock = %v, %v; want 2", days, ok)
	}
	c.SoldPerDay = 0.2
	if _, ok := c.DaysOfStock(); ok {
		t.Error("days of stock for something that hardly sells")
	}
	c.SoldOK = false
	if _, ok := c.ProfitPerDay(); ok {
		t.Error("profit per day without sales estimates")
	}
}

// weekRows is an item's rows over days from Monday 2 November, the same price in every part of a day, priced by
// the day of the week.
func weekRows(item int64, days int, price func(time.Weekday) int64, quantity float64) []db.ListPartPricesRow {
	rows := partRows(item, days, [4]int64{}, quantity)
	for i := range rows {
		d, _ := time.Parse(time.DateOnly, rows[i].Day)
		rows[i].MinUnitBuyout.Int64 = price(d.Weekday())
	}
	return rows
}

// weekFixture: the potion of planFixture, usually 1g but 1g 30s on Saturdays, from herbs usually 50s but 30s on
// Tuesdays, over the given days.
func weekFixture(days int, herbListed float64) (*recipe, map[int64]item, map[int64]*Timing) {
	rc, items, _ := planFixture(30)
	potion := func(d time.Weekday) int64 {
		if d == time.Saturday {
			return 13000
		}
		return 10000
	}
	herb := func(d time.Weekday) int64 {
		if d == time.Tuesday {
			return 3000
		}
		return 5000
	}
	return rc, items, buildTimings(append(weekRows(10, days, potion, 30), weekRows(20, days, herb, herbListed)...))
}

func TestWeekPlanForTimesTheWeek(t *testing.T) {
	rc, items, timings := weekFixture(21, 30)
	plan := weekPlanFor(rc, items, timings)
	if plan == nil {
		t.Fatal("no plan by day of the week")
	}
	// Buy herbs on Tuesdays (2 × 30s + 10s = 70s), sell on Saturdays (1g 30s × 0.95 = 1g 23.5s): 53.5s a craft.
	// At the week's usual prices it's 95s − 1g 10s = −15s, so +68.5s, on each of the 3 weeks.
	if plan.Buy != time.Tuesday || plan.Sell != time.Saturday || plan.SameDay() || plan.Profit != 5350 ||
		plan.Usual != -1500 || plan.Gain != 6850 || plan.Held != 3 || plan.Weeks != 3 {
		t.Errorf("plan = %+v", plan)
	}

	if rc, items, timings := weekFixture(WeekPlanDays-1, 30); weekPlanFor(rc, items, timings) != nil {
		t.Errorf("a plan by day of the week needs %d days", WeekPlanDays)
	}
	if rc, items, timings := weekFixture(21, 8); weekPlanFor(rc, items, timings) != nil {
		t.Error("a plan by day of the week needs its materials usually listed")
	}
	// Every day alike: no day of the week beats the week.
	rc, items, _ = planFixture(30)
	timings = buildTimings(append(partRows(10, 21, [4]int64{10000, 10000, 10000, 10000}, 30),
		partRows(20, 21, [4]int64{5000, 5000, 5000, 5000}, 30)...))
	if plan := weekPlanFor(rc, items, timings); plan != nil {
		t.Errorf("plan = %+v from flat prices", plan)
	}
}
