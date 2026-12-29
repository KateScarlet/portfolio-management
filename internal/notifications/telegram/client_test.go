package telegram

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestParseChatID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{name: "positive", input: "123456789", want: 123456789},
		{name: "negative group", input: "-1001234567890", want: -1001234567890},
		{name: "trimmed whitespace", input: "  42  ", want: 42},
		{name: "trailing letters", input: "123abc", wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "whitespace only", input: "   ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseChatID(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseChatID(%q) expected error, got %d", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseChatID(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("parseChatID(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestNewHTTPClient_SetsTimeout(t *testing.T) {
	c := newHTTPClient()
	if c == nil || c.Timeout <= 0 {
		t.Fatalf("expected positive HTTP timeout, got %+v", c)
	}
}

type failingRoundTripper struct {
	err error
}

func (f failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

func TestSanitizeError_RedactsBotToken(t *testing.T) {
	const token = "123456789:ABCdef_secret-token"
	raw := &url.Error{
		Op:  "Post",
		URL: "https://api.telegram.org/bot" + token + "/sendMessage",
		Err: context.DeadlineExceeded,
	}

	got := sanitizeError(raw, token)
	if strings.Contains(got.Error(), token) {
		t.Fatalf("sanitized error leaked token: %q", got.Error())
	}
	if !strings.Contains(got.Error(), "/bot[REDACTED]/sendMessage") {
		t.Fatalf("expected redacted path in error, got %q", got.Error())
	}
	if !errors.Is(got, context.DeadlineExceeded) {
		t.Fatalf("expected wrapped DeadlineExceeded preserved, got %v", got)
	}

	escaped := url.PathEscape(token)
	escapedErr := sanitizeError(errors.New("request failed: https://api.telegram.org/bot"+escaped+"/getMe"), token)
	if strings.Contains(escapedErr.Error(), escaped) || strings.Contains(escapedErr.Error(), token) {
		t.Fatalf("sanitized error leaked escaped token: %q", escapedErr.Error())
	}

	fallbackErr := sanitizeError(errors.New(`Post "https://api.telegram.org/bot999:OTHER_SECRET/sendPhoto": EOF`), "")
	if strings.Contains(fallbackErr.Error(), "OTHER_SECRET") {
		t.Fatalf("regex fallback failed to redact token: %q", fallbackErr.Error())
	}
}

func TestSendMessage_DoesNotLogOrReturnToken(t *testing.T) {
	const token = "987654321:XYZ_TOP_SECRET"
	var logBuf bytes.Buffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuf, nil)))
	defer slog.SetDefault(prevLogger)

	bot := &tgbotapi.BotAPI{
		Token:  token,
		Client: &http.Client{Transport: failingRoundTripper{err: context.DeadlineExceeded}},
	}
	bot.SetAPIEndpoint(tgbotapi.APIEndpoint)
	client := &Client{
		bot:    bot,
		chatID: 12345,
	}

	err := client.SendMessage("hello")
	if err == nil {
		t.Fatal("expected error from failing transport")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("returned error leaked bot token: %q", err.Error())
	}
	if strings.Contains(logBuf.String(), token) {
		t.Fatalf("slog output leaked bot token: %s", logBuf.String())
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded preserved, got %v", err)
	}
}
