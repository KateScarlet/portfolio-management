package bark

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"portfolio-management/internal/notifications"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var _ notifications.CleanupChannel = (*Channel)(nil)

// Channel implements notifications.Channel for Bark.
type Channel struct {
	db      *gorm.DB
	clients *notifications.ClientCache[string, *Client]
}

// NewChannel creates a new Bark notification channel.
func NewChannel(db *gorm.DB) *Channel {
	return &Channel{
		db: db,
		clients: notifications.NewClientCacheWithEvict[string, *Client](func(cl *Client) {
			cl.Close()
		}),
	}
}

func (c *Channel) Name() string { return "bark" }

// CleanupPortfolio evicts any cached Bark client for the given portfolio.
func (c *Channel) CleanupPortfolio(userID, portfolioID uuid.UUID) {
	c.clients.Delete(notifications.StateKey(userID, portfolioID))
}

// CleanupUser evicts all cached Bark clients belonging to the given user.
func (c *Channel) CleanupUser(userID uuid.UUID) {
	prefix := userID.String() + ":"
	c.clients.DeleteIf(func(k string) bool {
		return strings.HasPrefix(k, prefix)
	})
}

func (c *Channel) IsEnabled(userID, portfolioID uuid.UUID, db *gorm.DB) bool {
	return notifications.IsEnabled(db, userID, portfolioID, "barkEnabled")
}

func (c *Channel) IsPriceAlertEnabled(settings map[string]string) bool {
	return notifications.IsFeatureEnabled(settings, "barkPriceAlert")
}

func (c *Channel) IsDriftAlertEnabled(settings map[string]string) bool {
	return notifications.IsFeatureEnabled(settings, "barkDriftAlert")
}

func (c *Channel) PriceThreshold(settings map[string]string) decimal.Decimal {
	return notifications.ParseThreshold(settings, "barkPriceThreshold")
}

func (c *Channel) ShouldSendSummary(userID, portfolioID uuid.UUID, lastTime, now time.Time, db *gorm.DB) bool {
	return notifications.ShouldSendSummary(db, userID, portfolioID, "barkSummary", "barkSummaryInterval", lastTime, now)
}

func (c *Channel) getClient(userID, portfolioID uuid.UUID) (*Client, error) {
	deviceKey := notifications.LoadSetting(c.db, userID, portfolioID, "barkDeviceKey")
	serverURL := notifications.LoadSetting(c.db, userID, portfolioID, "barkServerURL")

	key := notifications.StateKey(userID, portfolioID)
	if deviceKey == "" {
		c.clients.Delete(key)
		return nil, nil
	}

	return c.clients.GetOrCreate(key, deviceKey+"\x00"+serverURL, func() (*Client, error) {
		return NewClient(deviceKey, serverURL)
	})
}

func formatTitle(base, portfolioName string) string {
	if portfolioName != "" {
		return base + " — " + portfolioName
	}
	return base
}

// FormatPriceAlertBody renders the body text for a Bark price alert.
func FormatPriceAlertBody(alerts []notifications.PriceAlert) string {
	lines := make([]string, len(alerts))
	for i, a := range alerts {
		lines[i] = fmt.Sprintf(
			"%s %s (%s)\n当前价: %s | 涨跌: %s%%",
			a.Arrow, a.Name, a.Symbol, a.Price, a.ChangePct,
		)
	}
	return strings.Join(lines, "\n\n")
}

// FormatDriftAlertBody renders the body text for a Bark allocation drift alert.
func FormatDriftAlertBody(alerts []notifications.DriftAlert) string {
	lines := make([]string, len(alerts))
	for i, a := range alerts {
		lines[i] = fmt.Sprintf(
			"%s: %s%% (目标 %s%%, 偏离 %s%%)",
			a.AssetName, a.Pct, a.Target, a.Diff,
		)
	}
	return "当前资产配置:\n" + strings.Join(lines, "\n")
}

// FormatSummaryBody renders the body text for a Bark portfolio summary.
func FormatSummaryBody(portfolioName string, data notifications.SummaryData) string {
	sym := data.CurrencySymbol
	if sym == "" {
		sym = "¥"
	}

	lines := []string{
		fmt.Sprintf("📊 %s — %s", formatTitle("投资组合摘要", portfolioName), data.Date),
		"",
		fmt.Sprintf("总资产: %s%s", sym, data.Total),
		fmt.Sprintf("累计投入: %s%s", sym, data.Principal),
	}
	if data.PnL != "" {
		lines = append(lines, fmt.Sprintf("累计收益: %s%%", data.PnL))
	}
	lines = append(lines, "")

	for _, a := range data.Assets {
		lines = append(lines, fmt.Sprintf("%s  %s%%  %s%s", a.Name, a.Pct, sym, a.Value))
		for _, h := range a.Holdings {
			line := fmt.Sprintf("  · %s  %s%%  %s%s", h.Name, h.Pct, sym, h.Value)
			if h.PnL != "" {
				line += fmt.Sprintf("  %s%%", h.PnL)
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

	title := formatTitle("价格波动提醒", portfolioName)
	if err := client.SendNotification(title, FormatPriceAlertBody(alerts), "价格告警"); err != nil {
		slog.Error("failed to send price alert via bark", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent price alert via bark", "userId", userID, "portfolioId", portfolioID, "count", len(alerts))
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

	title := formatTitle("配比偏离提醒", portfolioName)
	if err := client.SendNotification(title, FormatDriftAlertBody(alerts), "配比偏离"); err != nil {
		slog.Error("failed to send drift alert via bark", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent drift alert via bark", "userId", userID, "portfolioId", portfolioID, "count", len(alerts))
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

	title := formatTitle("投资组合摘要", portfolioName)
	if err := client.SendNotification(title, FormatSummaryBody(portfolioName, data), "组合摘要"); err != nil {
		slog.Error("failed to send portfolio summary via bark", "userId", userID, "portfolioId", portfolioID, "error", err)
		return err
	}
	slog.Info("sent portfolio summary via bark", "userId", userID, "portfolioId", portfolioID)
	return nil
}
