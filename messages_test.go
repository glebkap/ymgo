package ymgo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// --- AC-16: SendMessage success path ---
func TestSendMessage_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":42,"text":"hello","chat":{"id":"c1"}}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "chat1",
		Text:   "hello",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 42 {
		t.Errorf("expected message ID 42, got %d", msg.ID)
	}
	if msg.Text != "hello" {
		t.Errorf("expected text hello, got %s", msg.Text)
	}
}

// --- AC-16: SendMessage with Login recipient ---
func TestSendMessage_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":43,"text":"hi"}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendMessage(context.Background(), &SendMessageRequest{
		Login: "user1",
		Text:  "hi",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 43 {
		t.Errorf("expected message ID 43, got %d", msg.ID)
	}
}

// --- AC-17: SendMessage with optional fields ---
func TestSendMessage_WithOptionalFields(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"message":{"message_id":44}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID:           "c1",
		Text:             "hello",
		MarkImportant:    true,
		ReplyToMessageID: "msg-123",
		InlineKeyboard:   [][]InlineKeyboardButton{{{Text: "Click", CallbackID: "cb1"}}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 44 {
		t.Errorf("expected message ID 44, got %d", msg.ID)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"mark_important":true`) {
		t.Errorf("expected mark_important in body, got %s", body)
	}
	if !strings.Contains(body, `"reply_to_message_id":"msg-123"`) {
		t.Errorf("expected reply_to_message_id in body, got %s", body)
	}
	if !strings.Contains(body, `"inline_keyboard"`) {
		t.Errorf("expected inline_keyboard in body, got %s", body)
	}
}

// --- AC-26: Nil request returns ErrValidation ---
func TestSendMessage_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendMessage(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-27: Empty text validation ---
func TestSendMessage_EmptyText(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{ChatID: "c1"})
	if err == nil {
		t.Fatal("expected error for empty text")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-26: Both recipients ---
func TestSendMessage_BothRecipients(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "c1",
		Login:  "user1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error when both recipients set")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
	if !strings.Contains(err.Error(), "only one") {
		t.Errorf("expected 'only one' in error, got %v", err)
	}
}

// --- AC-26: No recipient ---
func TestSendMessage_NoRecipient(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{Text: "hello"})
	if err == nil {
		t.Fatal("expected error when no recipient")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
	if !strings.Contains(err.Error(), "either") {
		t.Errorf("expected 'either' in error, got %v", err)
	}
}

// --- AC-16: API error ---
func TestSendMessage_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"bad request"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "c1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T", err)
	}
}

// --- Edge case: Invalid JSON response ---
func TestSendMessage_InvalidJSON(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `not json`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "c1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("expected ErrInvalidResponse, got %v", err)
	}
}

// --- Edge case: OK=false in 200 response ---
func TestSendMessage_OKFalse(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID: "c1",
		Text:   "hello",
	})
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
}

// --- AC-14: Context cancel propagation ---
func TestSendMessage_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendMessage(ctx, &SendMessageRequest{ChatID: "c1", Text: "hi"})
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

// --- AC-18: SendFile success ---
func TestSendFile_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":10}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Document: strings.NewReader("file content"),
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 10 {
		t.Errorf("expected message ID 10, got %d", msg.ID)
	}
}

// --- AC-18: SendFile with Login ---
func TestSendFile_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message_id":15}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendFile(context.Background(), &SendFileRequest{
		Login:    "user1",
		Document: strings.NewReader("data"),
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 15 {
		t.Errorf("expected message ID 15, got %d", msg.ID)
	}
}

// --- AC-18: SendFile nil request ---
func TestSendFile_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendFile(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-27: SendFile nil document ---
func TestSendFile_NilDocument(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Filename: "test.txt",
	})
	if err == nil {
		t.Fatal("expected error for nil document")
	}
	if !strings.Contains(err.Error(), "document is required") {
		t.Errorf("expected 'document is required', got %v", err)
	}
}

// --- AC-27: SendFile empty filename ---
func TestSendFile_EmptyFilename(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Document: strings.NewReader("data"),
	})
	if err == nil {
		t.Fatal("expected error for empty filename")
	}
	if !strings.Contains(err.Error(), "filename is required") {
		t.Errorf("expected 'filename is required', got %v", err)
	}
}

// --- AC-26: SendFile both recipients ---
func TestSendFile_BothRecipients(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Login:    "user1",
		Document: strings.NewReader("data"),
		Filename: "test.txt",
	})
	if err == nil {
		t.Fatal("expected error when both recipients set")
	}
}

// --- AC-20: SendImage success ---
func TestSendImage_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":11}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendImage(context.Background(), &SendImageRequest{
		Login:    "user1",
		Image:    strings.NewReader("img data"),
		Filename: "pic.png",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 11 {
		t.Errorf("expected message ID 11, got %d", msg.ID)
	}
}

// --- AC-21: SendImage nil image ---
func TestSendImage_NilImage(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendImage(context.Background(), &SendImageRequest{
		ChatID:   "c1",
		Filename: "pic.png",
	})
	if err == nil {
		t.Fatal("expected error for nil image")
	}
	if !strings.Contains(err.Error(), "image is required") {
		t.Errorf("expected 'image is required', got %v", err)
	}
}

// --- AC-21: SendImage nil request ---
func TestSendImage_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendImage(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
}

// --- AC-27: SendImage empty filename ---
func TestSendImage_EmptyFilename(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendImage(context.Background(), &SendImageRequest{
		ChatID: "c1",
		Image:  strings.NewReader("data"),
	})
	if err == nil {
		t.Fatal("expected error for empty filename")
	}
	if !strings.Contains(err.Error(), "filename is required") {
		t.Errorf("expected 'filename is required', got %v", err)
	}
}

// --- AC-22: SendGallery success ---
func TestSendGallery_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":12}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendGallery(context.Background(), &SendGalleryRequest{
		ChatID: "c1",
		Images: []FilePart{
			{Reader: strings.NewReader("img1"), Filename: "a.png"},
			{Reader: strings.NewReader("img2"), Filename: "b.png"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 12 {
		t.Errorf("expected message ID 12, got %d", msg.ID)
	}
}

// --- AC-22: SendGallery with Login ---
func TestSendGallery_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":13}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.SendGallery(context.Background(), &SendGalleryRequest{
		Login: "user1",
		Images: []FilePart{
			{Reader: strings.NewReader("img1"), Filename: "a.png"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 13 {
		t.Errorf("expected message ID 13, got %d", msg.ID)
	}
}

// --- AC-23: SendGallery empty images ---
func TestSendGallery_EmptyImages(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendGallery(context.Background(), &SendGalleryRequest{ChatID: "c1"})
	if err == nil {
		t.Fatal("expected error for empty images")
	}
	if !strings.Contains(err.Error(), "at least one image") {
		t.Errorf("expected 'at least one image', got %v", err)
	}
}

// --- AC-22: SendGallery nil request ---
func TestSendGallery_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.SendGallery(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
}

// --- AC-23: SendGallery with missing filename in image ---
func TestSendGallery_ImageMissingFilename(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":14}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendGallery(context.Background(), &SendGalleryRequest{
		ChatID: "c1",
		Images: []FilePart{
			{Reader: strings.NewReader("img"), Filename: ""},
		},
	})
	if err == nil {
		t.Fatal("expected error for missing filename in gallery image")
	}
}

// --- AC-23: SendGallery with nil reader in image ---
func TestSendGallery_ImageNilReader(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":14}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendGallery(context.Background(), &SendGalleryRequest{
		ChatID: "c1",
		Images: []FilePart{
			{Reader: nil, Filename: "a.png"},
		},
	})
	if err == nil {
		t.Fatal("expected error for nil reader in gallery image")
	}
}

// --- AC-28: DeleteMessage success ---
func TestDeleteMessage_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		ChatID:    "c1",
		MessageID: 42,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-28: DeleteMessage with Login ---
func TestDeleteMessage_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		Login:     "user1",
		MessageID: 42,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-30: Zero message_id ---
func TestDeleteMessage_ZeroMessageID(t *testing.T) {
	c := NewClient("tok")
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{ChatID: "c1"})
	if err == nil {
		t.Fatal("expected error for zero message_id")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-28: Nil request ---
func TestDeleteMessage_NilRequest(t *testing.T) {
	c := NewClient("tok")
	err := c.DeleteMessage(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
}

// --- AC-29: DeleteMessage both recipients ---
func TestDeleteMessage_BothRecipients(t *testing.T) {
	c := NewClient("tok")
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		ChatID:    "c1",
		Login:     "user1",
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error when both recipients set")
	}
}

// --- AC-29: DeleteMessage no recipient ---
func TestDeleteMessage_NoRecipient(t *testing.T) {
	c := NewClient("tok")
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error when no recipient")
	}
}

// --- AC-24, AC-25: GetFile success ---
func TestGetFile_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			{
				StatusCode: 200,
				Header: func() http.Header {
					h := http.Header{}
					h.Set("Content-Type", "application/pdf")
					return h
				}(),
				Body:          io.NopCloser(strings.NewReader("pdf data")),
				ContentLength: 8,
			},
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	rc, meta, err := c.GetFile(context.Background(), "file-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer rc.Close()
	if meta.FileID != "file-123" {
		t.Errorf("expected file ID file-123, got %s", meta.FileID)
	}
	if meta.ContentType != "application/pdf" {
		t.Errorf("expected content type application/pdf, got %s", meta.ContentType)
	}
	if meta.ContentLength != 8 {
		t.Errorf("expected content length 8, got %d", meta.ContentLength)
	}
	// Read the body to verify
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("error reading body: %v", err)
	}
	if string(data) != "pdf data" {
		t.Errorf("expected 'pdf data', got %q", string(data))
	}
}

// --- AC-24: GetFile empty ID ---
func TestGetFile_EmptyID(t *testing.T) {
	c := NewClient("tok")
	_, _, err := c.GetFile(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty file_id")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-4: GetFile with JSON ok=false on HTTP 200 returns KindAPIError ---
func TestGetFile_JSONError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			{
				StatusCode: 200,
				Header: func() http.Header {
					h := http.Header{}
					h.Set("Content-Type", "application/json")
					return h
				}(),
				Body: io.NopCloser(strings.NewReader(`{"ok":false,"description":"not found"}`)),
			},
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, _, err := c.GetFile(context.Background(), "file-123")
	if err == nil {
		t.Fatal("expected error for JSON error response")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError (%d), got %d", KindAPIError, apiErr.Kind)
	}
	if apiErr.Description != "not found" {
		t.Errorf("expected description 'not found', got %q", apiErr.Description)
	}
}

// --- AC-1, AC-2: GetFile with JSON ok=true returns readable body ---
func TestGetFile_JSONOKTrue(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			{
				StatusCode: 200,
				Header: func() http.Header {
					h := http.Header{}
					h.Set("Content-Type", "application/json; charset=utf-8")
					return h
				}(),
				Body: io.NopCloser(strings.NewReader(`{"ok":true}`)),
			},
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	// When Content-Type is JSON and ok=true, it returns the body as a reader
	rc, _, err := c.GetFile(context.Background(), "file-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc == nil {
		t.Fatal("expected non-nil ReadCloser")
	}
	// AC-2, AC-15: Read and verify the actual content is available
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("expected no error reading from body, got: %v", err)
	}
	rc.Close()
	if string(data) != `{"ok":true}` {
		t.Errorf("expected body content %q, got %q", `{"ok":true}`, string(data))
	}
}

// --- AC-1: GetFile returns readable body for JSON ok=true with extra fields ---
func TestGetFile_JSONOKTrue_ReadableBody(t *testing.T) {
	// Simulate a response where ok=true and the body contains additional JSON data
	bodyContent := `{"ok":true,"file_url":"https://example.com/file.bin","size":42}`
	d := &mockDoer{
		responses: []*http.Response{
			{
				StatusCode: 200,
				Header: func() http.Header {
					h := http.Header{}
					h.Set("Content-Type", "application/json")
					return h
				}(),
				Body: io.NopCloser(strings.NewReader(bodyContent)),
			},
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	rc, _, err := c.GetFile(context.Background(), "file-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc == nil {
		t.Fatal("expected non-nil ReadCloser")
	}
	// AC-15: Verify the full raw body is returned and accessible
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("expected no error reading body, got: %v", err)
	}
	rc.Close()
	if string(data) != bodyContent {
		t.Errorf("expected body content %q, got %q", bodyContent, string(data))
	}
}

// --- AC-26: validateRecipient table-driven ---
func TestValidateRecipient(t *testing.T) {
	tests := []struct {
		chatID  ChatID
		login   UserLogin
		wantErr bool
		errMsg  string
	}{
		{"c1", "", false, ""},
		{"", "user1", false, ""},
		{"c1", "user1", true, "only one"},
		{"", "", true, "either"},
	}
	for _, tt := range tests {
		err := validateRecipient(tt.chatID, tt.login)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateRecipient(%q, %q) error=%v, wantErr=%v", tt.chatID, tt.login, err, tt.wantErr)
		}
		if err != nil && tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
			t.Errorf("validateRecipient(%q, %q) error=%q, expected to contain %q", tt.chatID, tt.login, err, tt.errMsg)
		}
		if err != nil && !errors.Is(err, ErrValidation) {
			t.Errorf("validateRecipient(%q, %q) should wrap ErrValidation", tt.chatID, tt.login)
		}
	}
}

// --- AC-17: SendMessageRequest JSON body sent to API ---
func TestSendMessage_RequestBody(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	tid := ThreadID(77)
	_, err := c.SendMessage(context.Background(), &SendMessageRequest{
		ChatID:   "c1",
		Text:     "hello",
		ThreadID: &tid,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"chat_id":"c1"`) {
		t.Errorf("expected chat_id in body, got %s", body)
	}
	if !strings.Contains(body, `"text":"hello"`) {
		t.Errorf("expected text in body, got %s", body)
	}
	if !strings.Contains(body, `"thread_id":77`) {
		t.Errorf("expected thread_id in body, got %s", body)
	}
}

// --- AC-18: SendFile sends multipart ---
func TestSendFile_MultipartBody(t *testing.T) {
	var capturedContentType string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedContentType = req.Header.Get("Content-Type")
		return newTestResponse(200, `{"ok":true,"message":{"message_id":10}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Document: strings.NewReader("file content"),
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(capturedContentType, "multipart/form-data") {
		t.Errorf("expected multipart content type, got %s", capturedContentType)
	}
}

// --- AC-20: SendImage sends multipart ---
func TestSendImage_MultipartBody(t *testing.T) {
	var capturedContentType string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedContentType = req.Header.Get("Content-Type")
		return newTestResponse(200, `{"ok":true,"message":{"message_id":11}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendImage(context.Background(), &SendImageRequest{
		ChatID:   "c1",
		Image:    strings.NewReader("img data"),
		Filename: "pic.png",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(capturedContentType, "multipart/form-data") {
		t.Errorf("expected multipart content type, got %s", capturedContentType)
	}
}

// --- AC-16: SendMessage to correct endpoint ---
func TestSendMessage_Endpoint(t *testing.T) {
	var capturedURL string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.Path
		return newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d), WithBaseURL("http://localhost"))
	_, _ = c.SendMessage(context.Background(), &SendMessageRequest{ChatID: "c1", Text: "hi"})
	if capturedURL != "/bot/v1/messages/sendText" {
		t.Errorf("expected path /bot/v1/messages/sendText, got %s", capturedURL)
	}
}

// --- AC-4: DeleteMessage ok=false on HTTP 200 returns KindAPIError ---
func TestDeleteMessage_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"message not found"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.DeleteMessage(context.Background(), &DeleteMessageRequest{
		ChatID:    "c1",
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T", err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError, got %d", apiErr.Kind)
	}
	if apiErr.Description != "message not found" {
		t.Errorf("expected description 'message not found', got %q", apiErr.Description)
	}
}

// --- AC-5: Filename injection is sanitized in multipart Content-Disposition ---
func TestFilenameInjection_Sanitized(t *testing.T) {
	tests := []struct {
		name         string
		filename     string
		wantFilename string
	}{
		{"quotes", `file"name.txt`, `file"name.txt`},
		{"backslash", `file\name.txt`, `file\name.txt`},
		{"newline", "file\nname.txt", "filename.txt"},
		{"carriage_return", "file\rname.txt", "filename.txt"},
		{"combined", "file\"\n\\name.txt", `file"\name.txt`},
		{"null_byte", "file\x00name.txt", "filename.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedBody []byte
			var capturedContentType string
			d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
				capturedBody, _ = io.ReadAll(req.Body)
				capturedContentType = req.Header.Get("Content-Type")
				return newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`), nil
			}}
			c := NewClient("tok", WithHTTPDoer(d))
			_, err := c.SendFile(context.Background(), &SendFileRequest{
				ChatID:   "c1",
				Document: strings.NewReader("data"),
				Filename: tt.filename,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// Parse the multipart body to verify Content-Disposition is valid
			_, params, err := mime.ParseMediaType(capturedContentType)
			if err != nil {
				t.Fatalf("failed to parse content type: %v", err)
			}
			boundary := params["boundary"]
			reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)
			for {
				part, err := reader.NextPart()
				if err != nil {
					break
				}
				if part.FormName() == "document" {
					fn := part.FileName()
					// Verify the filename does not contain control characters
					for _, r := range fn {
						if r < 0x20 {
							t.Errorf("filename contains control character U+%04X: %q", r, fn)
						}
					}
					if fn != tt.wantFilename {
						t.Errorf("expected filename %q, got %q", tt.wantFilename, fn)
					}
				}
				part.Close()
			}
		})
	}
}

// --- AC-14: SendFile multipart body structure verification ---
func TestSendFile_MultipartBodyStructure(t *testing.T) {
	var capturedBody []byte
	var capturedContentType string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		capturedContentType = req.Header.Get("Content-Type")
		return newTestResponse(200, `{"ok":true,"message":{"message_id":10}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Document: strings.NewReader("file content here"),
		Filename: "test.txt",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, params, err := mime.ParseMediaType(capturedContentType)
	if err != nil {
		t.Fatalf("failed to parse content type: %v", err)
	}
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	var foundChatID, foundFile bool
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		switch part.FormName() {
		case "chat_id":
			data, _ := io.ReadAll(part)
			if string(data) != "c1" {
				t.Errorf("expected chat_id=c1, got %q", string(data))
			}
			foundChatID = true
		case "document":
			if part.FileName() != "test.txt" {
				t.Errorf("expected filename=test.txt, got %q", part.FileName())
			}
			// AC-13: Verify Content-Type header on file part
			ct := part.Header.Get("Content-Type")
			if ct != "application/octet-stream" {
				t.Errorf("expected Content-Type=application/octet-stream on file part, got %q", ct)
			}
			data, _ := io.ReadAll(part)
			if string(data) != "file content here" {
				t.Errorf("expected file content, got %q", string(data))
			}
			foundFile = true
		}
		part.Close()
	}
	if !foundChatID {
		t.Error("chat_id field not found in multipart body")
	}
	if !foundFile {
		t.Error("document file part not found in multipart body")
	}
}

// --- AC-14: SendImage multipart body structure verification ---
func TestSendImage_MultipartBodyStructure(t *testing.T) {
	var capturedBody []byte
	var capturedContentType string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		capturedContentType = req.Header.Get("Content-Type")
		return newTestResponse(200, `{"ok":true,"message":{"message_id":11}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendImage(context.Background(), &SendImageRequest{
		ChatID:   "c1",
		Image:    strings.NewReader("img data here"),
		Filename: "pic.png",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, params, err := mime.ParseMediaType(capturedContentType)
	if err != nil {
		t.Fatalf("failed to parse content type: %v", err)
	}
	boundary := params["boundary"]
	reader := multipart.NewReader(bytes.NewReader(capturedBody), boundary)

	var foundChatID, foundImage bool
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		switch part.FormName() {
		case "chat_id":
			data, _ := io.ReadAll(part)
			if string(data) != "c1" {
				t.Errorf("expected chat_id=c1, got %q", string(data))
			}
			foundChatID = true
		case "image":
			if part.FileName() != "pic.png" {
				t.Errorf("expected filename=pic.png, got %q", part.FileName())
			}
			ct := part.Header.Get("Content-Type")
			if ct != "application/octet-stream" {
				t.Errorf("expected Content-Type=application/octet-stream on image part, got %q", ct)
			}
			data, _ := io.ReadAll(part)
			if string(data) != "img data here" {
				t.Errorf("expected image content, got %q", string(data))
			}
			foundImage = true
		}
		part.Close()
	}
	if !foundChatID {
		t.Error("chat_id field not found in multipart body")
	}
	if !foundImage {
		t.Error("image file part not found in multipart body")
	}
}

// --- AC-18: Benchmark buildSingleFilePayload ---
func BenchmarkBuildSingleFilePayload(b *testing.B) {
	data := strings.NewReader("benchmark file content for testing multipart build")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		data.Reset("benchmark file content for testing multipart build")
		_, _, err := buildSingleFilePayload("chat-1", "", nil, "document", "test.txt", data)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// --- AC-15: doMultipartMessage ok=false returns APIError with description ---
func TestSendFile_OKFalse_ReturnsAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"file too large"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.SendFile(context.Background(), &SendFileRequest{
		ChatID:   "c1",
		Document: strings.NewReader("data"),
		Filename: "test.txt",
	})
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError, got %d", apiErr.Kind)
	}
	if apiErr.Description != "file too large" {
		t.Errorf("expected description 'file too large', got %q", apiErr.Description)
	}
}

