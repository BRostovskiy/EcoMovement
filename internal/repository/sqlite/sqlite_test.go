package sqlite_test

import (
	"context"
	"path/filepath"
	"sort"
	"testing"

	"github.com/BRostovskiy/EcoMovement/internal/repository/sqlite"
	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func extID(s string) *string { return &s }

// newRepo opens a fresh file-backed SQLite db in a temp dir and self-migrates.
func newRepo(t *testing.T) *sqlite.Repository {
	t.Helper()
	db, err := sqlite.Open(context.Background(), sqlite.Config{Path: filepath.Join(t.TempDir(), "test.db")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return sqlite.New(db)
}

func TestNew_PanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { sqlite.New(nil) })
}

func TestOpen_BadPath(t *testing.T) {
	_, err := sqlite.Open(context.Background(), sqlite.Config{Path: "/no/such/dir/x.db"})
	assert.Error(t, err)
}

func TestCreateGet(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	created, err := r.Create(ctx, service.ChargePoint{
		Name: "Aldi", Status: service.StatusAvailable,
		Location: service.Location{Latitude: 51.22, Longitude: 6.77},
	})
	require.NoError(t, err)
	assert.NotEmpty(t, created.ID, "id should be generated")
	assert.False(t, created.CreatedAt.IsZero())
	assert.Equal(t, "Aldi", created.Name)

	got, err := r.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, got.ID)
	assert.Equal(t, service.StatusAvailable, got.Status)
	assert.InDelta(t, 51.22, got.Location.Latitude, 1e-9)
	assert.Equal(t, created.CreatedAt.UTC(), got.CreatedAt.UTC())
}

func TestCreate_DefaultStatusAndAnonymous(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()

	// Two anonymous (nil external_id) creates must both insert — NULLs don't collide.
	a, err := r.Create(ctx, service.ChargePoint{Name: "A", Status: service.StatusAvailable, Location: service.Location{Latitude: 1, Longitude: 1}})
	require.NoError(t, err)
	b, err := r.Create(ctx, service.ChargePoint{Name: "B", Status: service.StatusAvailable, Location: service.Location{Latitude: 2, Longitude: 2}})
	require.NoError(t, err)
	assert.NotEqual(t, a.ID, b.ID)
}

func TestGetNotFound(t *testing.T) {
	r := newRepo(t)
	_, err := r.GetByID(context.Background(), "missing")
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestCreate_IdempotentOnExternalID(t *testing.T) {
	r := newRepo(t)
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

	// First-write-wins: the repeat returns the original, unchanged.
	assert.Equal(t, first.ID, second.ID, "same external_id keeps the same id")
	assert.Equal(t, first.CreatedAt.UTC(), second.CreatedAt.UTC(), "created_at preserved")
	assert.Equal(t, "Before", second.Name, "first write wins — repeat does not overwrite")
	assert.Equal(t, service.StatusAvailable, second.Status)

	got, err := r.GetByID(ctx, first.ID)
	require.NoError(t, err)
	assert.Equal(t, "Before", got.Name, "stored row untouched by the repeat")
}

func TestNearby(t *testing.T) {
	r := newRepo(t)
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

func TestNearby_NonPositiveRadiusIsEmpty(t *testing.T) {
	r := newRepo(t)
	for _, radius := range []float64{0, -1} {
		got, err := r.Nearby(context.Background(), 1, 2, radius)
		assert.NoError(t, err)
		assert.Empty(t, got)
	}
}
