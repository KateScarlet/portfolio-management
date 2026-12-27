//go:build js && wasm

package api

import (
	"context"
	"math"
	"syscall/js"
	"time"
)

var knownSSEEventTypes = []string{
	"sync.started",
	"sync.completed",
	"sync.failed",
	"price.updated",
	"snapshot.created",
	"snapshot.failed",
	"account.sync.updated",
}

func (c *Client) subscribeEventsPlatform(ctx context.Context, onEvent SSEHandler) {
	esCtor := js.Global().Get("EventSource")
	if esCtor.IsUndefined() || esCtor.IsNull() {
		return
	}

	var connect func(retry int)
	connect = func(retry int) {
		if ctx.Err() != nil {
			return
		}
		opts := js.Global().Get("Object").New()
		opts.Set("withCredentials", true)
		es := esCtor.New(c.baseURL+"/api/events", opts)

		var funcs []js.Func
		closed := false
		cleanup := func() {
			if closed {
				return
			}
			closed = true
			es.Call("close")
			for _, fn := range funcs {
				fn.Release()
			}
			funcs = nil
		}

		register := func(eventType string) {
			fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
				if len(args) == 0 {
					return nil
				}
				rawData := args[0].Get("data").String()
				if ev, ok := parseSSEEvent(eventType, rawData); ok && onEvent != nil {
					onEvent(ev)
				}
				return nil
			})
			funcs = append(funcs, fn)
			es.Call("addEventListener", eventType, fn)
		}

		onConnected := js.FuncOf(func(_ js.Value, _ []js.Value) any {
			retry = 0
			if onEvent != nil {
				onEvent(SSEEvent{Type: "connected"})
			}
			return nil
		})
		funcs = append(funcs, onConnected)
		es.Call("addEventListener", "connected", onConnected)

		for _, t := range knownSSEEventTypes {
			register(t)
		}
		register("message")

		onErr := js.FuncOf(func(_ js.Value, _ []js.Value) any {
			if onEvent != nil {
				onEvent(SSEEvent{Type: "disconnected"})
			}
			cleanup()
			if ctx.Err() != nil {
				return nil
			}
			delaySec := math.Min(math.Pow(2, float64(retry)), 30)
			nextRetry := retry + 1
			go func() {
				select {
				case <-ctx.Done():
				case <-time.After(time.Duration(delaySec) * time.Second):
					connect(nextRetry)
				}
			}()
			return nil
		})
		funcs = append(funcs, onErr)
		es.Set("onerror", onErr)

		go func() {
			<-ctx.Done()
			cleanup()
		}()
	}

	connect(0)
}
