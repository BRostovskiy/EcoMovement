//go:build integration

package postgres_test

import (
	"context"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/repository/postgres"
	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// migrationsDir resolves <repo>/migrations relative to this file, not cwd.
func migrationsDir(t *testing.T) string {
	t.Helper()
	_, here, _, ok := runtime.Caller(0)
	require.True(t, ok, "runtime.Caller failed")
	return filepath.Join(filepath.Dir(here), "..", "..", "..", "migrations")
}

func setupRepo(t *testing.T) (*postgres.Repository, func()) {
	t.Helper()
	ctx := context.Background()

	upScripts, err := filepath.Glob(filepath.Join(migrationsDir(t), "*.up.sql"))
	require.NoError(t, err)
	require.NotEmpty(t, upScripts, "no *.up.sql found in migrations/")
	sort.Strings(upScripts)

	pgC, err := tcpostgres.Run(ctx, "postgres:16.4-alpine",
		tcpostgres.WithDatabase("test"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		tcpostgres.WithInitScripts(upScripts...),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	require.NoError(t, err)

	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := postgres.OpenPool(ctx, postgres.Config{DSN: dsn, MaxConns: 4, MinConns: 1, ConnectTimeout: 5 * time.Second})
	require.NoError(t, err)

	return postgres.New(pool), func() {
		pool.Close()
		_ = pgC.Terminate(ctx)
	}
}

func extID(s string) *string { return &s }

func TestIntegration_CreateGet(t *testing.T) {
	r, cleanup := setupRepo(t)
	defer cleanup()
	ctx := context.Background()

	created, err := r.Create(ctx, service.ChargePoint{
		Name: "Aldi Düsseldorf", Status: service.StatusAvailable,
		Location: service.Location{Latitude: 51.22, Longitude: 6.77},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, created.ID, "id should be server-generated")
	assert.False(t, created.CreatedAt.IsZero())

	got, err := r.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, got.ID)
	assert.Equal(t, service.StatusAvailable, got.Status)
	assert.InDelta(t, 51.22, got.Location.Latitude, 1e-9)
}

func TestIntegration_GetNotFound(t *testing.T) {
	r, cleanup := setupRepo(t)
	defer cleanup()

	_, err := r.GetByID(context.Background(), "22222222-2222-2222-2222-222222222222")
	assert.ErrorIs(t, err, service.ErrNotFound)
}

// Create is idempotent on external_id, first-write-wins: a second create with
// the same key returns the existing row unchanged — no duplicate, no overwrite,
// no conflict error.
func TestIntegration_CreateIdempotentOnExternalID(t *testing.T) {
	r, cleanup := setupRepo(t)
	defer cleanup()
	ctx := context.Background()

	first, err := r.Create(ctx, service.ChargePoint{
		ExternalID: extID("OP-1"), Name: "Before", Status: service.StatusAvailable,
		Location: service.Location{Latitude: 1, Longitude: 2},
	})
	require.NoError(t, err)

	second, err := r.Create(ctx, service.ChargePoint{
		ExternalID: extID("OP-1"), Name: "After", Status: service.StatusOffline,
		Location: service.Location{Latitude: 3, Longitude: 4},
	})
	require.NoError(t, err)

	assert.Equal(t, first.ID, second.ID, "same external_id keeps the same id")
	assert.Equal(t, "Before", second.Name, "first write wins — repeat does not overwrite")
	assert.Equal(t, service.StatusAvailable, second.Status)
	assert.Equal(t, first.CreatedAt, second.CreatedAt)

	got, err := r.GetByID(ctx, first.ID)
	require.NoError(t, err)
	assert.Equal(t, "Before", got.Name, "stored row untouched by the repeat")
}

func TestIntegration_Nearby(t *testing.T) {
	r, cleanup := setupRepo(t)
	defer cleanup()
	ctx := context.Background()

	seed := []service.ChargePoint{
		{Name: "Brandenburg Gate", Status: service.StatusAvailable, Location: service.Location{Latitude: 52.5163, Longitude: 13.3777}},
		{Name: "Alexanderplatz", Status: service.StatusAvailable, Location: service.Location{Latitude: 52.5219, Longitude: 13.4132}},
		{Name: "Munich", Status: service.StatusAvailable, Location: service.Location{Latitude: 48.1351, Longitude: 11.5820}},
	}
	for _, cp := range seed {
		_, err := r.Create(ctx, cp)
		require.NoError(t, err)
	}

	got, err := r.Nearby(ctx, 52.5163, 13.3777, 5)
	require.NoError(t, err)
	names := make([]string, len(got))
	for i, cp := range got {
		names[i] = cp.Name
		assert.LessOrEqual(t, cp.Distance, 5.0)
	}
	assert.Contains(t, names, "Brandenburg Gate")
	assert.Contains(t, names, "Alexanderplatz")
	assert.NotContains(t, names, "Munich")

	require.NotEmpty(t, got)
	assert.Equal(t, "Brandenburg Gate", got[0].Name)
	assert.True(t, sort.SliceIsSorted(got, func(i, j int) bool { return got[i].Distance < got[j].Distance }))
}
