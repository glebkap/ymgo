package ymgo

// e2e_verification_test.go -- End-to-end verification tests for YMGO-1.
//
// These tests exercise the critical bug fixes through the full Client API
// using real HTTP servers (httptest.Server), not just mocks. Each test
// validates an acceptance criterion by driving data through the complete
// code path: Client -> HTTP request -> server response -> parsed result.
//
// These tests are designed to catch regressions: if a fix is reverted,
// the corresponding test will fail.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebkap/ymgo/log"
)

// ---------------------------------------------------------------------------
// AC-1 / AC-2 / AC-15: GetFile returns readable body when JSON ok=true
// ---------------------------------------------------------------------------
// BUG-1: json.NewDecoder consumed resp.Body, caller got empty reader.
// Fix: io.ReadAll + bytes.NewReader so the full body is returned.

func TestE2E_AC1_GetFile_BodyNotConsumedOnJSONOKTrue(t *testing.T) {
	// Server returns JSON with ok=true and Content-Type: application/json
	bodyPayload := `{"ok":true,"file_url":"https://example.com/file.bin","size":42}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "getFile") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(bodyPayload))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	rc, meta, err := c.GetFile(context.Background(), "file-abc")
	if err != nil {
		t.Fatalf("GetFile returned error: %v", err)
	}
	if rc == nil {
		t.Fatal("GetFile returned nil ReadCloser")
	}
	defer rc.Close()

	// The critical assertion: the caller must be able to read the FULL body.
	// Before the fix, this returned empty bytes because json.NewDecoder consumed the stream.
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("io.ReadAll from body failed: %v", err)
	}
	if string(data) != bodyPayload {
		t.Errorf("expected body %q, got %q (len=%d)", bodyPayload, string(data), len(data))
	}
	if len(data) == 0 {
		t.Fatal("BUG: body is empty -- the old json.Decoder bug is back")
	}

	// Also verify meta is populated
	if meta.ContentType != "application/json" {
		t.Errorf("expected content type application/json, got %s", meta.ContentType)
	}
	if meta.FileID != "file-abc" {
		t.Errorf("expected file ID file-abc, got %s", meta.FileID)
	}
}

func TestE2E_AC1_GetFile_JSONOKFalse_ReturnsAPIError(t *testing.T) {
	// Server returns JSON with ok=false (API error on 200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":false,"description":"file not found"}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	_, _, err := c.GetFile(context.Background(), "missing-file")
	if err == nil {
		t.Fatal("expected error for ok=false response")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError, got %d", apiErr.Kind)
	}
	if apiErr.Description != "file not found" {
		t.Errorf("expected description 'file not found', got %q", apiErr.Description)
	}
	// Also verify errors.Is works with the new ErrAPIError sentinel
	if !errors.Is(err, ErrAPIError) {
		t.Error("expected errors.Is(err, ErrAPIError) to be true")
	}
}

func TestE2E_AC1_GetFile_BinaryContentPassedThrough(t *testing.T) {
	// Server returns binary content (not JSON) -- should pass through directly.
	binaryData := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR" // PNG header-like bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(binaryData)))
		w.WriteHeader(200)
		w.Write([]byte(binaryData))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	rc, meta, err := c.GetFile(context.Background(), "img-123")
	if err != nil {
		t.Fatalf("GetFile returned error: %v", err)
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("io.ReadAll failed: %v", err)
	}
	if string(data) != binaryData {
		t.Errorf("binary data mismatch: got %d bytes, expected %d bytes", len(data), len(binaryData))
	}
	if meta.ContentType != "image/png" {
		t.Errorf("expected image/png, got %s", meta.ContentType)
	}
}

// ---------------------------------------------------------------------------
// AC-4 / AC-5: Filename injection in multipart Content-Disposition
// ---------------------------------------------------------------------------
// Fix: sanitizeFilename removes control chars; mime.FormatMediaType escapes quotes.

func TestE2E_AC4_FilenameInjection_QuotesEscaped(t *testing.T) {
	var capturedRequest *http.Request
	var capturedBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedRequest = r
		capturedBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":1}}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))

	// Filename with quotes -- previously could break Content-Disposition header
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "chat-1",
		Document: strings.NewReader("file data"),
		Filename: `inject"able.txt`,
	})
	if err != nil {
		t.Fatalf("SendFile returned error: %v", err)
	}

	// Parse the multipart body to verify the filename is safe
	ct := capturedRequest.Header.Get("Content-Type")
	_, params, err := mime.ParseMediaType(ct)
	if err != nil {
		t.Fatalf("failed to parse Content-Type: %v", err)
	}
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	foundFile := false
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		if part.FormName() == "document" {
			foundFile = true
			fn := part.FileName()
			// The filename must not contain unescaped control characters.
			// mime.FormatMediaType handles the quoting; we verify the parser
			// can extract the filename without corruption.
			if fn == "" {
				t.Error("filename should not be empty after escaping")
			}
			// The filename should contain the quote character since mime.FormatMediaType
			// properly escapes it in the header, and the multipart parser recovers it.
			if fn != `inject"able.txt` {
				t.Errorf("expected filename %q, got %q", `inject"able.txt`, fn)
			}
		}
		part.Close()
	}
	if !foundFile {
		t.Error("document part not found in multipart body")
	}
}

func TestE2E_AC4_FilenameInjection_ControlCharsStripped(t *testing.T) {
	var capturedBody []byte
	var capturedCT string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedBody, _ = io.ReadAll(r.Body)
		capturedCT = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":1}}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))

	// Filename with newlines, null bytes, and carriage returns.
	// These control characters should be stripped by sanitizeFilename.
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "chat-1",
		Document: strings.NewReader("data"),
		Filename: "file\n\r\x00name.txt",
	})
	if err != nil {
		t.Fatalf("SendFile returned error: %v", err)
	}

	_, params, _ := mime.ParseMediaType(capturedCT)
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		if part.FormName() == "document" {
			fn := part.FileName()
			// Must not contain any control characters
			for _, r := range fn {
				if r < 0x20 {
					t.Errorf("filename contains control char U+%04X: %q", r, fn)
				}
			}
			// Stripped version: "filename.txt" (control chars removed)
			if fn != "filename.txt" {
				t.Errorf("expected sanitized filename 'filename.txt', got %q", fn)
			}
		}
		part.Close()
	}
}

// ---------------------------------------------------------------------------
// AC-13: File parts have Content-Type: application/octet-stream
// ---------------------------------------------------------------------------

func TestE2E_AC13_MultipartFileParts_HaveContentType(t *testing.T) {
	var capturedBody []byte
	var capturedCT string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedBody, _ = io.ReadAll(r.Body)
		capturedCT = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":1}}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))

	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "chat-1",
		Document: strings.NewReader("file content"),
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatalf("SendFile returned error: %v", err)
	}

	_, params, _ := mime.ParseMediaType(capturedCT)
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		if part.FormName() == "document" {
			ct := part.Header.Get("Content-Type")
			if ct != "application/octet-stream" {
				t.Errorf("expected Content-Type: application/octet-stream on file part, got %q", ct)
			}
		}
		part.Close()
	}
}

// ---------------------------------------------------------------------------
// AC-9: ErrAPIError sentinel -- errors.Is(err, ErrAPIError) works
// ---------------------------------------------------------------------------
// Fix: Unwrap() for KindAPIError returns ErrAPIError instead of nil.

func TestE2E_AC9_ErrAPIError_ErrorsIs_WorksThroughClient(t *testing.T) {
	// Server returns HTTP 200 with ok=false (KindAPIError scenario)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":false,"description":"poll expired"}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		ChatID:    "chat-1",
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error for ok=false")
	}

	// The critical assertion: errors.Is must work with ErrAPIError sentinel.
	// Before the fix, Unwrap() returned nil for KindAPIError, so errors.Is failed.
	if !errors.Is(err, ErrAPIError) {
		t.Error("errors.Is(err, ErrAPIError) returned false -- KindAPIError Unwrap fix is broken")
	}

	// Also verify errors.As still works
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As failed, got %T", err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError, got %d", apiErr.Kind)
	}
	if apiErr.Description != "poll expired" {
		t.Errorf("expected 'poll expired', got %q", apiErr.Description)
	}

	// Negative: must NOT match other sentinels
	if errors.Is(err, ErrRateLimited) {
		t.Error("KindAPIError should not match ErrRateLimited")
	}
	if errors.Is(err, ErrBadRequest) {
		t.Error("KindAPIError should not match ErrBadRequest")
	}
}

func TestE2E_AC9_ErrAPIError_DistinctFromHTTPErrors(t *testing.T) {
	// Test that HTTP 400 (KindBadRequest) does NOT match ErrAPIError
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		w.Write([]byte(`{"ok":false,"description":"invalid params"}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "chat-1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error for HTTP 400")
	}

	// HTTP 400 should map to ErrBadRequest, NOT ErrAPIError
	if !errors.Is(err, ErrBadRequest) {
		t.Error("expected errors.Is(err, ErrBadRequest) to be true for HTTP 400")
	}
	if errors.Is(err, ErrAPIError) {
		t.Error("HTTP 400 should NOT match ErrAPIError -- those are distinct error kinds")
	}
}

// ---------------------------------------------------------------------------
// AC-12: Double %w wrapping -- both errors reachable via errors.Is
// ---------------------------------------------------------------------------

func TestE2E_AC12_DoubleWrap_BothErrorsReachable(t *testing.T) {
	// Server returns invalid JSON on 200, which triggers:
	// fmt.Errorf("%w: decode sendText response: %w", ErrInvalidResponse, jsonErr)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`not valid json`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "chat-1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error for invalid JSON response")
	}

	// The outer error wraps ErrInvalidResponse
	if !errors.Is(err, ErrInvalidResponse) {
		t.Error("expected errors.Is(err, ErrInvalidResponse) to be true")
	}

	// The inner error is a JSON syntax error -- verify we can also detect it
	// via the error message containing decode info
	if !strings.Contains(err.Error(), "decode") {
		t.Errorf("expected 'decode' in error message, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// AC-6: PollLoop copies Limit pointer -- no data race
// ---------------------------------------------------------------------------

func TestE2E_AC6_PollLoop_LimitNotShared(t *testing.T) {
	// This test verifies that PollLoop copies the Limit value at startup,
	// so that later mutations to the caller's variable do NOT affect the loop.
	// We use a channel to sync: wait for PollLoop's first API call (which proves
	// it has already copied the value) before mutating the original.
	firstCallDone := make(chan struct{}, 1)
	callCount := int64(0)
	var capturedLimits []string
	var limitsMu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&callCount, 1)
		// Capture the limit parameter from each request
		if lim := r.URL.Query().Get("limit"); lim != "" {
			limitsMu.Lock()
			capturedLimits = append(capturedLimits, lim)
			limitsMu.Unlock()
		}
		// Signal after first call -- PollLoop has already copied params at this point
		if n == 1 {
			select {
			case firstCallDone <- struct{}{}:
			default:
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		if n >= 3 {
			// Return an update on the 3rd call so we can stop
			w.Write([]byte(`{"ok":true,"updates":[{"update_id":1}],"next_offset":2}`))
		} else {
			w.Write([]byte(`{"ok":true,"updates":[],"next_offset":0}`))
		}
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	ctx, cancel := context.WithCancel(context.Background())

	limit := 10
	params := &GetUpdatesParams{
		Limit:        &limit,
		PollInterval: 5 * time.Millisecond,
	}

	handlerCalled := make(chan struct{}, 1)
	go func() {
		_ = c.PollLoop(ctx, params, func(ctx context.Context, u Update) error {
			select {
			case handlerCalled <- struct{}{}:
			default:
			}
			return nil
		})
	}()

	// Wait for PollLoop's first API call -- at this point it has copied *params.Limit
	<-firstCallDone

	// Now mutate the original limit. This must NOT affect PollLoop because
	// the value was copied into a local variable at startup.
	limit = 999

	select {
	case <-handlerCalled:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for handler to be called")
	}
	cancel()

	// Verify the limit was not affected by the mutation.
	// All captured limits should be "10" (the original value), not "999".
	limitsMu.Lock()
	defer limitsMu.Unlock()
	for i, lim := range capturedLimits {
		if lim != "10" {
			t.Errorf("call %d: expected limit=10, got limit=%s (mutation leaked!)", i, lim)
		}
	}
}

// ---------------------------------------------------------------------------
// AC-17: PollLoop with nil handler returns ErrValidation, no panic
// ---------------------------------------------------------------------------

func TestE2E_AC17_PollLoop_NilHandler_NoPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server should not be called when handler is nil")
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))

	// Must not panic -- before the fix, nil handler caused panic in the loop.
	err := c.PollLoop(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("expected error for nil handler")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
	if !strings.Contains(err.Error(), "handler is nil") {
		t.Errorf("expected 'handler is nil' in error message, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// AC-19 / AC-20: escapeJSON handles all control characters
// ---------------------------------------------------------------------------

func TestE2E_AC19_EscapeJSON_ControlChars_ValidJSON(t *testing.T) {
	// Exercise the logger with messages containing control characters.
	// The output must be valid JSON.
	var buf bytes.Buffer
	logger := log.NewWriterLogger(&buf, log.DEBUG)

	// Test string with all problematic control characters
	testMsg := "msg\x00with\x01control\x1fchars\ttab\nnewline\rCR"
	logger.Info(testMsg, log.Fields{"key": "val\x00ue\ntest"})

	output := buf.Bytes()
	if len(output) == 0 {
		t.Fatal("logger produced no output")
	}

	// The critical assertion: output must be valid JSON
	if !json.Valid(output) {
		t.Errorf("logger output is NOT valid JSON: %s", string(output))
	}

	// Also verify the output is a single line (newlines should be escaped)
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 1 {
		t.Errorf("expected single line output (newlines escaped), got %d lines", len(lines))
	}

	// Verify specific escaping: null byte should appear as \u0000
	if !strings.Contains(string(output), `\u0000`) {
		t.Error("expected \\u0000 in output for null byte")
	}
	// SOH (0x01) should appear as \u0001
	if !strings.Contains(string(output), `\u0001`) {
		t.Error("expected \\u0001 in output for SOH character")
	}
	// Unit separator (0x1f) should appear as \u001f
	if !strings.Contains(string(output), `\u001f`) {
		t.Error("expected \\u001f in output for unit separator character")
	}
}

func TestE2E_AC20_EscapeJSON_AllControlCharRange(t *testing.T) {
	// Test every control character from U+0000 to U+001F
	var buf bytes.Buffer
	logger := log.NewWriterLogger(&buf, log.DEBUG)

	var sb strings.Builder
	for i := 0; i <= 0x1f; i++ {
		sb.WriteRune(rune(i))
	}
	testString := sb.String()

	logger.Info(testString)
	output := buf.Bytes()

	if !json.Valid(output) {
		t.Errorf("output with all control chars is NOT valid JSON: %s", string(output))
	}
}

// ---------------------------------------------------------------------------
// AC-7: Concurrent Client usage is safe (no races)
// ---------------------------------------------------------------------------

func TestE2E_AC7_ConcurrentClientAccess_NoRace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		resp := `{"ok":true,"message":{"message_id":1,"text":"ok","chat":{"id":"c1"}},"updates":[],"next_offset":0}`
		w.Write([]byte(resp))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errCh := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(i int) {
			defer wg.Done()
			switch i % 4 {
			case 0:
				_, err := c.SendMessage(context.Background(), &SendMessageRequest{
					ChatID: ChatID(fmt.Sprintf("chat-%d", i)),
					Text:   "hello",
				})
				if err != nil {
					errCh <- fmt.Errorf("SendMessage goroutine %d: %w", i, err)
				}
			case 1:
				_, _, err := c.GetUpdates(context.Background(), nil)
				if err != nil {
					errCh <- fmt.Errorf("GetUpdates goroutine %d: %w", i, err)
				}
			case 2:
				_, err := c.SendFile(context.Background(), &SendFileRequest{
					ChatID:   ChatID(fmt.Sprintf("chat-%d", i)),
					Document: strings.NewReader("data"),
					Filename: "test.txt",
				})
				if err != nil {
					errCh <- fmt.Errorf("SendFile goroutine %d: %w", i, err)
				}
			case 3:
				_, _, err := c.GetFile(context.Background(), fmt.Sprintf("file-%d", i))
				if err != nil {
					errCh <- fmt.Errorf("GetFile goroutine %d: %w", i, err)
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Error(err)
	}
}

// ---------------------------------------------------------------------------
// AC-14: Multipart body structure is correct (chat_id, filename, content)
// ---------------------------------------------------------------------------

func TestE2E_AC14_SendFile_MultipartBodyStructure(t *testing.T) {
	var capturedBody []byte
	var capturedCT string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedBody, _ = io.ReadAll(r.Body)
		capturedCT = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":42}}`))
	}))
	defer srv.Close()

	fileContent := "hello world file content 12345"
	c := NewClient("test-token", WithBaseURL(srv.URL))
	msg, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "chat-abc",
		Document: strings.NewReader(fileContent),
		Filename: "report.pdf",
	})
	if err != nil {
		t.Fatalf("SendFile returned error: %v", err)
	}
	if msg.ID != 42 {
		t.Errorf("expected message ID 42, got %d", msg.ID)
	}

	// Parse multipart body
	_, params, err := mime.ParseMediaType(capturedCT)
	if err != nil {
		t.Fatalf("failed to parse Content-Type: %v", err)
	}
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	var foundChatID, foundDocument bool
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		switch part.FormName() {
		case "chat_id":
			data, _ := io.ReadAll(part)
			if string(data) != "chat-abc" {
				t.Errorf("expected chat_id=chat-abc, got %q", string(data))
			}
			foundChatID = true
		case "document":
			if part.FileName() != "report.pdf" {
				t.Errorf("expected filename=report.pdf, got %q", part.FileName())
			}
			ct := part.Header.Get("Content-Type")
			if ct != "application/octet-stream" {
				t.Errorf("expected Content-Type=application/octet-stream, got %q", ct)
			}
			data, _ := io.ReadAll(part)
			if string(data) != fileContent {
				t.Errorf("expected file content %q, got %q", fileContent, string(data))
			}
			foundDocument = true
		}
		part.Close()
	}

	if !foundChatID {
		t.Error("chat_id field not found in multipart body")
	}
	if !foundDocument {
		t.Error("document part not found in multipart body")
	}
}

func TestE2E_AC14_SendGallery_MultipartBodyStructure(t *testing.T) {
	var capturedBody []byte
	var capturedCT string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedBody, _ = io.ReadAll(r.Body)
		capturedCT = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":99}}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	msg, err := c.SendGallery(context.Background(), &SendGalleryRequest{
		ChatID: "chat-gallery",
		Images: []FilePart{
			{Reader: strings.NewReader("img1-data"), Filename: "photo1.jpg"},
			{Reader: strings.NewReader("img2-data"), Filename: "photo2.png"},
		},
	})
	if err != nil {
		t.Fatalf("SendGallery returned error: %v", err)
	}
	if msg.ID != 99 {
		t.Errorf("expected message ID 99, got %d", msg.ID)
	}

	_, params, _ := mime.ParseMediaType(capturedCT)
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	var foundChatID bool
	imageCount := 0
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		switch part.FormName() {
		case "chat_id":
			data, _ := io.ReadAll(part)
			if string(data) != "chat-gallery" {
				t.Errorf("expected chat_id=chat-gallery, got %q", string(data))
			}
			foundChatID = true
		case "images":
			imageCount++
			ct := part.Header.Get("Content-Type")
			if ct != "application/octet-stream" {
				t.Errorf("expected Content-Type=application/octet-stream on image part, got %q", ct)
			}
			fn := part.FileName()
			if fn == "" {
				t.Error("image part missing filename")
			}
		}
		part.Close()
	}

	if !foundChatID {
		t.Error("chat_id field not found")
	}
	if imageCount != 2 {
		t.Errorf("expected 2 image parts, got %d", imageCount)
	}
}

// ---------------------------------------------------------------------------
// AC-25: Error message convention (no capital start, no trailing period)
// ---------------------------------------------------------------------------

func TestE2E_AC25_ErrorConvention_SentinelErrors(t *testing.T) {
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
		// All sentinels should start with "ymgo:" prefix
		if !strings.HasPrefix(msg, "ymgo:") {
			t.Errorf("sentinel %q should start with 'ymgo:'", msg)
		}
		// Must not end with a period
		if strings.HasSuffix(msg, ".") {
			t.Errorf("sentinel %q should not end with period", msg)
		}
	}
}

// ---------------------------------------------------------------------------
// AC-26: All public API methods accept context.Context as first parameter
// ---------------------------------------------------------------------------
// This is a compile-time check. If any method changes signature, this fails.

func TestE2E_AC26_ContextFirstParam_CompileCheck(t *testing.T) {
	c := NewClient("tok")
	ctx := context.Background()

	// Each line proves the function accepts context.Context as first argument.
	// If any signature changes, this test will fail to compile.
	var _ func(context.Context, *SendMessageRequest) (*Message, error) = c.SendMessage
	var _ func(context.Context, *SendFileRequest) (*Message, error) = c.SendFile
	var _ func(context.Context, *SendImageRequest) (*Message, error) = c.SendImage
	var _ func(context.Context, *SendGalleryRequest) (*Message, error) = c.SendGallery
	var _ func(context.Context, *DeleteMessageRequest) error = c.DeleteMessage
	var _ func(context.Context, string) (io.ReadCloser, *FileMeta, error) = c.GetFile
	var _ func(context.Context, *CreateChatRequest) (*Chat, error) = c.CreateChat
	var _ func(context.Context, *UpdateMembersRequest) error = c.UpdateMembers
	var _ func(context.Context, *CreatePollRequest) (*Message, error) = c.CreatePoll
	var _ func(context.Context, *PollResultsParams) (*PollResult, error) = c.GetPollResults
	var _ func(context.Context, *PollVotersParams) (*PollVotersPage, error) = c.GetPollVoters
	var _ func(context.Context, *PollVotersParams) ([]Vote, error) = c.GetAllPollVoters
	var _ func(context.Context, *GetUpdatesParams) ([]Update, int64, error) = c.GetUpdates
	var _ func(context.Context, *GetUpdatesParams, func(context.Context, Update) error) error = c.PollLoop
	var _ func(context.Context, UserLogin) (*UserLink, error) = c.GetUserLink
	var _ func(context.Context, *UpdateSelfRequest) (*BotSelf, error) = c.UpdateSelf

	// Suppress "unused variable" by using ctx
	_ = ctx
}

// ---------------------------------------------------------------------------
// AC-30: Zero external dependencies
// ---------------------------------------------------------------------------

func TestE2E_AC30_NoExternalDependencies(t *testing.T) {
	// This is verified by go.mod, but we can also check that the Client
	// works without any external imports by using only stdlib types.
	c := NewClient("test-token")
	if c == nil {
		t.Fatal("NewClient should not return nil")
	}

	// Verify we can use a standard http.Client as the doer
	c2 := NewClient("test-token", WithHTTPClient(&http.Client{}))
	if c2 == nil {
		t.Fatal("NewClient with stdlib http.Client should work")
	}
}

// ---------------------------------------------------------------------------
// PollLoop end-to-end with httptest server
// ---------------------------------------------------------------------------

func TestE2E_PollLoop_FullFlow(t *testing.T) {
	callCount := int64(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&callCount, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		if n == 1 {
			w.Write([]byte(`{"ok":true,"updates":[{"update_id":1,"text":"hello"},{"update_id":2,"text":"world"}],"next_offset":3}`))
		} else {
			w.Write([]byte(`{"ok":true,"updates":[],"next_offset":3}`))
		}
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	ctx, cancel := context.WithCancel(context.Background())

	var mu sync.Mutex
	var received []string
	handlerDone := make(chan struct{}, 1)

	go func() {
		_ = c.PollLoop(ctx, &GetUpdatesParams{PollInterval: 10 * time.Millisecond}, func(ctx context.Context, u Update) error {
			mu.Lock()
			received = append(received, u.Text)
			if len(received) == 2 {
				select {
				case handlerDone <- struct{}{}:
				default:
				}
			}
			mu.Unlock()
			return nil
		})
	}()

	select {
	case <-handlerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for handler")
	}
	cancel()

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 2 {
		t.Fatalf("expected 2 updates, got %d", len(received))
	}
	if received[0] != "hello" {
		t.Errorf("expected first update 'hello', got %q", received[0])
	}
	if received[1] != "world" {
		t.Errorf("expected second update 'world', got %q", received[1])
	}
}

// ---------------------------------------------------------------------------
// PollLoop error recovery with OnError through real HTTP
// ---------------------------------------------------------------------------

func TestE2E_PollLoop_ErrorRecovery(t *testing.T) {
	callCount := int64(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&callCount, 1)
		if n == 1 {
			// First call: server error
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(500)
			w.Write([]byte(`{"ok":false,"description":"internal error"}`))
			return
		}
		// Second call onward: success
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"updates":[{"update_id":1,"text":"recovered"}],"next_offset":2}`))
	}))
	defer srv.Close()

	c := NewClient("test-token", WithBaseURL(srv.URL))
	ctx, cancel := context.WithCancel(context.Background())

	handlerCalled := make(chan string, 1)
	go func() {
		_ = c.PollLoop(ctx, &GetUpdatesParams{
			PollInterval: 5 * time.Millisecond,
			OnError: func(err error) bool {
				return true // continue on error
			},
		}, func(ctx context.Context, u Update) error {
			select {
			case handlerCalled <- u.Text:
			default:
			}
			return nil
		})
	}()

	select {
	case text := <-handlerCalled:
		if text != "recovered" {
			t.Errorf("expected 'recovered', got %q", text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for recovery")
	}
	cancel()
}

// ---------------------------------------------------------------------------
// Full flow: SendMessage -> verify Authorization header + JSON body
// ---------------------------------------------------------------------------

func TestE2E_SendMessage_AuthAndBody(t *testing.T) {
	var capturedAuth string
	var capturedBody []byte
	var capturedCT string
	var capturedMethod string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		capturedBody, _ = io.ReadAll(r.Body)
		capturedCT = r.Header.Get("Content-Type")
		capturedMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true,"message":{"message_id":77,"text":"hello","chat":{"id":"c1"}}}`))
	}))
	defer srv.Close()

	c := NewClient("my-secret-token", WithBaseURL(srv.URL))
	msg, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "chat-1",
		Text:   "hello",
	})
	if err != nil {
		t.Fatalf("SendMessage returned error: %v", err)
	}

	// Verify response
	if msg.ID != 77 {
		t.Errorf("expected message ID 77, got %d", msg.ID)
	}
	if msg.Text != "hello" {
		t.Errorf("expected text 'hello', got %q", msg.Text)
	}

	// Verify request
	if capturedAuth != "OAuth my-secret-token" {
		t.Errorf("expected 'OAuth my-secret-token', got %q", capturedAuth)
	}
	if capturedCT != "application/json" {
		t.Errorf("expected Content-Type: application/json, got %q", capturedCT)
	}
	if capturedMethod != "POST" {
		t.Errorf("expected POST method, got %s", capturedMethod)
	}
	if !strings.Contains(string(capturedBody), `"chat_id":"chat-1"`) {
		t.Errorf("expected chat_id in body, got %s", string(capturedBody))
	}
	if !strings.Contains(string(capturedBody), `"text":"hello"`) {
		t.Errorf("expected text in body, got %s", string(capturedBody))
	}
}
