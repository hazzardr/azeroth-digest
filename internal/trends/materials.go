package trends

import (
	"cmp"
	"slices"
)

// Material is a gathered material worth farming.
type Material struct {
	ItemID     int64
	Item       string
	Profession string
	Series     Series
	// SoldPerDay is about how many sell a day on the market, when SoldOK, like Craft's.
	SoldPerDay float64
	SoldOK     bool
	score      float64
}

// DaysOfStock is how long what's listed would last at the market's sales a day, like Craft's.
func (m Material) DaysOfStock() (float64, bool) {
	return daysOfStock(m.Series[Now].Supply, m.SoldPerDay, m.SoldOK)
}

// momentum is how much a material's market is moving its way: the price change minus the supply change, against
// the longest window with data (a rising price and a thinning market both favor farming it). 0 with no history.
func momentum(s Series) float64 {
	for _, w := range []Window{Month, Week, Yesterday} {
		price, okP := s.PriceChange(w)
		supply, okS := s.SupplyChange(w)
		if okP || okS {
			return price - supply
		}
	}
	return 0
}

// MinSupply is how many units a material needs listed, on average over the last 24 hours, to be suggested: a
// rare drop with one listing says nothing about what farming it would fetch.
const MinSupply = 5

// topMaterials ranks the materials the user's gathering professions collect by what one is worth now, weighted
// by its momentum, at most TopN.
func topMaterials(gathered []gatheredItem, items map[int64]item, series map[int64]Series) []Material {
	var out []Material
	for _, g := range gathered {
		s := series[g.item]
		if !s[Now].OK || s[Now].Supply < MinSupply {
			continue // not listed often or widely enough to say what it's worth
		}
		// Momentum moves the ranking without letting a cheap material with a big swing outrank a valuable one:
		// the weight stays between 0.5 and 2.
		weight := min(max(1+momentum(s), 0.5), 2)
		out = append(out, Material{
			ItemID: g.item, Item: items[g.item].Name(g.item), Profession: g.profession, Series: s,
			score: float64(s[Now].Price) * weight,
		})
	}
	slices.SortFunc(out, func(a, b Material) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.Item, b.Item))
	})
	return out[:min(len(out), TopN)]
}
