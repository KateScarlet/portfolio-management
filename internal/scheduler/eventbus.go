package scheduler

import (
	"log/slog"
	"sync"
	"uuid"
)

const subscriberBufferSize = 64

type EventBus struct {
	mu     sync.RWMutex
	subs   map[uuid.UUID][]chan Event
	closed bool
}

func NewEventBus() *EventBus {
	return &EventBus{
		subs: make(map[uuid.UUID][]chan Event),
	}
}

func (eb *EventBus) Subscribe(userID uuid.UUID) (events <-chan Event, unsubscribe func()) {
	ch := make(chan Event, subscriberBufferSize)

	eb.mu.Lock()
	if eb.closed {
		eb.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	eb.subs[userID] = append(eb.subs[userID], ch)
	eb.mu.Unlock()

	unsubscribe = func() {
		eb.mu.Lock()
		defer eb.mu.Unlock()
		subs := eb.subs[userID]
		for i, sub := range subs {
			if sub == ch {
				eb.subs[userID] = append(subs[:i], subs[i+1:]...)
				close(ch)
				break
			}
		}
		if len(eb.subs[userID]) == 0 {
			delete(eb.subs, userID)
		}
	}

	return ch, unsubscribe
}

func (eb *EventBus) Publish(userID uuid.UUID, event Event) {
	eb.mu.RLock()
	defer eb.mu.RUnlock()

	if eb.closed {
		return
	}

	for _, ch := range eb.subs[userID] {
		select {
		case ch <- event:
		default:
			slog.Warn("sse subscriber buffer full, dropping event", "userId", userID, "eventType", event.Type)
		}
	}
}

// Close closes all active subscriber channels and prevents further publishes.
// It is safe to call multiple times.
func (eb *EventBus) Close() {
	eb.mu.Lock()
	defer eb.mu.Unlock()

	if eb.closed {
		return
	}
	eb.closed = true
	for userID, subs := range eb.subs {
		for _, ch := range subs {
			close(ch)
		}
		delete(eb.subs, userID)
	}
}
