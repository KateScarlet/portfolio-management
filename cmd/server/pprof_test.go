package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestValidatePprofAddr(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "ipv4 loopback", input: "127.0.0.1:6060", want: "127.0.0.1:6060"},
		{name: "ipv4 loopback with spaces", input: " 127.0.0.1:0 ", want: "127.0.0.1:0"},
		{name: "ipv6 loopback", input: "[::1]:6060", want: "[::1]:6060"},
		{name: "localhost normalized to ipv4 loopback", input: "localhost:6060", want: "127.0.0.1:6060"},
		{name: "wildcard rejected", input: ":6060", wantErr: true},
		{name: "all interfaces rejected", input: "0.0.0.0:6060", wantErr: true},
		{name: "ipv6 all interfaces rejected", input: "[::]:6060", wantErr: true},
		{name: "lan ip rejected", input: "192.168.1.10:6060", wantErr: true},
		{name: "arbitrary hostname rejected", input: "example.com:6060", wantErr: true},
		{name: "missing port rejected", input: "127.0.0.1:", wantErr: true},
		{name: "invalid format rejected", input: "not-an-addr", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validatePprofAddr(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("validatePprofAddr(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestStartPprofServer(t *testing.T) {
	srv, addr, err := startPprofServer("127.0.0.1:0")
	if err != nil {
		t.Fatalf("startPprofServer failed: %v", err)
	}
	t.Cleanup(func() {
		shutdownPprofServer(context.Background(), srv)
	})

	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	resp, err := client.Get("http://" + addr.String() + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET /debug/pprof/ failed: %v", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status code: %d", resp.StatusCode)
	}
}
