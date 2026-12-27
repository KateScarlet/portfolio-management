//go:build !js

package api

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"time"
)

func (c *Client) subscribeEventsPlatform(ctx context.Context, onEvent SSEHandler) {
	go func() {
		backoff := time.Second
		for {
			if ctx.Err() != nil {
				return
			}
			if err := c.streamSSEOnce(ctx, onEvent); err == nil {
				backoff = time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
				backoff = min(backoff*2, 30*time.Second)
			}
		}
	}()
}

func (c *Client) streamSSEOnce(ctx context.Context, onEvent SSEHandler) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")

	streamClient := &http.Client{
		Jar:       c.httpClient.Jar,
		Transport: c.httpClient.Transport,
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return &APIError{StatusCode: resp.StatusCode, Message: resp.Status}
	}
	if onEvent != nil {
		onEvent(SSEEvent{Type: "connected"})
		defer onEvent(SSEEvent{Type: "disconnected"})
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var eventType string
	var dataLines []string

	flush := func() {
		if len(dataLines) == 0 {
			eventType = ""
			return
		}
		if ev, ok := parseSSEEvent(eventType, strings.Join(dataLines, "\n")); ok && onEvent != nil {
			onEvent(ev)
		}
		eventType = ""
		dataLines = dataLines[:0]
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if after, ok := strings.CutPrefix(line, "event:"); ok {
			eventType = strings.TrimSpace(after)
		} else if after, ok := strings.CutPrefix(line, "data:"); ok {
			dataLines = append(dataLines, strings.TrimSpace(after))
		}
	}
	flush()
	return scanner.Err()
}
