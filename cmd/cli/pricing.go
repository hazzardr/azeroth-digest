package cli

import (
	"context"
	"errors"
	"log/slog"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

type PricingCommand struct {
	Scrape ScrapeCommand `cmd:"" help:"Store WoW: Forever auction house prices from the Battle.net API."`
}

type ScrapeCommand struct {
	// Credentials come from the environment only, so they never appear in process listings or shell history.
	ClientID     string `required:"" env:"AZDG_BNET_CLIENT_ID"     help:"Battle.net API client ID."     hidden:""`
	ClientSecret string `required:"" env:"AZDG_BNET_CLIENT_SECRET" help:"Battle.net API client secret." hidden:""`

	Region  string `default:"us" enum:"us,eu,kr,tw" help:"API region."`
	Ruleset []int  `default:"1"  help:"Ruleset IDs to scrape (1 PvP, 2 Normal, 3 Roleplay, 15 Roleplay PvP)."`
	AH      []int  `             help:"Auction house IDs to scrape. Default: every AH in each ruleset."`
	DB      string `default:"data/azdg.db" env:"AZDG_DB" type:"path" help:"SQLite database path."`
}

func (s *ScrapeCommand) Run() error {
	region, err := blizzard.ParseRegion(s.Region)
	if err != nil {
		return err
	}
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, s.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	scraper := &pricing.Scraper{
		Client: blizzard.NewClient(ctx, region, s.ClientID, s.ClientSecret),
		DB:     sqlDB,
	}

	var failed bool
	for _, rulesetID := range s.Ruleset {
		results, err := scraper.Scrape(ctx, rulesetID, s.AH)
		for _, r := range results {
			slog.Info("auction house scraped",
				slog.String("region", s.Region),
				slog.Int("ruleset", rulesetID),
				slog.Int("ah", r.AuctionHouse),
				slog.Int("stored", r.Stored),
				slog.Int("not_modified", r.NotModified),
				slog.Int("listings", r.Listings),
				slog.Int("items", r.Items),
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
