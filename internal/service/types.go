package service

import "time"

type Status string

const (
	StatusAvailable Status = "AVAILABLE"
	StatusOccupied  Status = "OCCUPIED"
	StatusOffline   Status = "OFFLINE"
)

func (s Status) Valid() bool {
	switch s {
	case StatusAvailable, StatusOccupied, StatusOffline:
		return true
	default:
		return false
	}
}

type Location struct {
	Latitude  float64
	Longitude float64
}

// ChargePoint is the shared domain entity: the repository persists it and the
// handler renders it, so it carries no json/db tags. ExternalID is the optional
// idempotency key; Distance is set only by Nearby.
type ChargePoint struct {
	ID         string
	ExternalID *string
	Name       string
	Location   Location
	Status     Status
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Distance   float64
}
