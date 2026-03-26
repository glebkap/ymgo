package ymgo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/glebkap/ymgo/log"
)

const defaultBaseURL = "https://botapi.messenger.yandex.net"

// HTTPDoer is the interface for executing HTTP requests.
// *http.Client satisfies this interface.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// RetryConfig configures the retry strategy.
type RetryConfig struct {
	MaxAttempts          int
	InitialBackoff       time.Duration
	MaxBackoff           time.Duration
	RetryHTTPStatuses    []int
	RetryOnNetworkErrors bool
}

// RateLimitConfig configures rate-limit handling behaviour.
type RateLimitConfig struct {
	UseRetryAfter  bool
	DefaultBackoff time.Duration
}

// Client is the Yandex Messenger Bot API client. All API methods are defined
// as methods on *Client. Client is safe for concurrent use.
type Client struct {
	httpDoer     HTTPDoer
	baseURL      string
	token        string
	logger       log.Logger
	retryCfg     RetryConfig
	rateLimitCfg RateLimitConfig
}

// Option configures the Client.
type Option func(*Client)

// WithBaseURL overrides the default base URL.
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithHTTPClient sets a custom *http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpDoer = hc
		}
	}
}

// WithHTTPDoer sets a custom HTTPDoer (useful for testing).
func WithHTTPDoer(d HTTPDoer) Option {
	return func(c *Client) {
		if d != nil {
			c.httpDoer = d
		}
	}
}

// WithRetryStrategy configures the retry strategy.
func WithRetryStrategy(cfg RetryConfig) Option {
	return func(c *Client) {
		c.retryCfg = cfg
	}
}

// WithRateLimitHandling configures rate-limit handling.
func WithRateLimitHandling(cfg RateLimitConfig) Option {
	return func(c *Client) {
		c.rateLimitCfg = cfg
	}
}

// WithLogger sets the logger for the client.
func WithLogger(l log.Logger) Option {
	return func(c *Client) {
		if l != nil {
			c.logger = l
		}
	}
}

// NewClient creates a new Yandex Messenger Bot API client.
// The token is used for OAuth authentication in every request.
// An empty token is allowed; requests will fail with 401 at runtime.
func NewClient(token string, opts ...Option) *Client {
	c := &Client{
		httpDoer: &http.Client{Timeout: 15 * time.Second},
		baseURL:  defaultBaseURL,
		token:    token,
		logger:   log.NopLogger{},
		retryCfg: RetryConfig{
			MaxAttempts:          1,
			InitialBackoff:       500 * time.Millisecond,
			MaxBackoff:           10 * time.Second,
			RetryHTTPStatuses:    []int{500, 502, 503, 504},
			RetryOnNetworkErrors: false,
		},
		rateLimitCfg: RateLimitConfig{
			UseRetryAfter:  false,
			DefaultBackoff: time.Second,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	// Normalise after options.
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if c.retryCfg.MaxAttempts < 1 {
		c.retryCfg.MaxAttempts = 1
	}
	if c.retryCfg.InitialBackoff <= 0 {
		c.retryCfg.InitialBackoff = 500 * time.Millisecond
	}
	if c.retryCfg.MaxBackoff <= 0 {
		c.retryCfg.MaxBackoff = 10 * time.Second
	}
	if c.retryCfg.RetryHTTPStatuses == nil {
		c.retryCfg.RetryHTTPStatuses = []int{500, 502, 503, 504}
	}
	if c.rateLimitCfg.DefaultBackoff <= 0 {
		c.rateLimitCfg.DefaultBackoff = time.Second
	}
	return c
}

// doJSON executes a JSON API request with retry logic.
func (c *Client) doJSON(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("ymgo: marshal request body: %w", err)
		}
	}

	url := c.baseURL + path
	return c.doWithRetry(ctx, method, path, func() (*http.Request, error) {
		var bodyReader io.Reader
		if payload != nil {
			bodyReader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
		if err != nil {
			return nil, err
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
}

// doMultipart executes a multipart API request with retry logic.
// The payload is the pre-built multipart body; contentType includes the boundary.
func (c *Client) doMultipart(ctx context.Context, path, contentType string, payload []byte) (*http.Response, error) {
	url := c.baseURL + path
	return c.doWithRetry(ctx, http.MethodPost, path, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		return req, nil
	})
}

// doWithRetry executes an HTTP request with retry logic including rate-limit
// and exponential backoff handling. The buildReq function is called on each
// attempt to create a fresh *http.Request.
func (c *Client) doWithRetry(ctx context.Context, method, path string, buildReq func() (*http.Request, error)) (*http.Response, error) {
	attempts := c.retryCfg.MaxAttempts
	backoff := c.retryCfg.InitialBackoff

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("ymgo: %w for %s %s", err, method, path)
		}

		req, reqErr := buildReq()
		if reqErr != nil {
			return nil, fmt.Errorf("ymgo: build request: %w", reqErr)
		}
		if c.token != "" {
			req.Header.Set("Authorization", "OAuth "+c.token)
		}

		resp, doErr := c.httpDoer.Do(req)
		if doErr != nil {
			lastErr = doErr
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, fmt.Errorf("ymgo: %w for %s %s", ctxErr, method, path)
			}
			var netErr net.Error
			if errors.As(doErr, &netErr) && c.retryCfg.RetryOnNetworkErrors && attempt < attempts {
				c.logger.Warning("retrying after network error",
					log.Fields{"attempt": attempt, "error": doErr.Error(), "path": path})
				sleepCtx(ctx, backoff)
				backoff = nextBackoff(backoff, c.retryCfg.MaxBackoff)
				continue
			}
			return nil, fmt.Errorf("ymgo: %w for %s %s", doErr, method, path)
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}

		apiErr, parseErr := c.newAPIError(method, path, resp)
		if parseErr != nil {
			return nil, parseErr
		}
		lastErr = apiErr

		if apiErr.Kind == KindRateLimited && attempt < attempts {
			sleep := c.rateLimitCfg.DefaultBackoff
			if c.rateLimitCfg.UseRetryAfter && apiErr.RetryAfter > 0 {
				sleep = apiErr.RetryAfter
			}
			if sleep <= 0 {
				sleep = c.rateLimitCfg.DefaultBackoff
			}
			c.logger.Warning("rate limited, retrying",
				log.Fields{"attempt": attempt, "retry_after": sleep.String(), "path": path})
			sleepCtx(ctx, sleep)
			continue
		}

		if shouldRetryHTTP(apiErr.HTTPStatus, c.retryCfg.RetryHTTPStatuses) && attempt < attempts {
			c.logger.Warning("retrying after HTTP error",
				log.Fields{"attempt": attempt, "status": apiErr.HTTPStatus, "path": path})
			sleepCtx(ctx, backoff)
			backoff = nextBackoff(backoff, c.retryCfg.MaxBackoff)
			continue
		}

		c.logger.Error("API error",
			log.Fields{"status": apiErr.HTTPStatus, "kind": int(apiErr.Kind), "path": path})
		return nil, apiErr
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("ymgo: retries exhausted for %s %s", method, path)
}

// newAPIError parses an error response from the API.
func (c *Client) newAPIError(method, path string, resp *http.Response) (*APIError, error) {
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ymgo: read response body: %w", err)
	}

	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Code        int    `json:"code"`
	}
	_ = json.Unmarshal(body, &parsed)

	kind := httpStatusToKind(resp.StatusCode)

	retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
	description := strings.TrimSpace(parsed.Description)
	if description == "" {
		description = strings.TrimSpace(string(body))
	}
	if description == "" {
		description = http.StatusText(resp.StatusCode)
	}
	if len(description) > 512 {
		description = description[:512]
	}

	return &APIError{
		Kind:        kind,
		Code:        parsed.Code,
		HTTPStatus:  resp.StatusCode,
		Description: description,
		RequestID:   getRequestID(resp.Header),
		Method:      method,
		Endpoint:    path,
		RetryAfter:  retryAfter,
	}, nil
}

// nextBackoff doubles the backoff duration, capped at maximum.
func nextBackoff(current, maximum time.Duration) time.Duration {
	if current <= 0 {
		current = 500 * time.Millisecond
	}
	next := current * 2
	if maximum > 0 && next > maximum {
		return maximum
	}
	return next
}

// shouldRetryHTTP checks if a status code is in the retryable list.
func shouldRetryHTTP(status int, list []int) bool {
	for _, s := range list {
		if status == s {
			return true
		}
	}
	return false
}

// parseRetryAfter parses the Retry-After header value as seconds.
func parseRetryAfter(value string) time.Duration {
	if value == "" {
		return 0
	}
	if secs, err := strconv.Atoi(value); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}

// getRequestID extracts the request ID from response headers.
func getRequestID(h http.Header) string {
	if h == nil {
		return ""
	}
	if id := h.Get("X-Request-Id"); id != "" {
		return id
	}
	return h.Get("X-Request-ID")
}

// sleepCtx sleeps for the given duration or until the context is cancelled.
func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
