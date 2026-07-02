package auth

import "errors"

var (
	ErrEmailExists     = errors.New("auth: email already registered")
	ErrInvalidCreds    = errors.New("auth: invalid email or password")
	ErrAccountDisabled = errors.New("auth: account is disabled")
	ErrInvalidTOTP     = errors.New("auth: invalid totp code")
	ErrTOTPAlreadyOn   = errors.New("auth: totp already enabled")
	ErrTOTPNotEnabled  = errors.New("auth: totp is not enabled")
	ErrInvalidToken    = errors.New("auth: invalid or expired token")
	ErrWrongPassword   = errors.New("auth: current password is incorrect")
)
