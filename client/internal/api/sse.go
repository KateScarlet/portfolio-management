package api

import (
	"context"
	"encoding/json"
)

// SSEHandler receives parsed SSE events from /api/events.
type SSEHandler func(event SSEEvent)

// parseSSEEvent unmarshals a single SSE data payload into SSEEvent.
func parseSSEEvent(eventType, rawData string) (SSEEvent, bool) {
	if rawData == "" {
		return SSEEvent{}, false
	}
	var ev SSEEvent
	if err := json.Unmarshal([]byte(rawData), &ev); err != nil {
		return SSEEvent{}, false
	}
	if ev.Type == "" {
		ev.Type = eventType
	}
	return ev, true
}

// SubscribeEvents opens a persistent SSE stream to /api/events until ctx is canceled.
func (c *Client) SubscribeEvents(ctx context.Context, onEvent SSEHandler) {
	c.subscribeEventsPlatform(ctx, onEvent)
}
