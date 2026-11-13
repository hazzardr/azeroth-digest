package trends

import (
	"testing"
	"time"
)

// scoreFixture is planFixture over 14 days; broken makes the herbs expensive in the evening on the last 7, so
// the pattern the plan was picked on stops holding.
func scoreFixture(broken bool) (*marketData, *recipe) {
	rc, items, _ := planFixture(30)
	herbs := partRows(20, 14, [4]int64{5000, 5000, 5000, 3000}, 30)
	if broken {
		for d := 7; d < 14; d++ {
			herbs[d*4+3].MinUnitBuyout.Int64 = 9000
		}
	}
	timings := buildTimings(append(partRows(10, 14, [4]int64{10000, 15000, 10000, 10000}, 30), herbs...))
	return &marketData{items: items, timings: timings}, rc
}

func TestScorePlan(t *testing.T) {
	md, rc := scoreFixture(false)
	now := planFor(rc, md.items, md.timings)
	// Picked from the first 7 days: herbs in the evening, sold the next morning. Run on the last 7, it gains
	// 87.5s on each of the 6 with a next morning.
	s := md.scorePlan(rc, now)
	if s == nil || s.Held != 6 || s.Days != 6 || s.Gain != 8750 || !s.Same {
		t.Errorf("score = %+v, want 6 of 6 days at +87.5s, the plan shown now", s)
	}
	card := scorecard([]Craft{{PlanScore: s}, {}})
	if card.Plans != 1 || card.Beat != 1 || card.Held != 6 || card.Days != 6 || card.Gain != 8750 {
		t.Errorf("scorecard = %+v", card)
	}

	// The evening herbs got dear in the last week: the plan picked before it loses on every day.
	md, rc = scoreFixture(true)
	s = md.scorePlan(rc, planFor(rc, md.items, md.timings))
	if s == nil || s.Held != 0 || s.Days != 6 || s.Gain >= 0 || s.Same {
		t.Errorf("score = %+v, want 0 of 6 days at a loss, and a different plan now", s)
	}
	if card := scorecard([]Craft{{PlanScore: s}}); card.Beat != 0 || card.Plans != 1 {
		t.Errorf("scorecard = %+v", card)
	}

	// 7 days or fewer: nothing to pick from.
	rc, items, timings := planFixture(30)
	short := &marketData{items: items, timings: timings}
	for id, tm := range timings {
		for d := range tm.ByDay {
			if d >= "2026-11-09" {
				delete(timings[id].ByDay, d)
			}
		}
	}
	if s := short.scorePlan(rc, nil); s != nil {
		t.Errorf("score = %+v from 7 days", s)
	}
}

func TestScoreWeekPlan(t *testing.T) {
	// weekFixture over 4 weeks: picked from the first 3, run on the last.
	rc, items, timings := weekFixture(28, 30)
	md := &marketData{items: items, timings: timings}
	now := weekPlanFor(rc, items, timings)
	s := md.scoreWeekPlan(rc, now)
	if now == nil || s == nil || s.Days != 1 || s.Held != 1 || s.Gain <= 0 || !s.Same {
		t.Errorf("week plan %+v, score %+v: want it to hold on the last week", now, s)
	}
}

// A week plan a score is from is picked without the scored days, its weeks' usual prices included: prices on
// days keep doesn't accept don't change how a candidate did. Its two Sundays are 15 and 22 November, and the
// week around the 22nd runs to Wednesday 25th, three of them scored days.
func TestScoreWeekPlanDoesNotSeeTheScoredDays(t *testing.T) {
	rc, items, timings := weekFixture(28, 30)
	product := timings[rc.product]
	cutoff := scoreCutoff(product)
	if cutoff != "2026-11-23" {
		t.Fatalf("cutoff %s", cutoff)
	}
	keep := func(d string) bool { return d >= "2026-11-15" && d < cutoff }
	mats, _ := planMaterials(rc, items, timings)
	days := sortedDays(product)
	want := weekBacktest(rc, product, mats, days, time.Sunday, time.Sunday, keep)
	for _, tm := range timings {
		for d, dp := range tm.ByDay {
			if d >= cutoff {
				dp.Usual *= 10
				tm.ByDay[d] = dp
			}
		}
	}
	got := weekBacktest(rc, product, mats, days, time.Sunday, time.Sunday, keep)
	if want == nil || got == nil || *got != *want {
		t.Errorf("Sunday to Sunday: %+v with the scored days' prices changed, want %+v", got, want)
	}
}
