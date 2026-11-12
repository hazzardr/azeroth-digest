package cli

import (
	"context"
	"log/slog"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

type PricingCommand struct {
	Scrape ScrapeCommand `cmd:"" help:"Store WoW: Forever auction house prices from the Battle.net API."`
	Rollup RollupCommand `cmd:"" help:"Summarize finished days of prices and prune old hourly rows."`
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

	return scraper.ScrapeRulesets(ctx, s.Ruleset, s.AH)
}

// RollupCommand runs the daily price summary that serve runs every hour.
type RollupCommand struct {
	Region string `default:"us" enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region."`
	DB     string `default:"data/azdg.db" env:"AZDG_DB" type:"path" help:"SQLite database path."`
}

func (r *RollupCommand) Run() error {
	region, err := blizzard.ParseRegion(r.Region)
	if err != nil {
		return err
	}
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, r.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	// The rollup only reads the database; the client just carries the region.
	scraper := &pricing.Scraper{Client: blizzard.NewClientWithHTTP(region, region.BaseURL(), nil), DB: sqlDB}
	res, err := scraper.RollUp(ctx)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "rollup done", slog.Int("days", res.Days), slog.Int("part_days", res.PartDays),
		slog.Int("gear_part_days", res.GearPartDays),
		slog.Int64("pruned_snapshots", res.Pruned))
	return nil
}
