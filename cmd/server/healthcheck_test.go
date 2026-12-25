package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunHealthCheck(t *testing.T) {
	t.Run("200 OK succeeds and ignores HTTP_PROXY", func(t *testing.T) {
		t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}))
		defer srv.Close()

		if err := runHealthCheck(context.Background(), srv.URL, time.Second); err != nil {
			t.Fatalf("expected success, got %v", err)
		}
	})

	t.Run("503 fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		if err := runHealthCheck(context.Background(), srv.URL, time.Second); err == nil {
			t.Fatal("expected error for 503 status")
		}
	})

	t.Run("302 redirect is rejected", func(t *testing.T) {
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer target.Close()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		}))
		defer srv.Close()

		if err := runHealthCheck(context.Background(), srv.URL, time.Second); err == nil {
			t.Fatal("expected error for redirect response")
		}
	})

	t.Run("timeout fails", func(t *testing.T) {
		done := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-r.Context().Done():
			case <-done:
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer func() {
			close(done)
			srv.Close()
		}()

		if err := runHealthCheck(context.Background(), srv.URL, 30*time.Millisecond); err == nil {
			t.Fatal("expected timeout error")
		}
	})

	t.Run("invalid URL scheme or missing host fails", func(t *testing.T) {
		for _, badURL := range []string{"", "ftp://127.0.0.1:3000/readyz", "http:///readyz", "://bad"} {
			if err := runHealthCheck(context.Background(), badURL, time.Second); err == nil {
				t.Fatalf("expected error for invalid URL %q", badURL)
			}
		}
	})
}
