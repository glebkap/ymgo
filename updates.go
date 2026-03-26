package ymgo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/glebkap/ymgo/log"
)

// GetUpdatesParams configures the GetUpdates request.
type GetUpdatesParams struct {
	Limit        *int
	Offset       *int64
	PollInterval time.Duration // Sleep between PollLoop iterations; defaults to 1s.
	// OnError is called when GetUpdates returns an error during PollLoop.
	// If OnError returns true, PollLoop continues after a sleep interval.
	// If OnError returns false or OnError is nil, PollLoop stops and returns the error.
	// The callback should implement circuit-breaker or max-retry logic to avoid
	// infinite loops on persistent errors.
	OnError func(error) bool
}

// GetUpdates fetches pending updates from the API.
// GET /bot/v1/messages/getUpdates?limit=&offset=
// Returns the list of updates and the next offset value.
func (c *Client) GetUpdates(ctx context.Context, params *GetUpdatesParams) ([]Update, int64, error) {
	path := "/bot/v1/messages/getUpdates"
	q := url.Values{}
	if params != nil {
		if params.Limit != nil {
			q.Set("limit", strconv.Itoa(*params.Limit))
		}
		if params.Offset != nil {
			q.Set("offset", strconv.FormatInt(*params.Offset, 10))
		}
	}
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}

	resp, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var parsed struct {
		OK         bool     `json:"ok"`
		Updates    []Update `json:"updates"`
		NextOffset int64    `json:"next_offset"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, 0, fmt.Errorf("%w: decode getUpdates response: %w", ErrInvalidResponse, err)
	}
	if !parsed.OK {
		return nil, 0, fmt.Errorf("%w: ok=false", ErrInvalidResponse)
	}

	nextOffset := parsed.NextOffset
	if nextOffset == 0 {
		var currentOffset *int64
		if params != nil {
			currentOffset = params.Offset
		}
		nextOffset = calculateNextOffset(parsed.Updates, currentOffset)
	}

	return parsed.Updates, nextOffset, nil
}

// PollLoop runs a long-polling loop that fetches updates and passes each one
// to handler. It blocks until the context is cancelled or handler returns an
// error. The loop is stopped by cancelling ctx.
func (c *Client) PollLoop(
	ctx context.Context,
	params *GetUpdatesParams,
	handler func(ctx context.Context, update Update) error,
) error {
	if handler == nil {
		return fmt.Errorf("%w: handler is nil", ErrValidation)
	}

	if params == nil {
		params = &GetUpdatesParams{}
	}

	interval := params.PollInterval
	if interval <= 0 {
		interval = time.Second
	}

	offset := params.Offset
	// AC-6: Copy the Limit value to avoid sharing a pointer with the caller.
	var limit *int
	if params.Limit != nil {
		v := *params.Limit
		limit = &v
	}
	onError := params.OnError

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		upds, nextOffset, err := c.GetUpdates(ctx, &GetUpdatesParams{
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			if onError != nil && onError(err) {
				c.logger.Warning("PollLoop: transient error, continuing",
					log.Fields{"error": err.Error()})
				sleepCtx(ctx, interval)
				continue
			}
			return err
		}

		for _, u := range upds {
			if err := handler(ctx, u); err != nil {
				return err
			}
		}

		offset = &nextOffset
		sleepCtx(ctx, interval)
	}
}

// calculateNextOffset computes the next offset from the received updates.
func calculateNextOffset(updates []Update, current *int64) int64 {
	var maxID int64
	if current != nil {
		maxID = *current
	}
	for _, u := range updates {
		if u.UpdateID >= maxID {
			maxID = u.UpdateID + 1
		}
	}
	return maxID
}
