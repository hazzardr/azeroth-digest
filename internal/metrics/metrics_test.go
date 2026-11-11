package metrics //nolint:testpackage // tests the unexported collector against its own registry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"azeroth-digest/internal/db"
)

func TestDBCollector(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "azdg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	// Three linked users: 1 active with a profession, 2 muted with one, 3 with one and no schedule. Plus a
	// schedule for 4, who has no profession chosen and so counts nowhere.
	for _, q := range []string{
		`INSERT INTO linked_accounts (discord_user_id, region, battlenet_account_id, linked_at) VALUES
			(1, 'us', 11, '2026-11-01 00:00:00+00:00'),
			(2, 'us', 12, '2026-11-01 00:00:00+00:00'),
			(3, 'us', 13, '2026-11-01 00:00:00+00:00'),
			(4, 'us', 14, '2026-11-01 00:00:00+00:00')`,
		`INSERT INTO characters (region, character_id, discord_user_id, slug, name, level, class_name, race_name,
			faction, updated_at) VALUES
			('us', 101, 1, 's', 'A', 60, 'Mage', 'Gnome', 'ALLIANCE', '2026-11-01 00:00:00+00:00'),
			('us', 102, 1, 's', 'B', 60, 'Mage', 'Gnome', 'ALLIANCE', '2026-11-01 00:00:00+00:00'),
			('us', 103, 2, 's', 'C', 60, 'Mage', 'Gnome', 'ALLIANCE', '2026-11-01 00:00:00+00:00'),
			('us', 104, 3, 's', 'D', 60, 'Mage', 'Gnome', 'ALLIANCE', '2026-11-01 00:00:00+00:00'),
			('us', 105, 4, 's', 'E', 60, 'Mage', 'Gnome', 'ALLIANCE', '2026-11-01 00:00:00+00:00')`,
		`INSERT INTO character_professions (region, character_id, profession_id, name, secondary, skill_points,
			max_skill_points) VALUES
			('us', 101, 1, 'Tailoring', 0, 1, 1), ('us', 102, 1, 'Tailoring', 0, 1, 1),
			('us', 103, 1, 'Tailoring', 0, 1, 1), ('us', 104, 1, 'Tailoring', 0, 1, 1)`,
		`INSERT INTO digest_professions (discord_user_id, region, character_id, profession_id) VALUES
			(1, 'us', 101, 1), (1, 'us', 102, 1), (2, 'us', 103, 1), (3, 'us', 104, 1)`,
		`INSERT INTO digest_schedules (discord_user_id, morning, evening, days, muted, updated_at) VALUES
			(1, 1, 0, 127, 0, '2026-11-01 00:00:00+00:00'),
			(2, 1, 0, 127, 1, '2026-11-01 00:00:00+00:00'),
			(4, 1, 0, 127, 0, '2026-11-01 00:00:00+00:00')`,
		`INSERT INTO snapshots (region, ruleset_id, auction_house_id, kind, last_modified, fetched_at, listings) VALUES
			('us', 1, 110, 'auctions', '2026-11-10 22:17:00+00:00', '2026-11-10 22:20:01.5+00:00', 5),
			('us', 1, 110, 'auctions', '2026-11-11 22:17:00+00:00', '2026-11-11 22:20:10.123456789+00:00', 5)`,
	} {
		if _, err := sqlDB.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(&dbCollector{db: sqlDB})
	//nolint:lll // the exposition format puts each HELP on one line
	want := `
# HELP azdg_auction_last_snapshot_timestamp_seconds When the newest stored auction house publication was fetched; 0 for none.
# TYPE azdg_auction_last_snapshot_timestamp_seconds gauge
azdg_auction_last_snapshot_timestamp_seconds 1.79443561e+09
# HELP azdg_database_stats_up 1 if the database counts were read at this scrape, 0 if the read failed.
# TYPE azdg_database_stats_up gauge
azdg_database_stats_up 1
# HELP azdg_digest_users Users with at least one profession in their digest, by schedule state (active, muted, or unscheduled: no schedule saved).
# TYPE azdg_digest_users gauge
azdg_digest_users{state="active"} 1
azdg_digest_users{state="muted"} 1
azdg_digest_users{state="unscheduled"} 1
# HELP azdg_linked_characters Characters on linked Battle.net accounts.
# TYPE azdg_linked_characters gauge
azdg_linked_characters 5
# HELP azdg_linked_users Discord users with a linked Battle.net account.
# TYPE azdg_linked_users gauge
azdg_linked_users 4
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want)); err != nil {
		t.Error(err)
	}

	// A closed database reports the read as down instead of failing the scrape.
	sqlDB.Close()
	if got := testutil.ToFloat64(&upOnly{&dbCollector{db: sqlDB}}); got != 0 {
		t.Errorf("azdg_database_stats_up after close = %v, want 0", got)
	}
}

// upOnly passes on only the azdg_database_stats_up metric, for testutil.ToFloat64.
type upOnly struct{ c *dbCollector }

func (u *upOnly) Describe(ch chan<- *prometheus.Desc) { ch <- statsUpDesc }

func (u *upOnly) Collect(ch chan<- prometheus.Metric) {
	all := make(chan prometheus.Metric, 16)
	u.c.Collect(all)
	close(all)
	for m := range all {
		if m.Desc() == statsUpDesc {
			ch <- m
		}
	}
}

func TestHandlerServesCounters(t *testing.T) {
	Links.WithLabelValues(LinkLinked).Inc()
	srv := httptest.NewServer(Handler())
	defer srv.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	for _, line := range []string{
		`azdg_battlenet_links_total{result="linked"}`,
		`azdg_battlenet_links_total{result="failed"} 0`, // pre-initialized
		`azdg_digests_total{result="sent"} 0`,
		`azdg_commodity_snapshots_total{sales="none"} 0`,
		`azdg_estimated_units_sold_total 0`,
	} {
		if !strings.Contains(string(body), line) {
			t.Errorf("/metrics is missing %s", line)
		}
	}
}
