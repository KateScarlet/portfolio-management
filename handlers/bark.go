package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/notifications"
	"portfolio-management/internal/notifications/bark"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

type barkTestSender struct {
	client *bark.Client
}

func (s barkTestSender) sendConnectionTest() (map[string]any, error) {
	return nil, s.client.SendNotification("连接测试", "Bark 通知已连接成功！", "portfolio")
}

func (s barkTestSender) sendPriceTest(portfolioName string, holdings []models.Holding) error {
	title := "价格波动提醒"
	if portfolioName != "" {
		title += " — " + portfolioName
	}
	lines := make([]string, 0, len(holdings)+1)
	for i := range holdings {
		h := &holdings[i]
		lines = append(lines, fmt.Sprintf("%s (%s)\n当前价: %s %s",
			h.Name, h.Symbol, h.Currency, h.Price.StringFixed(2)))
	}
	lines = append(lines, "— 这是一条测试消息")
	return s.client.SendNotification(title, strings.Join(lines, "\n\n"), "价格告警")
}

func (s barkTestSender) sendDriftTest(portfolioName string, alerts []notifications.DriftAlert) error {
	title := "配比偏离提醒"
	if portfolioName != "" {
		title += " — " + portfolioName
	}
	return s.client.SendNotification(title, bark.FormatDriftAlertBody(alerts)+"\n\n— 这是一条测试消息", "配比偏离")
}

func (s barkTestSender) sendSummaryTest(portfolioName string, data notifications.SummaryData) error {
	title := "投资组合摘要"
	if portfolioName != "" {
		title += " — " + portfolioName
	}
	return s.client.SendNotification(title, bark.FormatSummaryBody(portfolioName, data)+"\n\n— 这是一条测试消息", "组合摘要")
}

func TestBarkNotification(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			DeviceKey   string `json:"deviceKey"`
			ServerURL   string `json:"serverURL"`
			Type        string `json:"type"` // connection, price, drift, summary
			PortfolioID string `json:"portfolioId"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.DeviceKey == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "deviceKey 不能为空"})
			return
		}

		client, err := bark.NewClient(body.DeviceKey, body.ServerURL)
		if err != nil {
			slog.Warn("invalid bark test configuration", "error", err)
			msg := "Bark 配置无效"
			if errors.Is(err, bark.ErrInvalidServerURL) {
				msg = "无效的 Bark 服务器地址"
			}
			c.JSON(consts.StatusOK, map[string]any{
				"success": false,
				"error":   msg,
			})
			return
		}

		executeNotificationTest(ctx, c, db, router, body.Type, body.PortfolioID, barkTestSender{client: client})
	}
}
