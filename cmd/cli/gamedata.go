package cli

import (
	"context"
	"log/slog"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/gamedata"
)

type GamedataCommand struct {
	Sync GamedataSyncCommand `cmd:"" help:"Cache recipes and items from the static API, as serve does every hour."`
}

type GamedataSyncCommand struct {
	// Credentials come from the environment only, so they never appear in process listings or shell history.
	ClientID     string `required:"" env:"AZDG_BNET_CLIENT_ID"     help:"Battle.net API client ID."     hidden:""`
	ClientSecret string `required:"" env:"AZDG_BNET_CLIENT_SECRET" help:"Battle.net API client secret." hidden:""`

	Region string `default:"us" enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region."`
	DB     string `default:"data/azdg.db" env:"AZDG_DB" type:"path" help:"SQLite database path."`
}

func (g *GamedataSyncCommand) Run() error {
	region, err := blizzard.ParseRegion(g.Region)
	if err != nil {
		return err
	}
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, g.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	catalog := &gamedata.Catalog{Client: blizzard.NewClient(ctx, region, g.ClientID, g.ClientSecret), DB: sqlDB}
	res, err := catalog.Sync(ctx)
	slog.InfoContext(ctx, "game data synced",
		slog.Int("professions", res.Professions), slog.Int("recipes", res.Recipes), slog.Int("items", res.Items),
		slog.Int("failed", res.Failed))
	return err
}
