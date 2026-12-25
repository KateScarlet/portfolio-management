package notifications

import (
	"fmt"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// AssetOrder defines the canonical display order for asset classes in alerts and summaries.
var AssetOrder = models.AssetOrder

// AssetNames maps asset class IDs to localized display names.
var AssetNames = models.AssetShortNames

// DriftItem holds a formatted drift alert alongside its unrounded percentage difference.
type DriftItem struct {
	Alert DriftAlert
	Diff  decimal.Decimal
}

// DriftSnapshot contains total portfolio value and per-asset-class allocation drift items.
type DriftSnapshot struct {
	Total decimal.Decimal
	Items []DriftItem
}

// ParseTargetPcts parses target allocation percentages from portfolio settings,
// defaulting the classic 4 asset classes to 25% and newer classes to 0%,
// and normalizing to 100% when the sum differs.
func ParseTargetPcts(settings map[string]string) map[string]decimal.Decimal {
	targetPcts := make(map[string]decimal.Decimal, len(AssetOrder))
	for _, id := range AssetOrder {
		targetPcts[id] = models.DefaultAssetTargetPct(id)
	}
	for _, id := range AssetOrder {
		key := models.AssetTargetKey(id)
		v := settings[key]
		if v == "" && id == models.AssetCommodities {
			v = settings["targetGold"]
		}
		if v != "" {
			if pct, err := decimal.NewFromString(v); err == nil {
				targetPcts[id] = pct
			}
		}
	}

	targetTotal := decimal.Zero
	for _, v := range targetPcts {
		targetTotal = targetTotal.Add(v)
	}
	if targetTotal.GreaterThan(decimal.Zero) && !targetTotal.Equal(decimal.NewFromInt(100)) {
		hundred := decimal.NewFromInt(100)
		for _, id := range AssetOrder {
			targetPcts[id] = targetPcts[id].Div(targetTotal).Mul(hundred)
		}
	}
	return targetPcts
}

func resolveDisplayCurrency(settings map[string]string) string {
	if c := settings["displayCurrency"]; c != "" {
		return c
	}
	return "CNY"
}

func fxRate(conv *marketsource.RateConverter, fromCurrency string, strictFX bool) (decimal.Decimal, bool, error) {
	rate, err := conv.Rate(fromCurrency)
	if err != nil {
		if strictFX {
			return decimal.Zero, false, err
		}
		return decimal.NewFromInt(1), false, nil
	}
	return rate, true, nil
}

func computeAssetsAndTotal(
	db *gorm.DB,
	conv *marketsource.RateConverter,
	userID, portfolioID uuid.UUID,
	holdings []models.Holding,
	strictFX bool,
) (map[string]decimal.Decimal, decimal.Decimal, []models.Holding, error) {
	displayCurrency := conv.TargetCurrency()
	// Always copy the caller's slice so currency conversion never mutates caller state.
	// Filter out hidden holdings defensively.
	converted := make([]models.Holding, 0, len(holdings))
	for i := range holdings {
		if !holdings[i].Hidden {
			converted = append(converted, holdings[i])
		}
	}

	for i := range converted {
		h := &converted[i]
		if h.Currency != "" && h.Currency != displayCurrency && (!h.Value.IsZero() || !h.Cost.IsZero()) {
			rate, ok, err := fxRate(conv, h.Currency, strictFX)
			if err != nil {
				return nil, decimal.Zero, nil, err
			}
			if ok {
				h.Value = h.Value.Mul(rate)
				h.Cost = h.Cost.Mul(rate)
			}
		}
	}

	assets := models.NewZeroAssetMap()
	total := decimal.Zero
	for i := range converted {
		h := &converted[i]
		assets[h.AssetId] = assets[h.AssetId].Add(h.Value)
		total = total.Add(h.Value)
	}

	var funds []models.AvailableFund
	if err := db.Where("user_id = ? AND portfolio_id = ?", userID, portfolioID).Find(&funds).Error; err != nil {
		return nil, decimal.Zero, nil, fmt.Errorf("load available funds: %w", err)
	}
	for _, f := range funds {
		amt := f.Amount
		if f.Currency != "" && f.Currency != displayCurrency && !amt.IsZero() {
			rate, ok, err := fxRate(conv, f.Currency, strictFX)
			if err != nil {
				return nil, decimal.Zero, nil, err
			}
			if ok {
				amt = amt.Mul(rate)
			}
		}
		total = total.Add(amt)
	}

	return assets, total, converted, nil
}

// BuildDriftSnapshot computes current allocation percentages and drift vs targets for all asset classes.
func BuildDriftSnapshot(
	db *gorm.DB,
	router *marketsource.Router,
	userID, portfolioID uuid.UUID,
	settings map[string]string,
	strictFX bool,
) (DriftSnapshot, error) {
	displayCurrency := resolveDisplayCurrency(settings)

	var holdings []models.Holding
	if err := db.Where("portfolio_id = ? AND hidden = ?", portfolioID, false).Find(&holdings).Error; err != nil {
		return DriftSnapshot{}, fmt.Errorf("load holdings for drift: %w", err)
	}

	conv := router.NewRateConverter(userID, displayCurrency)
	assets, total, _, err := computeAssetsAndTotal(db, conv, userID, portfolioID, holdings, strictFX)
	if err != nil {
		return DriftSnapshot{}, err
	}
	if total.IsZero() {
		return DriftSnapshot{Total: decimal.Zero}, nil
	}

	targetPcts := ParseTargetPcts(settings)
	hundred := decimal.NewFromInt(100)
	items := make([]DriftItem, 0, len(AssetOrder))
	for _, id := range AssetOrder {
		if !models.IsCoreDefaultAsset(id) && assets[id].IsZero() && targetPcts[id].IsZero() {
			continue
		}
		pct := assets[id].Div(total).Mul(hundred)
		diff := pct.Sub(targetPcts[id])
		items = append(items, DriftItem{
			Alert: DriftAlert{
				AssetName: AssetNames[id],
				Pct:       pct.StringFixed(1),
				Target:    targetPcts[id].StringFixed(0),
				Diff:      diff.StringFixed(1),
			},
			Diff: diff,
		})
	}
	return DriftSnapshot{Total: total, Items: items}, nil
}

// BuildSummaryData computes a portfolio summary converted to the configured display currency.
// It never mutates the caller's holdings slice.
func BuildSummaryData(
	db *gorm.DB,
	router *marketsource.Router,
	userID, portfolioID uuid.UUID,
	settings map[string]string,
	holdings []models.Holding,
	now time.Time,
	includeHoldings bool,
	strictFX bool,
) (SummaryData, error) {
	displayCurrency := resolveDisplayCurrency(settings)
	conv := router.NewRateConverter(userID, displayCurrency)

	assets, total, convertedHoldings, err := computeAssetsAndTotal(db, conv, userID, portfolioID, holdings, strictFX)
	if err != nil {
		return SummaryData{}, err
	}

	var txs []models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type IN ?", portfolioID, []string{"transfer_in", "transfer_out"}).Find(&txs).Error; err != nil {
		return SummaryData{}, fmt.Errorf("load fund transactions for summary: %w", err)
	}
	byCurrency := make(map[string]decimal.Decimal)
	for i := range txs {
		if txs[i].Type == "transfer_in" {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Add(txs[i].Amount)
		} else {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Sub(txs[i].Amount)
		}
	}
	type apiPrincipalRow struct {
		Currency string          `gorm:"column:currency"`
		Amount   decimal.Decimal `gorm:"column:amount"`
	}
	var apiRows []apiPrincipalRow
	if err := db.Raw(`
		SELECT h.currency, COALESCE(SUM(h.cost), 0) AS amount
		FROM holdings h
		INNER JOIN accounts a ON a.id = h.account_id
		WHERE h.portfolio_id = ? AND a.management_type = ? AND h.hidden = FALSE AND h.cost != 0
		GROUP BY h.currency
	`, portfolioID, models.AccountManagementAPI).Scan(&apiRows).Error; err != nil {
		return SummaryData{}, fmt.Errorf("load api holding principal for summary: %w", err)
	}
	for i := range apiRows {
		byCurrency[apiRows[i].Currency] = byCurrency[apiRows[i].Currency].Add(apiRows[i].Amount)
	}
	principal := decimal.Zero
	for currency, amount := range byCurrency {
		if currency == displayCurrency || amount.IsZero() {
			principal = principal.Add(amount)
			continue
		}
		rate, ok, err := fxRate(conv, currency, strictFX)
		if err != nil {
			return SummaryData{}, err
		}
		if ok {
			principal = principal.Add(amount.Mul(rate))
		} else {
			principal = principal.Add(amount)
		}
	}

	var holdingsByAsset map[string][]models.Holding
	if includeHoldings {
		holdingsByAsset = make(map[string][]models.Holding, len(AssetOrder))
		for i := range convertedHoldings {
			h := &convertedHoldings[i]
			if !h.Shares.IsPositive() && !h.Value.IsPositive() {
				continue
			}
			holdingsByAsset[h.AssetId] = append(holdingsByAsset[h.AssetId], *h)
		}
	}

	hundred := decimal.NewFromInt(100)
	summaryAssets := make([]SummaryAsset, 0, len(AssetOrder))
	for _, id := range AssetOrder {
		if !models.IsCoreDefaultAsset(id) && assets[id].IsZero() && len(holdingsByAsset[id]) == 0 {
			continue
		}
		pct := decimal.Zero
		if total.IsPositive() {
			pct = assets[id].Div(total).Mul(hundred)
		}

		var summaryHoldings []SummaryHolding
		if includeHoldings {
			for i := range holdingsByAsset[id] {
				h := &holdingsByAsset[id][i]
				hPct := decimal.Zero
				if total.IsPositive() {
					hPct = h.Value.Div(total).Mul(hundred)
				}
				hPnL := ""
				if h.Cost.IsPositive() {
					pnl := h.Value.Sub(h.Cost).Div(h.Cost).Mul(hundred)
					hPnL = pnl.StringFixed(1)
				}
				summaryHoldings = append(summaryHoldings, SummaryHolding{
					Name:  h.Name,
					Pct:   hPct.StringFixed(1),
					Value: h.Value.StringFixed(2),
					PnL:   hPnL,
				})
			}
		}

		summaryAssets = append(summaryAssets, SummaryAsset{
			Name:     AssetNames[id],
			Pct:      pct.StringFixed(1),
			Value:    assets[id].StringFixed(2),
			Holdings: summaryHoldings,
		})
	}

	data := SummaryData{
		CurrencySymbol: CurrencySymbol(displayCurrency),
		Total:          total.StringFixed(2),
		Principal:      principal.StringFixed(2),
		Date:           now.Format("2006-01-02"),
		Assets:         summaryAssets,
	}
	if principal.IsPositive() {
		pnl := total.Sub(principal).Div(principal).Mul(hundred)
		data.PnL = pnl.StringFixed(2)
	}
	return data, nil
}
