package trends

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"azeroth-digest/internal/db"
)

// ExportFormat is the addon data file's format version (docs/addon-data.md). It changes only when a reader of the
// old one would misread the new one; new fields go on the end of exportFields instead.
const ExportFormat = 1

// exportFields are the columns of each item's line, in order. docs/addon-data.md says what each one is.
var exportFields = []string{
	"day", "week", "month", "mean", "supply", "supplyMonth", "sold",
	"cheapPart", "cheapChange", "dearPart", "dearChange", "days", "daily",
}

// dailySep separates the days in an item's daily field, which is one field of the comma-separated line.
const dailySep = ";"

// ExportedItem is one item's line in the addon data file. A nil field is unknown: too little history.
type ExportedItem struct {
	ItemID                 int64
	Day, Week, Month, Mean *int64
	Supply, SupplyMonth    *int64
	Sold                   *float64
	CheapPart, CheapChange *int64
	DearPart, DearChange   *int64
	Days                   int64
	// Daily is the item's price each day of the market's DailyFrom window, oldest first, nil on days without one;
	// nil altogether when it has none.
	Daily []*int64
}

// ExportedMarket is one market's items in the addon data file.
type ExportedMarket struct {
	Market
	// Latest is the newest snapshot behind the items; zero when the market has none.
	Latest time.Time
	// DailyFrom is the first of the monthDays days (UTC) the items' Daily prices cover, the 30 before today.
	DailyFrom time.Time
	Items     []ExportedItem // by item ID
}

// exportGearDays is how many of the 30 days before today an item sold as single auctions (gear that no recipe
// makes, recipes, librams) needs a price on before it's in the export: as many as a 7-day median needs.
const exportGearDays = minWeekDays

// Export reads every market's history for the addon, with the same numbers the digest, /timing and /flips use:
// each commodity and crafted item with time-of-day history, and each other item sold as single auctions with a
// price on exportGearDays of the last 30 days (its plain variant: no random suffixes), which has prices but no
// time of day or sales.
func (a *Analyzer) Export(ctx context.Context, now time.Time) ([]ExportedMarket, error) {
	q := db.New(a.DB)
	out := make([]ExportedMarket, 0, len(Markets))
	for _, m := range Markets {
		em, err := a.exportMarket(ctx, q, m, now)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Name, err)
		}
		out = append(out, em)
	}
	return out, nil
}

func (a *Analyzer) exportMarket(ctx context.Context, q *db.Queries, m Market, now time.Time) (ExportedMarket, error) {
	em := ExportedMarket{Market: m}
	timings, err := loadTimings(ctx, q, a.Region, m.AuctionHouse, now, nil)
	if err != nil {
		return em, err
	}
	ids, err := a.exportIDs(ctx, q, m, now, timings)
	if err != nil {
		return em, err
	}
	series, _, rows, _, err := loadSeries(ctx, q, a.Region, m.AuctionHouse, ids, now)
	if err != nil {
		return em, err
	}
	from, daily, err := dailyHistory(rows, now)
	if err != nil {
		return em, err
	}
	em.DailyFrom = from
	latest, err := q.LatestMarketSnapshots(ctx, db.LatestMarketSnapshotsParams{
		Region: a.Region, AuctionHouseID: m.AuctionHouse,
	})
	if err != nil {
		return em, fmt.Errorf("newest snapshots: %w", err)
	}
	for _, s := range latest {
		if s.LastModified.After(em.Latest) {
			em.Latest = s.LastModified
		}
	}

	em.Items = make([]ExportedItem, 0, len(ids))
	for _, id := range ids {
		s := series[id]
		it := ExportedItem{ItemID: id, Daily: daily[id]}
		it.Day, it.Week, it.Month = statPrice(s[Now]), statPrice(s[Week]), statPrice(s[Month])
		if s[Month].OK {
			it.Mean = ptr(s[Month].Mean)
		}
		it.Supply, it.SupplyMonth = supply(s[Now]), supply(s[Month])
		if t := timings[id]; t != nil { // none for gear without time-of-day history
			it.addTiming(t)
		}
		em.Items = append(em.Items, it)
	}
	return em, nil
}

// exportIDs are the market's items to export, by ID: those with time-of-day history (timings), and the gear
// with a price on exportGearDays.
func (a *Analyzer) exportIDs(ctx context.Context, q *db.Queries, m Market, now time.Time, timings map[int64]*Timing) (
	[]int64, error,
) {
	gear, err := q.ListAuctionItemsWithHistory(ctx, db.ListAuctionItemsWithHistoryParams{
		Region: a.Region, AuctionHouseID: m.AuctionHouse, SinceDay: monthStart(now).Format(time.DateOnly),
		MinDays: exportGearDays,
	})
	if err != nil {
		return nil, fmt.Errorf("gear with history: %w", err)
	}
	ids := make([]int64, 0, len(timings)+len(gear))
	for id := range timings {
		ids = append(ids, id)
	}
	for _, id := range gear {
		if timings[id] == nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// addTiming fills in the item's time-of-day history: its days, sales and pattern.
func (it *ExportedItem) addTiming(t *Timing) {
	it.Days = int64(t.Days)
	if sold, ok := t.Sales(); ok {
		it.Sold = ptr(math.Round(sold*10) / 10)
	}
	lo, hi := t.Pattern()
	if lo.OK {
		it.CheapPart, it.CheapChange = ptr(int64(lo.Part)), ptr(int64(math.Round(lo.Change*100)))
	}
	if hi.OK {
		it.DearPart, it.DearChange = ptr(int64(hi.Part)), ptr(int64(math.Round(hi.Change*100)))
	}
}

// dailyHistory is the items' price each day over the monthDays days before today (UTC), for the addon's charts,
// from the daily rows loadSeries read: the same daily prices (the median of each hour's cheapest buyout) the
// week and month medians come from. It returns the first of those days, and each item's prices oldest first,
// nil on a day without one. An item with no price on any of the days isn't in the map.
func dailyHistory(rows []db.ListDailyPricesRow, now time.Time) (time.Time, map[int64][]*int64, error) {
	from := monthStart(now)
	out := map[int64][]*int64{}
	for _, r := range rows {
		if !r.MinUnitBuyout.Valid {
			continue
		}
		day, err := time.Parse(time.DateOnly, r.Day)
		if err != nil {
			return from, nil, fmt.Errorf("daily price of %d: day %q: %w", r.ItemID, r.Day, err)
		}
		i := int(day.Sub(from) / (24 * time.Hour))
		if i < 0 || i >= monthDays { // today's, not summarized yet
			continue
		}
		if out[r.ItemID] == nil {
			out[r.ItemID] = make([]*int64, monthDays)
		}
		out[r.ItemID][i] = ptr(r.MinUnitBuyout.Int64)
	}
	return from, out, nil
}

func ptr[T any](v T) *T { return &v }

// statPrice is a window's price, or nil without enough data.
func statPrice(s Stat) *int64 {
	if !s.OK {
		return nil
	}
	return ptr(s.Price)
}

// supply is a window's average units listed, rounded, or nil when the window had too few hours or days to say
// (a Stat with no data at all has zero supply and isn't OK).
func supply(s Stat) *int64 {
	if !s.OK && s.Supply == 0 {
		return nil
	}
	return ptr(int64(math.Round(s.Supply)))
}

// ExportLua writes the markets as the addon's data file (docs/addon-data.md), built at generated.
func ExportLua(region string, generated time.Time, markets []ExportedMarket) []byte {
	return ExportLuaWith(region, generated, markets, nil)
}

// ExportLuaWith is ExportLua with more fields of AzerothDigestData after the markets: extra is their Lua,
// each line ending in a comma (a user's digest).
func ExportLuaWith(region string, generated time.Time, markets []ExportedMarket, extra []byte) []byte {
	var b bytes.Buffer
	b.WriteString("-- Azeroth Digest price history. Don't edit: `azeroth-digest addon sync` replaces it.\n")
	b.WriteString("AzerothDigestData = {\n")
	fmt.Fprintf(&b, "  format = %d,\n  generated = %d,\n  region = %s,\n  markets = {\n",
		ExportFormat, generated.Unix(), strconv.Quote(region))
	for _, m := range markets {
		fmt.Fprintf(&b, "    {\n      name = %s, ruleset = %d, faction = %s, auctionHouse = %d,\n",
			strconv.Quote(m.Name), m.Ruleset, strconv.Quote(m.Faction), m.AuctionHouse)
		if !m.Latest.IsZero() {
			fmt.Fprintf(&b, "      latest = %d,\n", m.Latest.Unix())
		}
		if !m.DailyFrom.IsZero() {
			fmt.Fprintf(&b, "      dailyFrom = %d,\n", m.DailyFrom.Unix())
		}
		b.WriteString("      fields = {")
		for i, f := range exportFields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(f))
		}
		b.WriteString("},\n      items = {\n")
		for _, it := range m.Items {
			fmt.Fprintf(&b, "        [%d] = \"%s\",\n", it.ItemID, it.Line())
		}
		b.WriteString("      },\n    },\n")
	}
	b.WriteString("  },\n")
	b.Write(extra)
	b.WriteString("}\n")
	return b.Bytes()
}

// Line is the item's values in exportFields order, comma separated, empty where unknown.
func (it ExportedItem) Line() string {
	vals := []string{
		intVal(it.Day), intVal(it.Week), intVal(it.Month), intVal(it.Mean),
		intVal(it.Supply), intVal(it.SupplyMonth), floatVal(it.Sold),
		intVal(it.CheapPart), intVal(it.CheapChange), intVal(it.DearPart), intVal(it.DearChange),
		strconv.FormatInt(it.Days, 10), dailyVal(it.Daily),
	}
	var b bytes.Buffer
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(v)
	}
	return b.String()
}

// dailyVal is an item's daily prices separated by dailySep, empty for a day without one; "" for none at all.
func dailyVal(days []*int64) string {
	vals := make([]string, len(days))
	for i, v := range days {
		vals[i] = intVal(v)
	}
	return strings.Join(vals, dailySep)
}

func intVal(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func floatVal(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}
