package ymgo

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// --- AC-60, AC-61: APIError.Error() format ---
func TestAPIError_Error(t *testing.T) {
	e := &APIError{
		Kind:        KindRateLimited,
		Code:        429,
		HTTPStatus:  429,
		Description: "too many requests",
		RequestID:   "abc-123",
		Method:      "POST",
		Endpoint:    "/bot/v1/messages/sendText",
		RetryAfter:  5 * time.Second,
	}
	s := e.Error()
	if s == "" {
		t.Fatal("expected non-empty error string")
	}
	for _, want := range []string{"kind=1", "http=429", "code=429", "request_id=abc-123", "POST /bot/v1/messages/sendText", "retry_after=5s", "too many requests"} {
		if !strings.Contains(s, want) {
			t.Errorf("error string %q missing %q", s, want)
		}
	}
}

// --- AC-61: Error() on nil returns empty string ---
func TestAPIError_ErrorNil(t *testing.T) {
	var e *APIError
	if e.Error() != "" {
		t.Fatal("expected empty string for nil APIError")
	}
}

// --- AC-61: Error() with minimal fields ---
func TestAPIError_ErrorMinimal(t *testing.T) {
	e := &APIError{Kind: KindUnknown}
	s := e.Error()
	if !strings.Contains(s, "kind=0") {
		t.Errorf("expected kind=0 in error string, got %q", s)
	}
}

// --- AC-61: Error() includes all specified fields ---
func TestAPIError_ErrorFormat_AllFields(t *testing.T) {
	e := &APIError{
		Kind:        KindNetwork,
		Code:        503,
		HTTPStatus:  503,
		Description: "service unavailable",
		RequestID:   "req-999",
		Method:      "GET",
		Endpoint:    "/bot/v1/test",
		RetryAfter:  10 * time.Second,
	}
	s := e.Error()
	// Check it starts with the expected prefix
	if !strings.HasPrefix(s, "ymgo/apierror") {
		t.Errorf("expected prefix 'ymgo/apierror', got %q", s)
	}
	// Verify all components
	for _, want := range []string{"kind=5", "http=503", "code=503", "request_id=req-999", "GET /bot/v1/test", "retry_after=10s", "service unavailable"} {
		if !strings.Contains(s, want) {
			t.Errorf("error string %q missing %q", s, want)
		}
	}
}

// --- AC-62: Unwrap returns sentinel errors ---
func TestAPIError_Unwrap(t *testing.T) {
	tests := []struct {
		kind    ErrorKind
		want    error
		wantNil bool
	}{
		{KindRateLimited, ErrRateLimited, false},
		{KindInvalidToken, ErrInvalidToken, false},
		{KindUnauthorized, ErrUnauthorized, false},
		{KindNetwork, ErrNetworkError, false},
		{KindBadRequest, ErrBadRequest, false},
		{KindAPIError, ErrAPIError, false},
		{KindUnknown, nil, true},
	}

	for _, tt := range tests {
		e := &APIError{Kind: tt.kind}
		got := e.Unwrap()
		if tt.wantNil {
			if got != nil {
				t.Errorf("Kind=%d: expected nil, got %v", tt.kind, got)
			}
			continue
		}
		if got != tt.want {
			t.Errorf("Kind=%d: expected %v, got %v", tt.kind, tt.want, got)
		}
	}
}

// --- AC-62: Unwrap on nil ---
func TestAPIError_UnwrapNil(t *testing.T) {
	var e *APIError
	if e.Unwrap() != nil {
		t.Fatal("expected nil for nil APIError")
	}
}

// --- AC-64: errors.Is compatibility ---
func TestErrorsIs(t *testing.T) {
	e := &APIError{Kind: KindRateLimited}
	if !errors.Is(e, ErrRateLimited) {
		t.Fatal("expected errors.Is to match ErrRateLimited")
	}
	if errors.Is(e, ErrUnauthorized) {
		t.Fatal("expected errors.Is NOT to match ErrUnauthorized")
	}
}

// --- AC-64: errors.Is for all kinds ---
func TestErrorsIs_AllKinds(t *testing.T) {
	tests := []struct {
		kind   ErrorKind
		target error
	}{
		{KindRateLimited, ErrRateLimited},
		{KindInvalidToken, ErrInvalidToken},
		{KindUnauthorized, ErrUnauthorized},
		{KindNetwork, ErrNetworkError},
		{KindBadRequest, ErrBadRequest},
	}
	for _, tt := range tests {
		e := &APIError{Kind: tt.kind}
		if !errors.Is(e, tt.target) {
			t.Errorf("errors.Is failed for Kind=%d against %v", tt.kind, tt.target)
		}
	}
}

// --- AC-64: errors.As compatibility ---
func TestErrorsAs(t *testing.T) {
	var original error = &APIError{Kind: KindBadRequest, Description: "bad"}
	var apiErr *APIError
	if !errors.As(original, &apiErr) {
		t.Fatal("expected errors.As to succeed")
	}
	if apiErr.Kind != KindBadRequest {
		t.Fatalf("expected KindBadRequest, got %d", apiErr.Kind)
	}
	if apiErr.Description != "bad" {
		t.Fatalf("expected description 'bad', got %q", apiErr.Description)
	}
}

// --- AC-64: errors.As extracts all APIError fields ---
func TestErrorsAs_ExtractsFields(t *testing.T) {
	var original error = &APIError{
		Kind:       KindNetwork,
		HTTPStatus: 503,
		Method:     "POST",
		Endpoint:   "/test",
		RequestID:  "rq-1",
		RetryAfter: 2 * time.Second,
	}
	var apiErr *APIError
	if !errors.As(original, &apiErr) {
		t.Fatal("errors.As should succeed")
	}
	if apiErr.HTTPStatus != 503 {
		t.Errorf("expected HTTPStatus=503, got %d", apiErr.HTTPStatus)
	}
	if apiErr.Method != "POST" {
		t.Errorf("expected Method=POST, got %s", apiErr.Method)
	}
	if apiErr.RequestID != "rq-1" {
		t.Errorf("expected RequestID=rq-1, got %s", apiErr.RequestID)
	}
	if apiErr.RetryAfter != 2*time.Second {
		t.Errorf("expected RetryAfter=2s, got %v", apiErr.RetryAfter)
	}
}

// --- AC-65: HTTP status to ErrorKind mapping ---
func TestHTTPStatusToKind(t *testing.T) {
	tests := []struct {
		status int
		want   ErrorKind
	}{
		{429, KindRateLimited},
		{401, KindUnauthorized},
		{403, KindInvalidToken},
		{400, KindBadRequest},
		{500, KindNetwork},
		{502, KindNetwork},
		{503, KindNetwork},
		{504, KindNetwork},
		{599, KindNetwork},
		{404, KindUnknown},
		{200, KindUnknown},
		{302, KindUnknown},
	}
	for _, tt := range tests {
		got := httpStatusToKind(tt.status)
		if got != tt.want {
			t.Errorf("httpStatusToKind(%d) = %d, want %d", tt.status, got, tt.want)
		}
	}
}

// --- AC-59: ErrorKind constants exist ---
func TestErrorKind_Constants(t *testing.T) {
	if KindUnknown != 0 {
		t.Errorf("expected KindUnknown=0, got %d", KindUnknown)
	}
	if KindRateLimited != 1 {
		t.Errorf("expected KindRateLimited=1, got %d", KindRateLimited)
	}
	if KindInvalidToken != 2 {
		t.Errorf("expected KindInvalidToken=2, got %d", KindInvalidToken)
	}
	if KindUnauthorized != 3 {
		t.Errorf("expected KindUnauthorized=3, got %d", KindUnauthorized)
	}
	if KindBadRequest != 4 {
		t.Errorf("expected KindBadRequest=4, got %d", KindBadRequest)
	}
	if KindNetwork != 5 {
		t.Errorf("expected KindNetwork=5, got %d", KindNetwork)
	}
}

// --- AC-63: Sentinel errors exist ---
func TestSentinelErrors_Exist(t *testing.T) {
	sentinels := []error{
		ErrRateLimited,
		ErrInvalidToken,
		ErrUnauthorized,
		ErrRequestTimeout,
		ErrNetworkError,
		ErrInvalidResponse,
		ErrValidation,
	}
	for _, s := range sentinels {
		if s == nil {
			t.Error("sentinel error should not be nil")
		}
		if s.Error() == "" {
			t.Error("sentinel error should have non-empty message")
		}
	}
}

// --- AC-63: Sentinel error messages are descriptive ---
func TestSentinelErrors_Messages(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{ErrRateLimited, "rate limited"},
		{ErrInvalidToken, "invalid token"},
		{ErrUnauthorized, "unauthorized"},
		{ErrRequestTimeout, "request timeout"},
		{ErrNetworkError, "network error"},
		{ErrInvalidResponse, "invalid response"},
		{ErrValidation, "validation error"},
	}
	for _, tt := range tests {
		if !strings.Contains(tt.err.Error(), tt.want) {
			t.Errorf("expected %q to contain %q", tt.err.Error(), tt.want)
		}
	}
}

// --- AC-3: KindBadRequest unwraps to ErrBadRequest, not ErrValidation ---
func TestErrorsIs_KindBadRequest_ErrBadRequest(t *testing.T) {
	e := &APIError{Kind: KindBadRequest}
	if !errors.Is(e, ErrBadRequest) {
		t.Fatal("expected errors.Is(KindBadRequest, ErrBadRequest) to be true")
	}
}

func TestErrorsIs_KindBadRequest_NotErrValidation(t *testing.T) {
	e := &APIError{Kind: KindBadRequest}
	if errors.Is(e, ErrValidation) {
		t.Fatal("expected errors.Is(KindBadRequest, ErrValidation) to be false")
	}
}

func TestErrorsIs_KindAPIError_NotErrBadRequest(t *testing.T) {
	e := &APIError{Kind: KindAPIError}
	if errors.Is(e, ErrBadRequest) {
		t.Fatal("expected errors.Is(KindAPIError, ErrBadRequest) to be false")
	}
}

// --- AC-3: ErrBadRequest sentinel exists ---
func TestSentinelError_ErrBadRequest(t *testing.T) {
	if ErrBadRequest == nil {
		t.Fatal("ErrBadRequest should not be nil")
	}
	if !strings.Contains(ErrBadRequest.Error(), "bad request") {
		t.Errorf("expected 'bad request' in message, got %q", ErrBadRequest.Error())
	}
}

// --- KindAPIError constant exists ---
func TestErrorKind_KindAPIError(t *testing.T) {
	if KindAPIError != 6 {
		t.Errorf("expected KindAPIError=6, got %d", KindAPIError)
	}
}

// --- AC-9: ErrAPIError sentinel exists and errors.Is works for KindAPIError ---
func TestErrAPIError_Sentinel(t *testing.T) {
	if ErrAPIError == nil {
		t.Fatal("ErrAPIError should not be nil")
	}
	if !strings.Contains(ErrAPIError.Error(), "api error") {
		t.Errorf("expected 'api error' in message, got %q", ErrAPIError.Error())
	}
}

func TestErrorsIs_KindAPIError_ErrAPIError(t *testing.T) {
	e := &APIError{Kind: KindAPIError, Description: "not found"}
	if !errors.Is(e, ErrAPIError) {
		t.Fatal("expected errors.Is(KindAPIError, ErrAPIError) to be true")
	}
}

func TestErrorsIs_KindAPIError_NotOtherSentinels(t *testing.T) {
	e := &APIError{Kind: KindAPIError}
	for _, sentinel := range []error{ErrRateLimited, ErrInvalidToken, ErrUnauthorized, ErrNetworkError, ErrBadRequest, ErrValidation} {
		if errors.Is(e, sentinel) {
			t.Errorf("expected errors.Is(KindAPIError, %v) to be false", sentinel)
		}
	}
}

// --- AC-12: Double %w wrapping verification ---
func TestDoubleWrap_ErrorsIs(t *testing.T) {
	// Simulate the pattern used in messages.go: fmt.Errorf("%w: ... %w", sentinel, inner)
	inner := errors.New("inner error")
	err := fmt.Errorf("%w: something failed: %w", ErrInvalidResponse, inner)
	if !errors.Is(err, ErrInvalidResponse) {
		t.Error("expected errors.Is to match ErrInvalidResponse in double-wrapped error")
	}
	if !errors.Is(err, inner) {
		t.Error("expected errors.Is to match inner error in double-wrapped error")
	}
}

// --- AC-25: Error messages follow Go convention ---
func TestSentinelErrors_GoConvention(t *testing.T) {
	sentinels := []error{
		ErrRateLimited,
		ErrInvalidToken,
		ErrUnauthorized,
		ErrRequestTimeout,
		ErrNetworkError,
		ErrInvalidResponse,
		ErrValidation,
		ErrBadRequest,
		ErrAPIError,
	}
	for _, s := range sentinels {
		msg := s.Error()
		// Sentinel errors use "ymgo: ..." prefix -- this is acceptable Go convention
		if !strings.HasPrefix(msg, "ymgo:") {
			t.Errorf("expected sentinel to start with 'ymgo:', got %q", msg)
		}
		// Should not end with a period
		if strings.HasSuffix(msg, ".") {
			t.Errorf("error message should not end with period: %q", msg)
		}
	}
}
