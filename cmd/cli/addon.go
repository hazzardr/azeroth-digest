package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"azeroth-digest/internal/addon"
	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/tray"
	"azeroth-digest/internal/trends"
)

type AddonCommand struct {
	Sync   AddonSyncCommand   `cmd:"" help:"Download the addon's price history into the game's AddOns folder."`
	Tray   AddonTrayCommand   `cmd:"" help:"Windows: sync from a tray icon (azeroth-digest-sync.exe runs this)."`
	Export AddonExportCommand `cmd:"" help:"Write the addon's data file from a database, as serve builds it."`
}

// AddonSyncCommand runs on the computer that plays: it keeps AzerothDigest_Data/Data.lua current.
type AddonSyncCommand struct {
	URL    string        `required:"" env:"AZDG_ADDON_URL"    help:"The bot's public URL, e.g. https://azdg.example.com."`
	Token  string        `required:"" env:"AZDG_ADDON_TOKEN"  help:"Your name's token in AZDG_ADDON_TOKENS." hidden:""`
	AddOns string        `required:"" env:"AZDG_ADDONS_DIR"   help:"The game's Interface/AddOns folder." type:"path"`
	Every  time.Duration `default:"0" help:"Sync again this often, e.g. 1h; 0 syncs once and exits."`
}

func (a *AddonSyncCommand) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := &addon.Syncer{URL: a.URL, Token: a.Token, AddOns: a.AddOns}
	syncOnce := func() error {
		res, err := s.Sync(ctx)
		switch {
		case err != nil:
			return err
		case res.Changed:
			slog.Info("addon data updated: /reload in the game to read it", slog.Int("bytes", res.Bytes))
		default:
			slog.Info("addon data already current")
		}
		return nil
	}
	if a.Every <= 0 {
		return syncOnce()
	}
	if a.Every < 5*time.Minute {
		return errors.New("--every under 5m: the bot builds the file once an hour")
	}
	for {
		if err := syncOnce(); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			slog.Warn("addon sync failed; trying again later", slog.Any("err", err))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(a.Every):
		}
	}
}

// AddonTrayCommand is the Windows tray: azeroth-digest-sync.exe runs it when started with no arguments.
type AddonTrayCommand struct{}

func (AddonTrayCommand) Run() error {
	logPath, err := LogPath()
	if err != nil {
		return err
	}
	return tray.Run(logPath)
}

// AddonExportCommand writes the data file serve would build, for a look at it or to copy into the game by hand.
type AddonExportCommand struct {
	Region string `default:"us"           enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region."`
	DB     string `default:"data/azdg.db" env:"AZDG_DB" type:"path" help:"SQLite database path."`
	Out    string `default:"-" help:"File to write; - for standard output."`
	// DigestFor puts a user's digest in the file, as their /addon token's download has it.
	DigestFor int64 `help:"Discord user ID whose digest to put in the file, as their download has it."`
}

func (e *AddonExportCommand) Run() error {
	region, err := blizzard.ParseRegion(e.Region)
	if err != nil {
		return err
	}
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, e.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	now := time.Now()
	analyzer := &trends.Analyzer{DB: sqlDB, Region: string(region)}
	markets, err := analyzer.Export(ctx, now)
	if err != nil {
		return err
	}
	groups, err := analyzer.StarterGroups(ctx, markets)
	if err != nil {
		return err
	}
	extra := trends.GroupsLua(groups)
	if e.DigestFor != 0 {
		linker := &link.Linker{DB: sqlDB}
		digest, err := addon.Digest(ctx, analyzer, linker.Characters, e.DigestFor, now)
		if err != nil {
			return fmt.Errorf("digest: %w", err)
		}
		extra = append(extra, digest...)
	}
	body := trends.ExportLuaWith(string(region), now, markets, extra)
	if e.Out == "-" {
		_, err = os.Stdout.Write(body)
		return err
	}
	if err := os.WriteFile(e.Out, body, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", e.Out, err)
	}
	for _, m := range markets {
		slog.Info("exported", slog.String("market", m.Name), slog.Int("items", len(m.Items)))
	}
	return nil
}
