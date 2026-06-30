package sqlite

import (
	"fmt"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/service"
)

// columns must stay in sync with scanRow's Scan order.
const columns = `id, external_id, name, latitude, longitude, status, created_at, updated_at`

// timeLayout is how timestamps are stored as TEXT (UTC).
const timeLayout = time.RFC3339Nano

type row interface {
	Scan(dest ...any) error
}

func scanRow(r row, cp *service.ChargePoint) error {
	var (
		status             string
		createdAt, updated string
	)
	if err := r.Scan(
		&cp.ID,
		&cp.ExternalID,
		&cp.Name,
		&cp.Location.Latitude,
		&cp.Location.Longitude,
		&status,
		&createdAt,
		&updated,
	); err != nil {
		return err
	}
	cp.Status = service.Status(status)

	var err error
	if cp.CreatedAt, err = time.Parse(timeLayout, createdAt); err != nil {
		return fmt.Errorf("parse created_at: %w", err)
	}
	if cp.UpdatedAt, err = time.Parse(timeLayout, updated); err != nil {
		return fmt.Errorf("parse updated_at: %w", err)
	}
	return nil
}
