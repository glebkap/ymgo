# ymgo

Go client for [Yandex Messenger Bot API](https://yandex.ru/dev/messenger/doc/ru/).

## Features

- Zero external dependencies (stdlib only)
- Thread-safe — safe for concurrent use from multiple goroutines
- Context support in all API methods
- Retry with exponential backoff and rate-limit handling
- Long-polling loop with error recovery callback
- Multipart file uploads (files, images, galleries)
- Structured error handling with `errors.Is` / `errors.As`

## Install

```bash
go get github.com/glebkap/ymgo
```

Requires Go 1.20+.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/glebkap/ymgo"
)

func main() {
	client := ymgo.NewClient("your-oauth-token")

	msg, err := client.SendMessage(context.Background(), &ymgo.SendMessageRequest{
		ChatID: "chat-id",
		Text:   "Hello from ymgo!",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Sent message %d\n", msg.ID)
}
```

## Polling for updates

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

err := client.PollLoop(ctx, &ymgo.GetUpdatesParams{
	PollInterval: 2 * time.Second,
	OnError: func(err error) bool {
		log.Println("transient error:", err)
		return true // continue polling
	},
}, func(ctx context.Context, u ymgo.Update) error {
	fmt.Printf("Update %d: %s\n", u.UpdateID, u.Text)
	return nil
})
```

## Sending files

```go
f, _ := os.Open("document.pdf")
defer f.Close()

msg, err := client.SendFile(ctx, &ymgo.SendFileRequest{
	ChatID:   "chat-id",
	Document: f,
	Filename: "document.pdf",
})
```

## Configuration

```go
client := ymgo.NewClient("token",
	ymgo.WithBaseURL("https://custom-api.example.com"),
	ymgo.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}),
	ymgo.WithRetryStrategy(ymgo.RetryConfig{
		MaxAttempts:       3,
		InitialBackoff:    time.Second,
		MaxBackoff:        30 * time.Second,
		RetryHTTPStatuses: []int{500, 502, 503, 504},
	}),
	ymgo.WithRateLimitHandling(ymgo.RateLimitConfig{
		UseRetryAfter:  true,
		DefaultBackoff: 2 * time.Second,
	}),
	ymgo.WithLogger(ymgolog.NewWriterLogger(os.Stderr, ymgolog.DEBUG)),
)
```

## Error handling

```go
var apiErr *ymgo.APIError
if errors.As(err, &apiErr) {
	fmt.Printf("API error: kind=%d status=%d desc=%s\n",
		apiErr.Kind, apiErr.HTTPStatus, apiErr.Description)
}

if errors.Is(err, ymgo.ErrRateLimited) {
	// handle rate limit
}

if errors.Is(err, ymgo.ErrAPIError) {
	// HTTP 200 but ok=false
}
```

## API methods

| Method | Description |
|--------|-------------|
| `SendMessage` | Send text message |
| `SendFile` | Send file attachment |
| `SendImage` | Send image |
| `SendGallery` | Send image gallery |
| `DeleteMessage` | Delete a message |
| `GetFile` | Download file by ID |
| `CreateChat` | Create chat or channel |
| `UpdateMembers` | Add/remove chat members |
| `CreatePoll` | Create a poll |
| `GetPollResults` | Get poll results |
| `GetPollVoters` | Get poll voters (paginated) |
| `GetAllPollVoters` | Get all poll voters |
| `GetUpdates` | Fetch pending updates |
| `PollLoop` | Long-polling loop |
| `GetUserLink` | Get user chat/call links |
| `UpdateSelf` | Update bot settings |

## License

MIT
