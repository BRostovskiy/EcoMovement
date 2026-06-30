package postgres

import (
	"context"
	"fmt"
	"sort"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/BRostovskiy/EcoMovement/internal/spatial"
)

// Bounding-box prefilter (indexed on lat/lon) narrows the scan; the exact
// haversine distance is then applied in Go.
const nearbyQuery = `SELECT ` + columns + `
FROM charge_points
WHERE latitude BETWEEN $1 AND $2 AND longitude BETWEEN $3 AND $4`

func (r *Repository) Nearby(ctx context.Context, lat, lon, radiusKm float64) ([]service.ChargePoint, error) {
	if radiusKm <= 0 {
		return []service.ChargePoint{}, nil
	}
	box := spatial.BoundingBox(lat, lon, radiusKm)

	rows, err := r.pool.Query(ctx, nearbyQuery, box.MinLat, box.MaxLat, box.MinLon, box.MaxLon)
	if err != nil {
		return nil, fmt.Errorf("nearby query: %w", err)
	}
	defer rows.Close()

	out := make([]service.ChargePoint, 0)
	for rows.Next() {
		var cp service.ChargePoint
		if err := scanRow(rows, &cp); err != nil {
			return nil, fmt.Errorf("nearby scan: %w", err)
		}
		d := spatial.HaversineKm(lat, lon, cp.Location.Latitude, cp.Location.Longitude)
		if d <= radiusKm {
			cp.Distance = d
			out = append(out, cp)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("nearby rows: %w", err)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Distance < out[j].Distance })
	return out, nil
}
