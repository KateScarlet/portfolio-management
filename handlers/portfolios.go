package handlers

import (
	"context"
	"strings"
	"uuid"

	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

func ListPortfolios(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		portfolios, err := gorm.G[models.Portfolio](db).Where("user_id = ?", user.UserID).Order("is_default DESC, created_at ASC").Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, portfolios)
	}
}

func CreatePortfolio(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		body.Name = strings.TrimSpace(body.Name)
		if body.Name == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "投资组合名称不能为空"})
			return
		}

		portfolio := models.Portfolio{
			ID:          uuid.New(),
			UserID:      user.UserID,
			Name:        body.Name,
			Description: body.Description,
			IsDefault:   false,
		}

		if err := gorm.G[models.Portfolio](db).Create(ctx, &portfolio); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusCreated, portfolio)
	}
}

func UpdatePortfolio(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		id := c.Param("id")
		portfolio, err := gorm.G[models.Portfolio](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "投资组合不存在"})
			return
		}

		var body struct {
			Name        *string `json:"name"`
			Description *string `json:"description"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			trimmed := strings.TrimSpace(*body.Name)
			if trimmed == "" {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "投资组合名称不能为空"})
				return
			}
			updates["name"] = trimmed
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}

		if len(updates) == 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有可更新的字段"})
			return
		}

		if _, err := gorm.G[map[string]any](db).Table("portfolios").Where("user_id = ? AND id = ?", user.UserID, id).Updates(ctx, updates); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		portfolio, err = gorm.G[models.Portfolio](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, portfolio)
	}
}

func DeletePortfolio(db *gorm.DB, sched ...*scheduler.PriceScheduler) app.HandlerFunc {
	var priceScheduler *scheduler.PriceScheduler
	if len(sched) > 0 {
		priceScheduler = sched[0]
	}
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		id := c.Param("id")

		portfolio, err := gorm.G[models.Portfolio](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "投资组合不存在"})
			return
		}

		if portfolio.IsDefault {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能删除默认组合"})
			return
		}

		var count int64
		if err := db.WithContext(ctx).Model(&models.Portfolio{}).Where("user_id = ?", user.UserID).Count(&count).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if count <= 1 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "至少需要保留一个投资组合"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, delErr := gorm.G[models.HoldingLot](tx).Where("holding_id IN (SELECT id FROM holdings WHERE portfolio_id = ?)", id).Delete(ctx); delErr != nil {
				return delErr
			}
			if _, delErr := gorm.G[models.Dividend](tx).Where("portfolio_id = ?", id).Delete(ctx); delErr != nil {
				return delErr
			}
			if _, delErr := gorm.G[models.Holding](tx).Where("portfolio_id = ?", id).Delete(ctx); delErr != nil {
				return delErr
			}
			if _, err := gorm.G[models.PortfolioRecord](tx).Where("portfolio_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Setting](tx).Where("portfolio_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.AvailableFund](tx).Where("portfolio_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.FundTransaction](tx).Where("portfolio_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Portfolio](tx).Where("id = ?", id).Delete(ctx); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if priceScheduler != nil {
			priceScheduler.StopPortfolio(user.UserID, portfolio.ID)
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
