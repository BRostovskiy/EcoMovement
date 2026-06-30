// Package sqlite implements service.Repo over the pure-Go modernc.org/sqlite
// driver (no CGO). It self-initialises its schema on Open, so the app runs from
// a single file with no external migration step.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type Config struct {
	Path string // file path, or ":memory:"
}

const schema = `
CREATE TABLE IF NOT EXISTS charge_points (
    id          TEXT PRIMARY KEY,
    external_id TEXT UNIQUE,
    name        TEXT NOT NULL,
    latitude    REAL NOT NULL CHECK (latitude  BETWEEN -90  AND 90),
    longitude   REAL NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    status      TEXT NOT NULL CHECK (status IN ('AVAILABLE','OCCUPIED','OFFLINE')),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS charge_points_lat_lon_idx ON charge_points (latitude, longitude);
`

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository {
	if db == nil {
		panic("sqlite: New requires non-nil db")
	}
	return &Repository{db: db}
}

// Open opens (or creates) the database, applies pragmas and the schema, and
// returns the handle (caller owns its lifetime). SQLite serialises writes, so
// the pool is pinned to a single connection.
func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	path := cfg.Path
	if path == "" {
		path = ":memory:"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	db.SetMaxOpenConns(1)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("pragma: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return db, nil
}
