package provider

import (
	"errors"
	"net/http"
)

// permanentError marks a failure that repeating the same request cannot fix.
type permanentError struct{ err error }

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent wraps err so retry loops stop immediately instead of backing off.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent reports whether err was marked with Permanent.
func IsPermanent(err error) bool {
	var permanent *permanentError
	return errors.As(err, &permanent)
}

// ClassifyHTTPStatus marks err as permanent when status says the request itself is
// at fault: malformed input, bad credentials, missing credit, or an unknown model.
// Rate limits, timeouts and server errors stay retryable.
func ClassifyHTTPStatus(status int, err error) error {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired,
		http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity:
		return Permanent(err)
	default:
		return err
	}
}
