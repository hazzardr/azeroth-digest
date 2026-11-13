package trends

import (
	"cmp"
	"context"
	"slices"
	"time"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
)

// A reminder goes out at the start of a part of the day, when it's time to buy or sell one of the user's crafts:
// its plan by part of the day buys or sells then, its plan by day of the week does today (said in the first
// reminder of the day, the morning's, or the night's for who has those), or prices right now are well off usual.
const (
	// remindSignal is how far from usual prices right now have to be for a reminder without a plan: more than
	// /now's NowSignal, so a reminder is worth the ping.
	remindSignal = 2 * NowSignal
	// RemindN is how many crafts a reminder names to buy, and as many to sell.
	RemindN = 5
)

// RemindReason is why a reminder names a craft.
type RemindReason int

const (
	RemindPlan     RemindReason = iota // its plan by part of the day buys or sells now
	RemindWeekPlan                     // its plan by day of the week buys or sells today
	RemindNow                          // prices right now are well off usual
)

// RemindItem is one craft in a reminder.
type RemindItem struct {
	Craft
	Reason RemindReason
}

// ReminderReport is one reminder: what to buy and sell, at the start of Part on Day.
type ReminderReport struct {
	Part      pricing.Part
	Day       time.Weekday
	Buy, Sell []RemindItem
}

// Empty is true when there's nothing to remind about.
func (r ReminderReport) Empty() bool { return len(r.Buy) == 0 && len(r.Sell) == 0 }

// Reminder works out the reminder for the part of the day now is in. first says whether it's the first reminder
// of the day the user gets, which names the day's plans by day of the week.
func (a *Analyzer) Reminder(ctx context.Context, discordUserID int64, chars []link.Character, now time.Time,
	first bool,
) (ReminderReport, error) {
	day, part := pricing.PartOf(now)
	r := ReminderReport{Part: part, Day: day.Weekday()}
	md, err := a.load(ctx, discordUserID, chars, now)
	if err == nil {
		err = md.timingsErr // plans are from them
	}
	if err != nil || !md.report.Followed || md.timings == nil {
		return r, err
	}
	best := map[int64]Craft{}
	for i := range md.recipes {
		rc := &md.recipes[i]
		if !rc.selected {
			continue
		}
		c, ok := md.pricer.craft(rc)
		if !ok {
			continue
		}
		md.enrich(&c)
		keepBestPlan(best, c)
	}
	for _, c := range best {
		if reason, ok := remindBuy(c, part, r.Day, first); ok {
			r.Buy = append(r.Buy, RemindItem{c, reason})
		}
		if reason, ok := remindSell(c, part, r.Day, first); ok {
			r.Sell = append(r.Sell, RemindItem{c, reason})
		}
	}
	for _, list := range []*[]RemindItem{&r.Buy, &r.Sell} {
		slices.SortFunc(*list, func(x, y RemindItem) int {
			return cmp.Or(cmp.Compare(x.Reason, y.Reason), cmp.Compare(y.gain(), x.gain()), cmp.Compare(x.Item, y.Item))
		})
		*list = (*list)[:min(len(*list), RemindN)]
	}
	return r, nil
}

// remindBuy says whether a reminder names the craft to buy materials for, and why. A plan's buy time is left out
// when prices right now say the materials are over usual: not today.
func remindBuy(c Craft, part pricing.Part, day time.Weekday, first bool) (RemindReason, bool) {
	dear := false
	if c.Now != nil {
		ch, ok := c.Now.BuyChange()
		dear = ok && ch >= NowSignal
	}
	switch {
	case c.Plan != nil && c.Plan.Buy == part && !dear:
		return RemindPlan, true
	case first && c.WeekPlan != nil && c.WeekPlan.Buy == day && !dear:
		return RemindWeekPlan, true
	case c.Now != nil && c.Now.BuyNow():
		ch, _ := c.Now.BuyChange()
		return RemindNow, ch <= -remindSignal && c.Profit[Now] > 0
	}
	return 0, false
}

// remindSell says whether a reminder names the craft to sell, and why. A plan's sell time is left out when the
// product is under usual right now.
func remindSell(c Craft, part pricing.Part, day time.Weekday, first bool) (RemindReason, bool) {
	cheap := c.Now != nil && c.Now.HoldNow()
	switch {
	case c.Plan != nil && c.Plan.Sell == part && !cheap:
		return RemindPlan, true
	case first && c.WeekPlan != nil && c.WeekPlan.Sell == day && !c.WeekPlan.SameDay() && !cheap:
		return RemindWeekPlan, true
	case c.Now != nil && c.Now.SellNow():
		ch, _ := c.Now.SellChange()
		return RemindNow, ch >= remindSignal
	}
	return 0, false
}

// gain is what the reason for naming the craft gains a craft: its plan's, or right now's.
func (it RemindItem) gain() int64 {
	switch {
	case it.Reason == RemindPlan && it.Plan != nil:
		return it.Plan.Gain
	case it.Reason == RemindWeekPlan && it.WeekPlan != nil:
		return it.WeekPlan.Gain
	case it.Now != nil:
		return it.Now.Gain()
	}
	return 0
}
