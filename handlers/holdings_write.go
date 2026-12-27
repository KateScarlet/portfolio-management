package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CreateHoldingInput struct {
	models.Holding
	TagIDs []string `json:"tagIds"`
}

func recalcHoldingWithCashDividends(tx *gorm.DB, h *models.Holding, lots []models.HoldingLot) error {
	cashDivs, err := models.LoadCashDividendsByHoldingIDs(tx, []uuid.UUID{h.ID})
	if err != nil {
		return err
	}
	models.RecalcFromLotsWithCashDividends(h, lots, cashDivs[h.ID])
	return nil
}

func CreateHolding(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var input CreateHoldingInput
		if err := c.BindJSON(&input); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		var parsedTagIDs []uuid.UUID
		if len(input.TagIDs) > 0 {
			var parseErr error
			parsedTagIDs, parseErr = parseTagIDList(input.TagIDs)
			if parseErr != nil {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": parseErr.Error()})
				return
			}
		}

		if input.Symbol != "" && input.Market != "" {
			input.Symbol = marketsource.NormalizeSymbol(input.Symbol, input.Market)
		}
		input.Currency = normalizeCurrency(input.Currency)
		if input.Currency == "" {
			input.Currency = "CNY"
		}
		input.Name = strings.TrimSpace(input.Name)
		if input.Symbol == "" && input.Name == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "手工资产名称不能为空"})
			return
		}

		if input.AssetId == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "assetId 不能为空"})
			return
		}
		if !models.IsValidAssetID(input.AssetId) {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 assetId"})
			return
		}
		if input.Shares.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "股数不能为负数"})
			return
		}
		if input.Cost.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "成本不能为负数"})
			return
		}
		if input.CostPrice.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "成本价不能为负数"})
			return
		}
		if input.Fee.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "手续费不能为负数"})
			return
		}
		if input.Price.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "价格不能为负数"})
			return
		}
		if input.Value.IsNegative() {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "市值不能为负数"})
			return
		}
		if input.Hidden {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "仅 API 托管账户支持隐藏资产"})
			return
		}
		input.Hidden = false
		input.TotalDividends = decimal.Zero

		isRegisterOnly := input.Shares.IsZero() && input.Cost.IsZero()
		if isRegisterOnly && (input.Value.IsPositive() || input.Fee.IsPositive()) {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "仅登记资产时市值和手续费必须为 0"})
			return
		}

		var created bool
		var result models.Holding
		var resultLots []models.HoldingLot
		var resultTags []models.Tag
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if input.AccountID == uuid.Nil() {
				var defaultAccount models.Account
				if err := tx.Where("user_id = ? AND is_default = ?", user.UserID, true).First(&defaultAccount).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return &httpError{status: consts.StatusBadRequest, msg: "默认账户不存在"}
					}
					return err
				}
				input.AccountID = defaultAccount.ID
			}
			if err := ensureManualAccount(tx, user.UserID, input.AccountID); err != nil {
				return err
			}

			var existing models.Holding
			var res *gorm.DB
			if input.Symbol != "" {
				res = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("portfolio_id = ? AND symbol = ? AND account_id = ? AND symbol != ''", portfolioID, input.Symbol, input.AccountID).
					First(&existing)
			} else {
				res = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("portfolio_id = ? AND name = ? AND asset_id = ? AND account_id = ? AND symbol = ''", portfolioID, input.Name, input.AssetId, input.AccountID).
					First(&existing)
			}

			if res.Error == nil {
				if isRegisterOnly {
					return &httpError{status: consts.StatusBadRequest, msg: "该资产已存在"}
				}
				inputCurrency := normalizeCurrency(input.Currency)
				if inputCurrency == "" {
					inputCurrency = "CNY"
				}
				existingCurrency := normalizeCurrency(existing.Currency)
				if existingCurrency == "" {
					existingCurrency = "CNY"
				}
				if inputCurrency != existingCurrency {
					return &httpError{
						status: consts.StatusBadRequest,
						msg:    fmt.Sprintf("该资产已存在且计价币种为 %s，不能使用 %s 合并", existingCurrency, inputCurrency),
					}
				}
				if existing.Symbol != "" && input.Market != "" && existing.Market != "" && input.Market != existing.Market {
					return &httpError{
						status: consts.StatusBadRequest,
						msg:    fmt.Sprintf("该资产已存在且所属市场为 %s，不能与 %s 合并", existing.Market, input.Market),
					}
				}
				// Load existing lots and append new lot without replacing historical rows
				existingLots, err := models.LoadLots(tx, existing.ID)
				if err != nil {
					return err
				}
				newLot := models.HoldingLot{
					ID:         uuid.New(),
					HoldingID:  existing.ID,
					Date:       input.Date,
					Shares:     input.Shares,
					CostPrice:  input.CostPrice,
					Cost:       input.Cost,
					ValueAdded: input.Value,
					Fee:        input.Fee,
				}
				if newLot.Date.IsZero() {
					newLot.Date = time.Now()
				}
				existingLots = append(existingLots, newLot)
				if existing.Symbol != "" && input.Price.IsPositive() {
					existing.Price = input.Price
				}
				changedLots := models.RecalcSellLotCosts(existing.Symbol, existingLots, uuid.Nil())
				if err := recalcHoldingWithCashDividends(tx, &existing, existingLots); err != nil {
					return err
				}
				created = false
				result = existing
				if err := tx.Save(&existing).Error; err != nil {
					return err
				}
				if err := models.CreateLot(tx, &newLot); err != nil {
					return err
				}
				for i := range changedLots {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ? AND holding_id = ?", changedLots[i].ID, existing.ID).
						Update("cost", changedLots[i].Cost).Error; err != nil {
						return err
					}
				}
				resultLots = existingLots
				tagsMap, err := models.LoadTagsByHoldingIDs(tx, []uuid.UUID{existing.ID})
				if err != nil {
					return err
				}
				if len(parsedTagIDs) > 0 {
					mergedIDs := make([]uuid.UUID, 0, len(tagsMap[existing.ID])+len(parsedTagIDs))
					for _, tg := range tagsMap[existing.ID] {
						mergedIDs = append(mergedIDs, tg.ID)
					}
					mergedIDs = append(mergedIDs, parsedTagIDs...)
					resolved, err := models.ReplaceHoldingTags(tx, user.UserID, existing.ID, mergedIDs)
					if err != nil {
						return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
					}
					resultTags = resolved
				} else {
					resultTags = tagsMap[existing.ID]
				}
			} else {
				if !errors.Is(res.Error, gorm.ErrRecordNotFound) {
					return res.Error
				}

				input.ID = uuid.New()
				input.UserID = user.UserID
				input.PortfolioID = portfolioID
				input.Currency = normalizeCurrency(input.Currency)
				if input.Currency == "" {
					input.Currency = "CNY"
				}
				created = true
				if err := tx.Create(&input.Holding).Error; err != nil {
					return err
				}
				result = input.Holding
				if !isRegisterOnly {
					newLot := models.HoldingLot{
						ID:         uuid.New(),
						HoldingID:  input.ID,
						Date:       input.Date,
						Shares:     input.Shares,
						CostPrice:  input.CostPrice,
						Cost:       input.Cost,
						ValueAdded: input.Value,
						Fee:        input.Fee,
					}
					if newLot.Date.IsZero() {
						newLot.Date = time.Now()
					}
					if err := models.CreateLot(tx, &newLot); err != nil {
						return err
					}
					resultLots = []models.HoldingLot{newLot}
					models.RecalcFromLotsWithCashDividends(&result, resultLots, decimal.Zero)
					if err := tx.Save(&result).Error; err != nil {
						return err
					}
				} else {
					resultLots = nil
				}
				if len(parsedTagIDs) > 0 {
					resolved, err := models.ReplaceHoldingTags(tx, user.UserID, input.ID, parsedTagIDs)
					if err != nil {
						return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
					}
					resultTags = resolved
				}
			}

			if !isRegisterOnly {
				addedCost := input.Cost.Add(input.Fee)
				if addedCost.IsPositive() {
					holdingCurrency := normalizeCurrency(result.Currency)
					if holdingCurrency == "" {
						holdingCurrency = "CNY"
					}

					if err := deductAvailableFund(tx, user.UserID, portfolioID, holdingCurrency, addedCost); err != nil {
						return err
					}

					if err := tx.Create(&models.FundTransaction{
						ID:          uuid.New(),
						UserID:      user.UserID,
						PortfolioID: portfolioID,
						Type:        "buy",
						Amount:      addedCost,
						Currency:    holdingCurrency,
						HoldingID:   &result.ID,
					}).Error; err != nil {
						return err
					}
				}
			}

			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}
		if created {
			c.JSON(consts.StatusCreated, HoldingResponse{Holding: result, Lots: resultLots, Tags: resultTags})
		} else {
			c.JSON(consts.StatusOK, HoldingResponse{Holding: result, Lots: resultLots, Tags: resultTags})
		}
	}
}

func UpdateHolding(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdingID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "持仓不存在"})
			return
		}
		var updates map[string]any
		if err := c.BindJSON(&updates); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if _, ok := updates["lots"]; ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能批量替换交易记录，请使用交易记录专用接口"})
			return
		}
		if _, ok := updates["assetId"]; ok {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能修改 assetId"})
			return
		}

		allowedFields := map[string]bool{
			"name": true, "symbol": true, "market": true, "price": true,
			"costPrice": true, "date": true, "value": true, "accountId": true, "portfolioId": true,
			"hidden": true,
		}
		safeUpdates := make(map[string]any)
		for k, v := range updates {
			if allowedFields[k] {
				safeUpdates[k] = v
			}
		}

		if len(safeUpdates) == 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "没有可更新的字段"})
			return
		}

		var targetAccountID uuid.UUID
		if accountRaw, ok := safeUpdates["accountId"]; ok {
			accountID, err := uuid.Parse(fmt.Sprint(accountRaw))
			if err != nil || accountID == uuid.Nil() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的账户ID"})
				return
			}
			targetAccountID = accountID
			delete(safeUpdates, "accountId")
			safeUpdates["account_id"] = accountID
		}

		var targetPortfolioID uuid.UUID
		if portfolioRaw, ok := safeUpdates["portfolioId"]; ok {
			pID, err := uuid.Parse(fmt.Sprint(portfolioRaw))
			if err != nil || pID == uuid.Nil() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的组合ID"})
				return
			}
			targetPortfolioID = pID
			delete(safeUpdates, "portfolioId")
			safeUpdates["portfolio_id"] = pID
		}

		var hasNewPrice bool
		var newPrice decimal.Decimal
		if priceRaw, ok := safeUpdates["price"]; ok {
			parsed, parseErr := parseDecimalAny(priceRaw)
			if parseErr != nil || parsed.IsNegative() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的价格格式"})
				return
			}
			hasNewPrice = true
			newPrice = parsed
			safeUpdates["price"] = newPrice
		}

		var hasNewCostPrice bool
		var newCostPrice decimal.Decimal
		if costPriceRaw, ok := safeUpdates["costPrice"]; ok {
			parsed, parseErr := parseDecimalAny(costPriceRaw)
			if parseErr != nil || parsed.IsNegative() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的成本价格式"})
				return
			}
			hasNewCostPrice = true
			newCostPrice = parsed
		}

		var hasNewValue bool
		var newVal decimal.Decimal
		if valueRaw, ok := safeUpdates["value"]; ok {
			parsed, parseErr := parseDecimalAny(valueRaw)
			if parseErr != nil || parsed.IsNegative() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的数值格式"})
				return
			}
			hasNewValue = true
			newVal = parsed
			safeUpdates["value"] = newVal
		}

		var hasHidden bool
		var hiddenVal bool
		if hiddenRaw, ok := safeUpdates["hidden"]; ok {
			val, ok := hiddenRaw.(bool)
			if !ok {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的隐藏状态"})
				return
			}
			hasHidden = true
			hiddenVal = val
			safeUpdates["hidden"] = hiddenVal
		}

		var holding models.Holding
		var lots []models.HoldingLot
		var tags []models.Tag
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("portfolio_id = ? AND user_id = ?", portfolioID, user.UserID).
				First(&holding, "id = ?", holdingID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "持仓不存在"}
				}
				return err
			}
			account, err := loadOwnedAccount(tx, user.UserID, holding.AccountID)
			if err != nil {
				return err
			}
			isAPIManaged := account.IsAPIManaged()
			if hasHidden && hiddenVal && !isAPIManaged {
				return &httpError{status: consts.StatusBadRequest, msg: "仅 API 托管账户支持隐藏资产"}
			}
			if isAPIManaged {
				// Allow manual cost-basis override, portfolio reassignment, and visibility toggle on API-managed holdings.
				for k := range safeUpdates {
					if k != "costPrice" && k != "portfolio_id" && k != "hidden" {
						return &httpError{status: consts.StatusForbidden, msg: apiAccountReadOnlyMsg}
					}
				}
			}

			effectiveSymbol := holding.Symbol
			if symRaw, ok := safeUpdates["symbol"]; ok {
				effectiveSymbol = strings.TrimSpace(fmt.Sprint(symRaw))
				safeUpdates["symbol"] = effectiveSymbol
			}
			if (holding.Symbol == "") != (effectiveSymbol == "") {
				return &httpError{status: consts.StatusBadRequest, msg: "不能在行情代码资产与手工资产之间切换 symbol"}
			}
			effectiveMarket := holding.Market
			if marketRaw, ok := safeUpdates["market"]; ok {
				effectiveMarket = fmt.Sprint(marketRaw)
			}
			if effectiveSymbol != "" && effectiveMarket != "" {
				normalized := marketsource.NormalizeSymbol(effectiveSymbol, effectiveMarket)
				_, hasSym := safeUpdates["symbol"]
				_, hasMkt := safeUpdates["market"]
				if hasSym || hasMkt || normalized != holding.Symbol {
					safeUpdates["symbol"] = normalized
				}
				effectiveSymbol = normalized
			}

			if hasNewValue && effectiveSymbol != "" {
				return &httpError{status: consts.StatusBadRequest, msg: "不能直接更新股票类持仓的价值"}
			}

			if targetAccountID != uuid.Nil() {
				if err := ensureManualAccount(tx, user.UserID, targetAccountID); err != nil {
					return err
				}
			}

			sourcePortfolioID := holding.PortfolioID
			effectivePortfolioID := holding.PortfolioID
			if targetPortfolioID != uuid.Nil() {
				var targetPortfolio models.Portfolio
				if err := tx.Where("id = ? AND user_id = ?", targetPortfolioID, user.UserID).First(&targetPortfolio).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return &httpError{status: consts.StatusNotFound, msg: "目标组合不存在"}
					}
					return err
				}
				effectivePortfolioID = targetPortfolioID
			}

			effectiveAccountID := holding.AccountID
			if targetAccountID != uuid.Nil() {
				effectiveAccountID = targetAccountID
			}
			effectiveName := holding.Name
			if nameRaw, ok := safeUpdates["name"]; ok {
				effectiveName = strings.TrimSpace(fmt.Sprint(nameRaw))
				if effectiveSymbol == "" && effectiveName == "" {
					return &httpError{status: consts.StatusBadRequest, msg: "手工资产名称不能为空"}
				}
				safeUpdates["name"] = effectiveName
			}

			if effectivePortfolioID != holding.PortfolioID || effectiveAccountID != holding.AccountID || effectiveSymbol != holding.Symbol || (effectiveSymbol == "" && effectiveName != holding.Name) {
				var dupCount int64
				dupQuery := tx.Model(&models.Holding{}).Where(
					"user_id = ? AND portfolio_id = ? AND account_id = ? AND id != ?",
					user.UserID, effectivePortfolioID, effectiveAccountID, holding.ID,
				)
				if effectiveSymbol != "" {
					dupQuery = dupQuery.Where("symbol = ? AND symbol != ''", effectiveSymbol)
				} else {
					dupQuery = dupQuery.Where("name = ? AND asset_id = ? AND symbol = ''", effectiveName, holding.AssetId)
				}
				if err := dupQuery.Count(&dupCount).Error; err != nil {
					return err
				}
				if dupCount > 0 {
					return &httpError{status: consts.StatusConflict, msg: "目标组合/账户中已存在相同的持仓"}
				}
			}

			if hasNewPrice && effectiveSymbol != "" {
				safeUpdates["value"] = holding.Shares.Mul(newPrice)
			}

			if hasNewValue && effectiveSymbol == "" {
				loadedLots, err := models.LoadLots(tx, holding.ID)
				if err != nil {
					return err
				}
				if !newVal.Equal(holding.Value) {
					currentLotsValue := decimal.Zero
					var hasSell bool
					var lastSellDate, maxDate time.Time
					lastIdx := -1
					for i := range loadedLots {
						if loadedLots[i].Type == "sell" {
							currentLotsValue = currentLotsValue.Sub(loadedLots[i].ValueAdded)
							if !hasSell || loadedLots[i].Date.After(lastSellDate) {
								hasSell = true
								lastSellDate = loadedLots[i].Date
							}
						} else {
							currentLotsValue = currentLotsValue.Add(loadedLots[i].ValueAdded)
						}
						if lastIdx < 0 || !loadedLots[i].Date.Before(maxDate) {
							maxDate = loadedLots[i].Date
							lastIdx = i
						}
					}
					diff := newVal.Sub(currentLotsValue)
					if !diff.IsZero() {
						adjDate := time.Now()
						if len(loadedLots) > 0 && !adjDate.After(maxDate) {
							adjDate = maxDate.Add(time.Millisecond)
						}
						if lastIdx >= 0 && loadedLots[lastIdx].Source == "valuation" && (!hasSell || loadedLots[lastIdx].Date.After(lastSellDate)) {
							loadedLots[lastIdx].ValueAdded = loadedLots[lastIdx].ValueAdded.Add(diff)
							loadedLots[lastIdx].Date = adjDate
							if loadedLots[lastIdx].ValueAdded.IsZero() {
								loadedLots = append(loadedLots[:lastIdx], loadedLots[lastIdx+1:]...)
							}
						} else {
							loadedLots = append(loadedLots, models.HoldingLot{
								ID:         uuid.New(),
								HoldingID:  holding.ID,
								Type:       "valuation",
								Date:       adjDate,
								Cost:       decimal.Zero,
								ValueAdded: diff,
								Source:     "valuation",
							})
						}
					}
					if err := models.ValidateLotsTimeline(effectiveSymbol, loadedLots); err != nil {
						return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
					}
					if err := recalcHoldingWithCashDividends(tx, &holding, loadedLots); err != nil {
						return err
					}
					if err := tx.Model(&holding).Updates(map[string]any{
						"shares":     holding.Shares,
						"value":      holding.Value,
						"cost":       holding.Cost,
						"cost_price": holding.CostPrice,
					}).Error; err != nil {
						return err
					}
					if err := models.ReplaceLots(tx, holding.ID, loadedLots); err != nil {
						return err
					}
					delete(safeUpdates, "value")
				}
			}

			if hasNewCostPrice {
				if !isAPIManaged {
					return &httpError{status: consts.StatusBadRequest, msg: "手工持仓请通过交易记录修改成本价"}
				}
				loadedLots, err := models.LoadLots(tx, holding.ID)
				if err != nil {
					return err
				}
				updatedSnapshotBuy := false
				for i := range loadedLots {
					if loadedLots[i].ExternalID != "" || loadedLots[i].Type == "sell" || loadedLots[i].Type == "valuation" || loadedLots[i].Source == "dividend_reinvest" || loadedLots[i].Source == "valuation" {
						continue
					}
					loadedLots[i].CostPrice = newCostPrice
					loadedLots[i].Cost = loadedLots[i].Shares.Mul(newCostPrice)
					if isAPIManaged {
						loadedLots[i].Source = "api_cost_override"
					}
					if err := tx.Save(&loadedLots[i]).Error; err != nil {
						return err
					}
					updatedSnapshotBuy = true
				}
				if !updatedSnapshotBuy {
					if len(loadedLots) == 0 && holding.Shares.IsPositive() {
						source := ""
						if isAPIManaged {
							source = "api_cost_override"
						}
						newLot := models.HoldingLot{
							ID:         uuid.New(),
							HoldingID:  holding.ID,
							Type:       "buy",
							Date:       time.Now(),
							Shares:     holding.Shares,
							CostPrice:  newCostPrice,
							Cost:       holding.Shares.Mul(newCostPrice),
							ValueAdded: holding.Shares.Mul(holding.Price),
							Fee:        decimal.Zero,
							Source:     source,
						}
						if err := models.CreateLot(tx, &newLot); err != nil {
							return err
						}
						loadedLots = []models.HoldingLot{newLot}
					} else {
						return &httpError{status: consts.StatusBadRequest, msg: "该持仓全部由成交流水构成，无期初快照批次可覆盖成本"}
					}
				}
				changed := models.RecalcSellLotCosts(holding.Symbol, loadedLots, uuid.Nil())
				for i := range changed {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ?", changed[i].ID).
						Update("cost", changed[i].Cost).Error; err != nil {
						return err
					}
				}
				cashDivs, err := models.LoadCashDividendsByHoldingIDs(tx, []uuid.UUID{holding.ID})
				if err != nil {
					return err
				}
				models.RecalcFromLotsWithCashDividends(&holding, loadedLots, cashDivs[holding.ID])
				if err := tx.Model(&holding).Updates(map[string]any{
					"shares":     holding.Shares,
					"value":      holding.Value,
					"cost":       holding.Cost,
					"cost_price": holding.CostPrice,
				}).Error; err != nil {
					return err
				}
				delete(safeUpdates, "costPrice")
			}

			if len(safeUpdates) > 0 {
				if err := tx.Model(&holding).Updates(safeUpdates).Error; err != nil {
					if errors.Is(err, gorm.ErrDuplicatedKey) {
						return &httpError{status: consts.StatusConflict, msg: "目标组合/账户中已存在相同的持仓"}
					}
					if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
						return &httpError{status: consts.StatusConflict, msg: "目标组合/账户中已存在相同的持仓"}
					}
					return err
				}
			}

			if effectivePortfolioID != sourcePortfolioID {
				if err := tx.Model(&models.Dividend{}).
					Where("holding_id = ? AND user_id = ?", holding.ID, user.UserID).
					Update("portfolio_id", effectivePortfolioID).Error; err != nil {
					return err
				}

				// Manual holdings derive portfolio principal from fund_transactions
				// (transfer_in - transfer_out), while API holdings derive it directly
				// from holdings.cost. Record a paired internal transfer of the holding's
				// remaining net investment so both portfolios stay balanced and global
				// user principal/cash flows remain conserved.
				if !isAPIManaged && !holding.Cost.IsZero() {
					currency := holding.Currency
					if currency == "" {
						currency = "CNY"
					}
					holdingLabel := effectiveSymbol
					if holdingLabel == "" {
						holdingLabel = effectiveName
					}
					srcType := "transfer_out"
					dstType := "transfer_in"
					transferAmt := holding.Cost
					if transferAmt.IsNegative() {
						srcType = "transfer_in"
						dstType = "transfer_out"
						transferAmt = transferAmt.Abs()
					}
					srcNote := "持仓迁移转出"
					dstNote := "持仓迁移转入"
					if holdingLabel != "" {
						srcNote = fmt.Sprintf("持仓迁移转出 (%s)", holdingLabel)
						dstNote = fmt.Sprintf("持仓迁移转入 (%s)", holdingLabel)
					}
					if err := tx.Create(&models.FundTransaction{
						ID:                uuid.New(),
						UserID:            user.UserID,
						PortfolioID:       sourcePortfolioID,
						Type:              srcType,
						Amount:            transferAmt,
						Currency:          currency,
						TargetPortfolioID: &effectivePortfolioID,
						HoldingID:         &holding.ID,
						Note:              srcNote,
					}).Error; err != nil {
						return err
					}
					if err := tx.Create(&models.FundTransaction{
						ID:                uuid.New(),
						UserID:            user.UserID,
						PortfolioID:       effectivePortfolioID,
						Type:              dstType,
						Amount:            transferAmt,
						Currency:          currency,
						TargetPortfolioID: &sourcePortfolioID,
						HoldingID:         &holding.ID,
						Note:              dstNote,
					}).Error; err != nil {
						return err
					}
				}
			}

			if err := tx.Where("portfolio_id = ? AND user_id = ?", effectivePortfolioID, user.UserID).First(&holding, "id = ?", holdingID).Error; err != nil {
				return err
			}
			loadedLots, err := models.LoadLots(tx, holding.ID)
			if err != nil {
				return err
			}
			lots = loadedLots
			tagsMap, err := models.LoadTagsByHoldingIDs(tx, []uuid.UUID{holding.ID})
			if err != nil {
				return err
			}
			tags = tagsMap[holding.ID]
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, HoldingResponse{Holding: holding, Lots: lots, Tags: tags})
	}
}

func DeleteHolding(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdingID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "Holding not found"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var holding models.Holding
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("portfolio_id = ? AND user_id = ?", portfolioID, user.UserID).
				First(&holding, "id = ?", holdingID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "Holding not found"}
				}
				return err
			}
			if err := ensureManualAccount(tx, user.UserID, holding.AccountID); err != nil {
				return err
			}

			// Holding.Cost is the remaining net cash invested. Reversing a
			// holding therefore returns a positive balance or reclaims a
			// negative balance already recovered through sales/dividends.
			refundAmount := holding.Cost
			if refundAmount.IsPositive() {
				currency := holding.Currency
				if currency == "" {
					currency = "CNY"
				}
				if err := addAvailableFund(tx, user.UserID, portfolioID, currency, refundAmount); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "delete_refund",
					Amount:      refundAmount,
					Currency:    currency,
					HoldingID:   &holding.ID,
					Note:        "删除持仓退回净投入",
				}).Error; err != nil {
					return err
				}
			} else if refundAmount.IsNegative() {
				currency := holding.Currency
				if currency == "" {
					currency = "CNY"
				}
				if err := deductAvailableFund(tx, user.UserID, portfolioID, currency, refundAmount.Abs()); err != nil {
					return err
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      user.UserID,
					PortfolioID: portfolioID,
					Type:        "delete_deduct",
					Amount:      refundAmount.Abs(),
					Currency:    currency,
					HoldingID:   &holding.ID,
					Note:        "删除持仓扣回已回收资金",
				}).Error; err != nil {
					return err
				}
			}

			var dividends []models.Dividend
			if err := tx.Where("holding_id = ? AND user_id = ?", holding.ID, user.UserID).Find(&dividends).Error; err != nil {
				return err
			}
			for i := range dividends {
				if err := tx.Where("id = ? AND user_id = ?", dividends[i].FundTxID, user.UserID).Delete(&models.FundTransaction{}).Error; err != nil {
					return err
				}
			}
			if err := tx.Where("holding_id = ? AND user_id = ?", holding.ID, user.UserID).Delete(&models.Dividend{}).Error; err != nil {
				return err
			}

			if err := models.DeleteHoldingTagsByHoldingID(tx, holding.ID); err != nil {
				return err
			}
			if err := models.DeleteLotsByHoldingID(tx, holding.ID); err != nil {
				return err
			}

			delRes := tx.Delete(&holding)
			if delRes.Error != nil {
				return delRes.Error
			}
			if delRes.RowsAffected == 0 {
				return &httpError{status: consts.StatusNotFound, msg: "Holding not found"}
			}

			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}
		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}
