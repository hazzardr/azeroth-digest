package db_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"azeroth-digest/internal/db"
)

func TestOpenAppliesMigrationsAndPragmas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "azdg.db") // Open creates missing directories
	sqlDB, err := db.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	var mode string
	if err := sqlDB.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "delete" { // see dsn: WAL breaks read-only opens of a closed database
		t.Errorf("journal_mode = %q, want delete", mode)
	}
	var fk int
	if err := sqlDB.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}

	// Reopening an up-to-date database is a no-op.
	sqlDB.Close()
	sqlDB, err = db.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer sqlDB.Close()
}

func TestDeletingSnapshotCascadesToPrices(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "azdg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	q := db.New(sqlDB)

	at := time.Date(2026, 11, 5, 21, 17, 20, 0, time.UTC)
	id, err := q.InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: "auctions",
		LastModified: at, FetchedAt: at, Listings: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	price := db.InsertItemPriceParams{SnapshotID: id, ItemID: 2, Quantity: 1, Auctions: 1}
	if err := q.InsertItemPrice(t.Context(), price); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(t.Context(), "DELETE FROM snapshots WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := sqlDB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM item_prices").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("item_prices after deleting its snapshot = %d, want 0", n)
	}
}

// Timestamps must be in a format SQLite's own date functions understand, so SQL (and DuckDB) can do date math.
func TestTimestampsAreSQLiteDates(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "azdg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	at := time.Date(2026, 11, 5, 21, 17, 20, 0, time.UTC)
	if _, err := db.New(sqlDB).InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: "auctions", LastModified: at, FetchedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	var parsed sql.NullString
	row := sqlDB.QueryRowContext(t.Context(), "SELECT datetime(last_modified) FROM snapshots")
	if err := row.Scan(&parsed); err != nil {
		t.Fatal(err)
	}
	if !parsed.Valid || parsed.String != "2026-11-05 21:17:20" {
		t.Errorf("datetime(last_modified) = %+v, want 2026-11-05 21:17:20", parsed)
	}
}

func TestSnapshotChecksRejectBadValues(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "azdg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	at := time.Now()
	_, err = db.New(sqlDB).InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "cn", RulesetID: 1, AuctionHouseID: 1, Kind: "auctions", LastModified: at, FetchedAt: at,
	})
	if err == nil {
		t.Error("region 'cn' should violate the CHECK constraint")
	}
}
