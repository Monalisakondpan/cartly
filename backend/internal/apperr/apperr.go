// Package apperr marks errors whose message is safe to show to users.
//
// The GraphQL error presenter shows an error's message only when it is an
// *Error from this package (or a GraphQL validation error). Everything else,
// such as database, network or third-party API errors, is logged in full
// and replaced by a generic message, so internal details never reach users.
package apperr

import (
	"errors"
	"fmt"
)

// Code is a stable, machine-readable error category for clients.
type Code string

const (
	BadInput        Code = "BAD_USER_INPUT"
	Unauthenticated Code = "UNAUTHENTICATED"
	Forbidden       Code = "FORBIDDEN"
	NotFound        Code = "NOT_FOUND"
	Conflict        Code = "CONFLICT"
	Unavailable     Code = "SERVICE_UNAVAILABLE"
	TooManyRequests Code = "TOO_MANY_REQUESTS"
	Internal        Code = "INTERNAL_SERVER_ERROR"
)

// Error is a user-facing error: its message is written for the user.
type Error struct {
	Code    Code
	Message string
}

func (e *Error) Error() string { return e.Message }

// New returns a user-facing error with the given code.
func New(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// As returns the user-facing error inside err, if there is one.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
