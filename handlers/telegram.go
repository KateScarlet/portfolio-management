package handlers

import (
	"context"
	"fmt"
	"html"
	"strings"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/notifications"
	"portfolio-management/internal/notifications/telegram"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

type telegramTestSender struct {
	client *telegram.Client
}

func (s telegramTestSender) sendConnectionTest() (map[string]any, error) {
	botName := s.client.BotName()
	msg := fmt.Sprintf("✅ <b>连接测试成功</b>\n\nBot: %s\n<i>— 这是一条测试消息</i>", html.EscapeString(botName))
	if err := s.client.SendMessage(msg); err != nil {
		return nil, err
	}
	return map[string]any{"botName": botName}, nil
}

func (s telegramTestSender) sendPriceTest(portfolioName string, holdings []models.Holding) error {
	title := "⚠️ <b>价格波动提醒</b>"
	if portfolioName != "" {
		title += " — <i>" + html.EscapeString(portfolioName) + "</i>"
	}
	lines := []string{title}
	for i := range holdings {
		h := &holdings[i]
		lines = append(lines, fmt.Sprintf("<b>%s</b> (%s)\n当前价: %s %s",
			html.EscapeString(h.Name), html.EscapeString(h.Symbol), html.EscapeString(h.Currency), h.Price.StringFixed(2)))
	}
	lines = append(lines, "<i>— 这是一条测试消息</i>")
	return s.client.SendMessage(strings.Join(lines, "\n\n"))
}

func (s telegramTestSender) sendDriftTest(portfolioName string, alerts []notifications.DriftAlert) error {
	msg := telegram.FormatDriftAlertMessage(portfolioName, alerts) + "\n\n<i>— 这是一条测试消息</i>"
	return s.client.SendMessage(msg)
}

func (s telegramTestSender) sendSummaryTest(portfolioName string, data notifications.SummaryData) error {
	msg := telegram.FormatSummaryMessage(portfolioName, data) + "\n\n<i>— 这是一条测试消息</i>"
	return s.client.SendMessage(msg)
}

func TestTelegramMessage(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			BotToken    string `json:"botToken"`
			ChatID      string `json:"chatID"`
			Type        string `json:"type"` // connection, price, drift, summary
			PortfolioID string `json:"portfolioId"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.BotToken == "" || body.ChatID == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "botToken 和 chatID 不能为空"})
			return
		}

		client, err := telegram.NewClient(body.BotToken, body.ChatID)
		if err != nil {
			c.JSON(consts.StatusOK, map[string]any{
				"success": false,
				"error":   err.Error(),
			})
			return
		}

		executeNotificationTest(ctx, c, db, router, body.Type, body.PortfolioID, telegramTestSender{client: client})
	}
}
