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
	"gorm.io/gorm/clause"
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
			writeInternalError(c, err)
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
			writeInternalError(c, err)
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

		id, err := uuid.Parse(c.Param("id"))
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

		var portfolio models.Portfolio
		res := db.WithContext(ctx).Model(&portfolio).
			Clauses(clause.Returning{}).
			Where("user_id = ? AND id = ?", user.UserID, id).
			Updates(updates)
		if res.Error != nil {
			writeInternalError(c, res.Error)
			return
		}
		if res.RowsAffected == 0 {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "投资组合不存在"})
			return
		}
		c.JSON(consts.StatusOK, portfolio)
	}
}

func DeletePortfolio(db *gorm.DB, priceScheduler *scheduler.PriceScheduler) app.HandlerFunc {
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
			writeInternalError(c, err)
			return
		}
		if count <= 1 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "至少需要保留一个投资组合"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var boundConfigs []models.AccountSyncConfig
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
				Where("user_id = ? AND target_portfolio_id = ?", user.UserID, portfolio.ID).
				Find(&boundConfigs).Error; err != nil {
				return err
			}
			if len(boundConfigs) > 0 {
				accountIDs := make([]uuid.UUID, len(boundConfigs))
				for i := range boundConfigs {
					accountIDs[i] = boundConfigs[i].AccountID
				}
				var boundAccounts []models.Account
				_ = tx.Select("name").Where("id IN ? AND user_id = ?", accountIDs, user.UserID).Find(&boundAccounts).Error
				names := make([]string, 0, len(boundAccounts))
				for _, acc := range boundAccounts {
					if n := strings.TrimSpace(acc.Name); n != "" {
						names = append(names, n)
					}
				}
				msg := "该投资组合仍被 API 同步账户用作目标组合，请先在账户管理中修改其目标组合或转为手工账户后再删除"
				if len(names) > 0 {
					msg = "该投资组合仍被 API 同步账户（" + strings.Join(names, "、") + "）用作目标组合，请先在账户管理中修改其目标组合或转为手工账户后再删除"
				}
				return &httpError{status: consts.StatusConflict, msg: msg}
			}

			if _, delErr := gorm.G[models.HoldingTag](tx).Where("holding_id IN (SELECT id FROM holdings WHERE portfolio_id = ?)", id).Delete(ctx); delErr != nil {
				return delErr
			}
			if _, delErr := gorm.G[models.PortfolioTagTarget](tx).Where("portfolio_id = ?", id).Delete(ctx); delErr != nil {
				return delErr
			}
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
			writeHTTPError(c, err)
			return
		}

		if priceScheduler != nil {
			priceScheduler.StopPortfolio(user.UserID, portfolio.ID)
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
