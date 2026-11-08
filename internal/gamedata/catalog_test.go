package gamedata_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/gamedata"
)

var now = time.Date(2026, 11, 7, 12, 25, 0, 0, time.UTC)

// fixture: Shuggie knows Barbaric Linen Vest (2368: 4 Bolt of Linen Cloth, 1 Light Leather, 1 Fine Thread, the
// thread listed twice) and Skinning (4767, which the API doesn't know). AH 113 lists Linen Cloth now; an item
// that was listed two days ago isn't looked up.
func fixture(t *testing.T) (*gamedata.Catalog, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	mux := http.NewServeMux()
	serve := func(path, body string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if ns := r.URL.Query().Get("namespace"); ns != "static-forever-us" {
				t.Errorf("%s: namespace %q", path, ns)
			}
			_, _ = w.Write([]byte(body))
		})
	}
	serve("/data/wow/recipe/2368", `{"id":2368,"name":"Barbaric Linen Vest",
		"crafted_item":{"name":"Barbaric Linen Vest","id":2578},
		"reagents":[{"reagent":{"name":"Bolt of Linen Cloth","id":2996},"quantity":4},
			{"reagent":{"name":"Light Leather","id":2318},"quantity":1},
			{"reagent":{"name":"Fine Thread","id":2321},"quantity":1},
			{"reagent":{"name":"Fine Thread","id":2321},"quantity":1}],
		"crafted_quantity":{"value":1.0}}`)
	item := func(id, name, class, subclass, binding string) {
		b := ""
		if binding != "" {
			b = `"preview_item":{"binding":{"type":"` + binding + `"}},`
		}
		serve("/data/wow/item/"+id, `{"id":`+id+`,"name":"`+name+`","quality":{"type":"COMMON"},`+b+
			`"item_class":{"id":`+class+`},"item_subclass":{"id":`+subclass+`},"purchase_price":100,"sell_price":25}`)
	}
	item("2578", "Barbaric Linen Vest", "4", "1", "ON_EQUIP")
	item("2996", "Bolt of Linen Cloth", "7", "5", "")
	item("2318", "Light Leather", "7", "6", "")
	item("2321", "Fine Thread", "7", "5", "")
	// Tailoring lists the vest and a recipe the API can't find; Skinning (no handler) is a 404 and has none.
	serve("/data/wow/profession/197", `{"id":197,"skill_tiers":[{"name":"Tailoring","id":2948}]}`)
	serve("/data/wow/profession/197/skill-tier/2948", `{"categories":[
		{"name":"Robes","recipes":[{"name":"Barbaric Linen Vest","id":2368}]},
		{"name":"Gloves","recipes":[{"name":"Missing Gloves","id":2369}]}]}`)
	// Forever's namespace is missing Linen Cloth; Classic Era's has it.
	mux.HandleFunc("GET /data/wow/item/2589", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("namespace") != "static-classic1x-us" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"id":2589,"name":"Linen Cloth","quality":{"type":"COMMON"},
			"item_class":{"id":7},"item_subclass":{"id":5},"purchase_price":55,"sell_price":13}`))
	})
	// Bolt of Linen Cloth's icon is in Forever's namespace; Linen Cloth's only in Classic Era's.
	serve("/data/wow/media/item/2996", `{"id":2996,"assets":[{"key":"icon",
		"value":"https://render.worldofwarcraft.com/forever-us/icons/56/132891.jpg"}]}`)
	mux.HandleFunc("GET /data/wow/media/item/2589", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("namespace") != "static-classic1x-us" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"id":2589,"assets":[{"key":"icon",
			"value":"https://render.worldofwarcraft.com/classic1x-us/icons/56/inv_fabric_linen_01.jpg"}]}`))
	})
	// Everything else is 404, like the API for an ID it doesn't know.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	for _, stmt := range []string{
		`INSERT INTO linked_accounts VALUES (1001, 'us', 42, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO characters (region, character_id, discord_user_id, slug, name, level, class_name, race_name,
			faction, updated_at) VALUES ('us', 7, 1001, 'shuggie-nite', 'Shuggie', 16, 'Mage', 'Orc', 'Horde',
			'2026-11-06 12:00:00+00:00')`,
		`INSERT INTO character_professions VALUES ('us', 7, 197, 'Tailoring', 0, 44, 75)`,
		`INSERT INTO character_professions VALUES ('us', 7, 393, 'Skinning', 0, 10, 75)`,
		`INSERT INTO character_recipes VALUES ('us', 7, 197, 2368, 'Barbaric Linen Vest')`,
		`INSERT INTO character_recipes VALUES ('us', 7, 393, 4767, 'Skinning')`,
	} {
		if _, err := sqlDB.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	listed := func(fetched time.Time, item int64) {
		q := db.New(sqlDB)
		id, err := q.InsertSnapshot(t.Context(), db.InsertSnapshotParams{
			Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: "commodities", LastModified: fetched,
			FetchedAt: fetched, Listings: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := q.InsertItemPrice(t.Context(), db.InsertItemPriceParams{
			SnapshotID: id, ItemID: item, Quantity: 1, Auctions: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	listed(now.Add(-time.Hour), 2589)
	listed(now.Add(-48*time.Hour), 9999)

	return &gamedata.Catalog{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client()),
		DB:     sqlDB,
		Now:    func() time.Time { return now },
	}, &requests
}

func TestSyncCachesRecipesAndItemsOnce(t *testing.T) {
	c, requests := fixture(t)
	res, err := c.Sync(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Tailoring and Skinning's lists; recipes 2368 and 4767 (known) and 2369 (Tailoring's, unknown to the API);
	// items 2578, 2996, 2318, 2321 from the recipe and 2589 from the auction house.
	if res.Professions != 2 || res.Recipes != 3 || res.Items != 5 || res.Failed != 0 {
		t.Errorf("Sync = %+v, want 2 professions, 3 recipes and 5 items", res)
	}
	var listed int
	if err := c.DB.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM profession_recipes WHERE profession_id = 197`).Scan(&listed); err != nil || listed != 2 {
		t.Errorf("Tailoring's recipe list = %d, %v; want 2", listed, err)
	}

	checkStored(t, c.DB)

	before := requests.Load()
	if res, err := c.Sync(t.Context()); err != nil || res.Professions+res.Recipes+res.Items != 0 {
		t.Errorf("second Sync = %+v, %v; want nothing new", res, err)
	}
	if n := requests.Load() - before; n != 0 {
		t.Errorf("second Sync made %d requests, want 0", n)
	}
}

// checkStored checks what the first sync stored for the vest's recipe and items.
func checkStored(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	scan := func(query string, dest ...any) {
		t.Helper()
		if err := sqlDB.QueryRowContext(t.Context(), query).Scan(dest...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var (
		crafted, unknown sql.NullInt64
		makes            float64
		thread, class    int
		binding          string
	)
	scan(`SELECT crafted_item_id, crafted_quantity FROM recipes WHERE recipe_id = 2368`, &crafted, &makes)
	scan(`SELECT quantity FROM recipe_reagents WHERE recipe_id = 2368 AND item_id = 2321`, &thread)
	scan(`SELECT crafted_item_id FROM recipes WHERE recipe_id = 4767`, &unknown)
	scan(`SELECT binding, item_class_id FROM items WHERE item_id = 2578`, &binding, &class)
	var linen string
	scan(`SELECT name FROM items WHERE item_id = 2589`, &linen)
	if linen != "Linen Cloth" {
		t.Errorf("item 2589 = %q, want Linen Cloth from the Classic Era namespace", linen)
	}
	if crafted.Int64 != 2578 || makes != 1 {
		t.Errorf("recipe 2368 makes %v x%v, want item 2578 x1", crafted, makes)
	}
	if thread != 2 {
		t.Errorf("Fine Thread x%d, want 2 (listed twice, added up)", thread)
	}
	if unknown.Valid {
		t.Errorf("unknown recipe 4767 makes %v; want stored with no item", unknown)
	}
	if binding != "ON_EQUIP" || class != 4 {
		t.Errorf("item 2578: binding %q class %d, want ON_EQUIP armor", binding, class)
	}
}
