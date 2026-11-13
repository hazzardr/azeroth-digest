package trends

import (
	"testing"
	"time"

	"azeroth-digest/internal/pricing"
)

func TestBestTimeByWeekday(t *testing.T) {
	// Three weeks: the herb 20% cheaper on Tuesdays, the potion 20% dearer on Saturdays.
	herb := buildTimings(weekRows(20, 21, func(d time.Weekday) int64 {
		if d == time.Tuesday {
			return 4000
		}
		return 5000
	}, 30))[20]
	if b := herb.BestTime(false); !b.DayOK || b.Day != time.Tuesday || !near(b.DayChange, -0.2) || b.PartOK {
		t.Errorf("herb best time = %+v, want Tuesdays at −20%% and no part of the day", b)
	}
	if b := herb.BestTime(true); b.DayOK {
		t.Errorf("herb best time to sell = %+v: no weekday is dearer", b)
	}
	potion := buildTimings(weekRows(10, 21, func(d time.Weekday) int64 {
		if d == time.Saturday {
			return 12000
		}
		return 10000
	}, 30))[10]
	if b := potion.BestTime(true); !b.DayOK || b.Day != time.Saturday || !near(b.DayChange, 0.2) {
		t.Errorf("potion best time to sell = %+v, want Saturdays", b)
	}
	// Under two weeks, no weekday.
	young := buildTimings(weekRows(20, 13, func(d time.Weekday) int64 {
		if d == time.Tuesday {
			return 4000
		}
		return 5000
	}, 30))[20]
	if b := young.BestTime(false); b.DayOK {
		t.Errorf("13 days: best time = %+v, want no weekday", b)
	}
	// A part of the day from planFixture: the herb is 40% cheaper in the evening.
	_, _, timings := planFixture(30)
	if b := timings[20].BestTime(false); !b.PartOK || b.Part != pricing.Evening || !near(b.PartChange, -0.4) {
		t.Errorf("planFixture herb best time = %+v", b)
	}
}

func TestExpandBreaksDownCraftedMaterials(t *testing.T) {
	// The vest takes 4 bolts, cheaper to make from 2 linen each, a leather and a vendor's thread.
	p := craftingFixture()
	out := map[int64]float64{}
	for _, rg := range p.recipes[0].reagents {
		p.expand(rg.item, float64(3*rg.quantity), 0, map[int64]bool{vest: true}, out)
	}
	if len(out) != 3 || out[linen] != 24 || out[leather] != 3 || out[thread] != 3 {
		t.Errorf("3 vests take %v, want 24 linen, 3 leather and 3 thread", out)
	}
}
