package pricing

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// ScrapeRulesets scrapes each ruleset in turn, logging one line per auction house. It keeps going after a
// failure and returns an error if any auction house failed; the details are logged.
func (s *Scraper) ScrapeRulesets(ctx context.Context, rulesetIDs, ahIDs []int) error {
	region := string(s.Client.Region())
	var failed bool
	for _, rulesetID := range rulesetIDs {
		results, err := s.Scrape(ctx, rulesetID, ahIDs)
		if ctx.Err() != nil {
			// Stopping mid-scrape: every snapshot already stored was committed whole, so there's nothing to report.
			slog.InfoContext(context.WithoutCancel(ctx), "scrape stopped", slog.String("region", region))
			return ctx.Err()
		}
		for _, r := range results {
			slog.InfoContext(ctx, "auction house scraped",
				slog.String("region", region),
				slog.Int("ruleset", rulesetID),
				slog.Int("ah", r.AuctionHouse),
				slog.Int("stored", r.Stored),
				slog.Int("not_modified", r.NotModified),
				slog.Int("listings", r.Listings),
				slog.Int("items", r.Items),
			)
		}
		if err != nil {
			slog.ErrorContext(ctx, "scrape errors",
				slog.String("region", region), slog.Int("ruleset", rulesetID), slog.Any("err", err))
			failed = true
		}
	}
	if failed {
		return errors.New("one or more auction houses failed to scrape")
	}
	return nil
}

// NextRun is the first time strictly after now that is minute minutes past an hour (UTC hours).
func NextRun(now time.Time, minute int) time.Time {
	next := now.Truncate(time.Hour).Add(time.Duration(minute) * time.Minute)
	if !next.After(now) {
		next = next.Add(time.Hour)
	}
	return next
}

// Hourly calls run once straight away, then at minute past every hour, until ctx is done. Runs never overlap:
// one that overruns the next slot delays it to the slot after. Blizzard republishes auction houses at about
// :17, so a minute of 20 picks up each publication soon after it appears; the run at startup catches up on
// anything missed while the process was down.
func Hourly(ctx context.Context, minute int, run func(context.Context)) {
	for {
		run(ctx)
		timer := time.NewTimer(time.Until(NextRun(time.Now(), minute)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
