package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"
)

const (
	envPprofAddr           = "PPROF_ADDR"
	pprofShutdownTimeout   = 5 * time.Second
	pprofReadHeaderTimeout = 10 * time.Second
)

func validatePprofAddr(raw string) (string, error) {
	addr := strings.TrimSpace(raw)
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("invalid %s %q: %w", envPprofAddr, raw, err)
	}
	if port == "" {
		return "", fmt.Errorf("invalid %s %q: missing port", envPprofAddr, raw)
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("invalid %s %q: host must be a loopback address (e.g. 127.0.0.1:6060)", envPprofAddr, raw)
	}
	return net.JoinHostPort(ip.String(), port), nil
}

func startPprofServer(rawAddr string) (*http.Server, net.Addr, error) {
	listenAddr, err := validatePprofAddr(rawAddr)
	if err != nil {
		return nil, nil, err
	}

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen %s: %w", listenAddr, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: pprofReadHeaderTimeout,
	}

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("pprof server exited unexpectedly", "addr", ln.Addr().String(), "error", err)
		}
	}()

	return srv, ln.Addr(), nil
}

func shutdownPprofServer(ctx context.Context, srv *http.Server) {
	if srv == nil {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, pprofShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("failed to shutdown pprof server", "error", err)
	}
}
