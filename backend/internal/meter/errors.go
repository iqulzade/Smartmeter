package meter

import "errors"

var (
	ErrNotFound     = errors.New("meter: not found")
	ErrForbidden    = errors.New("meter: not owned by user")
	ErrInvalidValue = errors.New("meter: reading value must be positive")
	ErrNoReadings   = errors.New("meter: no readings yet")
)
