package trends

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/link"
)

// WritsN is how many writs /writs lists. Each order can be delivered once a day, so it's a day's worth of the
// cheapest rather than a single best.
const WritsN = 10

// WritOffer is one Craftsman's Writ bought on the auction house now and the item it asks for, bought (with enough
// listed) or crafted with the user's recipes, whichever is cheaper.
type WritOffer struct {
	Writ gamedata.Writ
	// Price is the writ's price now and Listed how many of it are listed.
	Price, Listed int64
	// ItemCost is the whole order's cost (Count of the item), Made true when crafting it is cheaper than buying it.
	ItemCost int64
	Made     bool
}

// Cost is what the reputation costs: the writ and its item, in copper. The Coin Pouch the delivery pays is left
// out: the reputation is the point, and the pouch's amount is only what players report.
func (o WritOffer) Cost() int64 {
	return o.Price + o.ItemCost
}

// PerRep is the copper one point of reputation costs.
func (o WritOffer) PerRep() float64 {
	return float64(o.Cost()) / float64(o.Writ.Tier.Rep())
}

// WritsReport is /writs: the cheapest supply camp reputation on the user's market now.
type WritsReport struct {
	LevelMarket
	// At is when the newest snapshot was published; zero when there's none within NowMaxAge.
	At time.Time
	// Offers are the cheapest per reputation, at most WritsN, one per writ.
	Offers []WritOffer
}

// Writs works out /writs: which Craftsman's Writs buy reputation cheapest at the newest snapshot's prices, buying
// the writ and its item or crafting the item with any recipe the user's characters on the market know.
func (a *Analyzer) Writs(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	WritsReport, error,
) {
	var r WritsReport
	onMarket := r.pick(chars)
	if !r.Followed || r.Level < gamedata.WritLevel {
		return r, nil
	}
	ids := make([]int64, 0, 2*len(gamedata.Writs))
	for _, w := range gamedata.Writs {
		ids = append(ids, w.ID, w.ItemID)
	}
	p, at, err := a.nowPricer(ctx, discordUserID, onMarket, r.Market, ids, now)
	if err != nil || p == nil {
		return r, err
	}
	r.At = at
	r.Offers = writOffers(p)
	return r, nil
}

// writOffers is each writ listed now whose item can be bought (all of it listed) or made, cheapest per reputation
// first, at most WritsN.
func writOffers(p *pricer) []WritOffer {
	var out []WritOffer
	for _, w := range gamedata.Writs {
		writ := p.series[w.ID][Now]
		if !writ.OK {
			continue
		}
		unit, how, ok := p.unitCost(w.ItemID, Now, 0, map[int64]bool{})
		if !ok || how == routeBuy && p.series[w.ItemID][Now].Supply < float64(w.Count) {
			continue
		}
		out = append(out, WritOffer{
			Writ: w, Price: writ.Price, Listed: int64(writ.Supply),
			ItemCost: int64(math.Round(unit * float64(w.Count))), Made: how == routeCraft,
		})
	}
	slices.SortFunc(out, func(x, y WritOffer) int {
		return cmp.Or(cmp.Compare(x.PerRep(), y.PerRep()), cmp.Compare(x.Writ.Name, y.Writ.Name))
	})
	return out[:min(len(out), WritsN)]
}
