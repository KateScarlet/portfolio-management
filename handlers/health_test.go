package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

type mockDBPinger struct {
	err   error
	delay time.Duration
	calls atomic.Int64
}

func (m *mockDBPinger) PingContext(ctx context.Context) error {
	m.calls.Add(1)
	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return m.err
}

func makeHealthRequestContext(method, path string) *app.RequestContext {
	c := app.NewContext(0)
	c.Request.SetMethod(method)
	c.Request.SetRequestURI(path)
	return c
}

func TestHealthChecker_Liveness(t *testing.T) {
	cases := []struct {
		name      string
		setupMode bool
		wantMode  string
	}{
		{name: "normal", setupMode: false, wantMode: "normal"},
		{name: "setup", setupMode: true, wantMode: "setup"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hc := NewHealthChecker(nil, tc.setupMode)

			getCtx := makeHealthRequestContext(consts.MethodGet, "/healthz")
			hc.Liveness()(context.Background(), getCtx)
			if getCtx.Response.StatusCode() != consts.StatusOK {
				t.Fatalf("expected 200, got %d", getCtx.Response.StatusCode())
			}
			if cc := string(getCtx.Response.Header.Peek("Cache-Control")); cc != "no-store" {
				t.Fatalf("expected Cache-Control no-store, got %q", cc)
			}
			var body HealthResponse
			if err := json.Unmarshal(getCtx.Response.Body(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if body.Status != "ok" || body.Mode != tc.wantMode || len(body.Checks) != 0 {
				t.Fatalf("unexpected body: %+v", body)
			}

			headCtx := makeHealthRequestContext(consts.MethodHead, "/healthz")
			hc.Liveness()(context.Background(), headCtx)
			if headCtx.Response.StatusCode() != consts.StatusOK {
				t.Fatalf("expected HEAD 200, got %d", headCtx.Response.StatusCode())
			}
			if len(headCtx.Response.Body()) != 0 {
				t.Fatalf("expected empty HEAD body, got %q", string(headCtx.Response.Body()))
			}
			if cc := string(headCtx.Response.Header.Peek("Cache-Control")); cc != "no-store" {
				t.Fatalf("expected HEAD Cache-Control no-store, got %q", cc)
			}
		})
	}
}

func TestHealthChecker_Readiness(t *testing.T) {
	t.Run("setup mode returns 200 unconfigured", func(t *testing.T) {
		hc := NewHealthChecker(nil, true)
		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusOK {
			t.Fatalf("expected 200, got %d", c.Response.StatusCode())
		}
		var body HealthResponse
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "ok" || body.Mode != "setup" || body.Checks["database"] != "unconfigured" {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("normal healthy db returns 200 and HEAD has empty body", func(t *testing.T) {
		pinger := &mockDBPinger{}
		hc := NewHealthChecker(pinger, false)

		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusOK {
			t.Fatalf("expected 200, got %d", c.Response.StatusCode())
		}
		var body HealthResponse
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "ok" || body.Mode != "normal" || body.Checks["database"] != "ok" {
			t.Fatalf("unexpected body: %+v", body)
		}

		headCtx := makeHealthRequestContext(consts.MethodHead, "/readyz")
		hc.Readiness()(context.Background(), headCtx)
		if headCtx.Response.StatusCode() != consts.StatusOK {
			t.Fatalf("expected HEAD 200, got %d", headCtx.Response.StatusCode())
		}
		if len(headCtx.Response.Body()) != 0 {
			t.Fatalf("expected empty HEAD body, got %q", string(headCtx.Response.Body()))
		}
	})

	t.Run("failing db returns 503 without leaking error", func(t *testing.T) {
		const secretErr = "secret-postgres-password-leak"
		pinger := &mockDBPinger{err: errors.New(secretErr)}
		hc := NewHealthChecker(pinger, false)

		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", c.Response.StatusCode())
		}
		raw := string(c.Response.Body())
		if strings.Contains(raw, secretErr) {
			t.Fatalf("response leaked internal error: %s", raw)
		}
		var body HealthResponse
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "unavailable" || body.Mode != "normal" || body.Checks["database"] != "error" {
			t.Fatalf("unexpected body: %+v", body)
		}

		headCtx := makeHealthRequestContext(consts.MethodHead, "/readyz")
		hc.Readiness()(context.Background(), headCtx)
		if headCtx.Response.StatusCode() != consts.StatusServiceUnavailable {
			t.Fatalf("expected HEAD 503, got %d", headCtx.Response.StatusCode())
		}
		if len(headCtx.Response.Body()) != 0 {
			t.Fatalf("expected empty HEAD body, got %q", string(headCtx.Response.Body()))
		}
	})

	t.Run("slow db ping times out with 503", func(t *testing.T) {
		pinger := &mockDBPinger{delay: 200 * time.Millisecond}
		hc := NewHealthChecker(pinger, false)
		hc.pingTimeout = 20 * time.Millisecond

		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusServiceUnavailable {
			t.Fatalf("expected 503 on timeout, got %d", c.Response.StatusCode())
		}
	})

	t.Run("nil pinger in normal mode returns 503", func(t *testing.T) {
		hc := NewHealthChecker(nil, false)
		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", c.Response.StatusCode())
		}
		var body HealthResponse
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "unavailable" || body.Mode != "normal" || body.Checks["database"] != "error" {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("shutting down returns 503 without calling pinger", func(t *testing.T) {
		pinger := &mockDBPinger{}
		hc := NewHealthChecker(pinger, false)
		hc.MarkShuttingDown()

		c := makeHealthRequestContext(consts.MethodGet, "/readyz")
		hc.Readiness()(context.Background(), c)
		if c.Response.StatusCode() != consts.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", c.Response.StatusCode())
		}
		if pinger.calls.Load() != 0 {
			t.Fatalf("expected 0 pinger calls while shutting down, got %d", pinger.calls.Load())
		}
		var body HealthResponse
		if err := json.Unmarshal(c.Response.Body(), &body); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if body.Status != "shutting_down" || body.Mode != "normal" {
			t.Fatalf("unexpected body: %+v", body)
		}
	})
}
