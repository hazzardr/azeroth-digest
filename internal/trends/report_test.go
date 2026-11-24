package trends_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

var now = time.Date(2026, 11, 20, 14, 30, 0, 0, time.UTC)

func exec(t *testing.T, x db.DBTX, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := x.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// begin starts the transaction a fixture fills the database in, and commit ends it. Without WAL every commit
// waits on a disk flush, which is nearly free on macOS but not on the Linux CI runner: committing a fixture's
// hundreds of rows one at a time took minutes there.
func begin(t *testing.T, sqlDB *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := sqlDB.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() }) // a no-op once committed
	return tx
}

func commit(t *testing.T, tx *sql.Tx) {
	t.Helper()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// fixture: user 1001's Shuggie (PvP Horde) has Tailoring and Skinning in the digest and knows the vest and bolt
// recipes; Davina (Normal Alliance) has Cooking in the digest. AH 113 has two days of hourly prices (the vest
// sold for 300 yesterday and 400 since) and five summarized days at today's prices.
func fixture(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	tx := begin(t, sqlDB)
	exec(t, tx,
		`INSERT INTO linked_accounts VALUES (1001, 'us', 42, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO characters (region, character_id, discord_user_id, slug, name, level, class_name, race_name,
			faction, ruleset_id, updated_at) VALUES ('us', 7, 1001, 'shuggie-nite', 'Shuggie', 16, 'Mage', 'Orc',
			'Horde', 1, '2026-11-06 12:00:00+00:00'), ('us', 8, 1001, 'davina-asaria', 'Davina', 12, 'Priest',
			'Human', 'Alliance', 2, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO character_professions VALUES ('us', 7, 197, 'Tailoring', 0, 44, 75),
			('us', 7, 393, 'Skinning', 0, 50, 75), ('us', 8, 185, 'Cooking', 1, 5, 75)`,
		`INSERT INTO character_recipes VALUES ('us', 7, 197, 2385, 'Barbaric Linen Vest'),
			('us', 7, 197, 2963, 'Bolt of Linen Cloth')`,
		`INSERT INTO digest_professions VALUES (1001, 'us', 7, 197), (1001, 'us', 7, 393), (1001, 'us', 8, 185)`,
		`INSERT INTO recipes VALUES (2385, 'Barbaric Linen Vest', 2578, 1, '2026-11-07 00:00:00+00:00'),
			(2963, 'Bolt of Linen Cloth', 2996, 1, '2026-11-07 00:00:00+00:00')`,
		`INSERT INTO recipe_reagents VALUES (2385, 2996, 4), (2385, 2318, 1), (2385, 2321, 1), (2963, 2589, 2)`,
		// Tailoring also has two recipes Shuggie doesn't know, with Forever's skill levels (skills.csv): Red Linen
		// Robe turns yellow at 50, within reach of skill 44, and Gray Woolen Robe at 105, which isn't.
		`INSERT INTO profession_recipes VALUES (197, 2385), (197, 2963), (197, 2362), (197, 2374)`,
		`INSERT INTO recipes VALUES (2362, 'Red Linen Robe', 9000, 1, '2026-11-07 00:00:00+00:00'),
			(2374, 'Gray Woolen Robe', 9001, 1, '2026-11-07 00:00:00+00:00')`,
		`INSERT INTO recipe_reagents VALUES (2362, 2589, 3), (2374, 2589, 3)`,
		`INSERT INTO items (item_id, name, quality, item_class_id, item_subclass_id, purchase_price, sell_price,
			binding, fetched_at) VALUES
			(2578, 'Barbaric Linen Vest', 'UNCOMMON', 4, 1, 1120, 224, 'ON_EQUIP', '2026-11-07 00:00:00+00:00'),
			(2996, 'Bolt of Linen Cloth', 'COMMON', 7, 5, 160, 40, '', '2026-11-07 00:00:00+00:00'),
			(2589, 'Linen Cloth', 'COMMON', 7, 5, 55, 13, '', '2026-11-07 00:00:00+00:00'),
			(2318, 'Light Leather', 'COMMON', 7, 6, 60, 15, '', '2026-11-07 00:00:00+00:00'),
			(2321, 'Fine Thread', 'COMMON', 7, 5, 100, 25, '', '2026-11-07 00:00:00+00:00'),
			(9000, 'Red Linen Robe', 'UNCOMMON', 4, 1, 1000, 200, 'ON_EQUIP', '2026-11-07 00:00:00+00:00'),
			(9001, 'Gray Woolen Robe', 'UNCOMMON', 4, 1, 9000, 1800, 'ON_EQUIP', '2026-11-07 00:00:00+00:00')`,
	)
	q := db.New(tx)
	today := map[int64]int64{2578: 400, 2996: 60, 2589: 20, 2318: 30, 2321: 150, 9000: 500, 9001: 50000}
	for h := 1; h <= 48; h++ {
		published := now.Add(-time.Duration(h)*time.Hour + 17*time.Minute)
		id, err := q.InsertSnapshot(t.Context(), db.InsertSnapshotParams{
			Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: "auctions", LastModified: published,
			FetchedAt: published, Listings: 5,
		})
		if err != nil {
			t.Fatal(err)
		}
		for item, p := range today {
			if item == 2578 && h > 24 {
				p = 300
			}
			if err := q.InsertItemPrice(t.Context(), db.InsertItemPriceParams{
				SnapshotID: id, ItemID: item, MinUnitBuyout: sql.NullInt64{Int64: p, Valid: true},
				MedianUnitBuyout: sql.NullInt64{Int64: p, Valid: true}, Quantity: 40, Auctions: 4,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for d := 1; d <= 5; d++ {
		day := now.AddDate(0, 0, -d).Format(time.DateOnly)
		exec(t, tx, fmt.Sprintf(`INSERT INTO price_rollups VALUES ('us', '%s', '%s')`, day, day))
		for item, p := range today {
			exec(t, tx, fmt.Sprintf(`INSERT INTO item_prices_daily (region, auction_house_id, kind, item_id,
				bonus_lists, day, min_unit_buyout, median_unit_buyout, quantity, snapshots, day_snapshots)
				VALUES ('us', 113, 'auctions', %d, '', '%s', %d, %d, 40, 24, 24)`, item, day, p, p))
		}
	}
	commit(t, tx)
	return sqlDB
}

func characters() []link.Character {
	return []link.Character{
		{ID: 7, Name: "Shuggie", Faction: "Horde", Ruleset: 1, Professions: []link.Profession{
			{ID: 197, Name: "Tailoring", Skill: 44, Selected: true},
			{ID: 393, Name: "Skinning", Skill: 50, Selected: true},
		}},
		{ID: 8, Name: "Davina", Faction: "Alliance", Ruleset: 2, Professions: []link.Profession{
			{ID: 185, Name: "Cooking", Skill: 5, Secondary: true, Selected: true},
		}},
	}
}

func TestReport(t *testing.T) {
	a := &trends.Analyzer{DB: fixture(t), Region: "us"}
	r, err := a.Report(t.Context(), 1001, characters(), now)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Followed || r.Market.AuctionHouse != 113 || !r.History || !r.Crafting || !r.Gathering || r.Pending {
		t.Fatalf("report = %+v; want PvP Horde with history, crafting and gathering, nothing pending", r)
	}
	if !slices.Equal(r.Unfollowed, []string{"Normal Alliance"}) {
		t.Errorf("Unfollowed = %v, want Davina's Normal Alliance", r.Unfollowed)
	}
	if len(r.Crafts) != 2 || r.Crafts[0].Item != "Barbaric Linen Vest" || r.Crafts[0].Profit[trends.Now] != 90 {
		t.Fatalf("crafts = %+v; want the vest first at 90c profit", r.Crafts)
	}
	vest := r.Crafts[0]
	if d, ok := vest.ProfitChange(trends.Yesterday); !ok || d != 95 {
		t.Errorf("vest vs yesterday = %d, %v; want +95c (it sold for 300 then)", d, ok)
	}
	if d, ok := vest.ProfitChange(trends.Week); !ok || d != 0 {
		t.Errorf("vest vs 7 days = %d, %v; want 0 from five summarized days", d, ok)
	}
	if _, ok := vest.ProfitChange(trends.Month); ok {
		t.Error("five days isn't enough for a 30-day comparison")
	}
	// The robe: 500 less the cut = 475, less 3 Linen Cloth at 20c = 415. Gray Woolen Robe is out of reach.
	if len(r.Learnable) != 1 || r.Learnable[0].Item != "Red Linen Robe" || r.Learnable[0].Profit[trends.Now] != 415 {
		t.Errorf("learnable = %+v; want the Red Linen Robe at 415c", r.Learnable)
	}
	// Skinning 50 reaches item level 20: of the listed materials, only Light Leather is a skinned one.
	if len(r.Materials) != 1 || r.Materials[0].Item != "Light Leather" || r.Materials[0].Series[trends.Now].Price != 30 {
		t.Errorf("materials = %+v; want Light Leather at 30c", r.Materials)
	}
}

func TestReportWithoutHistoryOrMarket(t *testing.T) {
	a := &trends.Analyzer{DB: fixture(t), Region: "us"}
	r, err := a.Report(t.Context(), 1001, characters(), now.Add(30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Followed || r.History {
		t.Errorf("a month later with no new snapshots: Followed %v, History %v; want followed, no history",
			r.Followed, r.History)
	}

	alliance := characters()[1:]
	r, err = a.Report(t.Context(), 1001, alliance, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Followed || !slices.Equal(r.Unfollowed, []string{"Normal Alliance"}) {
		t.Errorf("only an Alliance character: %+v; want no market and Normal Alliance named", r)
	}
}

func TestReportPendingRecipes(t *testing.T) {
	sqlDB := fixture(t)
	a := &trends.Analyzer{DB: sqlDB, Region: "us"}
	pending := func() bool {
		t.Helper()
		r, err := a.Report(t.Context(), 1001, characters(), now)
		if err != nil {
			t.Fatal(err)
		}
		return r.Pending
	}
	// A Skinning "recipe" not fetched yet doesn't count: gathering professions' recipes aren't listed.
	exec(t, sqlDB, `INSERT INTO character_recipes VALUES ('us', 7, 393, 7000, 'Skinning Knife')`)
	if pending() {
		t.Error("Pending for an unfetched Skinning recipe")
	}
	// Cooking on Davina, who isn't on the followed market, doesn't count either.
	exec(t, sqlDB, `INSERT INTO character_recipes VALUES ('us', 8, 185, 7001, 'Spiced Wolf Meat')`)
	if pending() {
		t.Error("Pending for a character on an unfollowed market")
	}
	exec(t, sqlDB, `INSERT INTO character_recipes VALUES ('us', 7, 197, 7002, 'Brown Linen Pants')`)
	if !pending() {
		t.Error("not Pending with a known Tailoring recipe the sync hasn't fetched")
	}
	exec(t, sqlDB, `INSERT INTO recipes VALUES (7002, 'Brown Linen Pants', NULL, 1, '2026-11-07 00:00:00+00:00')`)
	if pending() {
		t.Error("Pending once the sync stored the recipe, even with no item")
	}
}
