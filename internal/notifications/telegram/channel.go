package telegram

import (
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"portfolio-management/internal/notifications"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var _ notifications.CleanupChannel = (*Channel)(nil)

// Channel implements notifications.Channel for Telegram.
type Channel struct {
	db      *gorm.DB
	clients *notifications.ClientCache[string, *Client]
}

// NewChannel creates a new Telegram notification channel.
func NewChannel(db *gorm.DB) *Channel {
	return &Channel{
		db: db,
		clients: notifications.NewClientCacheWithEvict[string, *Client](func(cl *Client) {
			cl.Close()
		}),
	}
}

func (c *Channel) Name() string { return "telegram" }

// CleanupPortfolio evicts any cached Telegram client for the given portfolio.
func (c *Channel) CleanupPortfolio(userID, portfolioID uuid.UUID) {
	c.clients.Delete(notifications.StateKey(userID, portfolioID))
}

// CleanupUser evicts all cached Telegram clients belonging to the given user.
func (c *Channel) CleanupUser(userID uuid.UUID) {
	prefix := userID.String() + ":"
	c.clients.DeleteIf(func(k string) bool {
		return strings.HasPrefix(k, prefix)
	})
}

func (c *Channel) IsEnabled(userID, portfolioID uuid.UUID, db *gorm.DB) bool {
	return notifications.IsEnabled(db, userID, portfolioID, "telegramEnabled")
}

func (c *Channel) IsPriceAlertEnabled(settings map[string]string) bool {
	return notifications.IsFeatureEnabled(settings, "telegramPriceAlert")
}

func (c *Channel) IsDriftAlertEnabled(settings map[string]string) bool {
	return notifications.IsFeatureEnabled(settings, "telegramDriftAlert")
}

func (c *Channel) PriceThreshold(settings map[string]string) decimal.Decimal {
	return notifications.ParseThreshold(settings, "telegramPriceThreshold")
}

func (c *Channel) ShouldSendSummary(userID, portfolioID uuid.UUID, lastTime, now time.Time, db *gorm.DB) bool {
	return notifications.ShouldSendSummary(db, userID, portfolioID, "telegramSummary", "telegramSummaryInterval", lastTime, now)
}

func (c *Channel) getClient(userID, portfolioID uuid.UUID) (*Client, error) {
	token := notifications.LoadSetting(c.db, userID, portfolioID, "telegramBotToken")
	chatID := notifications.LoadSetting(c.db, userID, portfolioID, "telegramChatID")

	key := notifications.StateKey(userID, portfolioID)
	if token == "" || chatID == "" {
		c.clients.Delete(key)
		return nil, nil
	}

	return c.clients.GetOrCreate(key, token+"\x00"+chatID, func() (*Client, error) {
		return NewClient(token, chatID)
	})
}

// FormatPriceAlertMessage renders a Telegram HTML price alert message.
func FormatPriceAlertMessage(portfolioName string, alerts []notifications.PriceAlert) string {
	lines := make([]string, len(alerts))
	for i, a := range alerts {
		lines[i] = fmt.Sprintf(
			"%s <b>%s</b> (%s)\n当前价: %s | 涨跌: %s%%",
			a.Arrow, html.EscapeString(a.Name), html.EscapeString(a.Symbol), html.EscapeString(a.Price), html.EscapeString(a.ChangePct),
		)
	}

	title := "⚠️ <b>价格波动提醒</b>"
	if portfolioName != "" {
		title += " — <i>" + html.EscapeString(portfolioName) + "</i>"
	}
	return title + "\n\n" + strings.Join(lines, "\n\n")
}

// FormatDriftAlertMessage renders a Telegram HTML allocation drift message.
func FormatDriftAlertMessage(portfolioName string, alerts []notifications.DriftAlert) string {
	lines := make([]string, len(alerts))
	for i, a := range alerts {
		lines[i] = fmt.Sprintf(
			"<b>%s</b>: %s%% (目标 %s%%, 偏离 %s%%)",
			html.EscapeString(a.AssetName), html.EscapeString(a.Pct), html.EscapeString(a.Target), html.EscapeString(a.Diff),
		)
	}

	title := "⚠️ <b>配比偏离提醒</b>"
	if portfolioName != "" {
		title += " — <i>" + html.EscapeString(portfolioName) + "</i>"
	}
	return title + "\n\n当前资产配置:\n" + strings.Join(lines, "\n")
}

// FormatSummaryMessage renders a Telegram HTML portfolio summary message.
func FormatSummaryMessage(portfolioName string, data notifications.SummaryData) string {
	sym := data.CurrencySymbol
	if sym == "" {
		sym = "¥"
	}
	escapedSym := html.EscapeString(sym)

	title := "📊 <b>投资组合摘要</b>"
	if portfolioName != "" {
		title += " — " + html.EscapeString(portfolioName)
	}
	title += " — " + html.EscapeString(data.Date)

	lines := []string{
		title,
		"",
		fmt.Sprintf("总资产: %s%s", escapedSym, html.EscapeString(data.Total)),
		fmt.Sprintf("累计投入: %s%s", escapedSym, html.EscapeString(data.Principal)),
	}
	if data.PnL != "" {
		lines = append(lines, fmt.Sprintf("累计收益: %s%%", html.EscapeString(data.PnL)))
	}
	lines = append(lines, "")

	for _, a := range data.Assets {
		lines = append(lines, fmt.Sprintf("<b>%s</b>  %s%%  %s%s", html.EscapeString(a.Name), html.EscapeString(a.Pct), escapedSym, html.EscapeString(a.Value)))
		for _, h := range a.Holdings {
			line := fmt.Sprintf("  · %s  %s%%  %s%s", html.EscapeString(h.Name), html.EscapeString(h.Pct), escapedSym, html.EscapeString(h.Value))
			if h.PnL != "" {
				line += fmt.Sprintf("  %s%%", html.EscapeString(h.PnL))
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (c *Channel) SendPriceAlert(userID, portfolioID uuid.UUID, portfolioName string, alerts []notifications.PriceAlert, db *gorm.DB) error {
	if len(alerts) == 0 {
		return nil
	}

	client, err := c.getClient(userID, portfolioID)
	if err != nil {
		return err
	}
	if client == nil {
		return nil
	}

	msg := FormatPriceAlertMessage(portfolioName, alerts)
	if err := client.SendMessage(msg); err != nil {
		slog.Error("failed to send price alert via telegram", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent price alert via telegram", "userId", userID, "portfolioId", portfolioID, "count", len(alerts))
	return nil
}

func (c *Channel) SendDriftAlert(userID, portfolioID uuid.UUID, portfolioName string, alerts []notifications.DriftAlert, db *gorm.DB) error {
	if len(alerts) == 0 {
		return nil
	}

	client, err := c.getClient(userID, portfolioID)
	if err != nil {
		return err
	}
	if client == nil {
		return nil
	}

	msg := FormatDriftAlertMessage(portfolioName, alerts)
	if err := client.SendMessage(msg); err != nil {
		slog.Error("failed to send drift alert via telegram", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent drift alert via telegram", "userId", userID, "portfolioId", portfolioID, "count", len(alerts))
	return nil
}

func (c *Channel) SendSummary(userID, portfolioID uuid.UUID, portfolioName string, data notifications.SummaryData, db *gorm.DB) error {
	client, err := c.getClient(userID, portfolioID)
	if err != nil {
		return err
	}
	if client == nil {
		return nil
	}

	msg := FormatSummaryMessage(portfolioName, data)
	if err := client.SendMessage(msg); err != nil {
		slog.Error("failed to send portfolio summary via telegram", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent portfolio summary via telegram", "userId", userID, "portfolioId", portfolioID)
	return nil
}
