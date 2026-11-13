package trends

import (
	"math"
	"slices"
)

// Plans are scored on days they didn't see: a plan is picked again from the history before the last ScoreDays,
// the same way, and run on those days. The history it's picked from is the price history; the checks that a
// craft sells and its materials are listed use all of it, which says nothing about how prices go.
const (
	// ScoreDays is how many of the latest days a plan's score is from.
	ScoreDays = 7
	// minScoreDays is how many of them a plan by part of the day needs priced to be scored.
	minScoreDays = 3
)

// PlanScore is how a plan picked without the last ScoreDays did on them, against usual prices.
type PlanScore struct {
	// Held is how many of Days (weeks, for a plan by day of the week) it beat usual prices, and Gain its median
	// gain a craft over them, in copper.
	Held, Days int
	Gain       int64
	// Same is true when the plan picked then is the one shown now.
	Same bool
}

// scoreCutoff is the first of the latest ScoreDays days with prices, and the days before it the history a plan is
// picked from; "" when there aren't ScoreDays days.
func scoreCutoff(t *Timing) string {
	days := make([]string, 0, len(t.ByDay))
	for d := range t.ByDay {
		days = append(days, d)
	}
	if len(days) <= ScoreDays {
		return ""
	}
	slices.Sort(days)
	return days[len(days)-ScoreDays]
}

// scorePlan scores the recipe's plan by part of the day, nil when there was none to pick from the days before
// the latest ScoreDays, or too few of those days have every price.
func (md *marketData) scorePlan(rc *recipe, now *CraftPlan) *PlanScore {
	product := md.timings[rc.product]
	if product == nil {
		return nil
	}
	cutoff := scoreCutoff(product)
	if cutoff == "" {
		return nil
	}
	before := func(d string) bool { return d < cutoff }
	picked := planForDays(rc, md.items, md.timings, before)
	mats, ok := planMaterials(rc, md.items, md.timings)
	if picked == nil || !ok {
		return nil
	}
	days := sortedDays(product)
	g := planGains(rc, product, mats, days, picked.Buy, picked.Sell, func(d string) bool { return d >= cutoff })
	if len(g.gain) < minScoreDays {
		return nil
	}
	return &PlanScore{Held: g.held, Days: len(g.gain), Gain: int64(math.Round(medianFloat(g.gain))),
		Same: now != nil && now.Buy == picked.Buy && now.Sell == picked.Sell}
}

// scoreWeekPlan scores the recipe's plan by day of the week the same way, on the weeks bought in the latest
// ScoreDays (and sold by the latest day): nil without one to pick or a week to score it on.
func (md *marketData) scoreWeekPlan(rc *recipe, now *WeekPlan) *PlanScore {
	product := md.timings[rc.product]
	if product == nil {
		return nil
	}
	cutoff := scoreCutoff(product)
	if cutoff == "" {
		return nil
	}
	picked := weekPlanForDays(rc, md.items, md.timings, func(d string) bool { return d < cutoff })
	mats, ok := planMaterials(rc, md.items, md.timings)
	if picked == nil || !ok {
		return nil
	}
	// The scored weeks are measured against all the days' prices: what usual was then, seen or not.
	g := weekGains(rc, product, mats, sortedDays(product), picked.Buy, picked.Sell,
		func(d string) bool { return d >= cutoff }, nil)
	if len(g.gain) == 0 {
		return nil
	}
	return &PlanScore{Held: g.held, Days: len(g.gain), Gain: int64(math.Round(medianFloat(g.gain))),
		Same: now != nil && now.Buy == picked.Buy && now.Sell == picked.Sell}
}

func sortedDays(t *Timing) []string {
	days := make([]string, 0, len(t.ByDay))
	for d := range t.ByDay {
		days = append(days, d)
	}
	slices.Sort(days)
	return days
}

// Scorecard sums up how the plans of a list of crafts did on days they didn't see.
type Scorecard struct {
	// Plans is how many crafts' plans by part of the day were scored, Beat how many beat usual prices on most
	// of their days, and Held of Days the days they did.
	Plans, Beat, Held, Days int
	// Gain is the median of their median gains a craft, in copper.
	Gain int64
}

// scorecard sums up the crafts' plans by part of the day.
func scorecard(crafts []Craft) Scorecard {
	var s Scorecard
	var gains []float64
	for _, c := range crafts {
		sc := c.PlanScore
		if sc == nil {
			continue
		}
		s.Plans++
		s.Held += sc.Held
		s.Days += sc.Days
		if 2*sc.Held > sc.Days {
			s.Beat++
		}
		gains = append(gains, float64(sc.Gain))
	}
	s.Gain = int64(math.Round(medianFloat(gains)))
	return s
}
