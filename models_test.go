package ymgo

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// --- AC-56: Update.ToMessage() conversion ---
func TestUpdate_ToMessage(t *testing.T) {
	chat := &Chat{ID: "chat1", Title: "Test"}
	from := &Sender{Login: "user1"}
	tid := ThreadID(42)
	u := &Update{
		UpdateID:  1,
		Chat:      chat,
		From:      from,
		Text:      "hello",
		Timestamp: 1234567890,
		MessageID: 100,
		ThreadID:  &tid,
	}

	m := u.ToMessage()
	if m == nil {
		t.Fatal("expected non-nil Message")
	}
	if m.ID != 100 {
		t.Errorf("expected message ID 100, got %d", m.ID)
	}
	if m.Chat.ID != "chat1" {
		t.Errorf("expected chat ID chat1, got %s", m.Chat.ID)
	}
	if m.From.Login != "user1" {
		t.Errorf("expected from login user1, got %s", m.From.Login)
	}
	if m.Text != "hello" {
		t.Errorf("expected text hello, got %s", m.Text)
	}
	if m.ThreadID == nil || *m.ThreadID != 42 {
		t.Errorf("expected thread_id 42")
	}
	if m.Timestamp != 1234567890 {
		t.Errorf("expected timestamp 1234567890, got %d", m.Timestamp)
	}
}

// --- AC-56: ToMessage on nil ---
func TestUpdate_ToMessage_Nil(t *testing.T) {
	var u *Update
	if u.ToMessage() != nil {
		t.Fatal("expected nil for nil Update")
	}
}

// --- AC-56: ToMessage with nil Chat/From ---
func TestUpdate_ToMessage_NilFields(t *testing.T) {
	u := &Update{
		UpdateID:  1,
		Text:      "test",
		MessageID: 50,
	}
	m := u.ToMessage()
	if m == nil {
		t.Fatal("expected non-nil Message")
	}
	if m.ID != 50 {
		t.Errorf("expected message ID 50, got %d", m.ID)
	}
	// Zero-value Chat and Sender when nil
	if m.Chat.ID != "" {
		t.Errorf("expected empty chat ID, got %s", m.Chat.ID)
	}
	if m.From.Login != "" {
		t.Errorf("expected empty from login, got %s", m.From.Login)
	}
}

// --- AC-56: ToMessage copies all attachment fields ---
func TestUpdate_ToMessage_WithAttachments(t *testing.T) {
	sticker := &Sticker{ID: "s1", Emoji: "🎉"}
	image := &Image{ID: "img1", URL: "https://img.url"}
	doc := &File{ID: "f1", Name: "test.pdf"}
	forward := &ForwardInfo{Chat: &Chat{ID: "fwd-chat"}, MessageID: 55}
	gallery := []Image{{ID: "g1"}, {ID: "g2"}}
	u := &Update{
		UpdateID:  1,
		MessageID: 100,
		Sticker:   sticker,
		Image:     image,
		Document:  doc,
		Forward:   forward,
		Gallery:   gallery,
	}

	m := u.ToMessage()
	if m.Sticker == nil || m.Sticker.ID != "s1" {
		t.Error("expected sticker to be copied")
	}
	if m.Image == nil || m.Image.ID != "img1" {
		t.Error("expected image to be copied")
	}
	if m.Document == nil || m.Document.ID != "f1" {
		t.Error("expected document to be copied")
	}
	if m.Forward == nil || m.Forward.MessageID != 55 {
		t.Error("expected forward to be copied")
	}
	if len(m.Gallery) != 2 {
		t.Errorf("expected 2 gallery images, got %d", len(m.Gallery))
	}
}

// --- AC-57: Message.ParseTime() ---
func TestMessage_ParseTime(t *testing.T) {
	m := &Message{CreatedAt: "2024-01-15T10:30:00Z"}
	tm, err := m.ParseTime()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	if !tm.Equal(expected) {
		t.Errorf("expected %v, got %v", expected, tm)
	}
}

// --- AC-57: ParseTime with timezone offset ---
func TestMessage_ParseTime_WithTimezone(t *testing.T) {
	m := &Message{CreatedAt: "2024-06-15T14:30:00+03:00"}
	tm, err := m.ParseTime()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tm.UTC().Hour() != 11 {
		t.Errorf("expected 11 UTC, got %d", tm.UTC().Hour())
	}
}

// --- AC-57: ParseTime invalid ---
func TestMessage_ParseTime_Invalid(t *testing.T) {
	m := &Message{CreatedAt: "not-a-date"}
	_, err := m.ParseTime()
	if err == nil {
		t.Fatal("expected error for invalid date")
	}
}

// --- AC-57: ParseTime empty ---
func TestMessage_ParseTime_Empty(t *testing.T) {
	m := &Message{}
	_, err := m.ParseTime()
	if err == nil {
		t.Fatal("expected error for empty created_at")
	}
}

// --- AC-54: ChatType constants ---
func TestChatType_Constants(t *testing.T) {
	if ChatTypePrivate != "private" {
		t.Errorf("expected 'private', got %s", ChatTypePrivate)
	}
	if ChatTypeGroup != "group" {
		t.Errorf("expected 'group', got %s", ChatTypeGroup)
	}
	if ChatTypeChannel != "channel" {
		t.Errorf("expected 'channel', got %s", ChatTypeChannel)
	}
}

// --- AC-53: Named types ---
func TestNamedTypes(t *testing.T) {
	var chatID ChatID = "chat-123"
	var login UserLogin = "user-abc"
	var msgID MessageID = 42
	var threadID ThreadID = 7
	var chatType ChatType = "group"

	if string(chatID) != "chat-123" {
		t.Errorf("ChatID string conversion failed")
	}
	if string(login) != "user-abc" {
		t.Errorf("UserLogin string conversion failed")
	}
	if int64(msgID) != 42 {
		t.Errorf("MessageID int64 conversion failed")
	}
	if int64(threadID) != 7 {
		t.Errorf("ThreadID int64 conversion failed")
	}
	if string(chatType) != "group" {
		t.Errorf("ChatType string conversion failed")
	}
}

// --- AC-58: Message JSON tags match API ---
func TestMessage_JSONTags(t *testing.T) {
	m := Message{
		ID:   42,
		Text: "hello",
		Chat: Chat{ID: "c1"},
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"message_id":42`) {
		t.Errorf("expected message_id in JSON, got: %s", s)
	}
	if !strings.Contains(s, `"text":"hello"`) {
		t.Errorf("expected text in JSON, got: %s", s)
	}
}

// --- AC-58: Update JSON tags ---
func TestUpdate_JSONTags(t *testing.T) {
	u := Update{UpdateID: 99, Text: "test"}
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"update_id":99`) {
		t.Errorf("expected update_id in JSON, got: %s", s)
	}
}

// --- AC-55, AC-58: Chat JSON serialization ---
func TestChat_JSONSerialization(t *testing.T) {
	chat := Chat{
		ID:          "c1",
		Type:        ChatTypeGroup,
		Title:       "My Chat",
		Description: "A test chat",
		IsChannel:   true,
	}
	data, err := json.Marshal(chat)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	s := string(data)
	for _, want := range []string{`"id":"c1"`, `"type":"group"`, `"title":"My Chat"`, `"description":"A test chat"`, `"is_channel":true`} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON %q missing %q", s, want)
		}
	}
}

// --- AC-55, AC-58: Chat JSON deserialization ---
func TestChat_JSONDeserialization(t *testing.T) {
	data := `{"id":"c2","type":"channel","title":"Chan","organization_id":"org1","is_channel":true}`
	var chat Chat
	if err := json.Unmarshal([]byte(data), &chat); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if chat.ID != "c2" {
		t.Errorf("expected id c2, got %s", chat.ID)
	}
	if chat.Type != ChatTypeChannel {
		t.Errorf("expected type channel, got %s", chat.Type)
	}
	if chat.OrganizationID != "org1" {
		t.Errorf("expected org_id org1, got %s", chat.OrganizationID)
	}
}

// --- AC-55: Sender JSON ---
func TestSender_JSON(t *testing.T) {
	robotTrue := true
	s := Sender{ID: "u1", Login: "alice", Name: "Alice", DisplayName: "Alice A", Robot: &robotTrue}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	str := string(data)
	if !strings.Contains(str, `"login":"alice"`) {
		t.Errorf("expected login in JSON, got: %s", str)
	}
	if !strings.Contains(str, `"robot":true`) {
		t.Errorf("expected robot in JSON, got: %s", str)
	}
}

// --- AC-55: Message JSON deserialization ---
func TestMessage_JSONDeserialization(t *testing.T) {
	data := `{"message_id":42,"text":"hello","chat":{"id":"c1","type":"private"},"from":{"login":"user1"},"created_at":"2024-01-01T00:00:00Z","timestamp":1704067200}`
	var m Message
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if m.ID != 42 {
		t.Errorf("expected id 42, got %d", m.ID)
	}
	if m.Text != "hello" {
		t.Errorf("expected text hello, got %s", m.Text)
	}
	if m.Chat.ID != "c1" {
		t.Errorf("expected chat id c1, got %s", m.Chat.ID)
	}
	if m.From.Login != "user1" {
		t.Errorf("expected from login user1, got %s", m.From.Login)
	}
	if m.CreatedAt != "2024-01-01T00:00:00Z" {
		t.Errorf("expected created_at, got %s", m.CreatedAt)
	}
}

// --- AC-55: Update JSON deserialization ---
func TestUpdate_JSONDeserialization(t *testing.T) {
	data := `{"update_id":5,"text":"msg","timestamp":1234,"message_id":10,"chat":{"id":"c1"},"from":{"login":"u1"}}`
	var u Update
	if err := json.Unmarshal([]byte(data), &u); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if u.UpdateID != 5 {
		t.Errorf("expected update_id 5, got %d", u.UpdateID)
	}
	if u.Text != "msg" {
		t.Errorf("expected text msg, got %s", u.Text)
	}
	if u.Chat == nil || u.Chat.ID != "c1" {
		t.Error("expected chat with id c1")
	}
}

// --- AC-55: PollResult JSON ---
func TestPollResult_JSON(t *testing.T) {
	pr := PollResult{VotedCount: 10, Answers: map[int]int{1: 5, 2: 5}}
	data, err := json.Marshal(pr)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if !strings.Contains(string(data), `"voted_count":10`) {
		t.Errorf("expected voted_count in JSON, got %s", string(data))
	}
}

// --- AC-55: Vote JSON ---
func TestVote_JSON(t *testing.T) {
	v := Vote{Timestamp: 123, User: UserRef{Login: "u1"}}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if !strings.Contains(string(data), `"timestamp":123`) {
		t.Errorf("expected timestamp in JSON, got %s", string(data))
	}
	if !strings.Contains(string(data), `"login":"u1"`) {
		t.Errorf("expected login in JSON, got %s", string(data))
	}
}

// --- AC-55: PollVotersPage JSON ---
func TestPollVotersPage_JSON(t *testing.T) {
	data := `{"answer_id":1,"voted_count":3,"cursor":42,"votes":[{"timestamp":1,"user":{"login":"a"}}]}`
	var page PollVotersPage
	if err := json.Unmarshal([]byte(data), &page); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if page.AnswerID != 1 {
		t.Errorf("expected answer_id 1, got %d", page.AnswerID)
	}
	if page.Cursor != 42 {
		t.Errorf("expected cursor 42, got %d", page.Cursor)
	}
	if len(page.Votes) != 1 {
		t.Errorf("expected 1 vote, got %d", len(page.Votes))
	}
}

// --- AC-55: BotSelf JSON ---
func TestBotSelf_JSON(t *testing.T) {
	webhookURL := "https://example.com/hook"
	bot := BotSelf{
		ID:            "bot1",
		DisplayName:   "MyBot",
		WebhookURL:    &webhookURL,
		Organizations: []int64{1, 2},
		Login:         "bot-login",
	}
	data, err := json.Marshal(bot)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"id":"bot1"`) {
		t.Errorf("expected id, got %s", s)
	}
	if !strings.Contains(s, `"webhook_url":"https://example.com/hook"`) {
		t.Errorf("expected webhook_url, got %s", s)
	}
	if !strings.Contains(s, `"login":"bot-login"`) {
		t.Errorf("expected login, got %s", s)
	}
}

// --- AC-55: UserLink JSON ---
func TestUserLink_JSON(t *testing.T) {
	data := `{"id":"u1","chat_link":"https://chat","call_link":"https://call"}`
	var link UserLink
	if err := json.Unmarshal([]byte(data), &link); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if link.ID != "u1" {
		t.Errorf("expected id u1, got %s", link.ID)
	}
	if link.ChatLink != "https://chat" {
		t.Errorf("expected chat_link, got %s", link.ChatLink)
	}
	if link.CallLink != "https://call" {
		t.Errorf("expected call_link, got %s", link.CallLink)
	}
}

// --- AC-55: UserRef JSON ---
func TestUserRef_JSON(t *testing.T) {
	ref := UserRef{Login: "alice"}
	data, err := json.Marshal(ref)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if !strings.Contains(string(data), `"login":"alice"`) {
		t.Errorf("expected login, got %s", string(data))
	}
}

// --- AC-55: InlineKeyboardButton JSON ---
func TestInlineKeyboardButton_JSON(t *testing.T) {
	btn := InlineKeyboardButton{Text: "Click", CallbackID: "cb1", URL: "https://example.com"}
	data, err := json.Marshal(btn)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, `"text":"Click"`) {
		t.Errorf("expected text, got %s", s)
	}
	if !strings.Contains(s, `"callback_id":"cb1"`) {
		t.Errorf("expected callback_id, got %s", s)
	}
}

// --- AC-55: FileMeta fields ---
func TestFileMeta_Fields(t *testing.T) {
	meta := FileMeta{
		FileID:        "f123",
		ContentType:   "application/pdf",
		ContentLength: 1024,
	}
	if meta.FileID != "f123" {
		t.Errorf("expected FileID f123, got %s", meta.FileID)
	}
	if meta.ContentType != "application/pdf" {
		t.Errorf("expected ContentType application/pdf, got %s", meta.ContentType)
	}
	if meta.ContentLength != 1024 {
		t.Errorf("expected ContentLength 1024, got %d", meta.ContentLength)
	}
}

// --- AC-55: ForwardInfo JSON ---
func TestForwardInfo_JSON(t *testing.T) {
	data := `{"from":{"login":"fwd_user"},"chat":{"id":"fwd_chat"},"message_id":999}`
	var fi ForwardInfo
	if err := json.Unmarshal([]byte(data), &fi); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if fi.From == nil || fi.From.Login != "fwd_user" {
		t.Error("expected from with login fwd_user")
	}
	if fi.Chat == nil || fi.Chat.ID != "fwd_chat" {
		t.Error("expected chat with id fwd_chat")
	}
	if fi.MessageID != 999 {
		t.Errorf("expected message_id 999, got %d", fi.MessageID)
	}
}

// --- AC-55: Sticker, Image, File JSON ---
func TestAttachments_JSON(t *testing.T) {
	// Sticker
	sData := `{"id":"s1","emoji":"😀"}`
	var sticker Sticker
	if err := json.Unmarshal([]byte(sData), &sticker); err != nil {
		t.Fatalf("unmarshal sticker error: %v", err)
	}
	if sticker.ID != "s1" || sticker.Emoji != "😀" {
		t.Error("sticker unmarshal failed")
	}

	// Image
	iData := `{"id":"i1","url":"https://img","width":100,"height":200}`
	var img Image
	if err := json.Unmarshal([]byte(iData), &img); err != nil {
		t.Fatalf("unmarshal image error: %v", err)
	}
	if img.Width != 100 || img.Height != 200 {
		t.Error("image unmarshal failed")
	}

	// File
	fData := `{"id":"f1","name":"test.pdf","mime_type":"application/pdf","size":1024,"url":"https://file"}`
	var file File
	if err := json.Unmarshal([]byte(fData), &file); err != nil {
		t.Fatalf("unmarshal file error: %v", err)
	}
	if file.Name != "test.pdf" || file.Size != 1024 {
		t.Error("file unmarshal failed")
	}
}

// --- AC-8: FilePart.Reader is io.Reader (not anonymous interface) ---
func TestFilePart_ReaderIsIOReader(t *testing.T) {
	// Verify that FilePart.Reader accepts standard io.Reader implementations
	var r io.Reader = strings.NewReader("test data")
	fp := FilePart{
		Reader:   r,
		Filename: "test.txt",
	}
	// Read from the FilePart.Reader to verify it works as io.Reader
	data, err := io.ReadAll(fp.Reader)
	if err != nil {
		t.Fatalf("unexpected error reading from FilePart.Reader: %v", err)
	}
	if string(data) != "test data" {
		t.Errorf("expected 'test data', got %q", string(data))
	}
}
