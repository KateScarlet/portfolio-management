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

type SellRequest struct {
	Shares decimal.Decimal `json:"shares"`
	Price  decimal.Decimal `json:"price"`
	Value  decimal.Decimal `json:"value"`
	Fee    decimal.Decimal `json:"fee"`
	Date   *time.Time      `json:"date,omitempty"`
}

func SellHolding(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的持仓ID"})
			return
		}

		var input SellRequest
		if err := c.BindJSON(&input); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if input.Fee.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "手续费不能为负数"})
			return
		}
		if input.Shares.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "股数不能为负数"})
			return
		}
		if input.Value.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "金额不能为负数"})
			return
		}
		if input.Shares.IsZero() && input.Value.IsZero() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "需要提供股数或金额"})
			return
		}

		var holding models.Holding
		var realizedValue decimal.Decimal
		var costReduction decimal.Decimal
		var newFundsAmount decimal.Decimal

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("portfolio_id = ? AND user_id = ?", portfolioID, user.UserID).
				First(&holding, "id = ?", id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "持仓不存在"}
				}
				return err
			}
			if err := ensureManualAccount(tx, user.UserID, holding.AccountID); err != nil {
				return err
			}

			lots, err := models.LoadLots(tx, holding.ID)
			if err != nil {
				return err
			}

			costBasis := models.CostBasis(lots)
			var grossProceeds decimal.Decimal
			var sellShares decimal.Decimal
			var sellPrice decimal.Decimal

			switch {
			case input.Shares.IsPositive():
				if !holding.Shares.IsPositive() {
					return &httpError{status: consts.StatusBadRequest, msg: "当前持仓份额为 0，请按金额卖出"}
				}
				if input.Shares.GreaterThan(holding.Shares) {
					return &httpError{status: consts.StatusBadRequest, msg: "卖出股数超过持仓"}
				}
				if !input.Price.IsPositive() {
					return &httpError{status: consts.StatusBadRequest, msg: "价格必须大于0"}
				}
				grossProceeds = input.Shares.Mul(input.Price)
				if holding.Symbol == "" && grossProceeds.GreaterThan(holding.Value) {
					return &httpError{status: consts.StatusBadRequest, msg: "卖出金额超过持仓市值，请先更新持仓估值"}
				}
				realizedValue = grossProceeds.Sub(input.Fee)
				sellShares = input.Shares
				sellPrice = input.Price
				if input.Shares.GreaterThanOrEqual(holding.Shares) {
					costReduction = costBasis
				} else {
					costReduction = costBasis.Div(holding.Shares).Mul(input.Shares)
				}
			case input.Value.IsPositive():
				if holding.Symbol != "" {
					if !holding.Shares.IsPositive() {
						return &httpError{status: consts.StatusBadRequest, msg: "卖出股数超过持仓"}
					}
					if !input.Price.IsPositive() {
						return &httpError{status: consts.StatusBadRequest, msg: "价格必须大于0"}
					}
					maxProceeds := holding.Shares.Mul(input.Price)
					if input.Value.GreaterThan(maxProceeds) {
						return &httpError{status: consts.StatusBadRequest, msg: "卖出金额超过持仓"}
					}
					if input.Value.Equal(maxProceeds) {
						sellShares = holding.Shares
					} else {
						sellShares = input.Value.Div(input.Price)
						if sellShares.GreaterThan(holding.Shares) {
							sellShares = holding.Shares
						}
					}
					grossProceeds = input.Value
					realizedValue = input.Value.Sub(input.Fee)
					sellPrice = input.Price
					if sellShares.GreaterThanOrEqual(holding.Shares) {
						costReduction = costBasis
					} else {
						costReduction = costBasis.Div(holding.Shares).Mul(sellShares)
					}
				} else {
					if input.Value.GreaterThan(holding.Value) {
						return &httpError{status: consts.StatusBadRequest, msg: "卖出金额超过持仓"}
					}
					grossProceeds = input.Value
					realizedValue = input.Value.Sub(input.Fee)
					if holding.Value.IsPositive() {
						if input.Value.GreaterThanOrEqual(holding.Value) {
							costReduction = costBasis
						} else {
							costReduction = costBasis.Div(holding.Value).Mul(input.Value)
						}
					} else if costBasis.IsPositive() {
						costReduction = costBasis
					}
					if holding.Shares.IsPositive() && holding.Value.IsPositive() {
						if input.Value.GreaterThanOrEqual(holding.Value) {
							sellShares = holding.Shares
						} else {
							sellShares = holding.Shares.Mul(input.Value).Div(holding.Value)
						}
					}
				}
			default:
				return &httpError{status: consts.StatusBadRequest, msg: "需要提供股数或金额"}
			}

			if input.Fee.IsPositive() && !input.Fee.LessThan(grossProceeds) {
				return &httpError{status: consts.StatusBadRequest, msg: "手续费不能超过卖出收入"}
			}

			sellDate := time.Now()
			if input.Date != nil && !input.Date.IsZero() {
				sellDate = *input.Date
			}

			var valuationLot *models.HoldingLot
			if holding.Symbol == "" && input.Shares.IsPositive() && sellShares.Equal(holding.Shares) && grossProceeds.LessThan(holding.Value) {
				valuationLot = &models.HoldingLot{
					ID:         uuid.New(),
					HoldingID:  holding.ID,
					Type:       "valuation",
					Date:       sellDate,
					Cost:       decimal.Zero,
					ValueAdded: grossProceeds.Sub(holding.Value),
					Source:     "valuation",
				}
			}

			sellLot := models.HoldingLot{
				ID:         uuid.New(),
				HoldingID:  holding.ID,
				Type:       "sell",
				Date:       sellDate,
				Shares:     sellShares,
				CostPrice:  sellPrice,
				Cost:       costReduction,
				ValueAdded: grossProceeds,
				Fee:        input.Fee,
			}

			if valuationLot != nil {
				lots = append(lots, *valuationLot)
			}
			lots = append(lots, sellLot)
			if err := models.ValidateLotsTimeline(holding.Symbol, lots); err != nil {
				return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
			}
			changedLots := models.RecalcSellLotCosts(holding.Symbol, lots, uuid.Nil())
			sellLot.Cost = lots[len(lots)-1].Cost
			if err := recalcHoldingWithCashDividends(tx, &holding, lots); err != nil {
				return err
			}
			if holding.Shares.IsNegative() || (holding.Symbol == "" && holding.Value.IsNegative()) {
				return &httpError{status: consts.StatusBadRequest, msg: "卖出后持仓数量或市值为负数"}
			}

			updates := map[string]any{
				"shares":     holding.Shares,
				"value":      holding.Value,
				"cost":       holding.Cost,
				"cost_price": holding.CostPrice,
			}
			if err := tx.Model(&holding).Updates(updates).Error; err != nil {
				return err
			}
			if valuationLot != nil {
				if err := models.CreateLot(tx, valuationLot); err != nil {
					return err
				}
			}
			if err := models.CreateLot(tx, &sellLot); err != nil {
				return err
			}
			for i := range changedLots {
				if changedLots[i].ID == sellLot.ID {
					continue
				}
				if err := tx.Model(&models.HoldingLot{}).
					Where("id = ? AND holding_id = ?", changedLots[i].ID, holding.ID).
					Update("cost", changedLots[i].Cost).Error; err != nil {
					return err
				}
			}

			if realizedValue.IsPositive() {
				currency := holding.Currency
				if currency == "" {
					currency = "CNY"
				}

				newFundsAmount, err = addAvailableFundReturningBalance(tx, user.UserID, portfolioID, currency, realizedValue)
				if err != nil {
					return err
				}

				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "sell",
					Amount:      realizedValue,
					Currency:    currency,
					HoldingID:   &holding.ID,
				}).Error; err != nil {
					return err
				}
			}

			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		// Reload lots for response
		lots, err := models.LoadLots(db, holding.ID)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		c.JSON(consts.StatusOK, map[string]any{
			"soldHolding":    HoldingResponse{Holding: holding, Lots: lots},
			"availableFunds": newFundsAmount.StringFixed(2),
		})
	}
}
