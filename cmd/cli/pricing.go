package cli

import (
	"context"
	"errors"
	"log/slog"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/pricing"
)

type PricingCommand struct {
	Scrape ScrapeCommand `cmd:"" help:"Snapshot WoW: Forever auction houses from the Battle.net API."`
}

type ScrapeCommand struct {
	// Credentials come from the environment only, so they never appear in process listings or shell history.
	ClientID     string `required:"" env:"AZDG_BNET_CLIENT_ID"     help:"Battle.net API client ID."     hidden:""`
	ClientSecret string `required:"" env:"AZDG_BNET_CLIENT_SECRET" help:"Battle.net API client secret." hidden:""`

	Region  string `default:"us" enum:"us,eu,kr,tw" help:"API region."`
	Ruleset []int  `default:"1"  help:"Ruleset IDs to scrape (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP)."`
	AH      []int  `             help:"Auction house IDs to scrape. Default: every AH in each ruleset."`
	Out     string `default:"data/pricing" type:"path" help:"Directory to write snapshots to."`
}

func (s *ScrapeCommand) Run() error {
	region, err := blizzard.ParseRegion(s.Region)
	if err != nil {
		return err
	}
	ctx := context.Background()
	scraper := &pricing.Scraper{
		Client: blizzard.NewClient(ctx, region, s.ClientID, s.ClientSecret),
		OutDir: s.Out,
	}

	var failed bool
	for _, rulesetID := range s.Ruleset {
		results, err := scraper.Scrape(ctx, rulesetID, s.AH)
		for _, r := range results {
			slog.Info("auction house scraped",
				slog.String("region", s.Region),
				slog.Int("ruleset", rulesetID),
				slog.Int("ah", r.AuctionHouse),
				slog.Bool("empty", r.Empty),
				slog.Bool("unchanged", r.Skipped),
				slog.Any("files", r.Files),
			)
		}
		if err != nil {
			slog.Error("scrape errors", slog.Int("ruleset", rulesetID), slog.Any("err", err))
			failed = true
		}
	}
	if failed {
		return errors.New("one or more auction houses failed to scrape")
	}
	return nil
}
