package backup

import (
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var assetAliases = map[string]string{
	"stocks":         models.AssetStocks,
	"stock":          models.AssetStocks,
	"股票":             models.AssetStocks,
	"bonds":          models.AssetBonds,
	"bond":           models.AssetBonds,
	"长期债券":           models.AssetBonds,
	"债券":             models.AssetBonds,
	"cash":           models.AssetCash,
	"现金":             models.AssetCash,
	"commodities":    models.AssetCommodities,
	"commodity":      models.AssetCommodities,
	"商品":             models.AssetCommodities,
	"crypto":         models.AssetCrypto,
	"cryptocurrency": models.AssetCrypto,
	"加密货币":           models.AssetCrypto,
	"数字货币":           models.AssetCrypto,
	"real_estate":    models.AssetRealEstate,
	"realestate":     models.AssetRealEstate,
	"reit":           models.AssetRealEstate,
	"reits":          models.AssetRealEstate,
	"房地产":            models.AssetRealEstate,
	"房产":             models.AssetRealEstate,
	"房地产/reits":      models.AssetRealEstate,
	"房产/reits":       models.AssetRealEstate,
	"other":          models.AssetOther,
	"alternatives":   models.AssetOther,
	"alternative":    models.AssetOther,
	"其他":             models.AssetOther,
	"另类":             models.AssetOther,
	"另类资产":           models.AssetOther,
}

var headerAliases = map[string]string{
	"assetid":     "assetId",
	"asset":       "assetId",
	"资产大类":        "assetId",
	"类别":          "assetId",
	"symbol":      "symbol",
	"代码":          "symbol",
	"name":        "name",
	"名称":          "name",
	"market":      "market",
	"市场":          "market",
	"account":     "accountName",
	"accountname": "accountName",
	"账户":          "accountName",
	"currency":    "currency",
	"币种":          "currency",
	"shares":      "shares",
	"份额":          "shares",
	"股数":          "shares",
	"price":       "price",
	"现价":          "price",
	"价格":          "price",
	"costprice":   "costPrice",
	"成本单价":        "costPrice",
	"成本价":         "costPrice",
	"cost":        "cost",
	"净投入":         "cost",
	"成本":          "cost",
	"value":       "value",
	"市值":          "value",
	"fee":         "fee",
	"手续费":         "fee",
	"date":        "date",
	"建仓日期":        "date",
	"日期":          "date",
}

func stripFormulaPrefix(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '\'' {
		switch s[1] {
		case '=', '+', '-', '@', '\t', '\r':
			return s[1:]
		}
	}
	return s
}

func parseOptionalDecimal(raw, fieldName string) (decimal.Decimal, bool, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if trimmed == "" {
		return decimal.Zero, false, nil
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("%s 不是有效数字: %s", fieldName, raw)
	}
	if d.IsNegative() {
		return decimal.Zero, false, fmt.Errorf("%s 不能为负数", fieldName)
	}
	return d, true, nil
}

func parseOptionalDate(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Now(), nil
	}
	for _, layout := range []string{"2006-01-02", "2006/01/02", time.RFC3339} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("日期格式无效: %s（支持 YYYY-MM-DD）", trimmed)
}

type parsedHoldingOp struct {
	row         CSVImportRow
	holdingKey  string
	accountName string
	accountID   uuid.UUID
	shares      decimal.Decimal
	price       decimal.Decimal
	costPrice   decimal.Decimal
	cost        decimal.Decimal
	value       decimal.Decimal
	fee         decimal.Decimal
	date        time.Time
}

// ImportHoldingsCSV parses, validates, previews (when dryRun), and atomically imports holdings CSV rows
// into a portfolio without deducting available funds, while recording per-currency transfer_in principal
// transactions for the imported net investment (cost + fee).
func ImportHoldingsCSV(
	ctx context.Context,
	db *gorm.DB,
	userID, portfolioID uuid.UUID,
	csvContent string,
	dryRun, autoCreateAccounts bool,
) (*CSVImportResult, error) {
	cleaned := strings.TrimPrefix(csvContent, "\uFEFF")
	r := csv.NewReader(strings.NewReader(cleaned))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	records, err := r.ReadAll()
	if err != nil {
		return nil, &ValidationError{Message: fmt.Sprintf("CSV 解析失败: %v", err)}
	}
	if len(records) < 2 {
		return nil, &ValidationError{Message: "CSV 文件至少需要包含表头和一行数据"}
	}

	colIndex := make(map[string]int)
	for i, raw := range records[0] {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF")))
		if canonical, ok := headerAliases[key]; ok {
			colIndex[canonical] = i
		}
	}
	if _, hasAsset := colIndex["assetId"]; !hasAsset {
		return nil, &ValidationError{Message: "CSV 缺少必需列：资产大类 (assetId)"}
	}

	getCell := func(rec []string, field string) string {
		idx, ok := colIndex[field]
		if !ok || idx >= len(rec) {
			return ""
		}
		return rec[idx]
	}

	existingAccounts, err := gorm.G[models.Account](db).Where("user_id = ?", userID).Order("is_default DESC, created_at ASC").Find(ctx)
	if err != nil {
		return nil, err
	}
	accByName := make(map[string]models.Account, len(existingAccounts))
	var defaultAcc models.Account
	for _, a := range existingAccounts {
		accByName[a.Name] = a
		if defaultAcc.ID == uuid.Nil() || a.IsDefault {
			defaultAcc = a
		}
	}
	if defaultAcc.ID == uuid.Nil() {
		return nil, &ValidationError{Message: "默认账户不存在"}
	}

	existingHoldings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID).Find(ctx)
	if err != nil {
		return nil, err
	}

	type holdingMeta struct {
		holding  models.Holding
		currency string
		market   string
	}
	makeHoldingKey := func(symbol, name, assetId, accKey string) string {
		if symbol != "" {
			return "S|" + symbol + "|" + accKey
		}
		return "M|" + name + "|" + assetId + "|" + accKey
	}

	existingByKey := make(map[string]holdingMeta, len(existingHoldings))
	accNameByID := make(map[uuid.UUID]string, len(existingAccounts))
	for _, a := range existingAccounts {
		accNameByID[a.ID] = a.Name
	}
	for _, h := range existingHoldings {
		accName := accNameByID[h.AccountID]
		if accName == "" {
			accName = defaultAcc.Name
		}
		cur := h.Currency
		if cur == "" {
			cur = "CNY"
		}
		existingByKey[makeHoldingKey(h.Symbol, h.Name, h.AssetId, accName)] = holdingMeta{
			holding:  h,
			currency: cur,
			market:   h.Market,
		}
	}

	// Track holdings introduced or validated in earlier CSV rows.
	seenInCSV := make(map[string]struct{ currency, market string })
	newAccountSet := make(map[string]bool)
	newAccounts := make([]string, 0)

	ops := make([]parsedHoldingOp, 0, len(records)-1)
	rows := make([]CSVImportRow, 0, len(records)-1)
	createCount, mergeCount, errorCount := 0, 0, 0

	for i := 1; i < len(records); i++ {
		rec := records[i]
		allBlank := true
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				allBlank = false
				break
			}
		}
		if allBlank {
			continue
		}

		rowNum := i + 1
		rawAsset := strings.TrimSpace(getCell(rec, "assetId"))
		assetId, okAsset := assetAliases[strings.ToLower(rawAsset)]
		symbol := stripFormulaPrefix(getCell(rec, "symbol"))
		name := stripFormulaPrefix(getCell(rec, "name"))
		market := strings.ToUpper(stripFormulaPrefix(getCell(rec, "market")))
		if symbol != "" && market != "" {
			symbol = marketsource.NormalizeSymbol(symbol, market)
		}
		accountName := stripFormulaPrefix(getCell(rec, "accountName"))
		if accountName == "" {
			accountName = defaultAcc.Name
		}
		currency := strings.ToUpper(strings.TrimSpace(getCell(rec, "currency")))
		if currency == "" {
			currency = "CNY"
		}

		row := CSVImportRow{
			RowNumber:   rowNum,
			AssetId:     assetId,
			Symbol:      symbol,
			Name:        name,
			Market:      market,
			AccountName: accountName,
			Currency:    currency,
		}

		setErr := func(msg string) {
			row.Action = "error"
			row.Error = msg
			errorCount++
			rows = append(rows, row)
		}

		if !okAsset {
			setErr(fmt.Sprintf("无效的资产大类: %s", rawAsset))
			continue
		}
		if symbol == "" && name == "" {
			setErr("代码和名称不能同时为空")
			continue
		}

		shares, _, err := parseOptionalDecimal(getCell(rec, "shares"), "份额")
		if err != nil {
			setErr(err.Error())
			continue
		}
		price, hasPrice, err := parseOptionalDecimal(getCell(rec, "price"), "现价")
		if err != nil {
			setErr(err.Error())
			continue
		}
		costPrice, hasCostPrice, err := parseOptionalDecimal(getCell(rec, "costPrice"), "成本单价")
		if err != nil {
			setErr(err.Error())
			continue
		}
		cost, hasCost, err := parseOptionalDecimal(getCell(rec, "cost"), "净投入")
		if err != nil {
			setErr(err.Error())
			continue
		}
		value, hasValue, err := parseOptionalDecimal(getCell(rec, "value"), "市值")
		if err != nil {
			setErr(err.Error())
			continue
		}
		fee, _, err := parseOptionalDecimal(getCell(rec, "fee"), "手续费")
		if err != nil {
			setErr(err.Error())
			continue
		}
		parsedDate, err := parseOptionalDate(getCell(rec, "date"))
		if err != nil {
			setErr(err.Error())
			continue
		}

		// Infer missing derived numeric fields cleanly.
		if !hasCostPrice && cost.IsPositive() && shares.IsPositive() {
			costPrice = cost.Div(shares)
		}
		if !hasCost && costPrice.IsPositive() && shares.IsPositive() {
			cost = costPrice.Mul(shares)
		}
		if !hasPrice {
			if value.IsPositive() && shares.IsPositive() {
				price = value.Div(shares)
			} else if costPrice.IsPositive() {
				price = costPrice
			}
		}
		if !hasValue {
			if price.IsPositive() && shares.IsPositive() {
				value = price.Mul(shares)
			} else if cost.IsPositive() {
				value = cost
			}
		}

		row.Shares = shares.String()
		row.Price = price.String()
		row.CostPrice = costPrice.String()
		row.Cost = cost.String()
		row.Value = value.String()
		row.Fee = fee.String()
		row.Date = formatDate(parsedDate)

		var accID uuid.UUID
		if acc, exists := accByName[accountName]; exists {
			if acc.IsAPIManaged() {
				setErr(fmt.Sprintf("账户 %s 由 API 自动同步管理，不支持 CSV 手工导入", accountName))
				continue
			}
			accID = acc.ID
		} else if autoCreateAccounts {
			if !newAccountSet[accountName] {
				newAccountSet[accountName] = true
				newAccounts = append(newAccounts, accountName)
			}
		} else {
			setErr(fmt.Sprintf("账户不存在: %s", accountName))
			continue
		}

		hKey := makeHoldingKey(symbol, name, assetId, accountName)
		if existing, exists := existingByKey[hKey]; exists {
			if existing.currency != currency {
				setErr(fmt.Sprintf("该资产已存在且币种为 %s，不能使用 %s 合并", existing.currency, currency))
				continue
			}
			if symbol != "" && market != "" && existing.market != "" && market != existing.market {
				setErr(fmt.Sprintf("该资产已存在且市场为 %s，不能与 %s 合并", existing.market, market))
				continue
			}
			row.Action = "merge"
			mergeCount++
		} else if prior, exists := seenInCSV[hKey]; exists {
			if prior.currency != currency {
				setErr(fmt.Sprintf("同一导入文件中存在同名但币种冲突的资产: %s / %s", prior.currency, currency))
				continue
			}
			if symbol != "" && market != "" && prior.market != "" && market != prior.market {
				setErr(fmt.Sprintf("同一导入文件中存在同名但市场冲突的资产: %s / %s", prior.market, market))
				continue
			}
			row.Action = "merge"
			mergeCount++
		} else {
			seenInCSV[hKey] = struct{ currency, market string }{currency: currency, market: market}
			row.Action = "create"
			createCount++
		}

		rows = append(rows, row)
		ops = append(ops, parsedHoldingOp{
			row:         row,
			holdingKey:  hKey,
			accountName: accountName,
			accountID:   accID,
			shares:      shares,
			price:       price,
			costPrice:   costPrice,
			cost:        cost,
			value:       value,
			fee:         fee,
			date:        parsedDate,
		})
	}

	result := &CSVImportResult{
		DryRun:      dryRun,
		TotalRows:   len(rows),
		ValidRows:   createCount + mergeCount,
		CreateCount: createCount,
		MergeCount:  mergeCount,
		ErrorCount:  errorCount,
		NewAccounts: newAccounts,
		Rows:        rows,
	}

	if dryRun {
		return result, nil
	}
	if errorCount > 0 {
		return result, &ValidationError{Message: fmt.Sprintf("CSV 存在 %d 条错误记录，已取消导入", errorCount)}
	}
	if result.ValidRows == 0 {
		return result, &ValidationError{Message: "CSV 中没有可导入的有效数据"}
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		createdAccIDs := make(map[string]uuid.UUID, len(newAccounts))
		for _, name := range newAccounts {
			acc := models.Account{
				ID:     uuid.New(),
				UserID: userID,
				Name:   name,
			}
			if err := tx.Create(&acc).Error; err != nil {
				return err
			}
			createdAccIDs[name] = acc.ID
		}

		workingHoldings := make(map[string]*models.Holding, len(existingByKey))
		for k, meta := range existingByKey {
			hCopy := meta.holding
			workingHoldings[k] = &hCopy
		}
		principalByCurrency := make(map[string]decimal.Decimal)

		for _, op := range ops {
			accID := op.accountID
			if accID == uuid.Nil() {
				accID = createdAccIDs[op.accountName]
			}
			isRegisterOnly := op.shares.IsZero() && op.cost.IsZero() && op.value.IsZero()

			if existing, exists := workingHoldings[op.holdingKey]; exists {
				if isRegisterOnly {
					continue
				}
				lots, err := models.LoadLots(tx, existing.ID)
				if err != nil {
					return err
				}
				lot := models.HoldingLot{
					ID:         uuid.New(),
					HoldingID:  existing.ID,
					Date:       op.date,
					Shares:     op.shares,
					CostPrice:  op.costPrice,
					Cost:       op.cost,
					ValueAdded: op.value,
					Fee:        op.fee,
					Source:     "trade",
				}
				if err := models.CreateLot(tx, &lot); err != nil {
					return err
				}
				lots = append(lots, lot)
				if existing.Symbol != "" && op.price.IsPositive() {
					existing.Price = op.price
				}
				if existing.Market == "" && op.row.Market != "" {
					existing.Market = op.row.Market
				}
				changedLots := models.RecalcSellLotCosts(existing.Symbol, lots, uuid.Nil())
				for i := range changedLots {
					if err := tx.Model(&models.HoldingLot{}).
						Where("id = ? AND holding_id = ?", changedLots[i].ID, existing.ID).
						Update("cost", changedLots[i].Cost).Error; err != nil {
						return err
					}
				}
				cashDivs, err := models.LoadCashDividendsByHoldingIDs(tx, []uuid.UUID{existing.ID})
				if err != nil {
					return err
				}
				models.RecalcFromLotsWithCashDividends(existing, lots, cashDivs[existing.ID])
				if err := tx.Save(existing).Error; err != nil {
					return err
				}
			} else {
				h := models.Holding{
					ID:          uuid.New(),
					UserID:      userID,
					PortfolioID: portfolioID,
					AccountID:   accID,
					AssetId:     op.row.AssetId,
					Symbol:      op.row.Symbol,
					Name:        op.row.Name,
					Market:      op.row.Market,
					Currency:    op.row.Currency,
					Price:       op.price,
					Date:        op.date,
				}
				if err := tx.Create(&h).Error; err != nil {
					return err
				}
				if !isRegisterOnly {
					lot := models.HoldingLot{
						ID:         uuid.New(),
						HoldingID:  h.ID,
						Date:       op.date,
						Shares:     op.shares,
						CostPrice:  op.costPrice,
						Cost:       op.cost,
						ValueAdded: op.value,
						Fee:        op.fee,
						Source:     "trade",
					}
					if err := models.CreateLot(tx, &lot); err != nil {
						return err
					}
					models.RecalcFromLotsWithCashDividends(&h, []models.HoldingLot{lot}, decimal.Zero)
					if err := tx.Save(&h).Error; err != nil {
						return err
					}
				}
				workingHoldings[op.holdingKey] = &h
			}

			if !isRegisterOnly {
				netInvested := op.cost.Add(op.fee)
				if netInvested.IsPositive() {
					principalByCurrency[op.row.Currency] = principalByCurrency[op.row.Currency].Add(netInvested)
				}
			}
		}

		if len(principalByCurrency) > 0 {
			currencies := make([]string, 0, len(principalByCurrency))
			for cur := range principalByCurrency {
				currencies = append(currencies, cur)
			}
			slices.Sort(currencies)
			for _, cur := range currencies {
				amt := principalByCurrency[cur]
				if !amt.IsPositive() {
					continue
				}
				if err := tx.Create(&models.FundTransaction{
					ID:          uuid.New(),
					UserID:      userID,
					PortfolioID: portfolioID,
					Type:        "transfer_in",
					Amount:      amt,
					Currency:    cur,
					Note:        "CSV 导入持仓补记本金",
				}).Error; err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}
