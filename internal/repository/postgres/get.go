package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/jackc/pgx/v5"
)

const getByIDQuery = `SELECT ` + columns + ` FROM charge_points WHERE id = $1`

func (r *Repository) GetByID(ctx context.Context, id string) (service.ChargePoint, error) {
	var cp service.ChargePoint
	err := scanRow(r.pool.QueryRow(ctx, getByIDQuery, id), &cp)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ChargePoint{}, service.ErrNotFound
	}
	if err != nil {
		return service.ChargePoint{}, fmt.Errorf("get charge point: %w", err)
	}
	return cp, nil
}
