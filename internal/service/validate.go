package service

import "strings"

const (
	minLatitude  = -90.0
	maxLatitude  = 90.0
	minLongitude = -180.0
	maxLongitude = 180.0
)

// Validate normalises cp in place (trim name, default status, blank external_id
// → nil) and rejects the first violation with a typed *ValidationError.
func Validate(cp *ChargePoint) error {
	cp.Name = strings.TrimSpace(cp.Name)
	if cp.Name == "" {
		return &ValidationError{ReasonMissingName, "name is required"}
	}
	if cp.ExternalID != nil {
		trimmed := strings.TrimSpace(*cp.ExternalID)
		if trimmed == "" {
			cp.ExternalID = nil
		} else {
			cp.ExternalID = &trimmed
		}
	}
	if cp.Status == "" {
		cp.Status = StatusAvailable
	}
	if !cp.Status.Valid() {
		return &ValidationError{ReasonInvalidStatus, "status must be AVAILABLE, OCCUPIED or OFFLINE"}
	}
	if cp.Location.Latitude < minLatitude || cp.Location.Latitude > maxLatitude {
		return &ValidationError{ReasonLatOutOfRange, "latitude must be within [-90, 90]"}
	}
	if cp.Location.Longitude < minLongitude || cp.Location.Longitude > maxLongitude {
		return &ValidationError{ReasonLonOutOfRange, "longitude must be within [-180, 180]"}
	}
	return nil
}
