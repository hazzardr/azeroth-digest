package trends_test

import (
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/trends"
)

func TestExport(t *testing.T) {
	markets, err := partsFixture(t).Export(t.Context(), now)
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
	// evenings 40% under the day's usual price and mornings 25% over, on 10 days.
	got := byID[2589].Line()
	if want := "20,20,,,40,,48,3,-40,1,25,10"; got != want {
		t.Errorf("Linen Cloth = %q, want %q", got, want)
	}
	// The quest page has parts but no hourly or daily prices: only its sales and pattern.
	if got, want := byID[2728].Line(), ",,,,,,48,3,-40,1,25,10"; got != want {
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
	day, sold := int64(1234), 840.5
	body := string(trends.ExportLua("us", time.Unix(1763820000, 0), []trends.ExportedMarket{{
		Market: trends.Markets[0], Latest: time.Unix(1763817420, 0),
		Items: []trends.ExportedItem{{ItemID: 2589, Day: &day, Sold: &sold, Days: 27}, {ItemID: 2592}},
	}}))
	for _, want := range []string{
		"-- Azeroth Digest price history.", // what addon sync checks for
		"AzerothDigestData = {",
		"format = 1,",
		"generated = 1763820000,",
		`region = "us",`,
		`name = "PvP Horde", ruleset = 1, faction = "Horde", auctionHouse = 113,`,
		"latest = 1763817420,",
		`fields = {"day", "week", "month", "mean", "supply", "supplyMonth", "sold", "cheapPart", "cheapChange", ` +
			`"dearPart", "dearChange", "days"},`,
		`[2589] = "1234,,,,,,840.5,,,,,27",`,
		`[2592] = ",,,,,,,,,,,0",`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("data file lacks %q:\n%s", want, body)
		}
	}
	if !strings.HasPrefix(body, "-- Azeroth Digest price history.") {
		t.Error("data file doesn't start with its header line")
	}
}
