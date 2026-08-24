package domain

import "errors"

var (
	ErrNotFound      = errors.New("safetrace: not found")
	ErrConflict      = errors.New("safetrace: conflict")
	ErrForbidden     = errors.New("safetrace: forbidden")
	ErrInvalidState  = errors.New("safetrace: invalid state")
	ErrValidation    = errors.New("safetrace: validation failed")
	ErrLeaseLost     = errors.New("safetrace: lease lost")
	ErrUnauthorized  = errors.New("safetrace: unauthorized")
	ErrAlreadyExists = errors.New("safetrace: already exists")
	ErrUnavailable   = errors.New("safetrace: dependency unavailable")
)

type FieldError struct {
	Field   string
	Message string
}

func (e FieldError) Error() string { return e.Field + ": " + e.Message }
func (e FieldError) Unwrap() error { return ErrValidation }

func Require(value, field string) error {
	if value == "" {
		return FieldError{Field: field, Message: "is required"}
	}
	return nil
}
