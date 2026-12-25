package handlers

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

const defaultHealthPingTimeout = 2 * time.Second

// DBPinger abstracts *sql.DB PingContext for readiness checks and tests.
type DBPinger interface {
	PingContext(ctx context.Context) error
}

// HealthResponse is returned by /healthz and /readyz.
type HealthResponse struct {
	Status string            `json:"status"`
	Mode   string            `json:"mode"`
	Checks map[string]string `json:"checks,omitempty"`
}

// HealthChecker serves liveness and readiness probes for container runtimes.
type HealthChecker struct {
	pinger       DBPinger
	setupMode    bool
	pingTimeout  time.Duration
	shuttingDown atomic.Bool
}

// NewHealthChecker constructs a HealthChecker for normal or setup mode.
func NewHealthChecker(pinger DBPinger, setupMode bool) *HealthChecker {
	return &HealthChecker{
		pinger:      pinger,
		setupMode:   setupMode,
		pingTimeout: defaultHealthPingTimeout,
	}
}

// MarkShuttingDown flips readiness checks to 503 during graceful shutdown.
func (hc *HealthChecker) MarkShuttingDown() {
	hc.shuttingDown.Store(true)
}

func (hc *HealthChecker) modeLabel() string {
	if hc.setupMode {
		return "setup"
	}
	return "normal"
}

func writeHealthResponse(c *app.RequestContext, status int, body HealthResponse) {
	c.Header("Cache-Control", "no-store")
	if string(c.Method()) == consts.MethodHead {
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Status(status)
		return
	}
	c.JSON(status, body)
}

// Liveness reports whether the HTTP process is alive.
func (hc *HealthChecker) Liveness() app.HandlerFunc {
	return func(_ context.Context, c *app.RequestContext) {
		writeHealthResponse(c, consts.StatusOK, HealthResponse{
			Status: "ok",
			Mode:   hc.modeLabel(),
		})
	}
}

// Readiness reports whether the service is ready to serve requests.
func (hc *HealthChecker) Readiness() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		if hc.shuttingDown.Load() {
			writeHealthResponse(c, consts.StatusServiceUnavailable, HealthResponse{
				Status: "shutting_down",
				Mode:   hc.modeLabel(),
			})
			return
		}
		if hc.setupMode {
			writeHealthResponse(c, consts.StatusOK, HealthResponse{
				Status: "ok",
				Mode:   "setup",
				Checks: map[string]string{"database": "unconfigured"},
			})
			return
		}
		if hc.pinger == nil {
			writeHealthResponse(c, consts.StatusServiceUnavailable, HealthResponse{
				Status: "unavailable",
				Mode:   "normal",
				Checks: map[string]string{"database": "error"},
			})
			return
		}

		timeout := hc.pingTimeout
		if timeout <= 0 {
			timeout = defaultHealthPingTimeout
		}
		pingCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		if err := hc.pinger.PingContext(pingCtx); err != nil {
			slog.Warn("readiness check failed", "check", "database", "error", err)
			writeHealthResponse(c, consts.StatusServiceUnavailable, HealthResponse{
				Status: "unavailable",
				Mode:   "normal",
				Checks: map[string]string{"database": "error"},
			})
			return
		}

		writeHealthResponse(c, consts.StatusOK, HealthResponse{
			Status: "ok",
			Mode:   "normal",
			Checks: map[string]string{"database": "ok"},
		})
	}
}

// RegisterHealthRoutes registers unauthenticated liveness and readiness routes.
func RegisterHealthRoutes(h *server.Hertz, hc *HealthChecker) {
	h.GET("/healthz", hc.Liveness())
	h.HEAD("/healthz", hc.Liveness())
	h.GET("/readyz", hc.Readiness())
	h.HEAD("/readyz", hc.Readiness())
}
