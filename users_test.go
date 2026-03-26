package ymgo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// --- AC-98: GetUserLink success (flat response) ---
func TestGetUserLink_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"id":"uid-1","chat_link":"https://chat","call_link":"https://call"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	link, err := c.GetUserLink(context.Background(), "user1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if link.ID != "uid-1" {
		t.Errorf("expected ID uid-1, got %s", link.ID)
	}
	if link.ChatLink != "https://chat" {
		t.Errorf("expected chat link https://chat, got %s", link.ChatLink)
	}
	if link.CallLink != "https://call" {
		t.Errorf("expected call link https://call, got %s", link.CallLink)
	}
}

// --- AC-98: GetUserLink success (nested link field) ---
func TestGetUserLink_SuccessWithLinkField(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"link":{"id":"uid-2","chat_link":"https://c2","call_link":"https://cl2"}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	link, err := c.GetUserLink(context.Background(), "user2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if link.ID != "uid-2" {
		t.Errorf("expected ID uid-2, got %s", link.ID)
	}
	if link.ChatLink != "https://c2" {
		t.Errorf("expected chat_link https://c2, got %s", link.ChatLink)
	}
}

// --- AC-98: GetUserLink sends correct query parameter ---
func TestGetUserLink_QueryParam(t *testing.T) {
	var capturedURL string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.String()
		return newTestResponse(200, `{"ok":true,"id":"uid-1","chat_link":"l","call_link":"l"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d), WithBaseURL("http://localhost"))
	_, err := c.GetUserLink(context.Background(), "alice")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(capturedURL, "login=alice") {
		t.Errorf("expected login=alice in URL, got %s", capturedURL)
	}
}

// --- AC-98: Empty login ---
func TestGetUserLink_EmptyLogin(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetUserLink(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty login")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-98: API error ---
func TestGetUserLink_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"not found"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.GetUserLink(context.Background(), "user1")
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T", err)
	}
}

// --- AC-98: GetUserLink context cancel ---
func TestGetUserLink_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.GetUserLink(ctx, "user1")
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

// --- AC-99: UpdateSelf success ---
func TestUpdateSelf_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"id":"bot-1","display_name":"MyBot","login":"mybot","organizations":[1,2]}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	webhookURL := "https://example.com/webhook"
	bot, err := c.UpdateSelf(context.Background(), &UpdateSelfRequest{
		WebhookURL: &webhookURL,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bot.ID != "bot-1" {
		t.Errorf("expected bot ID bot-1, got %s", bot.ID)
	}
	if bot.Login != "mybot" {
		t.Errorf("expected login mybot, got %s", bot.Login)
	}
	if bot.DisplayName != "MyBot" {
		t.Errorf("expected display_name MyBot, got %s", bot.DisplayName)
	}
	if len(bot.Organizations) != 2 {
		t.Errorf("expected 2 organizations, got %d", len(bot.Organizations))
	}
}

// --- AC-99: UpdateSelf with webhook_url response ---
func TestUpdateSelf_WithWebhookURLResponse(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"id":"bot-1","display_name":"Bot","login":"bot","webhook_url":"https://hook"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	bot, err := c.UpdateSelf(context.Background(), &UpdateSelfRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bot.WebhookURL == nil || *bot.WebhookURL != "https://hook" {
		t.Errorf("expected webhook_url https://hook")
	}
}

// --- AC-99: UpdateSelf sends correct body ---
func TestUpdateSelf_RequestBody(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"id":"b1","display_name":"B","login":"b"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	webhook := "https://example.com/hook"
	_, err := c.UpdateSelf(context.Background(), &UpdateSelfRequest{
		WebhookURL: &webhook,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"webhook_url":"https://example.com/hook"`) {
		t.Errorf("expected webhook_url in body, got %s", body)
	}
}

// --- AC-99: Nil request ---
func TestUpdateSelf_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.UpdateSelf(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-99: API error ---
func TestUpdateSelf_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"bad"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.UpdateSelf(context.Background(), &UpdateSelfRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- AC-4: GetUserLink ok=false on HTTP 200 returns KindAPIError ---
func TestGetUserLink_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"user not found"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.GetUserLink(context.Background(), "user1")
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError (%d), got %d", KindAPIError, apiErr.Kind)
	}
	if apiErr.Description != "user not found" {
		t.Errorf("expected description 'user not found', got %q", apiErr.Description)
	}
}

// --- AC-4: UpdateSelf ok=false on HTTP 200 returns KindAPIError ---
func TestUpdateSelf_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"webhook invalid"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.UpdateSelf(context.Background(), &UpdateSelfRequest{})
	if err == nil {
		t.Fatal("expected error for ok=false")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T: %v", err, err)
	}
	if apiErr.Kind != KindAPIError {
		t.Errorf("expected KindAPIError (%d), got %d", KindAPIError, apiErr.Kind)
	}
	if apiErr.Description != "webhook invalid" {
		t.Errorf("expected description 'webhook invalid', got %q", apiErr.Description)
	}
}

// --- AC-99: UpdateSelf context cancel ---
func TestUpdateSelf_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := &mockDoer{}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.UpdateSelf(ctx, &UpdateSelfRequest{})
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}
