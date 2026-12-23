package handlers

import (
	"context"
	"errors"
	"strconv"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/scheduler"
	"portfolio-management/internal/snapshot"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

func ListRecords(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		limit, offset, ok := parsePagination(c)
		if !ok {
			return
		}

		var totalCount int64
		if err := db.WithContext(ctx).Model(&models.PortfolioRecord{}).Where("portfolio_id = ?", portfolioID).Count(&totalCount).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.Header("X-Total-Count", strconv.FormatInt(totalCount, 10))

		query := db.WithContext(ctx).Where("portfolio_id = ?", portfolioID).Order("timestamp DESC")
		if limit > 0 {
			query = query.Limit(limit)
		}
		if offset > 0 {
			query = query.Offset(offset)
		}

		var records []models.PortfolioRecord
		if err := query.Find(&records).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if records == nil {
			records = []models.PortfolioRecord{}
		}
		c.JSON(consts.StatusOK, records)
	}
}

func CreateRecord(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		displayCurrency := c.Query("currency")
		if displayCurrency == "" {
			displayCurrency = "CNY"
		}

		record, err := snapshot.Create(ctx, db, router, snapshot.CreateInput{
			UserID:          user.UserID,
			PortfolioID:     portfolioID,
			DisplayCurrency: displayCurrency,
			Source:          snapshot.SourceManual,
		})
		if err != nil {
			if errors.Is(err, snapshot.ErrEmptyPortfolio) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusCreated, record)
	}
}

func GetSnapshotStatus(db *gorm.DB, s *scheduler.PriceScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}
		if s == nil {
			c.JSON(consts.StatusOK, scheduler.SnapshotStatus{
				Enabled:   false,
				Frequency: snapshot.FrequencyOff,
			})
			return
		}
		c.JSON(consts.StatusOK, s.GetSnapshotStatus(user.UserID, portfolioID))
	}
}

func DeleteRecord(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的记录ID"})
			return
		}
		rows, err := gorm.G[models.PortfolioRecord](db).Where("portfolio_id = ? AND id = ?", portfolioID, id).Delete(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if rows == 0 {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "记录不存在"})
			return
		}
		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
