package ymgo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// --- AC-45: CreatePoll success ---
func TestCreatePoll_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":99}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Best language?",
		Answers: []string{"Go", "Rust", "Python"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 99 {
		t.Errorf("expected message ID 99, got %d", msg.ID)
	}
}

// --- AC-45: CreatePoll with Login ---
func TestCreatePoll_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":100}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	msg, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		Login:   "user1",
		Title:   "Q?",
		Answers: []string{"A", "B"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != 100 {
		t.Errorf("expected message ID 100, got %d", msg.ID)
	}
}

// --- AC-46: CreatePoll with optional fields ---
func TestCreatePoll_WithOptionalFields(t *testing.T) {
	var capturedBody []byte
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedBody, _ = io.ReadAll(req.Body)
		return newTestResponse(200, `{"ok":true,"message":{"message_id":101}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	mc := 2
	anon := true
	tid := ThreadID(7)
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:      "c1",
		Title:       "Multi?",
		Answers:     []string{"A", "B", "C"},
		MaxChoices:  &mc,
		IsAnonymous: &anon,
		ThreadID:    &tid,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	body := string(capturedBody)
	if !strings.Contains(body, `"max_choices":2`) {
		t.Errorf("expected max_choices in body, got %s", body)
	}
	if !strings.Contains(body, `"is_anonymous":true`) {
		t.Errorf("expected is_anonymous in body, got %s", body)
	}
	if !strings.Contains(body, `"thread_id":7`) {
		t.Errorf("expected thread_id in body, got %s", body)
	}
}

// --- AC-45: Nil request ---
func TestCreatePoll_NilRequest(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
	if !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

// --- AC-47: Empty title ---
func TestCreatePoll_EmptyTitle(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Answers: []string{"A", "B"},
	})
	if err == nil {
		t.Fatal("expected error for empty title")
	}
	if !strings.Contains(err.Error(), "title is required") {
		t.Errorf("expected 'title is required', got %v", err)
	}
}

// --- AC-47: Too few answers ---
func TestCreatePoll_TooFewAnswers(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: []string{"A"},
	})
	if err == nil {
		t.Fatal("expected error for too few answers")
	}
	if !strings.Contains(err.Error(), "between 2 and 100") {
		t.Errorf("expected 'between 2 and 100', got %v", err)
	}
}

// --- AC-47: Zero answers ---
func TestCreatePoll_ZeroAnswers(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: []string{},
	})
	if err == nil {
		t.Fatal("expected error for zero answers")
	}
}

// --- AC-47: Too many answers ---
func TestCreatePoll_TooManyAnswers(t *testing.T) {
	answers := make([]string, 101)
	for i := range answers {
		answers[i] = "A"
	}
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: answers,
	})
	if err == nil {
		t.Fatal("expected error for too many answers")
	}
	if !strings.Contains(err.Error(), "between 2 and 100") {
		t.Errorf("expected 'between 2 and 100', got %v", err)
	}
}

// --- AC-47: Exactly 100 answers (valid) ---
func TestCreatePoll_MaxAnswers(t *testing.T) {
	answers := make([]string, 100)
	for i := range answers {
		answers[i] = "A"
	}
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: answers,
	})
	if err != nil {
		t.Fatalf("unexpected error for 100 answers: %v", err)
	}
}

// --- AC-47: Exactly 2 answers (valid) ---
func TestCreatePoll_MinAnswers(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"message":{"message_id":1}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: []string{"A", "B"},
	})
	if err != nil {
		t.Fatalf("unexpected error for 2 answers: %v", err)
	}
}

// --- AC-47: MaxChoices <= 0 ---
func TestCreatePoll_InvalidMaxChoices(t *testing.T) {
	c := NewClient("tok")
	mc := 0
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:     "c1",
		Title:      "Q",
		Answers:    []string{"A", "B"},
		MaxChoices: &mc,
	})
	if err == nil {
		t.Fatal("expected error for max_choices <= 0")
	}
	if !strings.Contains(err.Error(), "max_choices") {
		t.Errorf("expected 'max_choices', got %v", err)
	}
}

// --- AC-47: Negative MaxChoices ---
func TestCreatePoll_NegativeMaxChoices(t *testing.T) {
	c := NewClient("tok")
	mc := -1
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:     "c1",
		Title:      "Q",
		Answers:    []string{"A", "B"},
		MaxChoices: &mc,
	})
	if err == nil {
		t.Fatal("expected error for negative max_choices")
	}
}

// --- AC-47: No recipient ---
func TestCreatePoll_NoRecipient(t *testing.T) {
	c := NewClient("tok")
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		Title:   "Q",
		Answers: []string{"A", "B"},
	})
	if err == nil {
		t.Fatal("expected error for no recipient")
	}
}

// --- AC-48: GetPollResults success ---
func TestGetPollResults_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"voted_count":5,"answers":{"1":3,"2":2}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	result, err := c.GetPollResults(context.Background(), &PollResultsParams{
		ChatID:    "c1",
		MessageID: 42,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.VotedCount != 5 {
		t.Errorf("expected voted_count 5, got %d", result.VotedCount)
	}
	if result.Answers[1] != 3 {
		t.Errorf("expected answer 1 count 3, got %d", result.Answers[1])
	}
	if result.Answers[2] != 2 {
		t.Errorf("expected answer 2 count 2, got %d", result.Answers[2])
	}
}

// --- AC-49: GetPollResults with Login ---
func TestGetPollResults_WithLogin(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"voted_count":1,"answers":{"1":1}}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	result, err := c.GetPollResults(context.Background(), &PollResultsParams{
		Login:     "user1",
		MessageID: 42,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.VotedCount != 1 {
		t.Errorf("expected voted_count 1, got %d", result.VotedCount)
	}
}

// --- AC-48: Nil params ---
func TestGetPollResults_NilParams(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollResults(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil params")
	}
}

// --- AC-49: Zero message_id ---
func TestGetPollResults_ZeroMessageID(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollResults(context.Background(), &PollResultsParams{
		ChatID: "c1",
	})
	if err == nil {
		t.Fatal("expected error for zero message_id")
	}
}

// --- AC-49: No recipient ---
func TestGetPollResults_NoRecipient(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollResults(context.Background(), &PollResultsParams{
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error for no recipient")
	}
}

// --- AC-49: GetPollResults with optional params ---
func TestGetPollResults_WithOptionalParams(t *testing.T) {
	var capturedURL string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.String()
		return newTestResponse(200, `{"ok":true,"voted_count":1,"answers":{}}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d), WithBaseURL("http://localhost"))
	tid := ThreadID(99)
	_, err := c.GetPollResults(context.Background(), &PollResultsParams{
		ChatID:     "c1",
		MessageID:  42,
		InviteHash: "hash123",
		ThreadID:   &tid,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(capturedURL, "invite_hash=hash123") {
		t.Errorf("expected invite_hash in URL, got %s", capturedURL)
	}
	if !strings.Contains(capturedURL, "thread_id=99") {
		t.Errorf("expected thread_id in URL, got %s", capturedURL)
	}
}

// --- AC-50: GetPollVoters success ---
func TestGetPollVoters_Success(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":2,"cursor":0,"votes":[{"timestamp":123,"user":{"login":"u1"}}]}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	page, err := c.GetPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Votes) != 1 {
		t.Errorf("expected 1 vote, got %d", len(page.Votes))
	}
	if page.AnswerID != 1 {
		t.Errorf("expected answer_id 1, got %d", page.AnswerID)
	}
	if page.VotedCount != 2 {
		t.Errorf("expected voted_count 2, got %d", page.VotedCount)
	}
}

// --- AC-51: GetPollVoters with optional params ---
func TestGetPollVoters_WithOptionalParams(t *testing.T) {
	var capturedURL string
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.String()
		return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":0,"cursor":0,"votes":[]}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d), WithBaseURL("http://localhost"))
	limit := 20
	cursor := int64(50)
	_, err := c.GetPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
		Limit:     &limit,
		Cursor:    &cursor,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(capturedURL, "limit=20") {
		t.Errorf("expected limit=20 in URL, got %s", capturedURL)
	}
	if !strings.Contains(capturedURL, "cursor=50") {
		t.Errorf("expected cursor=50 in URL, got %s", capturedURL)
	}
}

// --- AC-50: Nil params ---
func TestGetPollVoters_NilParams(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollVoters(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil params")
	}
}

// --- AC-51: Missing required fields ---
func TestGetPollVoters_MissingRequired(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollVoters(context.Background(), &PollVotersParams{
		ChatID: "c1",
	})
	if err == nil {
		t.Fatal("expected error for missing message_id and answer_id")
	}
}

// --- AC-51: Missing only answer_id ---
func TestGetPollVoters_MissingAnswerID(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
	})
	if err == nil {
		t.Fatal("expected error for missing answer_id")
	}
}

// --- AC-52: GetAllPollVoters pagination ---
func TestGetAllPollVoters_Success(t *testing.T) {
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":2,"cursor":5,"votes":[{"timestamp":1,"user":{"login":"u1"}}]}`), nil
		}
		return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":2,"cursor":0,"votes":[{"timestamp":2,"user":{"login":"u2"}}]}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	votes, err := c.GetAllPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(votes) != 2 {
		t.Errorf("expected 2 votes, got %d", len(votes))
	}
	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
	if votes[0].User.Login != "u1" {
		t.Errorf("expected first vote from u1, got %s", votes[0].User.Login)
	}
	if votes[1].User.Login != "u2" {
		t.Errorf("expected second vote from u2, got %s", votes[1].User.Login)
	}
}

// --- AC-52: GetAllPollVoters single page (cursor=0 on first page) ---
func TestGetAllPollVoters_SinglePage(t *testing.T) {
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":1,"cursor":0,"votes":[{"timestamp":1,"user":{"login":"u1"}}]}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	votes, err := c.GetAllPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(votes) != 1 {
		t.Errorf("expected 1 vote, got %d", len(votes))
	}
	if callCount != 1 {
		t.Errorf("expected 1 call for single page, got %d", callCount)
	}
}

// --- AC-52: GetAllPollVoters empty results ---
func TestGetAllPollVoters_Empty(t *testing.T) {
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":0,"cursor":0,"votes":[]}`), nil
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	votes, err := c.GetAllPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(votes) != 0 {
		t.Errorf("expected 0 votes, got %d", len(votes))
	}
}

// --- AC-52: Nil params ---
func TestGetAllPollVoters_NilParams(t *testing.T) {
	c := NewClient("tok")
	_, err := c.GetAllPollVoters(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil params")
	}
}

// --- AC-52: GetAllPollVoters multiple pages ---
func TestGetAllPollVoters_ThreePages(t *testing.T) {
	callCount := 0
	d := &funcDoer{fn: func(req *http.Request) (*http.Response, error) {
		callCount++
		switch callCount {
		case 1:
			return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":3,"cursor":10,"votes":[{"timestamp":1,"user":{"login":"u1"}}]}`), nil
		case 2:
			return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":3,"cursor":20,"votes":[{"timestamp":2,"user":{"login":"u2"}}]}`), nil
		default:
			return newTestResponse(200, `{"ok":true,"answer_id":1,"voted_count":3,"cursor":0,"votes":[{"timestamp":3,"user":{"login":"u3"}}]}`), nil
		}
	}}
	c := NewClient("tok", WithHTTPDoer(d))
	votes, err := c.GetAllPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(votes) != 3 {
		t.Errorf("expected 3 votes, got %d", len(votes))
	}
	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

// --- AC-4: CreatePoll ok=false on HTTP 200 returns KindAPIError ---
func TestCreatePoll_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"invalid poll options"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q?",
		Answers: []string{"A", "B"},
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
	if apiErr.Description != "invalid poll options" {
		t.Errorf("expected description preserved, got %q", apiErr.Description)
	}
}

// --- AC-4: GetPollResults ok=false on HTTP 200 returns KindAPIError ---
func TestGetPollResults_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"poll expired"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.GetPollResults(context.Background(), &PollResultsParams{
		ChatID:    "c1",
		MessageID: 42,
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
	if apiErr.Description != "poll expired" {
		t.Errorf("expected description 'poll expired', got %q", apiErr.Description)
	}
}

// --- AC-4: GetPollVoters ok=false on HTTP 200 returns KindAPIError ---
func TestGetPollVoters_OKFalse_KindAPIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(200, `{"ok":false,"description":"no such poll"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.GetPollVoters(context.Background(), &PollVotersParams{
		ChatID:    "c1",
		MessageID: 42,
		AnswerID:  1,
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
	if apiErr.Description != "no such poll" {
		t.Errorf("expected description 'no such poll', got %q", apiErr.Description)
	}
}

// --- AC-45: CreatePoll API error ---
func TestCreatePoll_APIError(t *testing.T) {
	d := &mockDoer{
		responses: []*http.Response{
			newTestResponse(400, `{"ok":false,"description":"bad poll"}`),
		},
	}
	c := NewClient("tok", WithHTTPDoer(d))
	_, err := c.CreatePoll(context.Background(), &CreatePollRequest{
		ChatID:  "c1",
		Title:   "Q",
		Answers: []string{"A", "B"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
