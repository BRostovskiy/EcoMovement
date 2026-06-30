// Package spatial wraps github.com/golang/geo/s2 for the radius search: an
// exact great-circle distance and the bounding box used to prefilter candidates
// before the precise distance pass.
package spatial

import (
	"github.com/golang/geo/s1"
	"github.com/golang/geo/s2"
)

const earthRadiusKm = 6371.0

// HaversineKm returns the great-circle distance in kilometres between two WGS84
// points.
func HaversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	a := s2.LatLngFromDegrees(lat1, lon1)
	b := s2.LatLngFromDegrees(lat2, lon2)
	return a.Distance(b).Radians() * earthRadiusKm
}

// Box is a lat/lon rectangle in degrees, ready for a SQL BETWEEN prefilter.
type Box struct {
	MinLat, MaxLat, MinLon, MaxLon float64
}

// BoundingBox returns the rectangle that contains every point within radiusKm
// of (lat, lon). A box that crosses the antimeridian (or nears a pole) widens
// to the full longitude band so a single BETWEEN stays correct; the exact
// distance filter trims the surplus.
func BoundingBox(lat, lon, radiusKm float64) Box {
	region := s2.CapFromCenterAngle(
		s2.PointFromLatLng(s2.LatLngFromDegrees(lat, lon)),
		s1.Angle(radiusKm/earthRadiusKm),
	)
	r := region.RectBound()
	box := Box{
		MinLat: r.Lo().Lat.Degrees(),
		MaxLat: r.Hi().Lat.Degrees(),
		MinLon: r.Lo().Lng.Degrees(),
		MaxLon: r.Hi().Lng.Degrees(),
	}
	if box.MinLon > box.MaxLon { // longitude interval wrapped the antimeridian
		box.MinLon, box.MaxLon = -180, 180
	}
	return box
}
