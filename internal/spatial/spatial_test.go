package spatial

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHaversineKm(t *testing.T) {
	cases := []struct {
		name                   string
		lat1, lon1, lat2, lon2 float64
		wantKm, tolKm          float64
	}{
		{"same point is zero", 52.5, 13.4, 52.5, 13.4, 0, 0.001},
		{"one degree of longitude at equator", 0, 0, 0, 1, 111.19, 0.5},
		{"one degree of latitude", 0, 0, 1, 0, 111.19, 0.5},
		{"berlin to paris", 52.52, 13.405, 48.857, 2.352, 877, 10},
		{"new york to los angeles", 40.7128, -74.0060, 34.0522, -118.2437, 3936, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.InDelta(t, c.wantKm, HaversineKm(c.lat1, c.lon1, c.lat2, c.lon2), c.tolKm)
		})
	}
}

func TestHaversineKm_Symmetric(t *testing.T) {
	assert.InDelta(t, HaversineKm(10, 20, 30, 40), HaversineKm(30, 40, 10, 20), 1e-9)
}

func TestBoundingBox_ContainsCentre(t *testing.T) {
	lat, lon := 52.5, 13.4
	b := BoundingBox(lat, lon, 10)
	assert.Less(t, b.MinLat, lat)
	assert.Greater(t, b.MaxLat, lat)
	assert.Less(t, b.MinLon, lon)
	assert.Greater(t, b.MaxLon, lon)
}

// Recall: every point within the radius must fall inside the prefilter box.
func TestBoundingBox_Recall(t *testing.T) {
	lat, lon, radius := 52.5, 13.4, 25.0
	b := BoundingBox(lat, lon, radius)
	for dLat := -0.6; dLat <= 0.6; dLat += 0.05 {
		for dLon := -1.0; dLon <= 1.0; dLon += 0.05 {
			pLat, pLon := lat+dLat, lon+dLon
			if HaversineKm(lat, lon, pLat, pLon) > radius {
				continue
			}
			assert.GreaterOrEqual(t, pLat, b.MinLat)
			assert.LessOrEqual(t, pLat, b.MaxLat)
			assert.GreaterOrEqual(t, pLon, b.MinLon)
			assert.LessOrEqual(t, pLon, b.MaxLon)
		}
	}
}

func TestBoundingBox_WrapsToFullLongitude(t *testing.T) {
	cases := []struct {
		name             string
		lat, lon, radius float64
	}{
		{"near antimeridian", 0, 179.99, 50},
		{"near pole", 89.95, 0, 50},
		{"huge radius", 0, 0, 100000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := BoundingBox(c.lat, c.lon, c.radius)
			assert.Equal(t, -180.0, b.MinLon)
			assert.Equal(t, 180.0, b.MaxLon)
			assert.GreaterOrEqual(t, b.MinLat, -90.0)
			assert.LessOrEqual(t, b.MaxLat, 90.0)
		})
	}
}

func BenchmarkHaversineKm(b *testing.B) {
	var sink float64
	for i := 0; i < b.N; i++ {
		sink = HaversineKm(52.52, 13.405, 48.857, 2.352)
	}
	_ = sink
}

func BenchmarkBoundingBox(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = BoundingBox(52.5, 13.4, 10)
	}
}
