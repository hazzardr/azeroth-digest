package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"azeroth-digest/migrations"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the pure-Go "sqlite" driver
)

// Open opens the SQLite database at path, creating it and its directory if needed, and applies any pending
// migrations.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	sqlDB, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := migrate(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return sqlDB, nil
}

// dsn adds the connection settings every connection needs:
//   - foreign_keys: SQLite leaves them off per connection by default.
//   - busy_timeout: wait for a lock instead of failing at once with SQLITE_BUSY.
//   - _txlock=immediate: take the write lock at BEGIN, so a transaction can't fail on upgrade halfway through.
//   - _time_format=sqlite: write times as "2006-01-02 15:04:05.999999999-07:00", which SQLite's date functions
//     and DuckDB parse. The driver's default is Go's time.String() format, which neither does.
//
// The journal stays SQLite's default (rollback, not WAL). A closed WAL database can't be opened read-only
// until something recreates its -shm file, which would break `sqlite3 -readonly .backup` and read-only DuckDB
// scans whenever the app isn't running. With one writing process, WAL's concurrency isn't needed.
func dsn(path string) string {
	if !strings.HasPrefix(path, "file:") {
		path = "file:" + path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep +
		"_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate&_time_format=sqlite"
}

func migrate(ctx context.Context, sqlDB *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	for _, r := range results {
		slog.InfoContext(ctx, "applied migration",
			slog.Int64("version", r.Source.Version), slog.String("file", r.Source.Path))
	}
	return nil
}
