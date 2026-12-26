package handlers

import (
	"context"
	"errors"
	"time"
	"uuid"

	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func UpdateLot(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdingID, err := uuid.Parse(c.Param("hid"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的持仓ID"})
			return
		}
		lotID, err := uuid.Parse(c.Param("lid"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的记录ID"})
			return
		}

		var input struct {
			Date       *time.Time       `json:"date"`
			Shares     *decimal.Decimal `json:"shares"`
			CostPrice  *decimal.Decimal `json:"costPrice"`
			Cost       *decimal.Decimal `json:"cost"`
			ValueAdded *decimal.Decimal `json:"valueAdded"`
			Fee        *decimal.Decimal `json:"fee"`
		}
		if err := c.BindJSON(&input); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		if input.Shares != nil && input.Shares.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "交易记录股数不能为负数"})
			return
		}
		if input.CostPrice != nil && input.CostPrice.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "交易记录单价不能为负数"})
			return
		}
		if input.Cost != nil && input.Cost.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "交易记录成本不能为负数"})
			return
		}

		if input.Fee != nil && input.Fee.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "交易记录手续费不能为负数"})
			return
		}

		updates := make(map[string]any)
		if input.Date != nil {
			updates["date"] = *input.Date
		}
		if input.Shares != nil {
			updates["shares"] = *input.Shares
		}
		if input.CostPrice != nil {
			updates["cost_price"] = *input.CostPrice
		}
		if input.Cost != nil {
			updates["cost"] = *input.Cost
		}
		if input.ValueAdded != nil {
			updates["value_added"] = *input.ValueAdded
		}
		if input.Fee != nil {
			updates["fee"] = *input.Fee
		}

		if len(updates) == 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有可更新的字段"})
			return
		}

		var holding models.Holding
		var remainingLots []models.HoldingLot
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// 持仓必须同时属于当前用户和 URL 中的组合，不能只信任持仓 UUID。
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND portfolio_id = ? AND user_id = ?", holdingID, portfolioID, user.UserID).
				First(&holding).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "持仓不存在"}
				}
				return err
			}
			if err := ensureManualAccount(tx, user.UserID, holding.AccountID); err != nil {
				return err
			}

			var existingLot models.HoldingLot
			if err := tx.Where("id = ? AND holding_id = ?", lotID, holding.ID).First(&existingLot).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "交易记录不存在"}
				}
				return err
			}
			if existingLot.Type == "valuation" || existingLot.Source == "valuation" {
				return &httpError{status: consts.StatusConflict, msg: "估值调整记录不支持直接编辑，请通过更新持仓估值修改"}
			}
			if input.ValueAdded != nil && input.ValueAdded.IsNegative() {
				return &httpError{status: consts.StatusBadRequest, msg: "交易记录市值变动不能为负数"}
			}
			if existingLot.Source == "dividend_reinvest" {
				return &httpError{status: consts.StatusConflict, msg: "分红再投资批次只能通过编辑分红记录修改"}
			}
			var dividendLotCount int64
			if err := tx.Model(&models.Dividend{}).Where("holding_lot_id = ?", lotID).Count(&dividendLotCount).Error; err != nil {
				return err
			}
			if dividendLotCount > 0 {
				return &httpError{status: consts.StatusConflict, msg: "分红再投资批次只能通过编辑分红记录修改"}
			}

			// 先记录旧值，计算资金差额
			currency := holding.Currency
			if currency == "" {
				currency = "CNY"
			}

			var fundDelta decimal.Decimal
			if existingLot.Type == "sell" {
				newValueAdded := existingLot.ValueAdded
				if input.ValueAdded != nil {
					newValueAdded = *input.ValueAdded
				}
				newFee := existingLot.Fee
				if input.Fee != nil {
					newFee = *input.Fee
				}
				if newFee.IsPositive() && !newFee.LessThan(newValueAdded) {
					return &httpError{status: consts.StatusBadRequest, msg: "手续费不能超过卖出收入"}
				}
				oldRealized := existingLot.ValueAdded.Sub(existingLot.Fee)
				newRealized := newValueAdded.Sub(newFee)
				fundDelta = newRealized.Sub(oldRealized)
			} else {
				oldCost := existingLot.Cost.Add(existingLot.Fee)
				newCost := oldCost
				if input.Cost != nil {
					newCost = input.Cost.Add(existingLot.Fee)
				}
				if input.Fee != nil {
					if input.Cost != nil {
						newCost = input.Cost.Add(*input.Fee)
					} else {
						newCost = existingLot.Cost.Add(*input.Fee)
					}
				}
				fundDelta = oldCost.Sub(newCost) // 正数=退款, 负数=补扣
			}

			// 应用资金差额
			if fundDelta.IsPositive() {
				if err := addAvailableFund(tx, user.UserID, portfolioID, currency, fundDelta); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "adjust_refund",
					Amount:      fundDelta,
					Currency:    currency,
					HoldingID:   &holdingID,
					Note:        "调整交易记录退回资金",
				}).Error; err != nil {
					return err
				}
			} else if fundDelta.IsNegative() {
				abs := fundDelta.Abs()
				if err := deductAvailableFund(tx, user.UserID, portfolioID, currency, abs); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "adjust_deduct",
					Amount:      abs,
					Currency:    currency,
					HoldingID:   &holdingID,
					Note:        "调整交易记录补扣资金",
				}).Error; err != nil {
					return err
				}
			}

			if holding.Symbol == "" && existingLot.Type == "sell" && input.CostPrice == nil && existingLot.CostPrice.IsPositive() {
				newShares := existingLot.Shares
				if input.Shares != nil {
					newShares = *input.Shares
				}
				newValueAdded := existingLot.ValueAdded
				if input.ValueAdded != nil {
					newValueAdded = *input.ValueAdded
				}
				if newShares.IsPositive() && newValueAdded.IsPositive() {
					updates["cost_price"] = newValueAdded.Div(newShares)
				}
			}
			if err := tx.Model(&models.HoldingLot{}).Where("id = ? AND holding_id = ?", lotID, holding.ID).Updates(updates).Error; err != nil {
				return err
			}
			if holding.Symbol == "" {
				if err := reconcileManualSellValuations(tx, holding.ID); err != nil {
					return err
				}
			}
			remainingLots, err = models.LoadLots(tx, holding.ID)
			if err != nil {
				return err
			}
			if err := models.ValidateLotsTimeline(holding.Symbol, remainingLots); err != nil {
				return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
			}
			preserveID := uuid.Nil()
			if existingLot.Type == "sell" && input.Cost != nil {
				preserveID = existingLot.ID
			}
			changedLots := models.RecalcSellLotCosts(holding.Symbol, remainingLots, preserveID)
			for i := range changedLots {
				if err := tx.Model(&models.HoldingLot{}).
					Where("id = ? AND holding_id = ?", changedLots[i].ID, holding.ID).
					Update("cost", changedLots[i].Cost).Error; err != nil {
					return err
				}
			}
			if err := recalcHoldingWithCashDividends(tx, &holding, remainingLots); err != nil {
				return err
			}
			if holding.Shares.IsNegative() {
				return &httpError{status: consts.StatusBadRequest, msg: "修改交易记录会导致持仓份额为负数"}
			}
			if holding.Symbol == "" && holding.Value.IsNegative() {
				return &httpError{status: consts.StatusBadRequest, msg: "修改交易记录会导致持仓市值为负数"}
			}
			return tx.Save(&holding).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, HoldingResponse{Holding: holding, Lots: remainingLots})
	}
}

func DeleteLot(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdingID, err := uuid.Parse(c.Param("hid"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的持仓ID"})
			return
		}
		lotID, err := uuid.Parse(c.Param("lid"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的记录ID"})
			return
		}

		var holding models.Holding
		var remainingLots []models.HoldingLot
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// 持仓必须同时属于当前用户和 URL 中的组合，不能只信任持仓 UUID。
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND portfolio_id = ? AND user_id = ?", holdingID, portfolioID, user.UserID).
				First(&holding).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "持仓不存在"}
				}
				return err
			}
			if err := ensureManualAccount(tx, user.UserID, holding.AccountID); err != nil {
				return err
			}

			var lot models.HoldingLot
			if err := tx.Where("id = ? AND holding_id = ?", lotID, holding.ID).First(&lot).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "交易记录不存在"}
				}
				return err
			}
			if lot.Type == "valuation" || lot.Source == "valuation" {
				return &httpError{status: consts.StatusConflict, msg: "估值调整记录不支持直接删除，请通过更新持仓估值修改"}
			}
			if lot.Source == "dividend_reinvest" {
				return &httpError{status: consts.StatusConflict, msg: "分红再投资批次只能通过删除分红记录撤销"}
			}
			var dividendLotCount int64
			if err := tx.Model(&models.Dividend{}).Where("holding_lot_id = ?", lotID).Count(&dividendLotCount).Error; err != nil {
				return err
			}
			if dividendLotCount > 0 {
				return &httpError{status: consts.StatusConflict, msg: "分红再投资批次只能通过删除分红记录撤销"}
			}

			// 回退资金: 买入退回 cost+fee, 卖出扣回 valueAdded-fee
			currency := holding.Currency
			if currency == "" {
				currency = "CNY"
			}
			var fundDelta decimal.Decimal
			if lot.Type == "sell" {
				fundDelta = lot.ValueAdded.Sub(lot.Fee).Neg()
			} else {
				fundDelta = lot.Cost.Add(lot.Fee)
			}
			if fundDelta.IsPositive() {
				if err := addAvailableFund(tx, user.UserID, portfolioID, currency, fundDelta); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "delete_refund",
					Amount:      fundDelta,
					Currency:    currency,
					HoldingID:   &holdingID,
					Note:        "删除交易记录退回资金",
				}).Error; err != nil {
					return err
				}
			} else if fundDelta.IsNegative() {
				if err := deductAvailableFund(tx, user.UserID, portfolioID, currency, fundDelta.Abs()); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "delete_deduct",
					Amount:      fundDelta.Abs(),
					Currency:    currency,
					HoldingID:   &holdingID,
					Note:        "删除交易记录扣回资金",
				}).Error; err != nil {
					return err
				}
			}

			if err := tx.Where("id = ? AND holding_id = ?", lotID, holding.ID).Delete(&models.HoldingLot{}).Error; err != nil {
				return err
			}
			if holding.Symbol == "" {
				if err := reconcileManualSellValuations(tx, holding.ID); err != nil {
					return err
				}
			}
			remainingLots, err = models.LoadLots(tx, holding.ID)
			if err != nil {
				return err
			}
			if err := models.ValidateLotsTimeline(holding.Symbol, remainingLots); err != nil {
				return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
			}
			changedLots := models.RecalcSellLotCosts(holding.Symbol, remainingLots, uuid.Nil())
			for i := range changedLots {
				if err := tx.Model(&models.HoldingLot{}).
					Where("id = ? AND holding_id = ?", changedLots[i].ID, holding.ID).
					Update("cost", changedLots[i].Cost).Error; err != nil {
					return err
				}
			}
			if err := recalcHoldingWithCashDividends(tx, &holding, remainingLots); err != nil {
				return err
			}
			if holding.Shares.IsNegative() {
				return &httpError{status: consts.StatusBadRequest, msg: "删除交易记录会导致持仓份额为负数"}
			}
			if holding.Symbol == "" && holding.Value.IsNegative() {
				return &httpError{status: consts.StatusBadRequest, msg: "删除交易记录会导致持仓市值为负数"}
			}
			return tx.Save(&holding).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, HoldingResponse{Holding: holding, Lots: remainingLots})
	}
}
