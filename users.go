package ymgo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// UpdateSelfRequest is the request body for UpdateSelf.
type UpdateSelfRequest struct {
	WebhookURL *string `json:"webhook_url,omitempty"`
}

// GetUserLink retrieves links (chat, call) for a user by login.
// GET /bot/v1/users/getUserLink/?login=...
func (c *Client) GetUserLink(ctx context.Context, login UserLogin) (*UserLink, error) {
	if login == "" {
		return nil, fmt.Errorf("%w: login is required", ErrValidation)
	}

	params := url.Values{}
	params.Set("login", string(login))
	path := "/bot/v1/users/getUserLink/?" + params.Encode()

	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool   `json:"ok"`
		Link        *UserLink `json:"link,omitempty"`
		ID          string `json:"id,omitempty"`
		ChatLink    string `json:"chat_link,omitempty"`
		CallLink    string `json:"call_link,omitempty"`
		Description string `json:"description,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode getUserLink response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodGet,
			Endpoint:    "/bot/v1/users/getUserLink/",
		}
	}

	if parsed.Link != nil {
		return parsed.Link, nil
	}
	return &UserLink{
		ID:       parsed.ID,
		ChatLink: parsed.ChatLink,
		CallLink: parsed.CallLink,
	}, nil
}

// UpdateSelf updates the bot's own information (e.g. webhook URL).
// POST /bot/v1/self/update/
func (c *Client) UpdateSelf(ctx context.Context, req *UpdateSelfRequest) (*BotSelf, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/self/update/", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK            bool    `json:"ok"`
		ID            string  `json:"id"`
		DisplayName   string  `json:"display_name"`
		WebhookURL    *string `json:"webhook_url"`
		Organizations []int64 `json:"organizations"`
		Login         string  `json:"login"`
		Description   string  `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode self.update response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodPost,
			Endpoint:    "/bot/v1/self/update/",
		}
	}

	return &BotSelf{
		ID:            parsed.ID,
		DisplayName:   parsed.DisplayName,
		WebhookURL:    parsed.WebhookURL,
		Organizations: parsed.Organizations,
		Login:         UserLogin(parsed.Login),
	}, nil
}
