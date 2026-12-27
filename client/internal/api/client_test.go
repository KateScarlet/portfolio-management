package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientLoginAndMe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			if r.Method != http.MethodPost {
				t.Fatalf("expected POST, got %s", r.Method)
			}
			var req LoginRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if req.Username != "alice" || req.Password != "secret123" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "用户名或密码错误"})
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "auth_token", Value: "tok-1", Path: "/"})
			_ = json.NewEncoder(w).Encode(LoginResponse{
				User: UserInfo{ID: "u1", Username: "alice", Role: "admin"},
			})
		case "/api/auth/me":
			c, err := r.Cookie("auth_token")
			if err != nil || c.Value != "tok-1" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "未登录"})
				return
			}
			_ = json.NewEncoder(w).Encode(UserInfo{ID: "u1", Username: "alice", Role: "admin"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	ctx := context.Background()

	unauthorizedCalls := 0
	client.SetUnauthorizedHandler(func() {
		unauthorizedCalls++
	})

	if _, err := client.FetchMe(ctx); !IsUnauthorized(err) {
		t.Fatalf("expected 401 before login, got %v", err)
	}
	if unauthorizedCalls != 1 {
		t.Fatalf("expected unauthorized callback once, got %d", unauthorizedCalls)
	}

	loginResp, err := client.Login(ctx, "alice", "secret123")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if loginResp.User.Username != "alice" || loginResp.User.Role != "admin" {
		t.Fatalf("unexpected user: %+v", loginResp.User)
	}

	me, err := client.FetchMe(ctx)
	if err != nil {
		t.Fatalf("fetch me failed: %v", err)
	}
	if me.ID != "u1" {
		t.Fatalf("expected user u1, got %+v", me)
	}
}

func TestParseSSEEvent(t *testing.T) {
	ev, ok := parseSSEEvent("price.updated", `{"type":"price.updated","portfolioId":"p1","data":{"holdings":[]},"timestamp":"2026-12-27T00:00:00Z"}`)
	if !ok {
		t.Fatal("expected valid SSE event")
	}
	if ev.Type != "price.updated" || ev.PortfolioID != "p1" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	ev2, ok := parseSSEEvent("account.sync.updated", `{"data":{"accountId":"a1"}}`)
	if !ok || ev2.Type != "account.sync.updated" {
		t.Fatalf("expected fallback eventType account.sync.updated, got %+v", ev2)
	}
}

func TestParsePortfolioSettingsCamelCase(t *testing.T) {
	cfg := ParsePortfolioSettings(map[string]string{
		"driftThreshold":    "5",
		"colorScheme":       "red-up",
		"displayCurrency":   "CNY",
		"targetStocks":      "25",
		"targetBonds":       "50",
		"targetCash":        "0",
		"targetCommodities": "25",
	})
	if cfg.ColorScheme != "red-up" || cfg.TargetPcts[AssetBonds] != 50 || cfg.TargetPcts[AssetCash] != 0 {
		t.Fatalf("unexpected parsed settings: %+v", cfg)
	}
}
