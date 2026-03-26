package ymgo

import (
	"io"
	"time"
)

// ChatType represents the type of a chat.
type ChatType string

const (
	ChatTypePrivate ChatType = "private"
	ChatTypeGroup   ChatType = "group"
	ChatTypeChannel ChatType = "channel"
)

// ChatID is a typed identifier for a chat.
type ChatID string

// UserLogin is a typed identifier for a user login.
type UserLogin string

// MessageID is a typed identifier for a message.
type MessageID int64

// ThreadID is a typed identifier for a thread.
type ThreadID int64

// Chat represents a Yandex Messenger chat.
type Chat struct {
	ID             ChatID   `json:"id"`
	Type           ChatType `json:"type"`
	OrganizationID string   `json:"organization_id,omitempty"`
	Title          string   `json:"title,omitempty"`
	Description    string   `json:"description,omitempty"`
	IsChannel      bool     `json:"is_channel,omitempty"`
}

// Sender represents the author of a message.
type Sender struct {
	ID          string    `json:"id,omitempty"`
	Login       UserLogin `json:"login"`
	Name        string    `json:"name,omitempty"`
	DisplayName string    `json:"display_name,omitempty"`
	Robot       *bool     `json:"robot,omitempty"`
}

// ForwardInfo contains information about a forwarded message.
type ForwardInfo struct {
	From      *Sender   `json:"from,omitempty"`
	Chat      *Chat     `json:"chat,omitempty"`
	MessageID MessageID `json:"message_id,omitempty"`
}

// Sticker represents a sticker attachment.
type Sticker struct {
	ID    string `json:"id,omitempty"`
	Emoji string `json:"emoji,omitempty"`
}

// Image represents an image attachment.
type Image struct {
	ID     string `json:"id,omitempty"`
	URL    string `json:"url,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// File represents a file attachment.
type File struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Size     int64  `json:"size,omitempty"`
	URL      string `json:"url,omitempty"`
}

// Message represents a message in a chat.
type Message struct {
	ID        MessageID    `json:"message_id"`
	Chat      Chat         `json:"chat"`
	From      Sender       `json:"from"`
	Text      string       `json:"text,omitempty"`
	CreatedAt string       `json:"created_at,omitempty"`
	Timestamp int64        `json:"timestamp,omitempty"`
	ThreadID  *ThreadID    `json:"thread_id,omitempty"`
	Forward   *ForwardInfo `json:"forward,omitempty"`
	Sticker   *Sticker     `json:"sticker,omitempty"`
	Image     *Image       `json:"image,omitempty"`
	Gallery   []Image      `json:"gallery,omitempty"`
	Document  *File        `json:"document,omitempty"`
}

// ParseTime converts the CreatedAt field from RFC3339 to time.Time.
func (m *Message) ParseTime() (time.Time, error) {
	return time.Parse(time.RFC3339, m.CreatedAt)
}

// Update represents an incoming update from the Yandex Messenger Bot API.
type Update struct {
	UpdateID  int64        `json:"update_id"`
	Chat      *Chat        `json:"chat,omitempty"`
	From      *Sender      `json:"from,omitempty"`
	Text      string       `json:"text,omitempty"`
	Timestamp int64        `json:"timestamp,omitempty"`
	MessageID MessageID    `json:"message_id,omitempty"`
	ThreadID  *ThreadID    `json:"thread_id,omitempty"`
	Forward   *ForwardInfo `json:"forward,omitempty"`
	Sticker   *Sticker     `json:"sticker,omitempty"`
	Image     *Image       `json:"image,omitempty"`
	Gallery   []Image      `json:"gallery,omitempty"`
	Document  *File        `json:"document,omitempty"`
}

// ToMessage converts an Update to a Message by promoting its fields.
// It is nil-safe: if u.Chat or u.From is nil, the corresponding Message
// field will be zero-valued (unlike ymsdk which panics on nil dereference).
func (u *Update) ToMessage() *Message {
	if u == nil {
		return nil
	}

	m := &Message{
		ID:        u.MessageID,
		Text:      u.Text,
		Timestamp: u.Timestamp,
		ThreadID:  u.ThreadID,
		Forward:   u.Forward,
		Sticker:   u.Sticker,
		Image:     u.Image,
		Gallery:   u.Gallery,
		Document:  u.Document,
	}
	if u.Chat != nil {
		m.Chat = *u.Chat
	}
	if u.From != nil {
		m.From = *u.From
	}
	return m
}

// UserRef identifies a user by login for chat membership operations.
type UserRef struct {
	Login UserLogin `json:"login"`
}

// UserLink contains links associated with a user.
type UserLink struct {
	ID       string `json:"id"`
	ChatLink string `json:"chat_link"`
	CallLink string `json:"call_link"`
}

// PollResult contains the results of a poll.
type PollResult struct {
	VotedCount int         `json:"voted_count"`
	Answers    map[int]int `json:"answers"`
}

// Vote represents a single vote in a poll.
type Vote struct {
	Timestamp int64   `json:"timestamp"`
	User      UserRef `json:"user"`
}

// PollVotersPage represents a page of poll voters.
type PollVotersPage struct {
	AnswerID   int    `json:"answer_id"`
	VotedCount int    `json:"voted_count"`
	Cursor     int64  `json:"cursor"`
	Votes      []Vote `json:"votes"`
}

// BotSelf contains the bot's own information.
type BotSelf struct {
	ID            string    `json:"id"`
	DisplayName   string    `json:"display_name"`
	WebhookURL    *string   `json:"webhook_url,omitempty"`
	Organizations []int64   `json:"organizations,omitempty"`
	Login         UserLogin `json:"login"`
}

// FilePart represents a file to be uploaded as part of a multipart request.
type FilePart struct {
	Reader   io.Reader
	Filename string
}

// FileMeta contains metadata about a downloaded file.
type FileMeta struct {
	FileID        string
	ContentType   string
	ContentLength int64
}

// InlineKeyboardButton represents a button in an inline keyboard.
type InlineKeyboardButton struct {
	Text       string `json:"text"`
	CallbackID string `json:"callback_id,omitempty"`
	URL        string `json:"url,omitempty"`
}
