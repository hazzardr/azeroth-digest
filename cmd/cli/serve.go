package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"azeroth-digest/internal/addon"
	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/discord"
	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/metrics"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
	"azeroth-digest/internal/web"
)

const (
	// connectTimeout bounds the Discord login at startup.
	connectTimeout = 30 * time.Second
	// shutdownTimeout bounds how long a stop waits for HTTP requests in flight, and for the Discord gateway to
	// close.
	shutdownTimeout = 10 * time.Second
	// writeTimeout bounds a response. The Battle.net callback makes several API calls, so it's generous.
	writeTimeout = 45 * time.Second
)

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
	// BaseURL is the public URL; Battle.net redirects to BaseURL + web.CallbackPath, which must be registered on
	// the Battle.net client exactly.
	BaseURL string `env:"AZDG_BASE_URL" help:"Public URL of the HTTP server. Default http://localhost:PORT."`
	// MetricsAddr serves /metrics on a listener of its own, so it stays off whatever exposes the main one.
	MetricsAddr string `env:"AZDG_METRICS_ADDR" help:"host:port to serve Prometheus /metrics on. Empty: off."`

	// AddonTokens are tokens for the addon's data file download besides /addon's: each name=token is one
	// person's sync, with no digest in their file. Kept while syncs move to /addon tokens.
	AddonTokens string `env:"AZDG_ADDON_TOKENS" help:"name=token,... allowed addon data besides /addon's." hidden:""`
	// addonClients is AddonTokens, parsed by AfterApply.
	addonClients []addon.Client

	Region       string `default:"us" enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region to scrape."`
	Ruleset      []int  `default:"1"                                       help:"Ruleset IDs to scrape."`
	ScrapeMinute int    `default:"20"                                      help:"Minute past each hour to scrape."`
}

// AfterApply checks AZDG_ADDON_TOKENS as the command line is read. It's parsed here, not by kong, because kong
// quotes a bad value in its error, and this one holds tokens.
func (s *ServeCommand) AfterApply() error {
	var err error
	s.addonClients, err = addon.ParseTokens(s.AddonTokens)
	return err
}

func (s *ServeCommand) Run() error {
	region, err := blizzard.ParseRegion(s.Region)
	if err != nil {
		return err
	}
	if s.ScrapeMinute < 0 || s.ScrapeMinute > 59 {
		return fmt.Errorf("--scrape-minute must be 0-59, got %d", s.ScrapeMinute)
	}
	baseURL, err := parseBaseURL(s.BaseURL, s.Port)
	if err != nil {
		return err
	}

	// A stop signal cancels ctx: the scrape stops, then HTTP and Discord shut down.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sqlDB, err := db.Open(ctx, s.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	// Bind before connecting outward, so a taken port fails startup at once.
	ln, err := s.listen(ctx)
	if err != nil {
		return err
	}
	defer ln.close() // already closed by Serve/Shutdown on the normal path

	client := blizzard.NewClient(ctx, region, s.ClientID, s.ClientSecret)
	linker := &link.Linker{
		DB:     sqlDB,
		OAuth:  blizzard.OAuthConfig(s.ClientID, s.ClientSecret, baseURL+web.CallbackPath),
		Region: region,
		App:    client,
	}

	catalog := &gamedata.Catalog{Client: client, DB: sqlDB}
	bot, err := connectDiscord(ctx, s.DiscordToken, &discord.Deps{
		Linker: linker, Analyzer: &trends.Analyzer{DB: sqlDB, Region: string(region)}, ItemIcon: catalog.Icon,
		BaseURL: baseURL,
	})
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		bot.Close(closeCtx)
	}()
	slog.InfoContext(ctx, "discord connected")

	checks := []web.Check{
		{Name: "database", Run: sqlDB.PingContext, Critical: true},
		{Name: "discord", Run: bot.Check},
		{Name: "battlenet", Run: client.Check},
	}
	// Fail fast: a bad token or unreachable dependency stops startup instead of surfacing at the first scrape.
	if err := web.CheckAll(ctx, checks); err != nil {
		return fmt.Errorf("startup checks: %w", err)
	}
	slog.InfoContext(ctx, "startup checks passed")

	addonData := &addon.Server{
		Analyzer: &trends.Analyzer{DB: sqlDB, Region: string(region)}, DB: sqlDB, Clients: s.addonClients,
		Characters: linker.Characters,
	}
	startAddonMetrics(ctx, sqlDB, s.addonClients, baseURL)
	routes := &web.Server{
		InstallURL: bot.InstallURL(), Checks: checks, Linker: linker, OnLinked: bot.NotifyLinked,
		DiscordKey: bot.PublicKey(), OnInstalled: bot.Welcome, AddonData: addonData.Handler(),
	}
	servers, served := startHTTP(ctx, ln, routes.Routes(), sqlDB)
	slog.InfoContext(ctx, "http listening", slog.String("addr", ln.http.Addr().String()),
		slog.String("battlenet_redirect", linker.OAuth.RedirectURL), slog.String("discord_events", baseURL+web.EventsPath))

	scraper := &pricing.Scraper{Client: client, DB: sqlDB}
	var wg sync.WaitGroup
	wg.Go(func() {
		pricing.Hourly(ctx, s.ScrapeMinute, func(ctx context.Context) {
			hourly(ctx, scraper, linker, catalog, s.Ruleset, addonData)
		})
	})
	// Digest DMs at 9 AM and 6 PM New York time, for whoever has them scheduled.
	digests := &digest.Sender{
		DB: sqlDB, Characters: linker.Characters,
		Deliver: digestDelivery(&trends.Analyzer{DB: sqlDB, Region: string(region)}, bot),
		Failed:  bot.SendDigestFailed,
	}
	wg.Go(func() { digests.Run(ctx) })
	// Reminders at the start of each part of the day, for whoever turned them on with /remind.
	reminders := &digest.ReminderSender{
		DB: sqlDB, Characters: linker.Characters,
		Remind: reminderDelivery(&trends.Analyzer{DB: sqlDB, Region: string(region)}, bot),
	}
	wg.Go(func() { reminders.Run(ctx) })

	var serveErr error
	select {
	case err := <-served:
		serveErr = fmt.Errorf("http server: %w", err)
		stop()
	case <-ctx.Done():
		slog.Info("shutting down")
	}
	return errors.Join(serveErr, shutdown(servers, &wg))
}

// listeners are serve's bound sockets: the app's HTTP, and /metrics when --metrics-addr is set (nil otherwise).
type listeners struct {
	http, metrics net.Listener
}

func (s *ServeCommand) listen(ctx context.Context) (listeners, error) {
	var ln listeners
	var err error
	ln.http, err = (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return ln, fmt.Errorf("listen: %w", err)
	}
	if s.MetricsAddr != "" {
		ln.metrics, err = (&net.ListenConfig{}).Listen(ctx, "tcp", s.MetricsAddr)
		if err != nil {
			ln.http.Close()
			return ln, fmt.Errorf("listen for metrics: %w", err)
		}
	}
	return ln, nil
}

func (ln listeners) close() {
	ln.http.Close()
	if ln.metrics != nil {
		ln.metrics.Close()
	}
}

// startHTTP serves routes on ln.http and, when it's bound, /metrics (with the database gauges) on ln.metrics.
// Each server's exit goes to the returned channel; the servers are for shutdown.
func startHTTP(ctx context.Context, ln listeners, routes http.Handler, sqlDB *sql.DB) ([]*http.Server, <-chan error) {
	served := make(chan error, 2)
	server := &http.Server{
		Handler:      routes,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: writeTimeout,
		IdleTimeout:  120 * time.Second,
	}
	go func() { served <- server.Serve(ln.http) }()
	servers := []*http.Server{server}
	if ln.metrics != nil {
		metrics.RegisterDB(sqlDB)
		metricsServer := &http.Server{
			Handler:      metrics.Handler(),
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 15 * time.Second,
		}
		go func() { served <- metricsServer.Serve(ln.metrics) }()
		servers = append(servers, metricsServer)
		slog.InfoContext(ctx, "metrics listening", slog.String("addr", ln.metrics.Addr().String()))
	}
	return servers, served
}

// startAddonMetrics starts the download metrics of every client there is: AZDG_ADDON_TOKENS' names and the
// /addon tokens issued so far (new ones start their own).
func startAddonMetrics(ctx context.Context, sqlDB *sql.DB, clients []addon.Client, baseURL string) {
	names := make([]string, 0, len(clients))
	for _, c := range clients {
		names = append(names, c.Name)
	}
	issued, err := addon.TokenNames(ctx, sqlDB)
	if err != nil {
		slog.WarnContext(ctx, "addon tokens", slog.Any("err", err))
	}
	metrics.StartAddonClients(append(names, issued...))
	slog.InfoContext(ctx, "addon data download on", slog.String("url", baseURL+addon.DataPath),
		slog.Any("env_clients", names), slog.Int("addon_tokens", len(issued)))
}

// buildAddonData builds the addon's data file after a scrape. A failure keeps serving the last build, and the
// next hour tries again.
func buildAddonData(ctx context.Context, s *addon.Server) {
	if err := s.Build(ctx, time.Now()); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "build addon data", slog.Any("err", err))
	}
}

// hourly is the work after each auction house publication. Every step keeps going after a failure, which it
// logs, and the next hour retries.
func hourly(ctx context.Context, scraper *pricing.Scraper, linker *link.Linker, catalog *gamedata.Catalog,
	rulesets []int, addonData *addon.Server,
) {
	_ = scraper.ScrapeRulesets(ctx, rulesets, nil) // each AH's failure is already logged
	// Keep characters' professions current: those in someone's digest, and those with none yet.
	if err := linker.RefreshCharacters(ctx); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "refresh characters", slog.Any("err", err))
	}
	// Cache what new recipes make and use, and what newly listed items are.
	res, err := catalog.Sync(ctx)
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "sync game data", slog.Any("err", err))
	}
	if res.Professions+res.Recipes+res.Items+res.Failed > 0 {
		slog.InfoContext(ctx, "game data synced",
			slog.Int("professions", res.Professions), slog.Int("recipes", res.Recipes), slog.Int("items", res.Items),
			slog.Int("failed", res.Failed))
	}
	// Summarize finished days and prune old hourly rows.
	if _, err := scraper.RollUp(ctx); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "roll up prices", slog.Any("err", err))
	}
	// The addon's data file, from the new snapshot and summaries.
	buildAddonData(ctx, addonData)
}

// shutdown stops the HTTP servers, giving requests in flight shutdownTimeout, and waits for the scrape to stop.
// The scrape commits each snapshot in one transaction, so cancelling it mid-run loses nothing already stored.
func shutdown(servers []*http.Server, scrape *sync.WaitGroup) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	var errs []error
	for _, server := range servers {
		if err := server.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shut down http: %w", err))
		}
	}
	scrape.Wait()
	return errors.Join(errs...)
}

// connectDiscord logs the bot in and waits for the gateway, so a bad token fails startup.
func connectDiscord(ctx context.Context, token string, deps *discord.Deps) (*discord.Bot, error) {
	bot, err := discord.NewBot(token, deps)
	if err != nil {
		return nil, fmt.Errorf("create discord bot: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := bot.Connect(ctx); err != nil {
		closeCtx, cancelClose := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancelClose()
		bot.Close(closeCtx) // stop any reconnect loop the gateway started
		return nil, fmt.Errorf("connect to discord: %w", err)
	}
	return bot, nil
}

// parseBaseURL checks the public URL: http(s), a host, and no path, since routes live at the root. Empty means
// http://localhost:PORT, for local runs.
func parseBaseURL(raw, port string) (string, error) {
	if raw == "" {
		raw = "http://localhost:" + port
	}
	raw = strings.TrimSuffix(raw, "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("AZDG_BASE_URL must be an http(s) URL like https://azdg.example.com, got %q", raw)
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("AZDG_BASE_URL must be just a scheme and host, with no path, got %q", raw)
	}
	return raw, nil
}
