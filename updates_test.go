package ymgo

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- AC-37: GetUpdates success ---
func TestGetUpdates_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"updates":[{"update_id":1,"text":"hi"},{"update_id":2,"text":"hello"}],"next_offset":3}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	updates, next, err := c.GetUpdates(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(updates) != 2 {
		t.Errorf("expected 2 updates, got %d", len(updates))
	}
	if next != 3 {
		t.Errorf("expected next_offset 3, got %d", next)
	}
	if updates[0].Text != "hi" {
		t.Errorf("expected first update text 'hi', got %s", updates[0].Text)
	}
	if updates[1].Text != "hello" {
		t.Errorf("expected second update text 'hello', got %s", updates[1].Text)
	}
}

// --- AC-39: Empty update list ---
func TestGetUpdates_EmptyList(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"updates":[],"next_offset":0}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	updates, _, err := c.GetUpdates(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(updates) != 0 {
		t.Errorf("expected 0 updates, got %d", len(updates))
	}
}

// --- AC-40: Calculate offset when API returns next_offset=0 ---
func TestGetUpdates_CalculateOffset(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"updates":[{"update_id":10},{"update_id":15}],"next_offset":0}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, next, err := c.GetUpdates(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if next != 16 { // max(update_id)+1 = 15+1
		t.Errorf("expected calculated next_offset 16, got %d", next)
	}
}

// --- AC-38: GetUpdates with limit and offset params ---
func TestGetUpdates_WithParams(t *testing.T) {
	var capturedURL string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.String()
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":5}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d), WithBaseURL("http://localhost"))
	limit := 10
	offset := int64(5)
	_, next, err := c.GetUpdates(context.Background(), &GetUpdatesParams{
		Limit:  &limit,
		Offset: &offset,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if next != 5 {
		t.Errorf("expected next_offset 5, got %d", next)
	}
	// Verify query params are sent
	if !strings.Contains(capturedURL, "limit=10") {
		t.Errorf("expected limit=10 in URL, got %s", capturedURL)
	}
	if !strings.Contains(capturedURL, "offset=5") {
		t.Errorf("expected offset=5 in URL, got %s", capturedURL)
	}
}

// --- Edge case: Invalid JSON response ---
func TestGetUpdates_InvalidJSON(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `not json`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, _, err := c.GetUpdates(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("expected ErrInvalidResponse, got %v", err)
	}
}

// --- AC-37: GetUpdates API error ---
func TestGetUpdates_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(500, `{"ok":false,"description":"internal error"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, _, err := c.GetUpdates(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- AC-40: calculateNextOffset table-driven ---
func TestCalculateNextOffset(t *testing.T) {
	tests := []struct {
		name    string
		updates []Update
		current *int64
		want    int64
	}{
		{"nil_nil", nil, nil, 0},
		{"single_update", []Update{{UpdateID: 5}}, nil, 6},
		{"multiple_updates", []Update{{UpdateID: 3}, {UpdateID: 7}}, nil, 8},
		{"empty_with_current", []Update{}, intPtr(10), 10},
		{"update_less_than_current", []Update{{UpdateID: 5}}, intPtr(10), 10},
		{"update_greater_than_current", []Update{{UpdateID: 15}}, intPtr(10), 16},
		{"unordered_updates", []Update{{UpdateID: 20}, {UpdateID: 10}, {UpdateID: 15}}, nil, 21},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateNextOffset(tt.updates, tt.current)
			if got != tt.want {
				t.Errorf("calculateNextOffset(%v, %v) = %d, want %d", tt.updates, tt.current, got, tt.want)
			}
		})
	}
}

func intPtr(n int64) *int64 {
	return &n
}

// --- AC-12, AC-43: PollLoop stops on context cancel ---
func TestPollLoop_ContextCancel(t *testing.T) {
	// AC-16: Use channel-based sync instead of time.Sleep
	pollCalled := make(chan struct{}, 1)
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		select {
		case pollCalled <- struct{}{}:
		default:
		}
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":1}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		<-pollCalled // Wait for at least one poll call
		cancel()
	}()

	err := c.PollLoop(ctx, &GetUpdatesParams{PollInterval: 10 * time.Millisecond}, func(ctx context.Context, u Update) error {
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

// --- AC-44: PollLoop stops when handler returns error ---
func TestPollLoop_HandlerError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"updates":[{"update_id":1,"text":"hi"}],"next_offset":2}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	handlerErr := errors.New("handler failed")

	err := c.PollLoop(context.Background(), &GetUpdatesParams{PollInterval: time.Millisecond}, func(ctx context.Context, u Update) error {
		return handlerErr
	})
	if !errors.Is(err, handlerErr) {
		t.Errorf("expected handler error, got %v", err)
	}
}

// --- AC-42: PollLoop updates offset between iterations ---
func TestPollLoop_OffsetUpdate(t *testing.T) {
	// AC-16: Use channel-based sync instead of time.Sleep
	callCount := 0
	secondCallDone := make(chan struct{}, 1)
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			return newTestResponse(200, `{"ok":true,"updates":[{"update_id":5}],"next_offset":6}`), nil
		}
		query := req.URL.Query()
		offset := query.Get("offset")
		if offset != "6" {
			t.Errorf("expected offset=6, got %s", offset)
		}
		select {
		case secondCallDone <- struct{}{}:
		default:
		}
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":6}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		<-secondCallDone
		cancel()
	}()

	_ = c.PollLoop(ctx, &GetUpdatesParams{PollInterval: 10 * time.Millisecond}, func(ctx context.Context, u Update) error {
		return nil
	})
	if callCount < 2 {
		t.Errorf("expected at least 2 calls, got %d", callCount)
	}
}

// --- AC-41: PollLoop with nil params ---
func TestPollLoop_NilParams(t *testing.T) {
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":0}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	err := c.PollLoop(ctx, nil, func(ctx context.Context, u Update) error {
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

// --- AC-42: PollLoop calls handler for each update sequentially ---
func TestPollLoop_CallsHandlerSequentially(t *testing.T) {
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			return newTestResponse(200, `{"ok":true,"updates":[{"update_id":1,"text":"a"},{"update_id":2,"text":"b"},{"update_id":3,"text":"c"}],"next_offset":4}`), nil
		}
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":4}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	var mu sync.Mutex
	var received []string
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	_ = c.PollLoop(ctx, &GetUpdatesParams{PollInterval: 10 * time.Millisecond}, func(ctx context.Context, u Update) error {
		mu.Lock()
		received = append(received, u.Text)
		mu.Unlock()
		return nil
	})

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 3 {
		t.Fatalf("expected 3 handler calls, got %d", len(received))
	}
	if received[0] != "a" || received[1] != "b" || received[2] != "c" {
		t.Errorf("expected [a b c], got %v", received)
	}
}

// --- Edge case: PollLoop GetUpdates error stops the loop ---
func TestPollLoop_GetUpdatesError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(500, `{"ok":false,"description":"server error"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.PollLoop(context.Background(), &GetUpdatesParams{PollInterval: time.Millisecond}, func(ctx context.Context, u Update) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected error from GetUpdates")
	}
}

// --- AC-40: GetUpdates with ok=false ---
func TestGetUpdates_OKFalse(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"updates":[]}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, _, err := c.GetUpdates(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
}

// --- AC-14: GetUpdates with cancelled context ---
func TestGetUpdates_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, _, err := c.GetUpdates(ctx, nil)
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

// --- AC-12: PollLoop runs in a goroutine and stops correctly ---
func TestPollLoop_GoroutineSafety(t *testing.T) {
	// AC-16: Use channel-based sync instead of time.Sleep
	pollStarted := make(chan struct{}, 1)
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		select {
		case pollStarted <- struct{}{}:
		default:
		}
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":0}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- c.PollLoop(ctx, &GetUpdatesParams{PollInterval: 10 * time.Millisecond}, func(ctx context.Context, u Update) error {
			return nil
		})
	}()

	<-pollStarted
	cancel()

	err := <-errCh
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

// --- AC-6: PollLoop continues on transient error when OnError returns true ---
func TestPollLoop_OnError_ContinuesOnTrue(t *testing.T) {
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			// First call: error response
			return newTestResponse(500, `{"ok":false,"description":"server error"}`), nil
		}
		// Second call: success with update
		return newTestResponse(200, `{"ok":true,"updates":[{"update_id":1,"text":"hello"}],"next_offset":2}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	var received []string
	handlerCalled := make(chan struct{}, 1)
	err := make(chan error, 1)
	go func() {
		err <- c.PollLoop(ctx, &GetUpdatesParams{
			PollInterval: time.Millisecond,
			OnError: func(e error) bool {
				return true // continue on all errors
			},
		}, func(ctx context.Context, u Update) error {
			received = append(received, u.Text)
			handlerCalled <- struct{}{}
			return nil
		})
	}()

	// Wait for handler to be called (meaning recovery succeeded)
	select {
	case <-handlerCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handler to be called after error recovery")
	}
	cancel()
	<-err
	if len(received) == 0 {
		t.Fatal("expected at least one update after error recovery")
	}
	if received[0] != "hello" {
		t.Errorf("expected text 'hello', got %s", received[0])
	}
}

// --- AC-6: PollLoop stops when OnError returns false ---
func TestPollLoop_OnError_StopsOnFalse(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(500, `{"ok":false,"description":"server error"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	loopErr := c.PollLoop(context.Background(), &GetUpdatesParams{
		PollInterval: time.Millisecond,
		OnError: func(e error) bool {
			return false
		},
	}, func(ctx context.Context, u Update) error {
		return nil
	})
	if loopErr == nil {
		t.Fatal("expected error when OnError returns false")
	}
}

// --- AC-17: PollLoop with nil handler returns ErrValidation ---
func TestPollLoop_NilHandler(t *testing.T) {
	c := NewClient("tok")
	err := c.PollLoop(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("expected error for nil handler")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
	if !strings.Contains(err.Error(), "handler is nil") {
		t.Errorf("expected 'handler is nil' in error, got %v", err)
	}
}

// --- AC-6: PollLoop copies Limit to avoid shared pointer data race ---
func TestPollLoop_LimitCopied(t *testing.T) {
	// This test verifies that PollLoop copies *params.Limit at startup
	// so that later mutations to the original variable don't cause races.
	// We use a channel to ensure PollLoop has started (and copied the value)
	// before we mutate the original.
	pollStarted := make(chan struct{}, 1)
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		select {
		case pollStarted <- struct{}{}:
		default:
		}
		if callCount >= 2 {
			return newTestResponse(200, `{"ok":true,"updates":[{"update_id":1}],"next_offset":2}`), nil
		}
		return newTestResponse(200, `{"ok":true,"updates":[],"next_offset":0}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	ctx, cancel := context.WithCancel(context.Background())

	limit := 10
	params := &GetUpdatesParams{
		Limit:        &limit,
		PollInterval: time.Millisecond,
	}

	handlerCalled := make(chan struct{}, 1)
	go func() {
		_ = c.PollLoop(ctx, params, func(ctx context.Context, u Update) error {
			handlerCalled <- struct{}{}
			return nil
		})
	}()

	// Wait for PollLoop to start and copy the value before mutating
	<-pollStarted

	// Mutate the original limit value -- PollLoop should not be affected
	// because it copied the value at startup.
	limit = 999

	select {
	case <-handlerCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handler")
	}
	cancel()
}

// --- AC-6: PollLoop backward compatibility -- nil OnError stops on error ---
func TestPollLoop_OnError_NilStopsOnError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(500, `{"ok":false,"description":"server error"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	loopErr := c.PollLoop(context.Background(), &GetUpdatesParams{
		PollInterval: time.Millisecond,
	}, func(ctx context.Context, u Update) error {
		return nil
	})
	if loopErr == nil {
		t.Fatal("expected error when OnError is nil")
	}
}
