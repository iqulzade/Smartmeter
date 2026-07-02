package invoice

import "errors"

var (
	ErrNotFound  = errors.New("invoice: not found")
	ErrForbidden = errors.New("invoice: not accessible by user")
)
