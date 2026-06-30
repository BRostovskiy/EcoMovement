package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/BRostovskiy/EcoMovement/internal/service"
)

const getByIDQuery = `SELECT ` + columns + ` FROM charge_points WHERE id = ?`

func (r *Repository) GetByID(ctx context.Context, id string) (service.ChargePoint, error) {
	var cp service.ChargePoint
	err := scanRow(r.db.QueryRowContext(ctx, getByIDQuery, id), &cp)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ChargePoint{}, service.ErrNotFound
	}
	if err != nil {
		return service.ChargePoint{}, fmt.Errorf("get charge point: %w", err)
	}
	return cp, nil
}
