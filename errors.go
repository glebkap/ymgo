package ymgo

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrorKind classifies API errors.
type ErrorKind int

const (
	KindUnknown      ErrorKind = iota
	KindRateLimited            // HTTP 429
	KindInvalidToken           // HTTP 403
	KindUnauthorized           // HTTP 401
	KindBadRequest             // HTTP 400
	KindNetwork                // HTTP 5xx / network errors
	KindAPIError               // HTTP 200 with ok=false
)

// Sentinel errors for use with errors.Is / errors.As.
var (
	ErrRateLimited     = errors.New("ymgo: rate limited")
	ErrInvalidToken    = errors.New("ymgo: invalid token")
	ErrUnauthorized    = errors.New("ymgo: unauthorized")
	ErrRequestTimeout  = errors.New("ymgo: request timeout")
	ErrNetworkError    = errors.New("ymgo: network error")
	ErrInvalidResponse = errors.New("ymgo: invalid response")
	ErrValidation      = errors.New("ymgo: validation error")
	ErrBadRequest      = errors.New("ymgo: bad request")
	// ErrAPIError is returned (via Unwrap) by APIError with KindAPIError.
	// This allows callers to use errors.Is(err, ErrAPIError) to detect
	// API-level errors (HTTP 200 with ok=false).
	ErrAPIError = errors.New("ymgo: api error")
)

// APIError represents a structured error returned by the Yandex Messenger Bot API.
type APIError struct {
	Kind        ErrorKind
	Code        int
	HTTPStatus  int
	Description string
	RequestID   string
	Method      string
	Endpoint    string
	RetryAfter  time.Duration
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}

	var b strings.Builder
	b.WriteString("ymgo/apierror")
	b.WriteString(": kind=")
	b.WriteString(strconv.Itoa(int(e.Kind)))
	if e.HTTPStatus > 0 {
		b.WriteString(" http=")
		b.WriteString(strconv.Itoa(e.HTTPStatus))
	}
	if e.Code != 0 {
		b.WriteString(" code=")
		b.WriteString(strconv.Itoa(e.Code))
	}
	if e.RequestID != "" {
		b.WriteString(" request_id=")
		b.WriteString(e.RequestID)
	}
	if e.Method != "" || e.Endpoint != "" {
		b.WriteString(" op=")
		b.WriteString(strings.TrimSpace(e.Method + " " + e.Endpoint))
	}
	if e.RetryAfter > 0 {
		b.WriteString(" retry_after=")
		b.WriteString(e.RetryAfter.String())
	}
	if e.Description != "" {
		b.WriteString(": ")
		b.WriteString(e.Description)
	}

	return b.String()
}

// Unwrap returns the sentinel error corresponding to the error's Kind,
// enabling errors.Is / errors.As usage.
func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	switch e.Kind {
	case KindRateLimited:
		return ErrRateLimited
	case KindInvalidToken:
		return ErrInvalidToken
	case KindUnauthorized:
		return ErrUnauthorized
	case KindNetwork:
		return ErrNetworkError
	case KindBadRequest:
		return ErrBadRequest
	case KindAPIError:
		return ErrAPIError
	default:
		return nil
	}
}

// httpStatusToKind maps an HTTP status code to an ErrorKind.
func httpStatusToKind(status int) ErrorKind {
	switch status {
	case 429:
		return KindRateLimited
	case 401:
		return KindUnauthorized
	case 403:
		return KindInvalidToken
	case 400:
		return KindBadRequest
	default:
		if status >= 500 {
			return KindNetwork
		}
		return KindUnknown
	}
}
