package ymgo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebkap/ymgo/log"
)

// mockDoer is a test double implementing HTTPDoer.
// It is NOT safe for concurrent use; use funcDoer or threadSafeDoer for concurrent tests.
type mockDoer struct {
	responses []*http.Response
	errors    []error
	calls     int
}

func (m *mockDoer) Do(req *http.Request) (*http.Response, error) {
	idx := m.calls
	m.calls++
	if idx < len(m.errors) && m.errors[idx] != nil {
		return nil, m.errors[idx]
	}
	if idx < len(m.responses) {
		return m.responses[idx], nil
	}
	return newTestResponse(500, `{"ok":false}`), nil
}

// newTestResponse creates an *http.Response for testing.
func newTestResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newTestResponseWithHeader(status int, body string, headers map[string]string) *http.Response {
	resp := newTestResponse(status, body)
	for k, v := range headers {
		resp.Header.Set(k, v)
	}
	return resp
}

// funcDoer is a helper for inline test mocks.
type funcDoer struct {
	fn func(*http.Request) (*http.Response, error)
}

func (f *funcDoer) Do(req *http.Request) (*http.Response, error) {
	return f.fn(req)
}

// threadSafeDoer is a concurrency-safe mock for race condition tests.
type threadSafeDoer struct {
	fn       func(*http.Request) (*http.Response, error)
	callCnt  int64
}

func (d *threadSafeDoer) Do(req *http.Request) (*http.Response, error) {
	atomic.AddInt64(&d.callCnt, 1)
	return d.fn(req)
}

// --- AC-1: NewClient with token and options ---
func TestNewClient_Defaults(t *testing.T) {
	c := NewClient("test-token")
	if c.token != "test-token" {
		t.Errorf("expected token test-token, got %s", c.token)
	}
	if c.baseURL != defaultBaseURL {
		t.Errorf("expected base URL %s, got %s", defaultBaseURL, c.baseURL)
	}
	if c.retryCfg.MaxAttempts != 1 {
		t.Errorf("expected MaxAttempts=1, got %d", c.retryCfg.MaxAttempts)
	}
	if c.retryCfg.InitialBackoff != 500*time.Millisecond {
		t.Errorf("expected InitialBackoff=500ms, got %v", c.retryCfg.InitialBackoff)
	}
	if c.retryCfg.MaxBackoff != 10*time.Second {
		t.Errorf("expected MaxBackoff=10s, got %v", c.retryCfg.MaxBackoff)
	}
}

// --- AC-9: Empty token does not panic; error happens at runtime (401) ---
func TestNewClient_EmptyToken(t *testing.T) {
	c := NewClient("")
	if c == nil {
		t.Fatal("expected non-nil client")
	}
}

// --- AC-9: Empty token leads to request without Authorization header ---
func TestNewClient_EmptyToken_NoAuthHeader(t *testing.T) {
	var capturedReq *http.Request
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedReq = req
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("", WithHTTPDoer(d))
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if capturedReq.Header.Get("Authorization") != "" {
		t.Errorf("expected no Authorization header for empty token, got %q", capturedReq.Header.Get("Authorization"))
	}
}

// --- AC-1, AC-3, AC-4, AC-5, AC-7, AC-8: Functional options ---
func TestNewClient_Options(t *testing.T) {
	c := NewClient("tok",
		WithBaseURL("https://example.com/"),
		WithRetryStrategy(RetryConfig{MaxAttempts: 3}),
		WithRateLimitHandling(RateLimitConfig{UseRetryAfter: true, DefaultBackoff: 2 * time.Second}),
		WithLogger(log.NopLogger{}),
	)
	if c.baseURL != "https://example.com" {
		t.Errorf("expected trimmed base URL, got %s", c.baseURL)
	}
	if c.retryCfg.MaxAttempts != 3 {
		t.Errorf("expected MaxAttempts=3, got %d", c.retryCfg.MaxAttempts)
	}
	if !c.rateLimitCfg.UseRetryAfter {
		t.Error("expected UseRetryAfter=true")
	}
	if c.rateLimitCfg.DefaultBackoff != 2*time.Second {
		t.Errorf("expected DefaultBackoff=2s, got %v", c.rateLimitCfg.DefaultBackoff)
	}
}

// --- AC-13: WithBaseURL does not strip trailing slash; normalization is only in NewClient ---
func TestNewClient_BaseURL_SingleNormalization(t *testing.T) {
	// WithBaseURL should pass the URL through to NewClient, which normalizes once.
	// Verify that a trailing-slash URL is trimmed exactly once (not double-trimmed).
	c := NewClient("tok", WithBaseURL("https://example.com/api/"))
	if c.baseURL != "https://example.com/api" {
		t.Errorf("expected 'https://example.com/api', got %q", c.baseURL)
	}
	// Verify a URL without trailing slash is not modified.
	c2 := NewClient("tok", WithBaseURL("https://example.com/api"))
	if c2.baseURL != "https://example.com/api" {
		t.Errorf("expected 'https://example.com/api', got %q", c2.baseURL)
	}
}

// --- AC-3: Default base URL ---
func TestNewClient_DefaultBaseURL(t *testing.T) {
	c := NewClient("tok")
	if c.baseURL != "https://botapi.messenger.yandex.net" {
		t.Errorf("expected default base URL, got %s", c.baseURL)
	}
}

// --- AC-4: WithHTTPDoer ---
func TestNewClient_WithHTTPDoer(t *testing.T) {
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	if c.httpDoer != d {
		t.Fatal("expected custom doer to be set")
	}
}

// --- AC-4: WithHTTPClient ---
func TestNewClient_WithHTTPClient(t *testing.T) {
	hc := &http.Client{Timeout: 30 * time.Second}
	c := NewClient("tok", WithHTTPClient(hc))
	if c.httpDoer != hc {
		t.Fatal("expected custom http.Client to be set")
	}
}

// --- AC-4: nil doer is ignored ---
func TestNewClient_WithHTTPDoerNil(t *testing.T) {
	c := NewClient("tok", WithHTTPDoer(nil))
	if c.httpDoer == nil {
		t.Fatal("expected default doer when nil passed")
	}
}

// --- AC-4: nil http.Client is ignored ---
func TestNewClient_WithHTTPClientNil(t *testing.T) {
	c := NewClient("tok", WithHTTPClient(nil))
	if c.httpDoer == nil {
		t.Fatal("expected default doer when nil passed")
	}
}

// --- AC-8: nil logger is ignored ---
func TestNewClient_WithLoggerNil(t *testing.T) {
	c := NewClient("tok", WithLogger(nil))
	if c.logger == nil {
		t.Fatal("expected default logger when nil passed")
	}
}

// --- AC-6: Default retry config values ---
func TestNewClient_DefaultRetryConfig(t *testing.T) {
	c := NewClient("tok")
	if c.retryCfg.MaxAttempts != 1 {
		t.Errorf("expected MaxAttempts=1, got %d", c.retryCfg.MaxAttempts)
	}
	if c.retryCfg.InitialBackoff != 500*time.Millisecond {
		t.Errorf("expected InitialBackoff=500ms, got %v", c.retryCfg.InitialBackoff)
	}
	if c.retryCfg.MaxBackoff != 10*time.Second {
		t.Errorf("expected MaxBackoff=10s, got %v", c.retryCfg.MaxBackoff)
	}
	expected := []int{500, 502, 503, 504}
	if len(c.retryCfg.RetryHTTPStatuses) != len(expected) {
		t.Fatalf("expected %d retry statuses, got %d", len(expected), len(c.retryCfg.RetryHTTPStatuses))
	}
	for i, s := range expected {
		if c.retryCfg.RetryHTTPStatuses[i] != s {
			t.Errorf("expected RetryHTTPStatuses[%d]=%d, got %d", i, s, c.retryCfg.RetryHTTPStatuses[i])
		}
	}
	if c.retryCfg.RetryOnNetworkErrors {
		t.Error("expected RetryOnNetworkErrors=false")
	}
}

// --- AC-6: Invalid retry config values are normalized ---
func TestNewClient_NormalizesRetryConfig(t *testing.T) {
	c := NewClient("tok", WithRetryStrategy(RetryConfig{
		MaxAttempts:    0,
		InitialBackoff: -1,
		MaxBackoff:     -1,
	}))
	if c.retryCfg.MaxAttempts < 1 {
		t.Error("expected MaxAttempts to be at least 1")
	}
	if c.retryCfg.InitialBackoff <= 0 {
		t.Error("expected InitialBackoff to be positive")
	}
	if c.retryCfg.MaxBackoff <= 0 {
		t.Error("expected MaxBackoff to be positive")
	}
}

// --- AC-7: Default rate limit config ---
func TestNewClient_DefaultRateLimitConfig(t *testing.T) {
	c := NewClient("tok")
	if c.rateLimitCfg.UseRetryAfter {
		t.Error("expected UseRetryAfter=false by default")
	}
	if c.rateLimitCfg.DefaultBackoff != time.Second {
		t.Errorf("expected DefaultBackoff=1s, got %v", c.rateLimitCfg.DefaultBackoff)
	}
}

// --- AC-2, AC-73: Authorization header and Content-Type ---
func TestDoJSON_AuthorizationHeader(t *testing.T) {
	var capturedReq *http.Request
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedReq = req
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("my-token", WithHTTPDoer(d))
	body := map[string]string{"key": "val"}
	resp, err := c.doJSON(context.Background(), "POST", "/test", body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if capturedReq.Header.Get("Authorization") != "OAuth my-token" {
		t.Errorf("expected 'OAuth my-token', got %q", capturedReq.Header.Get("Authorization"))
	}
	if capturedReq.Header.Get("Content-Type") != "application/json" {
		t.Errorf("expected application/json content type, got %q", capturedReq.Header.Get("Content-Type"))
	}
}

// --- AC-7: GET request without body should not set Content-Type ---
func TestDoJSON_GET_NoContentType(t *testing.T) {
	var capturedReq *http.Request
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedReq = req
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("my-token", WithHTTPDoer(d))
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if ct := capturedReq.Header.Get("Content-Type"); ct != "" {
		t.Errorf("expected no Content-Type for GET without body, got %q", ct)
	}
}

// --- AC-73: JSON request sends marshalled body ---
func TestDoJSON_SendsJSONBody(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	body := map[string]string{"key": "value"}
	resp, err := c.doJSON(context.Background(), "POST", "/test", body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if !strings.Contains(string(capturedBody), `"key":"value"`) {
		t.Errorf("expected JSON body, got %q", string(capturedBody))
	}
}

func TestDoJSON_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

func TestDoJSON_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"bad request","code":400}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.doJSON(context.Background(), "POST", "/test", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != 400 {
		t.Errorf("expected HTTP 400, got %d", apiErr.HTTPStatus)
	}
	if apiErr.Kind != KindBadRequest {
		t.Errorf("expected KindBadRequest, got %d", apiErr.Kind)
	}
}

// --- AC-68, AC-71: Retry on 5xx with exponential backoff ---
func TestDoJSON_RetryOn5xx(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(503, `{"ok":false}`),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{503},
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-72: After exhausting retries returns last error ---
func TestDoJSON_RetryExhausted(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(503, `{"ok":false,"description":"unavailable"}`),
			newTestResponse(503, `{"ok":false,"description":"still unavailable"}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{503},
		}),
	)
	_, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err == nil {
		t.Fatal("expected error after exhausted retries")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if !strings.Contains(apiErr.Description, "still unavailable") {
		t.Errorf("expected last error description, got %q", apiErr.Description)
	}
}

// --- AC-69: Rate-limit 429 with Retry-After header ---
func TestDoJSON_RateLimit429(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponseWithHeader(429, `{"ok":false}`, map[string]string{"Retry-After": "1"}),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500},
		}),
		WithRateLimitHandling(RateLimitConfig{
			UseRetryAfter:  true,
			DefaultBackoff: time.Millisecond,
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-69: 429 without Retry-After uses DefaultBackoff ---
func TestDoJSON_RateLimit429_NoRetryAfterHeader(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(429, `{"ok":false}`),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500},
		}),
		WithRateLimitHandling(RateLimitConfig{
			UseRetryAfter:  true,
			DefaultBackoff: time.Millisecond,
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-69: 429 with invalid Retry-After value uses DefaultBackoff ---
func TestDoJSON_RateLimit429_InvalidRetryAfter(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponseWithHeader(429, `{"ok":false}`, map[string]string{"Retry-After": "not-a-number"}),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500},
		}),
		WithRateLimitHandling(RateLimitConfig{
			UseRetryAfter:  true,
			DefaultBackoff: time.Millisecond,
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls after invalid Retry-After, got %d", d.calls)
	}
}

// --- AC-70: Network errors without retry ---
func TestDoJSON_NetworkError_NoRetry(t *testing.T) {
	d := &mockDoer{
		errors: []error{&net.OpError{Op: "dial", Err: errors.New("connection refused")}},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if d.calls != 1 {
		t.Errorf("expected 1 call (no retry), got %d", d.calls)
	}
}

// --- AC-70: Network errors with RetryOnNetworkErrors=true ---
func TestDoJSON_NetworkError_WithRetry(t *testing.T) {
	d := &mockDoer{
		errors:    []error{&net.OpError{Op: "dial", Err: errors.New("connection refused")}, nil},
		responses: []*http.Response{nil, newTestResponse(200, `{"ok":true}`)},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:          2,
			InitialBackoff:       time.Millisecond,
			MaxBackoff:           10 * time.Millisecond,
			RetryHTTPStatuses:    []int{500},
			RetryOnNetworkErrors: true,
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-14: Cancelled context returns context error ---
func TestDoJSON_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.doJSON(ctx, "GET", "/test", nil)
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
	if !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("expected context canceled in error, got %v", err)
	}
}

// --- AC-15: Context cancel between retries stops retry ---
func TestDoJSON_ContextCancelBetweenRetries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			cancel()
			return newTestResponse(503, `{"ok":false}`), nil
		}
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       3,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{503},
		}),
	)
	_, err := c.doJSON(ctx, "GET", "/test", nil)
	if err == nil {
		t.Fatal("expected error after context cancel")
	}
}

// --- AC-14: Context deadline/timeout returns error ---
func TestDoJSON_ContextDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond) // Ensure deadline passed
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.doJSON(ctx, "GET", "/test", nil)
	if err == nil {
		t.Fatal("expected error on deadline exceeded")
	}
	if !strings.Contains(err.Error(), "deadline exceeded") && !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("expected deadline exceeded in error, got %v", err)
	}
}

// --- AC-74, AC-75: Multipart Content-Type and retry ---
func TestDoMultipart_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	resp, err := c.doMultipart(context.Background(), "/test", "multipart/form-data; boundary=xxx", []byte("body"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
}

// --- AC-74: Multipart Authorization header ---
func TestDoMultipart_AuthorizationHeader(t *testing.T) {
	var capturedReq *http.Request
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedReq = req
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("my-token", WithHTTPDoer(d))
	resp, err := c.doMultipart(context.Background(), "/test", "multipart/form-data; boundary=xxx", []byte("body"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if capturedReq.Header.Get("Authorization") != "OAuth my-token" {
		t.Errorf("expected 'OAuth my-token', got %q", capturedReq.Header.Get("Authorization"))
	}
	if capturedReq.Header.Get("Content-Type") != "multipart/form-data; boundary=xxx" {
		t.Errorf("expected multipart content type, got %q", capturedReq.Header.Get("Content-Type"))
	}
}

// --- AC-75: Multipart retry ---
func TestDoMultipart_Retry(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(503, `{"ok":false}`),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{503},
		}),
	)
	resp, err := c.doMultipart(context.Background(), "/test", "multipart/form-data", []byte("body"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-75: Multipart retry with rate limit ---
func TestDoMultipart_RateLimitRetry(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponseWithHeader(429, `{"ok":false}`, map[string]string{"Retry-After": "1"}),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500},
		}),
		WithRateLimitHandling(RateLimitConfig{
			UseRetryAfter:  true,
			DefaultBackoff: time.Millisecond,
		}),
	)
	resp, err := c.doMultipart(context.Background(), "/test", "multipart/form-data", []byte("body"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-75: Multipart retry on network error ---
func TestDoMultipart_NetworkErrorRetry(t *testing.T) {
	d := &mockDoer{
		errors:    []error{&net.OpError{Op: "dial", Err: errors.New("connection refused")}, nil},
		responses: []*http.Response{nil, newTestResponse(200, `{"ok":true}`)},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:          2,
			InitialBackoff:       time.Millisecond,
			MaxBackoff:           10 * time.Millisecond,
			RetryHTTPStatuses:    []int{500},
			RetryOnNetworkErrors: true,
		}),
	)
	resp, err := c.doMultipart(context.Background(), "/test", "multipart/form-data", []byte("body"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 2 {
		t.Errorf("expected 2 calls, got %d", d.calls)
	}
}

// --- AC-75: Multipart context cancel ---
func TestDoMultipart_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := NewClient("tok", WithHTTPDoer(&mockDoer{}))
	_, err := c.doMultipart(ctx, "/test", "multipart/form-data", []byte("body"))
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

// --- AC-66, AC-67: newAPIError parses headers ---
func TestNewAPIError_ParsesHeaders(t *testing.T) {
	resp := newTestResponseWithHeader(429, `{"ok":false,"description":"rate limited","code":429}`,
		map[string]string{
			"Retry-After":  "3",
			"X-Request-Id": "req-42",
		})
	c := NewClient("tok")
	apiErr, err := c.newAPIError("GET", "/test", resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if apiErr.RetryAfter != 3*time.Second {
		t.Errorf("expected RetryAfter=3s, got %v", apiErr.RetryAfter)
	}
	if apiErr.RequestID != "req-42" {
		t.Errorf("expected RequestID=req-42, got %s", apiErr.RequestID)
	}
	if apiErr.Kind != KindRateLimited {
		t.Errorf("expected KindRateLimited, got %d", apiErr.Kind)
	}
}

// --- AC-67: X-Request-ID (uppercase D) ---
func TestNewAPIError_XRequestIDUppercase(t *testing.T) {
	resp := newTestResponseWithHeader(500, `{"ok":false}`, map[string]string{
		"X-Request-ID": "req-upper",
	})
	c := NewClient("tok")
	apiErr, err := c.newAPIError("GET", "/test", resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if apiErr.RequestID != "req-upper" {
		t.Errorf("expected RequestID=req-upper, got %s", apiErr.RequestID)
	}
}

// --- Edge case: description truncated to 512 chars ---
func TestNewAPIError_TruncatesDescription(t *testing.T) {
	longBody := `{"ok":false,"description":"` + strings.Repeat("x", 600) + `"}`
	resp := newTestResponse(400, longBody)
	c := NewClient("tok")
	apiErr, err := c.newAPIError("GET", "/test", resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(apiErr.Description) > 512 {
		t.Errorf("expected description truncated to 512, got %d", len(apiErr.Description))
	}
}

// --- Edge case: empty body in error response ---
func TestNewAPIError_EmptyBody(t *testing.T) {
	resp := newTestResponse(500, "")
	c := NewClient("tok")
	apiErr, err := c.newAPIError("GET", "/test", resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	// Should use http.StatusText as fallback
	if apiErr.Description == "" {
		t.Error("expected non-empty description from StatusText fallback")
	}
}

// --- Edge case: non-JSON body in error response ---
func TestNewAPIError_NonJSONBody(t *testing.T) {
	resp := newTestResponse(502, "Bad Gateway")
	c := NewClient("tok")
	apiErr, err := c.newAPIError("GET", "/test", resp)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if apiErr.Description != "Bad Gateway" {
		t.Errorf("expected 'Bad Gateway', got %q", apiErr.Description)
	}
}

// --- AC-68: Exponential backoff doubles ---
func TestNextBackoff(t *testing.T) {
	b := nextBackoff(500*time.Millisecond, 10*time.Second)
	if b != time.Second {
		t.Errorf("expected 1s, got %v", b)
	}
	b = nextBackoff(8*time.Second, 10*time.Second)
	if b != 10*time.Second {
		t.Errorf("expected capped at 10s, got %v", b)
	}
	b = nextBackoff(0, 10*time.Second)
	if b != time.Second {
		t.Errorf("expected 1s for zero input, got %v", b)
	}
}

// --- AC-68: Backoff is exponential (table-driven) ---
func TestNextBackoff_Exponential(t *testing.T) {
	tests := []struct {
		current time.Duration
		max     time.Duration
		want    time.Duration
	}{
		{100 * time.Millisecond, 10 * time.Second, 200 * time.Millisecond},
		{200 * time.Millisecond, 10 * time.Second, 400 * time.Millisecond},
		{500 * time.Millisecond, 10 * time.Second, time.Second},
		{time.Second, 10 * time.Second, 2 * time.Second},
		{5 * time.Second, 10 * time.Second, 10 * time.Second},
		{10 * time.Second, 10 * time.Second, 10 * time.Second},
		{0, 10 * time.Second, time.Second}, // zero defaults to 500ms then doubles
	}
	for _, tt := range tests {
		got := nextBackoff(tt.current, tt.max)
		if got != tt.want {
			t.Errorf("nextBackoff(%v, %v) = %v, want %v", tt.current, tt.max, got, tt.want)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"", 0},
		{"5", 5 * time.Second},
		{"abc", 0},
		{"0", 0},
		{"-1", 0},
		{"3.5", 0}, // Non-integer
	}
	for _, tt := range tests {
		got := parseRetryAfter(tt.input)
		if got != tt.want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestGetRequestID(t *testing.T) {
	h := http.Header{}
	h.Set("X-Request-Id", "abc")
	if getRequestID(h) != "abc" {
		t.Error("expected abc")
	}

	h2 := http.Header{}
	h2.Set("X-Request-ID", "def")
	if getRequestID(h2) != "def" {
		t.Error("expected def")
	}

	if getRequestID(nil) != "" {
		t.Error("expected empty for nil")
	}
}

func TestShouldRetryHTTP(t *testing.T) {
	if !shouldRetryHTTP(503, []int{500, 502, 503, 504}) {
		t.Error("expected true for 503")
	}
	if shouldRetryHTTP(400, []int{500, 502, 503, 504}) {
		t.Error("expected false for 400")
	}
	if shouldRetryHTTP(503, nil) {
		t.Error("expected false for nil list")
	}
	if shouldRetryHTTP(503, []int{}) {
		t.Error("expected false for empty list")
	}
}

// --- AC-10, AC-11: Concurrent access to Client is safe ---
func TestClient_ConcurrentAccess(t *testing.T) {
	d := &threadSafeDoer{fn: func(req *http.Request) (*http.Response, error) {
		return newTestResponse(200, `{"ok":true,"message":{"message_id":1,"text":"ok","chat":{"id":"c1"}}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errs := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(i int) {
			defer wg.Done()
			msg, err := c.SendMessage(context.Background(), &SendMessageRequest{
				ChatID: ChatID(fmt.Sprintf("chat-%d", i)),
				Text:   fmt.Sprintf("hello from %d", i),
			})
			if err != nil {
				errs <- err
				return
			}
			if msg.ID != 1 {
				errs <- fmt.Errorf("unexpected message ID: %d", msg.ID)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent call error: %v", err)
	}
	total := atomic.LoadInt64(&d.callCnt)
	if total != goroutines {
		t.Errorf("expected %d calls, got %d", goroutines, total)
	}
}

// --- AC-11: Concurrent mixed API calls ---
func TestClient_ConcurrentMixedAPICalls(t *testing.T) {
	d := &threadSafeDoer{fn: func(req *http.Request) (*http.Response, error) {
		return newTestResponse(200, `{"ok":true,"message":{"message_id":1},"updates":[],"next_offset":0,"chat_id":"c1","id":"uid","chat_link":"link","call_link":"link"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))

	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		c.SendMessage(context.Background(), &SendMessageRequest{ChatID: "c1", Text: "hi"})
	}()
	go func() {
		defer wg.Done()
		c.CreateChat(context.Background(), &CreateChatRequest{Name: "test"})
	}()
	go func() {
		defer wg.Done()
		c.GetUpdates(context.Background(), nil)
	}()
	go func() {
		defer wg.Done()
		c.GetUserLink(context.Background(), "user1")
	}()

	wg.Wait()
}

// --- AC-84: Logger is called on retry ---
func TestDoJSON_RetryLogsWarning(t *testing.T) {
	var buf bytes.Buffer
	logger := log.NewWriterLogger(&buf, log.DEBUG)
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(503, `{"ok":false}`),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithLogger(logger),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{503},
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()

	logOutput := buf.String()
	if !strings.Contains(logOutput, "retrying") {
		t.Errorf("expected retry log message, got: %s", logOutput)
	}
}

// --- AC-84: Logger is called on API error ---
func TestDoJSON_ErrorLogsError(t *testing.T) {
	var buf bytes.Buffer
	logger := log.NewWriterLogger(&buf, log.DEBUG)
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"bad"}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithLogger(logger),
	)
	_, _ = c.doJSON(context.Background(), "GET", "/test", nil)

	logOutput := buf.String()
	if !strings.Contains(logOutput, "error") {
		t.Errorf("expected error log, got: %s", logOutput)
	}
}

// --- AC-84: Logger is called on rate limit ---
func TestDoJSON_RateLimitLogsWarning(t *testing.T) {
	var buf bytes.Buffer
	logger := log.NewWriterLogger(&buf, log.DEBUG)
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponseWithHeader(429, `{"ok":false}`, map[string]string{"Retry-After": "1"}),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithLogger(logger),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       2,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500},
		}),
		WithRateLimitHandling(RateLimitConfig{
			UseRetryAfter:  true,
			DefaultBackoff: time.Millisecond,
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()

	logOutput := buf.String()
	if !strings.Contains(logOutput, "rate limited") {
		t.Errorf("expected rate limit log message, got: %s", logOutput)
	}
}

// --- AC-76: HTTPDoer interface is satisfied by http.Client ---
func TestHTTPDoer_InterfaceCompliance(t *testing.T) {
	// Compile-time check that *http.Client satisfies HTTPDoer
	var _ HTTPDoer = &http.Client{}
	var _ HTTPDoer = &mockDoer{}
	var _ HTTPDoer = &funcDoer{fn: func(*http.Request) (*http.Response, error) { return nil, nil }}
}

// --- Edge case: Empty body on 2xx triggers ErrInvalidResponse when decoded ---
func TestDoJSON_EmptyBodyOn200(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, ``),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	// doJSON returns resp, caller (SendMessage) will fail on decode
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error at doJSON level: %v", err)
	}
	resp.Body.Close()
	// But if we use SendMessage, it should fail to decode:
	d2 := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, ``),
		},
	}
	c2 := NewClient("tok", WithHTTPDoer(d2))
	_, err = c2.SendMessage(context.Background(), &SendMessageRequest{ChatID: "c1", Text: "hi"})
	if err == nil {
		t.Fatal("expected error for empty body decode")
	}
	if !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("expected ErrInvalidResponse, got %v", err)
	}
}

// --- AC-18: Benchmark doJSON success path ---
func BenchmarkDoJSON_Success(b *testing.B) {
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		return newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx := context.Background()
	body := map[string]string{"text": "hello"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := c.doJSON(ctx, "POST", "/test", body)
		if err != nil {
			b.Fatal(err)
		}
		resp.Body.Close()
	}
}

// --- AC-68: Multiple retries verify backoff is exponential by counting calls ---
func TestDoJSON_RetryMultiple5xx(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(500, `{"ok":false}`),
			newTestResponse(502, `{"ok":false}`),
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok",
		WithHTTPDoer(d),
		WithRetryStrategy(RetryConfig{
			MaxAttempts:       3,
			InitialBackoff:    time.Millisecond,
			MaxBackoff:        10 * time.Millisecond,
			RetryHTTPStatuses: []int{500, 502, 503, 504},
		}),
	)
	resp, err := c.doJSON(context.Background(), "GET", "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()
	if d.calls != 3 {
		t.Errorf("expected 3 calls, got %d", d.calls)
	}
}
