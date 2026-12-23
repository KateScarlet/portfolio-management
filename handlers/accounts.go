package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ListAccounts(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Order("is_default DESC, created_at ASC").Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, accounts)
	}
}

func CreateAccount(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Broker      string `json:"broker"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		body.Name = strings.TrimSpace(body.Name)
		if body.Name == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "账户名称不能为空"})
			return
		}

		account := models.Account{
			ID:          uuid.New(),
			UserID:      user.UserID,
			Name:        body.Name,
			Description: body.Description,
			Broker:      body.Broker,
		}

		if err := gorm.G[models.Account](db).Create(ctx, &account); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusCreated, account)
	}
}

func UpdateAccount(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		id := c.Param("id")
		_, err := gorm.G[models.Account](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		var body struct {
			Name        *string `json:"name"`
			Description *string `json:"description"`
			Broker      *string `json:"broker"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			trimmed := strings.TrimSpace(*body.Name)
			if trimmed == "" {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "账户名称不能为空"})
				return
			}
			updates["name"] = trimmed
		}
		if body.Description != nil {
			updates["description"] = *body.Description
		}
		if body.Broker != nil {
			updates["broker"] = *body.Broker
		}

		if len(updates) == 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有可更新的字段"})
			return
		}

		if _, err := gorm.G[map[string]any](db).Table("accounts").Where("user_id = ? AND id = ?", user.UserID, id).Updates(ctx, updates); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		account, err := gorm.G[models.Account](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		c.JSON(consts.StatusOK, account)
	}
}

func DeleteAccount(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		id := c.Param("id")

		account, err := gorm.G[models.Account](db).Where("user_id = ? AND id = ?", user.UserID, id).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		if account.IsDefault {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能删除默认账户"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			defaultAccount, err := gorm.G[models.Account](tx).Where("user_id = ? AND is_default = ?", user.UserID, true).First(ctx)
			if err != nil {
				return fmt.Errorf("未找到默认账户")
			}

			var sourceHoldings []models.Holding
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND account_id = ?", user.UserID, account.ID).
				Find(&sourceHoldings).Error; err != nil {
				return err
			}

			for i := range sourceHoldings {
				src := &sourceHoldings[i]
				var dst models.Holding
				var lookup *gorm.DB
				if src.Symbol != "" {
					lookup = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("portfolio_id = ? AND symbol = ? AND account_id = ? AND symbol != ''", src.PortfolioID, src.Symbol, defaultAccount.ID).
						First(&dst)
				} else {
					lookup = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("portfolio_id = ? AND name = ? AND asset_id = ? AND account_id = ? AND symbol = ''", src.PortfolioID, src.Name, src.AssetId, defaultAccount.ID).
						First(&dst)
				}

				if errors.Is(lookup.Error, gorm.ErrRecordNotFound) {
					if err := tx.Model(src).Update("account_id", defaultAccount.ID).Error; err != nil {
						return err
					}
					continue
				}
				if lookup.Error != nil {
					return lookup.Error
				}

				if dst.Currency != src.Currency || dst.Market != src.Market {
					return &httpError{
						status: consts.StatusConflict,
						msg:    "默认账户中存在同名但不同币种或市场的持仓，无法自动合并，请先手动处理",
					}
				}

				if err := tx.Model(&models.HoldingLot{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}
				if err := tx.Model(&models.Dividend{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}
				if err := tx.Model(&models.FundTransaction{}).Where("holding_id = ?", src.ID).Update("holding_id", dst.ID).Error; err != nil {
					return err
				}

				dst.TotalDividends = dst.TotalDividends.Add(src.TotalDividends)
				if dst.Price.IsZero() && src.Price.IsPositive() {
					dst.Price = src.Price
				}
				if !src.Date.IsZero() && (dst.Date.IsZero() || src.Date.Before(dst.Date)) {
					dst.Date = src.Date
				}
				mergedLots, err := models.LoadLots(tx, dst.ID)
				if err != nil {
					return err
				}
				models.RecalcFromLots(&dst, mergedLots)
				if err := tx.Save(&dst).Error; err != nil {
					return err
				}
				if err := tx.Delete(src).Error; err != nil {
					return err
				}
			}

			if _, err := gorm.G[models.Account](tx).Where("id = ?", account.ID).Delete(ctx); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			if he, ok := errors.AsType[*httpError](err); ok {
				c.JSON(he.status, map[string]string{"error": he.msg})
			} else {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			return
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}

// HoldingWithAccount is a Holding enriched with account name for the account view.
type HoldingWithAccount struct {
	models.Holding
	AccountName string              `json:"accountName"`
	Lots        []models.HoldingLot `json:"lots"`
}

// ListAllAccountHoldings returns all holdings across all portfolios with account names.
func ListAllAccountHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		// Load all accounts for name lookup
		accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		accountNameMap := make(map[uuid.UUID]string, len(accounts))
		for _, a := range accounts {
			accountNameMap[a.ID] = a.Name
		}

		// Load all holdings across all portfolios
		holdings, err := gorm.G[models.Holding](db).Where("user_id = ?", user.UserID).Order("asset_id").Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Load lots for all holdings
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Filter by account_id if specified
		filterAccountID := c.Query("account_id")
		if filterAccountID != "" {
			filtered := make([]models.Holding, 0)
			for i := range holdings {
				if holdings[i].AccountID.String() == filterAccountID {
					filtered = append(filtered, holdings[i])
				}
			}
			holdings = filtered
		}

		// Currency conversion
		if displayCurrency := c.Query("currency"); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		// Enrich with account names
		result := make([]HoldingWithAccount, len(holdings))
		for i := range holdings {
			accountName := accountNameMap[holdings[i].AccountID]
			result[i] = HoldingWithAccount{
				Holding:     holdings[i],
				AccountName: accountName,
				Lots:        lotsMap[holdings[i].ID],
			}
		}

		c.JSON(consts.StatusOK, result)
	}
}

// ListAccountHoldings returns raw holdings for a specific account.
func ListAccountHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		accountID := c.Param("id")

		// Verify account ownership
		_, err := gorm.G[models.Account](db).Where("user_id = ? AND id = ?", user.UserID, accountID).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "账户不存在"})
			return
		}

		holdings, err := gorm.G[models.Holding](db).Where("user_id = ? AND account_id = ?", user.UserID, accountID).Order("asset_id").Find(ctx)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Load lots for all holdings
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if displayCurrency := c.Query("currency"); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		// Attach lots to response
		type HoldingWithLots struct {
			models.Holding
			Lots []models.HoldingLot `json:"lots"`
		}
		result := make([]HoldingWithLots, len(holdings))
		for i := range holdings {
			result[i] = HoldingWithLots{Holding: holdings[i], Lots: lotsMap[holdings[i].ID]}
		}

		c.JSON(consts.StatusOK, result)
	}
}
