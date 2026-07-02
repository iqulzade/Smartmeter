package notification

import "errors"

var (
	// ErrNotFound is returned when a notification does not exist or is not owned
	// by the requesting user.
	ErrNotFound = errors.New("notification: not found")
	// ErrInvalidDevice is returned when a device registration payload is invalid.
	ErrInvalidDevice = errors.New("notification: invalid device")
)
