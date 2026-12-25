package handlers

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/notifications"
	"portfolio-management/internal/notifications/bark"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

type notificationTestSender interface {
	sendConnectionTest() (map[string]any, error)
	sendPriceTest(portfolioName string, holdings []models.Holding) error
	sendDriftTest(portfolioName string, alerts []notifications.DriftAlert) error
	sendSummaryTest(portfolioName string, data notifications.SummaryData) error
}

func publicNotificationTestError(err error) string {
	if errors.Is(err, bark.ErrInvalidServerURL) {
		return "无效的 Bark 服务器地址"
	}
	return "通知发送失败，请检查配置和服务器连通性"
}

func executeNotificationTest(
	ctx context.Context,
	c *app.RequestContext,
	db *gorm.DB,
	router *marketsource.Router,
	msgType, portfolioIDStr string,
	sender notificationTestSender,
) {
	switch msgType {
	case "connection", "":
		extra, err := sender.sendConnectionTest()
		if err != nil {
			slog.Warn("notification connection test failed", "error", err)
			c.JSON(consts.StatusOK, map[string]any{"success": false, "error": publicNotificationTestError(err)})
			return
		}
		resp := map[string]any{"success": true}
		maps.Copy(resp, extra)
		c.JSON(consts.StatusOK, resp)
		return

	case "price", "drift", "summary":
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		portfolioID, err := uuid.Parse(portfolioIDStr)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的组合ID"})
			return
		}
		owned, err := userOwnsPortfolio(db, user.UserID, portfolioID)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		if !owned {
			c.JSON(consts.StatusForbidden, map[string]string{"error": "无权访问该组合"})
			return
		}

		var portfolio models.Portfolio
		if err := db.Where("id = ? AND user_id = ?", portfolioID, user.UserID).First(&portfolio).Error; err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "组合不存在"})
			return
		}

		var sendErr error
		switch msgType {
		case "price":
			var holdings []models.Holding
			if err := db.Where("user_id = ? AND portfolio_id = ? AND hidden = ?", user.UserID, portfolioID, false).Limit(5).Find(&holdings).Error; err != nil {
				writeInternalError(c, err)
				return
			}
			if len(holdings) == 0 {
				c.JSON(consts.StatusOK, map[string]any{"success": false, "error": "无持仓数据"})
				return
			}
			sendErr = sender.sendPriceTest(portfolio.Name, holdings)

		case "drift":
			settings := notifications.LoadPortfolioSettings(db, portfolio.ID)
			snap, err := notifications.BuildDriftSnapshot(db, router, user.UserID, portfolio.ID, settings, false)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			if snap.Total.IsZero() {
				c.JSON(consts.StatusOK, map[string]any{"success": false, "error": "组合无资产数据"})
				return
			}
			alerts := make([]notifications.DriftAlert, len(snap.Items))
			for i, item := range snap.Items {
				alerts[i] = item.Alert
			}
			sendErr = sender.sendDriftTest(portfolio.Name, alerts)

		case "summary":
			settings := notifications.LoadPortfolioSettings(db, portfolio.ID)
			holdings, err := gorm.G[models.Holding](db).Where("user_id = ? AND portfolio_id = ? AND hidden = ?", user.UserID, portfolioID, false).Find(ctx)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			data, err := notifications.BuildSummaryData(db, router, user.UserID, portfolio.ID, settings, holdings, time.Now(), false, false)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			sendErr = sender.sendSummaryTest(portfolio.Name, data)
		}

		if sendErr != nil {
			slog.Warn("notification test failed", "type", msgType, "error", sendErr)
			c.JSON(consts.StatusOK, map[string]any{"success": false, "error": publicNotificationTestError(sendErr)})
			return
		}
		c.JSON(consts.StatusOK, map[string]any{"success": true})

	default:
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的测试类型: " + msgType})
	}
}
