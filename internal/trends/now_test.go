package trends

import (
	"database/sql"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// nowFixture is planFixture's potion with the newest snapshot's prices: the potion at 1g 20s (20% over its
// usual 1g) and the herb at 40s (20% under its usual 50s), herbs listed.
func nowFixture(herbListed int64) (*marketData, *recipe) {
	rc, items, timings := planFixture(30)
	series := map[int64]Series{10: stats(10000, 0), 20: stats(5000, 0)}
	at := time.Date(2026, 11, 12, 14, 22, 0, 0, time.UTC)
	latest := &latestPrices{at: at, prices: map[int64]db.ListSnapshotItemPricesRow{
		10: {ItemID: 10, MinUnitBuyout: sql.NullInt64{Int64: 12000, Valid: true}, Quantity: 50},
		20: {ItemID: 20, MinUnitBuyout: sql.NullInt64{Int64: 4000, Valid: true}, Quantity: herbListed},
	}}
	md := &marketData{items: items, timings: timings, latest: latest,
		pricer: newPricer([]recipe{*rc}, items, series)}
	return md, rc
}

func TestRightNow(t *testing.T) {
	md, rc := nowFixture(100)
	r := md.rightNow(rc)
	if r == nil {
		t.Fatal("no right now")
	}
	// Materials: 2 herbs at 40s and the vendor's 10s thread, 90s against a usual 1g 10s. The potion fetches
	// 1g 14s after the cut against a usual 95s.
	if r.Cost != 9000 || r.UsualCost != 11000 || r.Sell != 11400 || r.UsualSell != 9500 || !r.BuyOK || !r.SellOK {
		t.Errorf("right now = %+v", r)
	}
	if ch, _ := r.BuyChange(); !r.BuyNow() || !near(ch, 9000.0/11000-1) {
		t.Errorf("buy change %v: want a good time to buy", ch)
	}
	if !r.SellNow() || r.HoldNow() || r.Gain() != 2000 {
		t.Errorf("sell now %v, hold %v, gain %d: want a good time to sell, gaining 20s on the materials",
			r.SellNow(), r.HoldNow(), r.Gain())
	}
	if profit, ok := r.Profit(); !ok || profit != 2400 || r.UsualProfit() != -1500 {
		t.Errorf("profit now %d (%v), usually %d", profit, ok, r.UsualProfit())
	}
}

func TestRightNowTargets(t *testing.T) {
	md, rc := nowFixture(100)
	r := md.rightNow(rc)
	// The potion's good price is its usual morning (1g 50s); break-even 1g 10s / 0.95.
	p := r.Product
	if p.Good != 15000 || !p.GoodPartOK || p.GoodPart != pricing.Morning || !p.LimitOK || p.Limit != 11579 {
		t.Errorf("product = %+v", p)
	}
	herb, thread := r.Materials[0], r.Materials[1]
	// The herb's good price is its usual evening, 30s; it breaks even at (95s − 10s) / 2.
	if herb.Fixed || herb.Now != 4000 || herb.Usual != 5000 || herb.Good != 3000 || !herb.GoodPartOK ||
		herb.GoodPart != pricing.Evening || herb.Limit != 4250 || herb.Thin() {
		t.Errorf("herb = %+v", herb)
	}
	if !thread.Fixed || thread.Vendor != 1000 || thread.Now != 1000 || thread.Usual != 1000 || thread.Thin() {
		t.Errorf("thread = %+v", thread)
	}
}

func TestRightNowGuardrails(t *testing.T) {
	// Too few herbs listed to buy 5 crafts' worth: cheap, but not a good time to buy.
	md, rc := nowFixture(8)
	if r := md.rightNow(rc); r == nil || r.BuyNow() || !r.Materials[0].Thin() {
		t.Errorf("right now = %+v: want not a good time to buy, with the herb thin", r)
	}
	// The herb isn't listed now: no cost now, but the potion still sells.
	md, rc = nowFixture(100)
	delete(md.latest.prices, 20)
	if r := md.rightNow(rc); r == nil || r.BuyOK || r.BuyNow() || !r.SellNow() {
		t.Errorf("right now = %+v: want no cost now and a good time to sell", r)
	}
	// Without the newest snapshot or the product's prices by part of day, there's nothing to say.
	md, rc = nowFixture(100)
	md.latest = nil
	if r := md.rightNow(rc); r != nil {
		t.Errorf("right now = %+v without a snapshot", r)
	}
	md, rc = nowFixture(100)
	delete(md.timings, 10)
	if r := md.rightNow(rc); r != nil {
		t.Errorf("right now = %+v without the potion's timing", r)
	}
}

func TestUsualNowComparesLikeWithLike(t *testing.T) {
	// Three old days priced by the cheapest unit at 1g, then two by the 25th percentile at 2g: the usual is
	// the 25th percentile's, from those two only.
	tm := &Timing{ByDay: map[string]DayPrices{
		"2026-11-01": {Usual: 10000}, "2026-11-02": {Usual: 10000}, "2026-11-03": {Usual: 10000},
		"2026-11-04": {Usual: 20000, P25: true}, "2026-11-05": {Usual: 21000, P25: true},
	}}
	if usual, p25, ok := tm.usualNow(); !ok || !p25 || usual != 20500 {
		t.Errorf("usualNow = %v, %v, %v; want 2g 5s from the 25th percentile days", usual, p25, ok)
	}
	// Of the latest RecentDays, the median.
	tm.ByDay["2026-11-06"] = DayPrices{Usual: 30000, P25: true}
	if usual, _, _ := tm.usualNow(); usual != 21000 {
		t.Errorf("usualNow = %v, want the median of the last 3 days", usual)
	}
	// One day isn't enough.
	if _, _, ok := (&Timing{ByDay: map[string]DayPrices{"2026-11-06": {Usual: 1, P25: true}}}).usualNow(); ok {
		t.Error("one day: no usual price")
	}
}
