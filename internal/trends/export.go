package trends

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"azeroth-digest/internal/db"
)

// ExportFormat is the addon data file's format version (docs/addon-data.md). It changes only when a reader of the
// old one would misread the new one; new fields go on the end of exportFields instead.
const ExportFormat = 1

// exportFields are the columns of each item's line, in order. docs/addon-data.md says what each one is.
var exportFields = []string{
	"day", "week", "month", "mean", "supply", "supplyMonth", "sold",
	"cheapPart", "cheapChange", "dearPart", "dearChange", "days",
}

// ExportedItem is one item's line in the addon data file. A nil field is unknown: too little history.
type ExportedItem struct {
	ItemID                 int64
	Day, Week, Month, Mean *int64
	Supply, SupplyMonth    *int64
	Sold                   *float64
	CheapPart, CheapChange *int64
	DearPart, DearChange   *int64
	Days                   int64
}

// ExportedMarket is one market's items in the addon data file.
type ExportedMarket struct {
	Market
	// Latest is the newest snapshot behind the items; zero when the market has none.
	Latest time.Time
	Items  []ExportedItem // by item ID
}

// Export reads every market's history for the addon: each commodity and crafted item with time-of-day history,
// with the same numbers the digest, /timing and /flips use.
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
	ids := make([]int64, 0, len(timings))
	for id := range timings {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	series, _, _, err := loadSeries(ctx, q, a.Region, m.AuctionHouse, ids, now)
	if err != nil {
		return em, err
	}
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
		t, s := timings[id], series[id]
		it := ExportedItem{ItemID: id, Days: int64(t.Days)}
		it.Day, it.Week, it.Month = statPrice(s[Now]), statPrice(s[Week]), statPrice(s[Month])
		if s[Month].OK {
			it.Mean = ptr(s[Month].Mean)
		}
		it.Supply, it.SupplyMonth = supply(s[Now]), supply(s[Month])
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
		em.Items = append(em.Items, it)
	}
	return em, nil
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
	b.WriteString("  },\n}\n")
	return b.Bytes()
}

// Line is the item's values in exportFields order, comma separated, empty where unknown.
func (it ExportedItem) Line() string {
	vals := []string{
		intVal(it.Day), intVal(it.Week), intVal(it.Month), intVal(it.Mean),
		intVal(it.Supply), intVal(it.SupplyMonth), floatVal(it.Sold),
		intVal(it.CheapPart), intVal(it.CheapChange), intVal(it.DearPart), intVal(it.DearChange),
		strconv.FormatInt(it.Days, 10),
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
