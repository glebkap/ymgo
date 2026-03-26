package ymgo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	maxAdminsChat      = 100
	maxMembersChat     = 500
	maxSubscribersChat = 500
)

// CreateChatRequest is the request body for CreateChat.
type CreateChatRequest struct {
	Name string `json:"name"`
	// Description is sent as empty string if not set (no omitempty).
	// This is intentional: the API distinguishes between empty and absent description.
	Description string `json:"description"`
	AvatarURL   *string   `json:"avatar_url,omitempty"`
	Channel     bool      `json:"channel"`
	Admins      []UserRef `json:"admins,omitempty"`
	Members     []UserRef `json:"members,omitempty"`
	Subscribers []UserRef `json:"subscribers,omitempty"`
}

// UpdateMembersRequest is the request body for UpdateMembers.
type UpdateMembersRequest struct {
	ChatID      ChatID    `json:"chat_id"`
	Members     []UserRef `json:"members,omitempty"`
	Admins      []UserRef `json:"admins,omitempty"`
	Subscribers []UserRef `json:"subscribers,omitempty"`
	Remove      []UserRef `json:"remove,omitempty"`
}

// CreateChat creates a new chat or channel.
// POST /bot/v1/chats/create/
func (c *Client) CreateChat(ctx context.Context, req *CreateChatRequest) (*Chat, error) {
	if err := validateCreateChat(req); err != nil {
		return nil, err
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/chats/create/", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool   `json:"ok"`
		ChatID      ChatID `json:"chat_id"`
		Chat        *Chat  `json:"chat,omitempty"`
		Description string `json:"description,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode create chat response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodPost,
			Endpoint:    "/bot/v1/chats/create/",
		}
	}

	chat := parsed.Chat
	if chat == nil {
		chat = &Chat{
			ID:          parsed.ChatID,
			Title:       req.Name,
			Description: req.Description,
			IsChannel:   req.Channel,
		}
	}
	return chat, nil
}

// UpdateMembers updates the members of a chat or channel.
// POST /bot/v1/chats/updateMembers/
func (c *Client) UpdateMembers(ctx context.Context, req *UpdateMembersRequest) error {
	if err := validateUpdateMembers(req); err != nil {
		return err
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/chats/updateMembers/", req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return fmt.Errorf("%w: decode updateMembers response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodPost,
			Endpoint:    "/bot/v1/chats/updateMembers/",
		}
	}
	return nil
}

func validateCreateChat(req *CreateChatRequest) error {
	if req == nil {
		return fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if req.Name == "" {
		return fmt.Errorf("%w: chat name is required", ErrValidation)
	}
	if req.Channel {
		if len(req.Members) > 0 {
			return fmt.Errorf("%w: members must be empty when creating a channel", ErrValidation)
		}
		if len(req.Subscribers) > maxSubscribersChat {
			return fmt.Errorf("%w: subscribers limit exceeded: %d", ErrValidation, len(req.Subscribers))
		}
	} else {
		if len(req.Subscribers) > 0 {
			return fmt.Errorf("%w: subscribers must be empty when creating a chat", ErrValidation)
		}
		if len(req.Members) > maxMembersChat {
			return fmt.Errorf("%w: members limit exceeded: %d", ErrValidation, len(req.Members))
		}
	}
	if len(req.Admins) > maxAdminsChat {
		return fmt.Errorf("%w: admins limit exceeded: %d", ErrValidation, len(req.Admins))
	}
	return nil
}

func validateUpdateMembers(req *UpdateMembersRequest) error {
	if req == nil {
		return fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if req.ChatID == "" {
		return fmt.Errorf("%w: chat_id is required", ErrValidation)
	}
	total := len(req.Members) + len(req.Admins) + len(req.Subscribers) + len(req.Remove)
	if total == 0 {
		return fmt.Errorf("%w: at least one of members/admins/subscribers/remove is required", ErrValidation)
	}
	if len(req.Members) > maxMembersChat {
		return fmt.Errorf("%w: members limit exceeded", ErrValidation)
	}
	if len(req.Subscribers) > maxSubscribersChat {
		return fmt.Errorf("%w: subscribers limit exceeded", ErrValidation)
	}
	if len(req.Admins) > maxAdminsChat {
		return fmt.Errorf("%w: admins limit exceeded", ErrValidation)
	}
	// Check for duplicate logins across all lists.
	seen := make(map[UserLogin]struct{})
	for _, lst := range [][]UserRef{req.Members, req.Admins, req.Subscribers, req.Remove} {
		for _, u := range lst {
			if _, ok := seen[u.Login]; ok {
				return fmt.Errorf("%w: duplicate user login: %s", ErrValidation, u.Login)
			}
			seen[u.Login] = struct{}{}
		}
	}
	return nil
}
