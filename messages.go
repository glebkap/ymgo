package ymgo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

// SendMessageRequest is the request body for SendMessage.
type SendMessageRequest struct {
	ChatID        ChatID    `json:"chat_id,omitempty"`
	Login         UserLogin `json:"login,omitempty"`
	Text          string    `json:"text"`
	MarkImportant bool      `json:"mark_important,omitempty"`
	// ReplyToMessageID is the string identifier of the message to reply to.
	// Note: this is a string, not MessageID (int64), as the API expects a
	// string identifier for reply references.
	ReplyToMessageID string `json:"reply_to_message_id,omitempty"`
	InlineKeyboard   [][]InlineKeyboardButton `json:"inline_keyboard,omitempty"`
	ThreadID         *ThreadID              `json:"thread_id,omitempty"`
}

// SendFileRequest is the request for sending a file attachment.
type SendFileRequest struct {
	ChatID   ChatID
	Login    UserLogin
	ThreadID *ThreadID
	Document io.Reader
	Filename string
}

// SendImageRequest is the request for sending an image attachment.
type SendImageRequest struct {
	ChatID   ChatID
	Login    UserLogin
	ThreadID *ThreadID
	Image    io.Reader
	Filename string
}

// SendGalleryRequest is the request for sending a gallery of images.
type SendGalleryRequest struct {
	ChatID   ChatID
	Login    UserLogin
	ThreadID *ThreadID
	Images   []FilePart
}

// DeleteMessageRequest is the request for deleting a message.
type DeleteMessageRequest struct {
	ChatID    ChatID    `json:"chat_id,omitempty"`
	Login     UserLogin `json:"login,omitempty"`
	MessageID MessageID `json:"message_id"`
	ThreadID  *ThreadID `json:"thread_id,omitempty"`
}

// SendMessage sends a text message to a chat or user.
// POST /bot/v1/messages/sendText
func (c *Client) SendMessage(ctx context.Context, req *SendMessageRequest) (*Message, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return nil, err
	}
	if req.Text == "" {
		return nil, fmt.Errorf("%w: text is required", ErrValidation)
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/messages/sendText", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK      bool     `json:"ok"`
		Message *Message `json:"message"`
		// Flat fields returned by the API for channel messages (no "message" wrapper).
		MessageID MessageID `json:"message_id"`
		Chat      Chat      `json:"chat"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode sendText response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, fmt.Errorf("%w: ok=false", ErrInvalidResponse)
	}
	if parsed.Message != nil {
		return parsed.Message, nil
	}
	// Channel responses return message_id and chat at the top level.
	if parsed.MessageID != 0 {
		return &Message{
			ID:   parsed.MessageID,
			Chat: parsed.Chat,
		}, nil
	}
	return nil, fmt.Errorf("%w: ok=true but no message data", ErrInvalidResponse)
}

// SendFile sends a file attachment via multipart/form-data.
// POST /bot/v1/messages/sendFile/
func (c *Client) SendFile(ctx context.Context, req *SendFileRequest) (*Message, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return nil, err
	}
	if req.Document == nil {
		return nil, fmt.Errorf("%w: document is required", ErrValidation)
	}
	if req.Filename == "" {
		return nil, fmt.Errorf("%w: filename is required", ErrValidation)
	}

	payload, contentType, err := buildSingleFilePayload(
		req.ChatID, req.Login, req.ThreadID, "document", req.Filename, req.Document,
	)
	if err != nil {
		return nil, err
	}
	return c.doMultipartMessage(ctx, "/bot/v1/messages/sendFile/", contentType, payload)
}

// SendImage sends an image attachment via multipart/form-data.
// POST /bot/v1/messages/sendImage/
func (c *Client) SendImage(ctx context.Context, req *SendImageRequest) (*Message, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return nil, err
	}
	if req.Image == nil {
		return nil, fmt.Errorf("%w: image is required", ErrValidation)
	}
	if req.Filename == "" {
		return nil, fmt.Errorf("%w: filename is required", ErrValidation)
	}

	payload, contentType, err := buildSingleFilePayload(
		req.ChatID, req.Login, req.ThreadID, "image", req.Filename, req.Image,
	)
	if err != nil {
		return nil, err
	}
	return c.doMultipartMessage(ctx, "/bot/v1/messages/sendImage/", contentType, payload)
}

// SendGallery sends a gallery of images via multipart/form-data.
// POST /bot/v1/messages/sendGallery/
func (c *Client) SendGallery(ctx context.Context, req *SendGalleryRequest) (*Message, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return nil, err
	}
	if len(req.Images) == 0 {
		return nil, fmt.Errorf("%w: at least one image is required", ErrValidation)
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if req.ChatID != "" {
		if err := writer.WriteField("chat_id", string(req.ChatID)); err != nil {
			return nil, err
		}
	}
	if req.Login != "" {
		if err := writer.WriteField("login", string(req.Login)); err != nil {
			return nil, err
		}
	}
	if req.ThreadID != nil {
		if err := writer.WriteField("thread_id", fmt.Sprintf("%d", *req.ThreadID)); err != nil {
			return nil, err
		}
	}
	for i, img := range req.Images {
		if img.Reader == nil || img.Filename == "" {
			return nil, fmt.Errorf("%w: image %d missing reader or filename", ErrValidation, i)
		}
		safeName := sanitizeFilename(img.Filename)
		headers := textproto.MIMEHeader{}
		headers.Set("Content-Disposition",
			mime.FormatMediaType("form-data", map[string]string{"name": "images", "filename": safeName}))
		headers.Set("Content-Type", "application/octet-stream")
		part, err := writer.CreatePart(headers)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(part, img.Reader); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	return c.doMultipartMessage(ctx, "/bot/v1/messages/sendGallery/", writer.FormDataContentType(), buf.Bytes())
}

// DeleteMessage deletes a message from a chat.
// POST /bot/v1/messages/delete/
//
// Note: MessageID=0 is rejected by validation. The zero value of MessageID (int64)
// cannot be used to delete a message.
func (c *Client) DeleteMessage(ctx context.Context, req *DeleteMessageRequest) error {
	if req == nil {
		return fmt.Errorf("%w: request is nil", ErrValidation)
	}
	if err := validateRecipient(req.ChatID, req.Login); err != nil {
		return err
	}
	if req.MessageID == 0 {
		return fmt.Errorf("%w: message_id is required", ErrValidation)
	}

	resp, err := c.doJSON(ctx, http.MethodPost, "/bot/v1/messages/delete/", req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return fmt.Errorf("%w: decode delete response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      http.MethodPost,
			Endpoint:    "/bot/v1/messages/delete/",
		}
	}
	return nil
}

// GetFile downloads a file by its ID.
// GET /bot/v1/messages/getFile/?file_id=...
// The caller must close the returned io.ReadCloser.
func (c *Client) GetFile(ctx context.Context, fileID string) (io.ReadCloser, *FileMeta, error) {
	if fileID == "" {
		return nil, nil, fmt.Errorf("%w: file_id is required", ErrValidation)
	}
	path := "/bot/v1/messages/getFile/?file_id=" + url.QueryEscape(fileID)
	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, nil, err
	}

	meta := &FileMeta{
		FileID:        fileID,
		ContentType:   resp.Header.Get("Content-Type"),
		ContentLength: resp.ContentLength,
	}

	if strings.HasPrefix(meta.ContentType, "application/json") {
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, nil, fmt.Errorf("%w: read getFile response: %w", ErrInvalidResponse, readErr)
		}
		var parsed struct {
			OK          bool   `json:"ok"`
			Description string `json:"description"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, nil, fmt.Errorf("%w: decode getFile response: %w", ErrInvalidResponse, err)
		}
		if !parsed.OK {
			return nil, nil, &APIError{
				Kind:        KindAPIError,
				HTTPStatus:  resp.StatusCode,
				Description: parsed.Description,
				Method:      http.MethodGet,
				Endpoint:    "/bot/v1/messages/getFile/",
			}
		}
		// ok=true: return full raw body as ReadCloser so the caller
		// receives the complete response data.
		return io.NopCloser(bytes.NewReader(raw)), meta, nil
	}

	return resp.Body, meta, nil
}

// doMultipartMessage is a helper that sends a multipart request and parses the
// standard message response.
func (c *Client) doMultipartMessage(ctx context.Context, path, contentType string, payload []byte) (*Message, error) {
	resp, err := c.doMultipart(ctx, path, contentType, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK          bool      `json:"ok"`
		Message     *Message  `json:"message"`
		MessageID   MessageID `json:"message_id"`
		Description string    `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode multipart response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, &APIError{
			Kind:        KindAPIError,
			HTTPStatus:  resp.StatusCode,
			Description: parsed.Description,
			Method:      "POST",
			Endpoint:    path,
		}
	}
	if parsed.Message != nil {
		return parsed.Message, nil
	}
	if parsed.MessageID != 0 {
		return &Message{ID: parsed.MessageID}, nil
	}
	return nil, fmt.Errorf("%w: message missing", ErrInvalidResponse)
}

// validateRecipient ensures exactly one of chatID or login is provided.
func validateRecipient(chatID ChatID, login UserLogin) error {
	hasChat := chatID != ""
	hasLogin := login != ""
	if !hasChat && !hasLogin {
		return fmt.Errorf("%w: either chat_id or login is required", ErrValidation)
	}
	if hasChat && hasLogin {
		return fmt.Errorf("%w: only one of chat_id or login must be set", ErrValidation)
	}
	return nil
}

// sanitizeFilename removes control characters (U+0000..U+001F) from a filename
// to prevent header injection in multipart Content-Disposition headers.
func sanitizeFilename(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// buildSingleFilePayload builds a multipart form body for a single file upload.
func buildSingleFilePayload(
	chatID ChatID, login UserLogin, threadID *ThreadID,
	field, filename string, reader io.Reader,
) ([]byte, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	if chatID != "" {
		if err := writer.WriteField("chat_id", string(chatID)); err != nil {
			return nil, "", err
		}
	}
	if login != "" {
		if err := writer.WriteField("login", string(login)); err != nil {
			return nil, "", err
		}
	}
	if threadID != nil {
		if err := writer.WriteField("thread_id", fmt.Sprintf("%d", *threadID)); err != nil {
			return nil, "", err
		}
	}

	safeName := sanitizeFilename(filename)
	headers := textproto.MIMEHeader{}
	headers.Set("Content-Disposition",
		mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": safeName}))
	headers.Set("Content-Type", "application/octet-stream")
	part, err := writer.CreatePart(headers)
	if err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(part, reader); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}

	return buf.Bytes(), writer.FormDataContentType(), nil
}
