package errors

import (
	"errors"
)

// Data carries error details. Use a struct to control which fields appear in JSON.
type Data any

// Error scopes a numeric code to the layer that reported the failure.
type Error struct {
	Message string
	Layer   string
	Code    int
	Data    Data
}

// New returns an [Error] that [Is] can still match after [WithData] adds details.
func New(message, layer string, code int) error {
	return Error{
		Message: message,
		Layer:   layer,
		Code:    code,
		Data:    nil,
	}
}

// WithData returns the [Error] in parent's chain with data as its Data. A nil parent returns nil,
// and a parent with no [Error] in its chain comes back unchanged.
func WithData(parent error, data Data) error {
	if err, ok := errors.AsType[Error](parent); ok {
		err.Data = data

		return err
	}

	return parent
}

func (e Error) Error() string {
	return e.Message
}

// Is ignores Data so that WithData copies still match their sentinel.
func (e Error) Is(target error) bool {
	t, ok := target.(Error)
	if !ok {
		return false
	}

	return e.Message == t.Message && e.Layer == t.Layer && e.Code == t.Code
}

// Wrap uses [errors.Join] so callers can match either error.
func Wrap(err error, next error) error {
	return errors.Join(err, next)
}

// As stores the first matching error in target. See [errors.As].
func As(err error, target any) bool {
	return errors.As(err, target)
}

// Is checks the entire error tree for a match. See [errors.Is].
func Is(err, target error) bool {
	return errors.Is(err, target)
}
