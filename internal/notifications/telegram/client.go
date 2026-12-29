package telegram

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const defaultHTTPTimeout = 15 * time.Second

var botTokenPathRe = regexp.MustCompile(`/bot[^/\s"']+`)

func redactToken(s, token string) string {
	if token != "" {
		s = strings.ReplaceAll(s, token, "[REDACTED]")
		if escaped := url.PathEscape(token); escaped != token {
			s = strings.ReplaceAll(s, escaped, "[REDACTED]")
		}
		if escaped := url.QueryEscape(token); escaped != token {
			s = strings.ReplaceAll(s, escaped, "[REDACTED]")
		}
	}
	return botTokenPathRe.ReplaceAllString(s, "/bot[REDACTED]")
}

func sanitizeError(err error, token string) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		innerErr := ue.Err
		if innerErr != nil {
			rawInner := innerErr.Error()
			if redacted := redactToken(rawInner, token); redacted != rawInner {
				innerErr = errors.New(redacted)
			}
		}
		return &url.Error{
			Op:  redactToken(ue.Op, token),
			URL: redactToken(ue.URL, token),
			Err: innerErr,
		}
	}
	return errors.New(redactToken(err.Error(), token))
}

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultHTTPTimeout}
}

type Client struct {
	bot    *tgbotapi.BotAPI
	chatID int64
}

func (c *Client) token() string {
	if c == nil || c.bot == nil {
		return ""
	}
	return c.bot.Token
}

func parseChatID(chatID string) (int64, error) {
	cid, err := strconv.ParseInt(strings.TrimSpace(chatID), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid chat ID %q: %w", chatID, err)
	}
	return cid, nil
}

func NewClient(token, chatID string) (*Client, error) {
	bot, err := tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, newHTTPClient())
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", sanitizeError(err, token))
	}

	cid, err := parseChatID(chatID)
	if err != nil {
		return nil, err
	}

	return &Client{bot: bot, chatID: cid}, nil
}

func (c *Client) BotName() string {
	return c.bot.Self.UserName
}

// Close releases idle HTTP connections held by this client.
func (c *Client) Close() {
	if c == nil || c.bot == nil || c.bot.Client == nil {
		return
	}
	if hc, ok := c.bot.Client.(*http.Client); ok && hc != nil {
		hc.CloseIdleConnections()
	}
}

func (c *Client) SendMessage(text string) error {
	msg := tgbotapi.NewMessage(c.chatID, text)
	msg.ParseMode = tgbotapi.ModeHTML
	_, err := c.bot.Send(msg)
	if err != nil {
		err = sanitizeError(err, c.token())
		slog.Error("failed to send telegram message", "error", err)
		return err
	}
	return nil
}

func (c *Client) SendPhoto(photoBytes []byte, caption string) error {
	photo := tgbotapi.NewPhoto(c.chatID, tgbotapi.FileBytes{
		Name:  "chart",
		Bytes: photoBytes,
	})
	if caption != "" {
		photo.Caption = caption
		photo.ParseMode = tgbotapi.ModeHTML
	}
	_, err := c.bot.Send(photo)
	if err != nil {
		err = sanitizeError(err, c.token())
		slog.Error("failed to send telegram photo", "error", err)
		return err
	}
	return nil
}

func (c *Client) SendPhotoAndMessage(photoBytes []byte, caption, text string) error {
	if err := c.SendPhoto(photoBytes, caption); err != nil {
		return err
	}
	if text != "" {
		return c.SendMessage(text)
	}
	return nil
}

func TestConnection(token, chatID string) (string, error) {
	bot, err := tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, newHTTPClient())
	if err != nil {
		return "", fmt.Errorf("invalid bot token: %w", sanitizeError(err, token))
	}

	cid, err := parseChatID(chatID)
	if err != nil {
		return "", err
	}

	msg := tgbotapi.NewMessage(cid, "✅ Telegram 通知已连接成功！")
	_, err = bot.Send(msg)
	if err != nil {
		return "", fmt.Errorf("failed to send test message: %w", sanitizeError(err, token))
	}

	return bot.Self.UserName, nil
}
