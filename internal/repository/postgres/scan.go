package postgres

import "github.com/BRostovskiy/EcoMovement/internal/service"

// columns must stay in sync with scanRow's Scan order.
const columns = `id, external_id, name, latitude, longitude, status, created_at, updated_at`

type row interface {
	Scan(dest ...any) error
}

func scanRow(r row, cp *service.ChargePoint) error {
	var status string
	if err := r.Scan(
		&cp.ID,
		&cp.ExternalID,
		&cp.Name,
		&cp.Location.Latitude,
		&cp.Location.Longitude,
		&status,
		&cp.CreatedAt,
		&cp.UpdatedAt,
	); err != nil {
		return err
	}
	cp.Status = service.Status(status)
	return nil
}
