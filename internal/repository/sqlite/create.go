package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/google/uuid"
)

// First-write-wins on external_id. NULL never conflicts, so anonymous rows
// always insert; on a conflict DO NOTHING leaves RETURNING empty (ErrNoRows),
// signalling "already exists — return the stored row". id and timestamps are
// generated here (SQLite has no gen_random_uuid()/NOW()).
const insertQuery = `INSERT INTO charge_points (id, external_id, name, latitude, longitude, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (external_id) DO NOTHING
RETURNING ` + columns

const selectByExternalIDQuery = `SELECT ` + columns + ` FROM charge_points WHERE external_id = ?`

func (r *Repository) Create(ctx context.Context, cp service.ChargePoint) (service.ChargePoint, error) {
	now := time.Now().UTC().Format(timeLayout)
	id := uuid.NewString()

	var out service.ChargePoint
	err := scanRow(r.db.QueryRowContext(ctx, insertQuery,
		id, cp.ExternalID, cp.Name, cp.Location.Latitude, cp.Location.Longitude, string(cp.Status), now, now), &out)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return service.ChargePoint{}, fmt.Errorf("insert charge point: %w", err)
	}

	if err := scanRow(r.db.QueryRowContext(ctx, selectByExternalIDQuery, cp.ExternalID), &out); err != nil {
		return service.ChargePoint{}, fmt.Errorf("load existing charge point: %w", err)
	}
	return out, nil
}
