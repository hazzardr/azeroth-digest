// Package metrics is the Prometheus side of the serve process: counters the bot and web handlers bump as things
// happen, gauges read from the database at each scrape, and the handler that serves them. It's served on its own
// listener (serve's --metrics-addr), never the public one, since the counts say how many people use the bot.
//
// Nothing here is per user: the bot is public, so a Discord ID label would grow without bound. Who ran what is
// in the log, one line per interaction.
// The one exception is the addon data download's client label: its values are the names in AZDG_ADDON_TOKENS,
// which the operator hands out, so they stay few.
package metrics

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"azeroth-digest/internal/db"
)

// Registry holds every metric the app serves. It's the package's own, not Prometheus's global one, so tests and
// the CLI's other commands don't share it.
var Registry = prometheus.NewRegistry()

var factory = promauto.With(Registry)

// resultLabel is the outcome label on every counter.
const resultLabel = "result"

// Interaction kinds, for Interactions' kind label.
const (
	KindCommand      = "command"
	KindAutocomplete = "autocomplete"
	KindComponent    = "component"
	KindModal        = "modal"
	KindOther        = "other"
)

// Interactions counts Discord interactions by kind, command (empty for components and modals, whose custom IDs
// aren't commands) and result ("ok" or "error": the handler returned an error).
var Interactions = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_discord_interactions_total",
	Help: "Discord interactions handled, by kind, command and result.",
}, []string{"kind", "command", resultLabel})

// Battle.net link results, for Links' result label.
const (
	LinkLinked       = "linked"
	LinkCancelled    = "cancelled"     // the player declined, or Battle.net refused the request
	LinkIncomplete   = "incomplete"    // no state or code
	LinkExpired      = "expired"       // unknown, used or expired state
	LinkNoCharacters = "no_characters" // the account has no Forever characters
	LinkFailed       = "failed"        // Battle.net or the database failed
)

// Links counts Battle.net link callbacks by result.
var Links = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_battlenet_links_total",
	Help: "Battle.net link callbacks, by result.",
}, []string{resultLabel})

// Digest send results, for Digests' result label.
const (
	DigestSent      = "sent"
	DigestRetrying  = "retrying"   // failed, and will be tried again in the slot's window
	DigestFailed    = "failed"     // failed for the last time; the user is told
	DigestMaybeSent = "maybe_sent" // reached Discord with no answer, so never tried again
)

// Digests counts digest sends by result. One digest can count as retrying more than once before sent or failed.
var Digests = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_digests_total",
	Help: "Digest DM sends, by result.",
}, []string{resultLabel})

// Sales estimate outcomes, for CommoditySnapshots' and GearSnapshots' sales label.
const (
	SalesEstimated = "estimated"
	SalesNone      = "none" // the first since starting, or too long after the one before
)

// CommoditySnapshots counts stored commodity snapshots by whether their sales were estimated from the one
// before. All "none" after the first hour means the comparison isn't happening.
var CommoditySnapshots = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_commodity_snapshots_total",
	Help: "Commodity snapshots stored, by whether their sales were estimated from the one before.",
}, []string{"sales"})

// UnitsSold counts estimated commodity units sold, over every auction house.
var UnitsSold = factory.NewCounter(prometheus.CounterOpts{
	Name: "azdg_estimated_units_sold_total",
	Help: "Estimated commodity units sold, over every auction house: a lower bound.",
})

// GearSnapshots counts stored auctions (gear) snapshots by whether crafted gear's sales were estimated from the
// one before, like CommoditySnapshots.
var GearSnapshots = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_gear_snapshots_total",
	Help: "Auctions (gear) snapshots stored, by whether crafted gear's sales were estimated from the one before.",
}, []string{"sales"})

// GearSold counts estimated crafted gear sold, over every auction house.
var GearSold = factory.NewCounter(prometheus.CounterOpts{
	Name: "azdg_estimated_gear_sold_total",
	Help: "Estimated crafted gear sold, over every auction house: a lower bound.",
})

// Addon data download results, for AddonDownloads' result label.
const (
	AddonOK           = "ok"           // sent the file
	AddonNotModified  = "not_modified" // the client has it already (304)
	AddonUnauthorized = "unauthorized" // no token, or an unknown one (401)
	AddonUnavailable  = "unavailable"  // no file built yet (503)
)

// AddonUnknownClient is AddonDownloads' client label for a request whose token matched no name.
const AddonUnknownClient = "unknown"

// AddonDownloads counts requests for the addon's data file by client (the token's name in AZDG_ADDON_TOKENS) and
// result.
var AddonDownloads = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_addon_downloads_total",
	Help: "Addon data file requests, by client (token name, or unknown) and result.",
}, []string{"client", resultLabel})

// AddonLastPull is when each client last got the data file or was told it had it (ok or not_modified).
var AddonLastPull = factory.NewGaugeVec(prometheus.GaugeOpts{
	Name: "azdg_addon_last_pull_timestamp_seconds",
	Help: "When each client (token name) last pulled the addon data file, ok or not modified; absent until then.",
}, []string{"client"})

// Addon data file build results, for AddonExports' result label.
const (
	ExportOK     = "ok"
	ExportFailed = "failed"
)

// AddonExports counts builds of the addon's data file by result.
var AddonExports = factory.NewCounterVec(prometheus.CounterOpts{
	Name: "azdg_addon_exports_total",
	Help: "Builds of the addon data file, by result.",
}, []string{resultLabel})

// AddonExportTime is when the addon data file being served was built, and AddonExportItems how many items it has.
var (
	AddonExportTime = factory.NewGauge(prometheus.GaugeOpts{
		Name: "azdg_addon_export_timestamp_seconds",
		Help: "When the addon data file being served was built; 0 for none yet.",
	})
	AddonExportItems = factory.NewGauge(prometheus.GaugeOpts{
		Name: "azdg_addon_export_items",
		Help: "Items in the addon data file being served, over every market.",
	})
)

// StartAddonClients starts each client's download series at 0, so a client that never pulls still has a series
// for an alert to find.
func StartAddonClients(names []string) {
	for _, n := range append(names, AddonUnknownClient) {
		for _, r := range []string{AddonOK, AddonNotModified, AddonUnauthorized, AddonUnavailable} {
			if (n == AddonUnknownClient) != (r == AddonUnauthorized) { // only unknown tokens are refused
				continue
			}
			AddonDownloads.WithLabelValues(n, r)
		}
	}
}

// Start every bounded series at 0, so the first link or digest after a restart shows up in increase().
func init() {
	for _, r := range []string{LinkLinked, LinkCancelled, LinkIncomplete, LinkExpired, LinkNoCharacters, LinkFailed} {
		Links.WithLabelValues(r)
	}
	for _, r := range []string{DigestSent, DigestRetrying, DigestFailed, DigestMaybeSent} {
		Digests.WithLabelValues(r)
	}
	for _, s := range []string{SalesEstimated, SalesNone} {
		CommoditySnapshots.WithLabelValues(s)
		GearSnapshots.WithLabelValues(s)
	}
	for _, r := range []string{ExportOK, ExportFailed} {
		AddonExports.WithLabelValues(r)
	}
}

// statsTimeout bounds the database read behind each scrape.
const statsTimeout = 5 * time.Second

// Database gauges, read at each scrape.
var (
	linkedUsersDesc = prometheus.NewDesc("azdg_linked_users",
		"Discord users with a linked Battle.net account.", nil, nil)
	charactersDesc = prometheus.NewDesc("azdg_linked_characters",
		"Characters on linked Battle.net accounts.", nil, nil)
	digestUsersDesc = prometheus.NewDesc("azdg_digest_users",
		"Users with at least one profession in their digest, by schedule state "+
			"(active, muted, or unscheduled: no schedule saved).", []string{"state"}, nil)
	lastSnapshotDesc = prometheus.NewDesc("azdg_auction_last_snapshot_timestamp_seconds",
		"When the newest stored auction house publication was fetched; 0 for none.", nil, nil)
	statsUpDesc = prometheus.NewDesc("azdg_database_stats_up",
		"1 if the database counts were read at this scrape, 0 if the read failed.", nil, nil)
)

// dbCollector reads the database gauges at each scrape.
type dbCollector struct {
	db *sql.DB
}

// RegisterDB adds the database gauges, read from sqlDB at each scrape, plus the Go runtime and process metrics.
// serve calls it once.
func RegisterDB(sqlDB *sql.DB) {
	Registry.MustRegister(
		&dbCollector{db: sqlDB},
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
}

func (c *dbCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- linkedUsersDesc
	ch <- charactersDesc
	ch <- digestUsersDesc
	ch <- lastSnapshotDesc
	ch <- statsUpDesc
}

func (c *dbCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), statsTimeout)
	defer cancel()
	s, err := db.New(c.db).UsageStats(ctx)
	if err != nil {
		slog.WarnContext(ctx, "read metrics from database", slog.Any("err", err))
		ch <- prometheus.MustNewConstMetric(statsUpDesc, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(statsUpDesc, prometheus.GaugeValue, 1)
	ch <- prometheus.MustNewConstMetric(linkedUsersDesc, prometheus.GaugeValue, float64(s.LinkedUsers))
	ch <- prometheus.MustNewConstMetric(charactersDesc, prometheus.GaugeValue, float64(s.Characters))
	ch <- prometheus.MustNewConstMetric(digestUsersDesc, prometheus.GaugeValue, float64(s.ActiveDigests), "active")
	ch <- prometheus.MustNewConstMetric(digestUsersDesc, prometheus.GaugeValue, float64(s.MutedDigests), "muted")
	ch <- prometheus.MustNewConstMetric(digestUsersDesc, prometheus.GaugeValue,
		float64(s.DigestUsers-s.ActiveDigests-s.MutedDigests), "unscheduled")
	ch <- prometheus.MustNewConstMetric(lastSnapshotDesc, prometheus.GaugeValue, float64(s.LastSnapshot))
}

// Handler serves the registry in the Prometheus text format.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{Registry: Registry}))
	return mux
}
