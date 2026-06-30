package postgres_test

import (
	"context"
	"testing"

	"github.com/BRostovskiy/EcoMovement/internal/repository/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lazyPool returns a non-nil pool that hasn't contacted the server yet.
func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db?sslmode=disable")
	require.NoError(t, err)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func TestNew_PanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { postgres.New(nil) })
}

func TestNew_HappyPath(t *testing.T) {
	assert.NotNil(t, postgres.New(lazyPool(t)))
}

func TestNearby_NonPositiveRadiusIsEmpty(t *testing.T) {
	r := postgres.New(lazyPool(t))
	for _, radius := range []float64{0, -1} {
		got, err := r.Nearby(context.Background(), 1, 2, radius)
		assert.NoError(t, err)
		assert.Empty(t, got)
	}
}

func TestOpenPool_RejectsBadDSN(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
	}{
		{"unparsable dsn", "::not-a-dsn::"},
		{"unsupported scheme", "ftp://x/y"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool, err := postgres.OpenPool(context.Background(), postgres.Config{DSN: c.dsn})
			assert.Error(t, err)
			assert.Nil(t, pool)
		})
	}
}
