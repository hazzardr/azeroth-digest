package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/discord"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/web"
)

// shutdownTimeout bounds how long a stop waits for HTTP requests in flight and for the Discord gateway to close.
const shutdownTimeout = 10 * time.Second

// ServeCommand is the long-running process: the Discord bot, the HTTP server, and the hourly scrape.
// Configuration is environment variables; the flags exist for local runs.
type ServeCommand struct {
	// Credentials come from the environment only, so they never appear in process listings or shell history.
	DiscordToken string `required:"" env:"AZDG_DISC_TOKEN"         help:"Discord bot token."            hidden:""`
	ClientID     string `required:"" env:"AZDG_BNET_CLIENT_ID"     help:"Battle.net API client ID."     hidden:""`
	ClientSecret string `required:"" env:"AZDG_BNET_CLIENT_SECRET" help:"Battle.net API client secret." hidden:""`

	DB   string `default:"data/azdg.db" env:"AZDG_DB"   type:"path" help:"SQLite database path."`
	Host string `default:"127.0.0.1"    env:"AZDG_HOST"             help:"HTTP listen address."`
	Port string `default:"8080"         env:"PORT"                  help:"HTTP listen port."`

	Region       string `default:"us" enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region to scrape."`
	Ruleset      []int  `default:"1"                                       help:"Ruleset IDs to scrape."`
	ScrapeMinute int    `default:"20"                                      help:"Minute past each hour to scrape."`
}

func (s *ServeCommand) Run() error {
	region, err := blizzard.ParseRegion(s.Region)
	if err != nil {
		return err
	}
	if s.ScrapeMinute < 0 || s.ScrapeMinute > 59 {
		return fmt.Errorf("--scrape-minute must be 0-59, got %d", s.ScrapeMinute)
	}

	// A stop signal cancels ctx: the scrape stops, then HTTP and Discord shut down.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sqlDB, err := db.Open(ctx, s.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	// Listen before anything connects outward, so a taken port fails startup at once.
	addr := net.JoinHostPort(s.Host, s.Port)
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &http.Server{
		Handler:      web.Routes(sqlDB),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: shutdownTimeout,
		IdleTimeout:  120 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	slog.InfoContext(ctx, "http listening", slog.String("addr", addr))

	bot, err := discord.NewBot(s.DiscordToken)
	if err != nil {
		return errors.Join(fmt.Errorf("create discord bot: %w", err), server.Close())
	}
	if err := bot.Start(ctx); err != nil {
		return errors.Join(fmt.Errorf("connect to discord: %w", err), server.Close())
	}
	slog.InfoContext(ctx, "discord connection successful")

	scraper := &pricing.Scraper{Client: blizzard.NewClient(ctx, region, s.ClientID, s.ClientSecret), DB: sqlDB}
	var wg sync.WaitGroup
	wg.Go(func() {
		pricing.Hourly(ctx, s.ScrapeMinute, func(ctx context.Context) {
			// Each AH's failure is already logged; the next run retries.
			_ = scraper.ScrapeRulesets(ctx, s.Ruleset, nil)
		})
	})

	var serveErr error
	select {
	case err := <-served:
		serveErr = fmt.Errorf("http server: %w", err)
		stop()
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		serveErr = errors.Join(serveErr, fmt.Errorf("shut down http: %w", err))
	}
	bot.Close(shutdownCtx)
	wg.Wait() // the scrape commits each snapshot in one transaction, so cancelling it mid-run loses nothing stored
	return serveErr
}
