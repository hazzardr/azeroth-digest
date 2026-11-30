package trends

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/link"
)

// CratesN is how many crates /crates lists.
const CratesN = 5

// CrateOffer is the cheapest way to fill one Waylaid Crate bought on the auction house now: the crate, and the
// option that's cheapest to get, bought (with enough listed) or crafted with the user's recipes.
type CrateOffer struct {
	Crate gamedata.Crate
	// Price is one crate's price now and Listed how many crates are listed.
	Price, Listed int64
	Option        gamedata.CrateOption
	// OptionCost is the whole option's cost, Made true when crafting it is cheaper than buying it.
	OptionCost int64
	Made       bool
}

// Cost is the Favor's net cost: the crate and its option, less what the turn-in pays back, in copper.
func (o CrateOffer) Cost() int64 {
	return o.Price + o.OptionCost - o.Crate.Reward
}

// PerFavor is the copper one Merchant's Favor costs.
func (o CrateOffer) PerFavor() float64 {
	return float64(o.Cost()) / float64(o.Crate.Favor)
}

// CratesReport is /crates: the cheapest Merchant's Favor on the user's market now.
type CratesReport struct {
	LevelMarket
	// At is when the newest snapshot was published; zero when there's none within NowMaxAge.
	At time.Time
	// Offers are the cheapest per Favor, at most CratesN, one per crate.
	Offers []CrateOffer
}

// LevelMarket is the market a command about turn-ins follows (/crates, /writs): the first followed one among the
// user's characters, any profession or none.
type LevelMarket struct {
	Market     Market
	Followed   bool
	Unfollowed []string
	// Level is the user's highest character level on the market, which decides what they can turn in.
	Level int
}

// Crates works out /crates: which Waylaid Crate and option buys Merchant's Favor cheapest at the newest snapshot's
// prices, for crates the user's highest character on the market can fill. Options can be crafted with any recipe
// the user's characters there know.
func (a *Analyzer) Crates(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time) (
	CratesReport, error,
) {
	var r CratesReport
	onMarket := r.pick(chars)
	if !r.Followed {
		return r, nil
	}
	var ids []int64
	for _, c := range gamedata.Crates {
		ids = append(ids, c.ID)
		for _, o := range c.Options {
			ids = append(ids, o.ItemID)
		}
	}
	p, at, err := a.nowPricer(ctx, discordUserID, onMarket, r.Market, ids, now)
	if err != nil || p == nil {
		return r, err
	}
	r.At = at
	r.Offers = crateOffers(r.Level, p)
	return r, nil
}

// nowPricer prices at the market's newest snapshots, crafting with the recipes of the user's characters in
// onMarket: what /crates and /writs go by. ids are the items to price besides the recipes'. It's nil, with no
// error, when there's no snapshot within NowMaxAge; at is when the newest was published.
func (a *Analyzer) nowPricer(ctx context.Context, discordUserID int64, onMarket map[int64]bool, m Market,
	ids []int64, now time.Time,
) (*pricer, time.Time, error) {
	q := db.New(a.DB)
	recipes, err := a.recipes(ctx, q, discordUserID, onMarket)
	if err != nil {
		return nil, time.Time{}, err
	}
	ids = append(itemIDs(recipes, nil), ids...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	items, err := listItems(ctx, q, ids)
	if err != nil {
		return nil, time.Time{}, err
	}
	latest, fresh, err := loadLatest(ctx, q, a.Region, m.AuctionHouse, ids, now)
	if err != nil || !fresh {
		return nil, time.Time{}, err
	}
	return newPricer(recipes, items, latest.series()), latest.at, nil
}

// pick chooses the market: the first followed one among the user's characters, any profession or none. It
// returns the IDs of the characters on it, sets Level to their highest, and notes the markets left out.
func (r *LevelMarket) pick(chars []link.Character) map[int64]bool {
	on := map[int64]bool{}
	for _, c := range chars {
		m, ok := MarketFor(c.Ruleset, c.Faction)
		switch {
		case ok && (!r.Followed || m == r.Market):
			r.Market, r.Followed = m, true
			on[c.ID] = true
			r.Level = max(r.Level, c.Level)
		case !ok && c.Ruleset != 0:
			if name := marketName(c.Ruleset, c.Faction); !slices.Contains(r.Unfollowed, name) {
				r.Unfollowed = append(r.Unfollowed, name)
			}
		}
	}
	return on
}

// series is the newest prices as Now-window series, so a pricer prices materials now: the 25th percentile unit's
// price where it's recorded (as /now), else the cheapest's, with what's listed as the supply.
func (l *latestPrices) series() map[int64]Series {
	out := make(map[int64]Series, len(l.prices))
	for id := range l.prices {
		price, listed, ok := l.price(id, true)
		if !ok {
			price, listed, ok = l.price(id, false)
		}
		var s Series
		s[Now] = Stat{Price: price, Supply: float64(listed), OK: ok}
		out[id] = s
	}
	return out
}

// crateOffers is the cheapest option of each crate a character at level can fill, for the crates listed now,
// cheapest per Favor first, at most CratesN. An option bought on the auction house needs all of it listed.
func crateOffers(level int, p *pricer) []CrateOffer {
	var out []CrateOffer
	for _, c := range gamedata.Crates {
		crate := p.series[c.ID][Now]
		if c.Level > level || !crate.OK {
			continue
		}
		var best *CrateOffer
		for _, o := range c.Options {
			unit, how, ok := p.unitCost(o.ItemID, Now, 0, map[int64]bool{})
			if !ok || how == routeBuy && p.series[o.ItemID][Now].Supply < float64(o.Count) {
				continue
			}
			offer := CrateOffer{
				Crate: c, Price: crate.Price, Listed: int64(crate.Supply), Option: o,
				OptionCost: int64(math.Round(unit * float64(o.Count))), Made: how == routeCraft,
			}
			if best == nil || offer.OptionCost < best.OptionCost {
				best = &offer
			}
		}
		if best != nil {
			out = append(out, *best)
		}
	}
	slices.SortFunc(out, func(x, y CrateOffer) int {
		return cmp.Or(cmp.Compare(x.PerFavor(), y.PerFavor()), cmp.Compare(x.Crate.Name, y.Crate.Name))
	})
	return out[:min(len(out), CratesN)]
}
