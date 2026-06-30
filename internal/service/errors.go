package service

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("charge point not found")

// RejectReason is the stable validation code surfaced as `code` in 400 bodies.
type RejectReason string

const (
	ReasonMissingName   RejectReason = "missing_name"
	ReasonLatOutOfRange RejectReason = "lat_out_of_range"
	ReasonLonOutOfRange RejectReason = "lon_out_of_range"
	ReasonInvalidStatus RejectReason = "invalid_status"
)

type ValidationError struct {
	Reason  RejectReason
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Reason, e.Message)
}

func AsValidationError(err error) (*ValidationError, bool) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve, true
	}
	return nil, false
}
