package trends_test

import (
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/trends"
)

func TestExport(t *testing.T) {
	a := partsFixture(t)
	// A daily row for today, which a rollup in progress could leave: not in the daily prices.
	exec(t, a.DB, `INSERT INTO item_prices_daily (region, auction_house_id, kind, item_id, bonus_lists, day,
		min_unit_buyout, median_unit_buyout, quantity, snapshots, day_snapshots)
		VALUES ('us', 113, 'auctions', 2589, '', '2026-11-20', 999, 999, 40, 12, 12)`)
	markets, err := a.Export(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(markets) != 1 || markets[0].Name != "PvP Horde" || markets[0].AuctionHouse != 113 {
		t.Fatalf("markets = %+v, want PvP Horde alone", markets)
	}
	m := markets[0]
	if want := now.Add(-time.Hour + 17*time.Minute); !m.Latest.Equal(want) {
		t.Errorf("latest = %v, want the newest snapshot, %v", m.Latest, want)
	}
	if want := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC); !m.DailyFrom.Equal(want) {
		t.Errorf("daily from = %v, want the 30 days before today, from %v", m.DailyFrom, want)
	}
	// Every item with time-of-day history, by ID.
	var ids []int64
	byID := map[int64]trends.ExportedItem{}
	for _, it := range m.Items {
		ids = append(ids, it.ItemID)
		byID[it.ItemID] = it
	}
	if want := []int64{777, 2320, 2512, 2589, 2728, 2996, 17056}; !equalIDs(ids, want) {
		t.Fatalf("items = %v, want %v", ids, want)
	}

	// Linen Cloth: 20c the last day and the five summarized days; too few days for 30; 40 listed; 48 sold a day;
	// evenings 40% under the day's usual price and mornings 25% over, on 10 days. Daily: nothing until the five
	// summarized days at the end, and not today's.
	got := byID[2589].Line()
	if want := "20,20,,,40,,48,3,-40,1,25,10," + strings.Repeat(";", 25) + "20;20;20;20;20"; got != want {
		t.Errorf("Linen Cloth = %q, want %q", got, want)
	}
	// The quest page has parts but no hourly or daily prices: only its sales and pattern.
	if got, want := byID[2728].Line(), ",,,,,,48,3,-40,1,25,10,"; got != want {
		t.Errorf("quest page = %q, want %q", got, want)
	}
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestExportLua(t *testing.T) {
	day, sold, a, b := int64(1234), 840.5, int64(1200), int64(1250)
	body := string(trends.ExportLua("us", time.Unix(1763820000, 0), []trends.ExportedMarket{{
		Market: trends.Markets[0], Latest: time.Unix(1763817420, 0), DailyFrom: time.Unix(1761004800, 0),
		Items: []trends.ExportedItem{
			{ItemID: 2589, Day: &day, Sold: &sold, Days: 27, Daily: []*int64{&a, nil, &b}},
			{ItemID: 2592},
		},
	}}))
	for _, want := range []string{
		"-- Azeroth Digest price history.", // what addon sync checks for
		"AzerothDigestData = {",
		"format = 1,",
		"generated = 1763820000,",
		`region = "us",`,
		`name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113,`,
		"latest = 1763817420,",
		"dailyFrom = 1761004800,",
		`fields = {"day", "week", "month", "mean", "supply", "supplyMonth", "sold", "cheapPart", "cheapChange", ` +
			`"dearPart", "dearChange", "days", "daily"},`,
		`[2589] = "1234,,,,,,840.5,,,,,27,1200;;1250",`,
		`[2592] = ",,,,,,,,,,,0,",`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("data file lacks %q:\n%s", want, body)
		}
	}
	if !strings.HasPrefix(body, "-- Azeroth Digest price history.") {
		t.Error("data file doesn't start with its header line")
	}
}

func TestStarterGroups(t *testing.T) {
	a := partsFixture(t)
	// Linen and its bolt are cloth (whatever the fixture had them as). Wool Cloth has no history, so it isn't in
	// the export or a group.
	exec(t, a.DB, `INSERT OR REPLACE INTO items (item_id, name, quality, item_class_id, item_subclass_id, purchase_price,
		sell_price, binding, fetched_at) VALUES
		(2589, 'Linen Cloth', 'COMMON', 7, 5, 0, 13, '', '2026-11-07 00:00:00+00:00'),
		(2996, 'Bolt of Linen Cloth', 'COMMON', 7, 5, 0, 40, '', '2026-11-07 00:00:00+00:00'),
		(2592, 'Wool Cloth', 'COMMON', 7, 5, 0, 33, '', '2026-11-07 00:00:00+00:00')`)
	markets, err := a.Export(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := a.StarterGroups(t.Context(), markets)
	if err != nil {
		t.Fatal(err)
	}
	// Coarse Thread is cloth as well; the feather, arrow and quest page are in no starter group's class.
	if len(groups) != 1 || groups[0].Name != "Cloth" || !equalIDs(groups[0].Items, []int64{2320, 2589, 2996}) {
		t.Fatalf("groups = %+v, want Cloth with 2320, 2589 and 2996", groups)
	}
	if got, want := string(trends.GroupsLua(groups)),
		"  groups = {\n    { name = \"Cloth\", items = {2320, 2589, 2996} },\n  },\n"; got != want {
		t.Errorf("groups Lua = %q, want %q", got, want)
	}
	if trends.GroupsLua(nil) != nil {
		t.Error("no groups should write no field")
	}
}
