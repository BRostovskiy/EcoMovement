package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/jackc/pgx/v5"
)

// First-write-wins on external_id. NULL never conflicts, so anonymous rows
// always insert; on a conflict DO NOTHING leaves RETURNING empty (ErrNoRows),
// signalling "already exists — return the stored row".
const insertQuery = `INSERT INTO charge_points (external_id, name, latitude, longitude, status)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (external_id) DO NOTHING
RETURNING ` + columns

const selectByExternalIDQuery = `SELECT ` + columns + ` FROM charge_points WHERE external_id = $1`

func (r *Repository) Create(ctx context.Context, cp service.ChargePoint) (service.ChargePoint, error) {
	var out service.ChargePoint
	err := scanRow(r.pool.QueryRow(ctx, insertQuery,
		cp.ExternalID, cp.Name, cp.Location.Latitude, cp.Location.Longitude, string(cp.Status)), &out)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return service.ChargePoint{}, fmt.Errorf("insert charge point: %w", err)
	}

	// Conflict: external_id exists (non-nil — NULL never conflicts).
	if err := scanRow(r.pool.QueryRow(ctx, selectByExternalIDQuery, cp.ExternalID), &out); err != nil {
		return service.ChargePoint{}, fmt.Errorf("load existing charge point: %w", err)
	}
	return out, nil
}
