package trends

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/db"
)

// Window is a stretch of time an item's price and supply are summarized over.
type Window int

const (
	Now       Window = iota // the last 24 hours
	Yesterday               // the 24 hours before that
	Week                    // the 7 days before today (UTC)
	Month                   // the 30 days before today (UTC)
)

// Compared are the windows the current one is compared with, in the order the digest shows them.
var Compared = []Window{Yesterday, Week, Month}

// Label is how the digest names a comparison with the window.
func (w Window) Label() string {
	switch w {
	case Yesterday:
		return "yesterday"
	case Week:
		return "7 days"
	case Month:
		return "30 days"
	default:
		return "now"
	}
}

const (
	weekDays  = 7
	monthDays = 30
	// minNowHours and minYesterdayHours are how many hourly snapshots the 24-hour windows need: a few hours say
	// what something costs, but a comparison needs most of a day. minWeekDays and minMonthDays are the same for
	// summarized days.
	minNowHours       = 6
	minYesterdayHours = 12
	minWeekDays       = 4
	minMonthDays      = 15
)

// Stat is an item over one window: the median of its cheapest buyout per hour (or per day, for Week and Month),
// and the average units listed, counting hours or days it wasn't listed as none. OK is false when the window
// doesn't have enough data: too few hours or days recorded, or the item listed in fewer than half of them.
type Stat struct {
	Price int64
	// Mean is the mean of the same hourly or daily prices, rounded to the copper.
	Mean   int64
	Supply float64
	OK     bool
}

// Series is an item's stats over every window.
type Series [Month + 1]Stat

// PriceChange is the fractional price change from window w to now; ok is false if either lacks data.
func (s Series) PriceChange(w Window) (float64, bool) {
	now, then := s[Now], s[w]
	if !now.OK || !then.OK || then.Price == 0 {
		return 0, false
	}
	return float64(now.Price-then.Price) / float64(then.Price), true
}

// SupplyChange is the fractional change in units listed from window w to now.
func (s Series) SupplyChange(w Window) (float64, bool) {
	now, then := s[Now], s[w]
	if !now.OK || !then.OK || then.Supply == 0 {
		return 0, false
	}
	return (now.Supply - then.Supply) / then.Supply, true
}

// point is one hour's or day's record of an item.
type point struct {
	price    sql.NullInt64
	quantity float64
}

// loadSeries reads every window for the items on one auction house. history is false when the auction house
// has too few hours recorded in the last 24 for any item to have a price.
// The month's daily rows it read are returned too, for the addon's daily history (dailyHistory).
func loadSeries(ctx context.Context, q *db.Queries, region string, ah int64, items []int64, now time.Time) (
	map[int64]Series, dailyPrices, []db.ListDailyPricesRow, bool, error,
) {
	out := make(map[int64]Series, len(items))
	now = now.UTC()
	nowHours, err := loadHourly(ctx, q, region, ah, items, now, out)
	if err != nil {
		return nil, nil, nil, false, err
	}
	daily, rows, err := loadDaily(ctx, q, region, ah, items, now, out)
	if err != nil {
		return nil, nil, nil, false, err
	}
	return out, daily, rows, nowHours >= minNowHours, nil
}

// monthStart is the first of the monthDays summarized days before now's (UTC): the Month window's days, and the
// addon's daily history.
func monthStart(now time.Time) time.Time {
	return now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -monthDays)
}

// dailyPrices is the items' daily prices (the median of each hour's cheapest buyout) over the last
// ConsistencyDays summarized days, by day (YYYY-MM-DD, UTC) and item.
type dailyPrices map[string]map[int64]int64

func (d dailyPrices) add(r db.ListDailyPricesRow) {
	if !r.MinUnitBuyout.Valid {
		return
	}
	if d[r.Day] == nil {
		d[r.Day] = map[int64]int64{}
	}
	d[r.Day][r.ItemID] = r.MinUnitBuyout.Int64
}

// loadHourly fills the Now and Yesterday windows and returns how many hours the Now window recorded.
func loadHourly(ctx context.Context, q *db.Queries, region string, ah int64, items []int64, now time.Time,
	out map[int64]Series,
) (int, error) {
	since := now.Add(-48 * time.Hour)
	snaps, err := q.ListMarketSnapshots(ctx, db.ListMarketSnapshotsParams{
		Region: region, AuctionHouseID: ah, Since: since,
	})
	if err != nil {
		return 0, fmt.Errorf("list snapshots: %w", err)
	}
	// Auctions and commodities publish together each hour, and an item is in one or the other, so a window's
	// expected count is its distinct publication hours.
	hours := [2]map[time.Time]bool{{}, {}} // Now, Yesterday
	window := func(t time.Time) (int, bool) {
		switch {
		case !t.Before(now.Add(-24*time.Hour)) && t.Before(now.Add(time.Minute)):
			return int(Now), true
		case !t.Before(since):
			return int(Yesterday), true
		}
		return 0, false
	}
	for _, s := range snaps {
		if w, ok := window(s.LastModified); ok {
			hours[w][s.LastModified.UTC().Truncate(time.Hour)] = true
		}
	}

	if len(items) == 0 {
		return len(hours[Now]), nil
	}
	rows, err := q.ListHourlyPrices(ctx, db.ListHourlyPricesParams{
		Region: region, AuctionHouseID: ah, Since: since, ItemIds: items,
	})
	if err != nil {
		return 0, fmt.Errorf("list hourly prices: %w", err)
	}
	points := map[int64]*[2][]point{}
	for _, r := range rows {
		w, ok := window(r.LastModified)
		if !ok {
			continue
		}
		p, ok := points[r.ItemID]
		if !ok {
			p = &[2][]point{}
			points[r.ItemID] = p
		}
		p[w] = append(p[w], point{r.MinUnitBuyout, float64(r.Quantity)})
	}
	for id, p := range points {
		s := out[id]
		s[Now] = summarize(p[Now], len(hours[Now]), minNowHours)
		s[Yesterday] = summarize(p[Yesterday], len(hours[Yesterday]), minYesterdayHours)
		out[id] = s
	}
	return len(hours[Now]), nil
}

func loadDaily(ctx context.Context, q *db.Queries, region string, ah int64, items []int64, now time.Time,
	out map[int64]Series,
) (dailyPrices, []db.ListDailyPricesRow, error) {
	daily := dailyPrices{}
	if len(items) == 0 {
		return daily, nil, nil
	}
	today := now.Truncate(24 * time.Hour)
	dayOf := func(back int) string { return today.AddDate(0, 0, -back).Format(time.DateOnly) }
	monthFrom, weekStart := monthStart(now).Format(time.DateOnly), dayOf(weekDays)
	todayText := today.Format(time.DateOnly)

	rolled, err := q.ListRolledUpDaysSince(ctx, db.ListRolledUpDaysSinceParams{Region: region, SinceDay: monthFrom})
	if err != nil {
		return nil, nil, fmt.Errorf("list summarized days: %w", err)
	}
	var weekCount, monthCount int
	for _, d := range rolled {
		if d < todayText {
			monthCount++
			if d >= weekStart {
				weekCount++
			}
		}
	}

	rows, err := q.ListDailyPrices(ctx, db.ListDailyPricesParams{
		Region: region, AuctionHouseID: ah, SinceDay: monthFrom, ItemIds: items,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list daily prices: %w", err)
	}
	consistencyStart := dayOf(ConsistencyDays)
	week, month := map[int64][]point{}, map[int64][]point{}
	for _, r := range rows {
		if r.Day >= todayText {
			continue
		}
		if r.Day >= consistencyStart {
			daily.add(r)
		}
		p := point{r.MinUnitBuyout, r.Quantity}
		month[r.ItemID] = append(month[r.ItemID], p)
		if r.Day >= weekStart {
			week[r.ItemID] = append(week[r.ItemID], p)
		}
	}
	for id, p := range month {
		s := out[id]
		s[Week] = summarize(week[id], weekCount, minWeekDays)
		s[Month] = summarize(p, monthCount, minMonthDays)
		out[id] = s
	}
	return daily, rows, nil
}

// summarize turns a window's points into a Stat. expected is how many hours or days the window recorded; it
// needs at least minExpected of them, and the item priced in at least half.
func summarize(points []point, expected, minExpected int) Stat {
	if expected < max(minExpected, 1) {
		return Stat{}
	}
	var (
		prices []int64
		total  float64
	)
	for _, p := range points {
		total += p.quantity
		if p.price.Valid {
			prices = append(prices, p.price.Int64)
		}
	}
	st := Stat{Supply: total / float64(expected)}
	if len(prices)*2 < expected {
		return st
	}
	slices.Sort(prices)
	st.Price, st.OK = prices[(len(prices)-1)/2], true
	var sum float64
	for _, p := range prices {
		sum += float64(p)
	}
	st.Mean = int64(math.Round(sum / float64(len(prices))))
	return st
}
