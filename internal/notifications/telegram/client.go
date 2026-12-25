package telegram

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const defaultHTTPTimeout = 15 * time.Second

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultHTTPTimeout}
}

type Client struct {
	bot    *tgbotapi.BotAPI
	chatID int64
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
		return nil, fmt.Errorf("failed to create bot: %w", err)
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

func (c *Client) SendMessage(text string) error {
	msg := tgbotapi.NewMessage(c.chatID, text)
	msg.ParseMode = tgbotapi.ModeHTML
	_, err := c.bot.Send(msg)
	if err != nil {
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
		return "", fmt.Errorf("invalid bot token: %w", err)
	}

	cid, err := parseChatID(chatID)
	if err != nil {
		return "", err
	}

	msg := tgbotapi.NewMessage(cid, "✅ Telegram 通知已连接成功！")
	_, err = bot.Send(msg)
	if err != nil {
		return "", fmt.Errorf("failed to send test message: %w", err)
	}

	return bot.Self.UserName, nil
}
