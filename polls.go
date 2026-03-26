package ymgo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// CreatePollRequest is the request body for CreatePoll.
type CreatePollRequest struct {
	ChatID      ChatID    `json:"chat_id,omitempty"`
	Login       UserLogin `json:"login,omitempty"`
	Title       string    `json:"title"`
	Answers     []string  `json:"answers"`
	MaxChoices  *int      `json:"max_choices,omitempty"`
	IsAnonymous *bool     `json:"is_anonymous,omitempty"`
	ThreadID    *ThreadID `json:"thread_id,omitempty"`
}

// PollResultsParams configures GetPollResults.
type PollResultsParams struct {
	ChatID     ChatID
	Login      UserLogin
	MessageID  MessageID
	InviteHash string
	ThreadID   *ThreadID
}

// PollVotersParams configures GetPollVoters and GetAllPollVoters.
type PollVotersParams struct {
	ChatID     ChatID
	Login      UserLogin
	MessageID  MessageID
	AnswerID   int
	InviteHash string
	Limit      *int
	Cursor     *int64
	ThreadID   *ThreadID
}

// CreatePoll creates a poll in a chat.
// POST /bot/v1/messages/createPoll/
func (c *Client) CreatePoll(ctx context.Context, req *CreatePollRequest) (*Message, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return nil, err
	}
	if req.Title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrValidation)
	}
	if len(req.Answers) < 2 || len(req.Answers) > 100 {
		return nil, fmt.Errorf("%w: answers must be between 2 and 100", ErrValidation)
	}
	if req.MaxChoices != nil && *req.MaxChoices <= 0 {
		return nil, fmt.Errorf("%w: max_choices must be > 0", ErrValidation)
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/messages/createPoll/", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool     `json:"ok"`
		Message     *Message `json:"message"`
		Description string   `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode createPoll response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK || parsed.Message == nil {
		desc := parsed.Description
		if desc == "" {
			desc = "create poll failed"
		}
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: desc,
			Method:      http.MethodPost,
			Endpoint:    "/bot/v1/messages/createPoll/",
		}
	}
	return parsed.Message, nil
}

// GetPollResults retrieves poll results.
// GET /bot/v1/polls/getResults/?...
func (c *Client) GetPollResults(ctx context.Context, params *PollResultsParams) (*PollResult, error) {
	if params == nil {
		return nil, fmt.Errorf("%w: params is nil", ErrValidation)
	}
	if err := validateRecipient(params.ChatID, params.Login); err != nil {
		return nil, err
	}
	if params.MessageID == 0 {
		return nil, fmt.Errorf("%w: message_id is required", ErrValidation)
	}

	q := url.Values{}
	if params.ChatID != "" {
		q.Set("chat_id", string(params.ChatID))
	}
	if params.Login != "" {
		q.Set("login", string(params.Login))
	}
	q.Set("message_id", strconv.FormatInt(int64(params.MessageID), 10))
	if params.InviteHash != "" {
		q.Set("invite_hash", params.InviteHash)
	}
	if params.ThreadID != nil {
		q.Set("thread_id", strconv.FormatInt(int64(*params.ThreadID), 10))
	}

	path := "/bot/v1/polls/getResults/?" + q.Encode()
	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool           `json:"ok"`
		VotedCount  int            `json:"voted_count"`
		Answers     map[string]int `json:"answers"`
		Description string         `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode getResults response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodGet,
			Endpoint:    "/bot/v1/polls/getResults/",
		}
	}

	answerMap := make(map[int]int, len(parsed.Answers))
	for k, v := range parsed.Answers {
		if id, err := strconv.Atoi(k); err == nil {
			answerMap[id] = v
		}
	}
	return &PollResult{
		VotedCount: parsed.VotedCount,
		Answers:    answerMap,
	}, nil
}

// GetPollVoters retrieves a page of poll voters.
// GET /bot/v1/polls/getVoters/?...
//
// Note: AnswerID=0 is rejected by validation. If the API uses 0-based answer IDs,
// this method cannot retrieve voters for answer 0.
func (c *Client) GetPollVoters(ctx context.Context, params *PollVotersParams) (*PollVotersPage, error) {
	if params == nil {
		return nil, fmt.Errorf("%w: params is nil", ErrValidation)
	}
	if err := validateRecipient(params.ChatID, params.Login); err != nil {
		return nil, err
	}
	if params.MessageID == 0 || params.AnswerID == 0 {
		return nil, fmt.Errorf("%w: message_id and answer_id are required", ErrValidation)
	}

	q := url.Values{}
	if params.ChatID != "" {
		q.Set("chat_id", string(params.ChatID))
	}
	if params.Login != "" {
		q.Set("login", string(params.Login))
	}
	q.Set("message_id", strconv.FormatInt(int64(params.MessageID), 10))
	q.Set("answer_id", strconv.Itoa(params.AnswerID))
	if params.InviteHash != "" {
		q.Set("invite_hash", params.InviteHash)
	}
	if params.Limit != nil {
		q.Set("limit", strconv.Itoa(*params.Limit))
	}
	if params.Cursor != nil {
		q.Set("cursor", strconv.FormatInt(*params.Cursor, 10))
	}
	if params.ThreadID != nil {
		q.Set("thread_id", strconv.FormatInt(int64(*params.ThreadID), 10))
	}

	path := "/bot/v1/polls/getVoters/?" + q.Encode()
	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool   `json:"ok"`
		AnswerID    int    `json:"answer_id"`
		VotedCount  int    `json:"voted_count"`
		Cursor      int64  `json:"cursor"`
		Votes       []Vote `json:"votes"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode getVoters response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodGet,
			Endpoint:    "/bot/v1/polls/getVoters/",
		}
	}

	return &PollVotersPage{
		AnswerID:   parsed.AnswerID,
		VotedCount: parsed.VotedCount,
		Cursor:     parsed.Cursor,
		Votes:      parsed.Votes,
	}, nil
}

// GetAllPollVoters paginates through all voters and returns them as a single slice.
func (c *Client) GetAllPollVoters(ctx context.Context, params *PollVotersParams) ([]Vote, error) {
	if params == nil {
		return nil, fmt.Errorf("%w: params is nil", ErrValidation)
	}

	// Copy params so we don't mutate the caller's struct.
	p := *params

	var all []Vote
	for {
		page, err := c.GetPollVoters(ctx, &p)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Votes...)
		if len(page.Votes) == 0 || page.Cursor <= 0 {
			break
		}
		p.Cursor = &page.Cursor
	}
	return all, nil
}
