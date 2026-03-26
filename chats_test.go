package ymgo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// --- AC-31: CreateChat success ---
func TestCreateChat_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"chat_id":"new-chat","chat":{"id":"new-chat","title":"Test Chat"}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	chat, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name: "Test Chat",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if chat.ID != "new-chat" {
		t.Errorf("expected chat ID new-chat, got %s", chat.ID)
	}
}

// --- AC-31: CreateChat without chat field in response ---
func TestCreateChat_SuccessWithoutChatField(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"chat_id":"c2"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	chat, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "My Chat",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if chat.ID != "c2" {
		t.Errorf("expected chat ID c2, got %s", chat.ID)
	}
	if chat.Title != "My Chat" {
		t.Errorf("expected title My Chat, got %s", chat.Title)
	}
	if chat.Description != "desc" {
		t.Errorf("expected description desc, got %s", chat.Description)
	}
}

// --- AC-31: CreateChat channel ---
func TestCreateChat_Channel(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"chat_id":"ch1"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	chat, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:    "My Channel",
		Channel: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !chat.IsChannel {
		t.Error("expected IsChannel to be true")
	}
}

// --- AC-31: CreateChat sends correct body ---
func TestCreateChat_RequestBody(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"chat_id":"c1"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	avatarURL := "https://avatar.url"
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "Test",
		Description: "A desc",
		AvatarURL:   &avatarURL,
		Channel:     true,
		Admins:      []UserRef{{Login: "admin1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"name":"Test"`) {
		t.Errorf("expected name in body, got %s", body)
	}
	if !strings.Contains(body, `"description":"A desc"`) {
		t.Errorf("expected description in body, got %s", body)
	}
	if !strings.Contains(body, `"avatar_url":"https://avatar.url"`) {
		t.Errorf("expected avatar_url in body, got %s", body)
	}
	if !strings.Contains(body, `"channel":true`) {
		t.Errorf("expected channel in body, got %s", body)
	}
}

// --- AC-32: Nil request ---
func TestCreateChat_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-33: Empty name ---
func TestCreateChat_EmptyName(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{})
	if err == nil {
		t.Fatal("expected error for empty name")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-33: Channel with members ---
func TestCreateChat_ChannelWithMembers(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:    "Chan",
		Channel: true,
		Members: []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error for channel with members")
	}
	if !strings.Contains(err.Error(), "members must be empty") {
		t.Errorf("expected 'members must be empty', got %v", err)
	}
}

// --- AC-33: Chat with subscribers ---
func TestCreateChat_ChatWithSubscribers(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "Chat",
		Channel:     false,
		Subscribers: []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error for chat with subscribers")
	}
	if !strings.Contains(err.Error(), "subscribers must be empty") {
		t.Errorf("expected 'subscribers must be empty', got %v", err)
	}
}

// --- AC-33: Admins limit exceeded ---
func TestCreateChat_AdminsLimit(t *testing.T) {
	admins := make([]UserRef, 101)
	for i := range admins {
		admins[i] = UserRef{Login: UserLogin(fmt.Sprintf("user%d", i))}
	}
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:   "Chat",
		Admins: admins,
	})
	if err == nil {
		t.Fatal("expected error for admins limit exceeded")
	}
	if !strings.Contains(err.Error(), "admins limit") {
		t.Errorf("expected 'admins limit', got %v", err)
	}
}

// --- AC-33: Members limit (chat, non-channel) ---
func TestCreateChat_MembersLimit(t *testing.T) {
	members := make([]UserRef, 501)
	for i := range members {
		members[i] = UserRef{Login: UserLogin(fmt.Sprintf("user%d", i))}
	}
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:    "Chat",
		Members: members,
	})
	if err == nil {
		t.Fatal("expected error for members limit exceeded")
	}
	if !strings.Contains(err.Error(), "members limit") {
		t.Errorf("expected 'members limit', got %v", err)
	}
}

// --- AC-33: Subscribers limit (channel) ---
func TestCreateChat_SubscribersLimit(t *testing.T) {
	subs := make([]UserRef, 501)
	for i := range subs {
		subs[i] = UserRef{Login: UserLogin(fmt.Sprintf("user%d", i))}
	}
	c := NewClient("tok")
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "Channel",
		Channel:     true,
		Subscribers: subs,
	})
	if err == nil {
		t.Fatal("expected error for subscribers limit exceeded")
	}
	if !strings.Contains(err.Error(), "subscribers limit") {
		t.Errorf("expected 'subscribers limit', got %v", err)
	}
}

// --- AC-33: Valid channel with subscribers and admins ---
func TestCreateChat_ValidChannelWithSubscribers(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"chat_id":"ch1"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "Channel",
		Channel:     true,
		Subscribers: []UserRef{{Login: "u1"}},
		Admins:      []UserRef{{Login: "admin1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-33: Valid chat with members ---
func TestCreateChat_ValidChatWithMembers(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"chat_id":"c1"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:    "Chat",
		Members: []UserRef{{Login: "u1"}, {Login: "u2"}},
		Admins:  []UserRef{{Login: "admin1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-34: UpdateMembers success ---
func TestUpdateMembers_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: []UserRef{{Login: "u1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-34: UpdateMembers with all operations ---
func TestUpdateMembers_AllOperations(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:      "c1",
		Members:     []UserRef{{Login: "u1"}},
		Admins:      []UserRef{{Login: "admin1"}},
		Subscribers: []UserRef{{Login: "sub1"}},
		Remove:      []UserRef{{Login: "remove1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-35: UpdateMembers remove only ---
func TestUpdateMembers_RemoveOnly(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID: "c1",
		Remove: []UserRef{{Login: "u1"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- AC-35: Nil request ---
func TestUpdateMembers_NilRequest(t *testing.T) {
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
}

// --- AC-36: Empty chat_id ---
func TestUpdateMembers_EmptyChatID(t *testing.T) {
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		Members: []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error for empty chat_id")
	}
}

// --- AC-36: No lists ---
func TestUpdateMembers_NoLists(t *testing.T) {
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID: "c1",
	})
	if err == nil {
		t.Fatal("expected error for no lists")
	}
	if !strings.Contains(err.Error(), "at least one") {
		t.Errorf("expected 'at least one', got %v", err)
	}
}

// --- AC-36: Duplicate login across lists ---
func TestUpdateMembers_DuplicateLogin(t *testing.T) {
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: []UserRef{{Login: "u1"}},
		Admins:  []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error for duplicate login")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("expected 'duplicate' in error, got %v", err)
	}
}

// --- AC-36: Duplicate login between Subscribers and Remove ---
func TestUpdateMembers_DuplicateLoginSubscribersRemove(t *testing.T) {
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:      "c1",
		Subscribers: []UserRef{{Login: "u1"}},
		Remove:      []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error for duplicate login")
	}
}

// --- AC-36: Members limit exceeded ---
func TestUpdateMembers_MembersLimit(t *testing.T) {
	members := make([]UserRef, 501)
	for i := range members {
		members[i] = UserRef{Login: UserLogin(fmt.Sprintf("user%d", i))}
	}
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: members,
	})
	if err == nil {
		t.Fatal("expected error for members limit")
	}
}

// --- AC-36: Admins limit exceeded ---
func TestUpdateMembers_AdminsLimit(t *testing.T) {
	admins := make([]UserRef, 101)
	for i := range admins {
		admins[i] = UserRef{Login: UserLogin(fmt.Sprintf("admin%d", i))}
	}
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID: "c1",
		Admins: admins,
	})
	if err == nil {
		t.Fatal("expected error for admins limit")
	}
}

// --- AC-36: Subscribers limit exceeded ---
func TestUpdateMembers_SubscribersLimit(t *testing.T) {
	subs := make([]UserRef, 501)
	for i := range subs {
		subs[i] = UserRef{Login: UserLogin(fmt.Sprintf("sub%d", i))}
	}
	c := NewClient("tok")
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:      "c1",
		Subscribers: subs,
	})
	if err == nil {
		t.Fatal("expected error for subscribers limit")
	}
}

// --- AC-34: UpdateMembers API error ---
func TestUpdateMembers_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"invalid"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: []UserRef{{Login: "u1"}},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- AC-31: CreateChat API error ---
func TestCreateChat_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"invalid name"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name: "Test",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

// --- AC-34: UpdateMembers request body ---
func TestUpdateMembers_RequestBody(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: []UserRef{{Login: "u1"}},
		Remove:  []UserRef{{Login: "u2"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"chat_id":"c1"`) {
		t.Errorf("expected chat_id in body, got %s", body)
	}
	if !strings.Contains(body, `"login":"u1"`) {
		t.Errorf("expected member login in body, got %s", body)
	}
	if !strings.Contains(body, `"login":"u2"`) {
		t.Errorf("expected remove login in body, got %s", body)
	}
}

// --- AC-4: CreateChat ok=false on HTTP 200 returns KindAPIError ---
func TestCreateChat_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"chat limit exceeded"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name: "Test",
	})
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
	if apiErr.Description != "chat limit exceeded" {
		t.Errorf("expected description 'chat limit exceeded', got %q", apiErr.Description)
	}
}

// --- AC-4: UpdateMembers ok=false on HTTP 200 returns KindAPIError ---
func TestUpdateMembers_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"member not found"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	err := c.UpdateMembers(context.Background(), &UpdateMembersRequest{
		ChatID:  "c1",
		Members: []UserRef{{Login: "u1"}},
	})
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
	if apiErr.Description != "member not found" {
		t.Errorf("expected description 'member not found', got %q", apiErr.Description)
	}
}

// --- AC-9: CreateChatRequest.Description serializes empty string (no omitempty) ---
func TestCreateChatRequest_EmptyDescription_Serialized(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"chat_id":"c1"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:        "Test",
		Description: "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	// With omitempty removed, empty description should still appear in JSON as ""
	if !strings.Contains(body, `"description":""`) {
		t.Errorf("expected empty description field in JSON body, got %s", body)
	}
}

// --- AC-10: CreateChatRequest.AvatarURL nil is omitted from JSON ---
func TestCreateChatRequest_NilAvatarURL_Omitted(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"chat_id":"c1"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name: "Test",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if strings.Contains(body, `"avatar_url"`) {
		t.Errorf("expected avatar_url to be omitted when nil, got %s", body)
	}
}

// --- AC-10: CreateChatRequest.AvatarURL set is included in JSON ---
func TestCreateChatRequest_AvatarURL_Included(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"chat_id":"c1"}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	avatarURL := "https://avatar.example.com/img.png"
	_, err := c.CreateChat(context.Background(), &CreateChatRequest{
		Name:      "Test",
		AvatarURL: &avatarURL,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"avatar_url":"https://avatar.example.com/img.png"`) {
		t.Errorf("expected avatar_url in JSON body, got %s", body)
	}
}

