package trends

import (
	"testing"

	"azeroth-digest/internal/gamedata"
)

func TestWritOffers(t *testing.T) {
	listed := func(price int64, supply float64) Series {
		var s Series
		s[Now] = Stat{Price: price, Supply: supply, OK: true}
		return s
	}
	const (
		quiverWrit, quiver      = 264043, 7371  // Journeyman: 75 rep
		shotWrit, shot          = 264037, 8069  // Journeyman, 200 Crafted Solid Shot
		bagWrit, bag            = 264104, 10050 // Expert: 125 rep
		bootsWrit, boots        = 264154, 13864 // Artisan: 200 rep
		keyWrit, key, mageweave = 264023, 15869, 4338
		lockWrit, lock          = 264033, 6712
		ironBar                 = 3575
	)
	series := map[int64]Series{
		quiverWrit: listed(5000, 3), quiver: listed(10000, 2),
		// Too little shot is listed for the order, and nobody here makes it.
		shotWrit: listed(100, 9), shot: listed(1, 150),
		// The bag is cheaper made from Mageweave Cloth than bought.
		bagWrit: listed(10000, 1), bag: listed(60000, 4), mageweave: listed(1000, 500),
		bootsWrit: listed(20000, 2), boots: listed(30000, 1),
		// The key's writ isn't listed, so the key doesn't count.
		key: listed(1, 10),
		// The lock is listed but its writ has no price.
		lockWrit: {}, lock: listed(1, 10),
		ironBar: listed(1, 10),
	}
	sew := recipe{id: 1, name: "Mageweave Bag", product: bag, makes: 1, profession: "Tailoring",
		reagents: []reagent{{mageweave, 4}}}
	offers := writOffers(newPricer([]recipe{sew}, map[int64]item{}, series))

	type want struct {
		writ, price, cost, listed int64
		made                      bool
		perRep                    float64
	}
	wants := []want{
		// 1g writ + 4 Mageweave at 10s = 1g 40s for 125 rep.
		{bagWrit, 10000, 4000, 1, true, 112},
		// 50s writ + 1g quiver = 1g 50s for 75.
		{quiverWrit, 5000, 10000, 3, false, 200},
		// 2g writ + 3g boots = 5g for 200.
		{bootsWrit, 20000, 30000, 2, false, 250},
	}
	if len(offers) != len(wants) {
		t.Fatalf("offers = %+v, want %d", offers, len(wants))
	}
	for i, w := range wants {
		o := offers[i]
		if o.Writ.ID != w.writ || o.Price != w.price || o.ItemCost != w.cost || o.Listed != w.listed ||
			o.Made != w.made || !near(o.PerRep(), w.perRep) {
			t.Errorf("offer %d = %+v (%.2fc a rep), want %+v", i, o, o.PerRep(), w)
		}
	}

	// With 200 shot listed, its writ is the cheapest: 1s + 200 × 1c = 3s for 75.
	series[shot] = listed(1, 200)
	if offers := writOffers(newPricer(nil, map[int64]item{}, series)); len(offers) == 0 ||
		offers[0].Writ.ID != shotWrit || offers[0].Cost() != 300 {
		t.Errorf("enough shot: offers = %+v, want the shot writ first at 3s", offers)
	}

	// At most WritsN, and at the same prices the Artisan writs pay the most rep for them.
	many := map[int64]Series{}
	for _, w := range gamedata.Writs {
		many[w.ID], many[w.ItemID] = listed(10000, 1), listed(10000, 1000)
	}
	if offers := writOffers(newPricer(nil, map[int64]item{}, many)); len(offers) != WritsN ||
		offers[0].Writ.Tier != gamedata.Artisan {
		t.Errorf("every writ listed: %d offers, first %+v, want %d with an Artisan writ first", len(offers),
			offers[0].Writ, WritsN)
	}
}
