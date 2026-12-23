package handlers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"portfolio-management/internal/analytics"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// GetPortfolioAnalytics computes the net value curve and institutional performance metrics
// for a single portfolio using historical snapshots, external cash flows, and live valuation.
func GetPortfolioAnalytics(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		rng, err := analytics.ValidateRange(c.Query("range"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 range 参数，支持 1M/3M/6M/YTD/1Y/ALL"})
			return
		}

		displayCurrency := c.Query("currency")
		if displayCurrency == "" {
			displayCurrency = "CNY"
		}

		var records []models.PortfolioRecord
		if err := db.Where("portfolio_id = ?", portfolioID).Order("timestamp ASC").Find(&records).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var txs []models.FundTransaction
		if err := db.Where("portfolio_id = ? AND type IN ?", portfolioID, []string{"transfer_in", "transfer_out"}).
			Order("created_at ASC").Find(&txs).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var holdings []models.Holding
		if err := db.Where("portfolio_id = ?", portfolioID).Find(&holdings).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var funds []models.AvailableFund
		if err := db.Where("user_id = ? AND portfolio_id = ?", user.UserID, portfolioID).Find(&funds).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		rateCache := make(map[string]decimal.Decimal)
		getRate := func(fromCurrency string) (decimal.Decimal, error) {
			if fromCurrency == "" || fromCurrency == displayCurrency {
				return decimal.NewFromInt(1), nil
			}
			pair := fromCurrency + displayCurrency
			if rate, cached := rateCache[pair]; cached {
				return rate, nil
			}
			rate, err := router.ExchangeRate(user.UserID, pair)
			if err != nil {
				return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: %w", pair, err)
			}
			rateCache[pair] = rate
			return rate, nil
		}

		points := make([]analytics.ValuationPoint, 0, len(records)+1)
		for i := range records {
			r := &records[i]
			rate, err := getRate(r.Currency)
			if err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			assets := make(map[string]decimal.Decimal, len(r.Assets))
			for k, v := range r.Assets {
				assets[k] = v.Mul(rate)
			}
			points = append(points, analytics.ValuationPoint{
				Timestamp: r.Timestamp,
				Total:     r.Total.Mul(rate),
				Principal: r.Principal.Mul(rate),
				Assets:    assets,
				IsLive:    false,
			})
		}

		cashFlows := make([]analytics.CashFlow, 0, len(txs))
		livePrincipal := decimal.Zero
		for i := range txs {
			tx := &txs[i]
			rate, err := getRate(tx.Currency)
			if err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			amt := tx.Amount.Mul(rate)
			if tx.Type == "transfer_out" {
				amt = amt.Neg()
			}
			cashFlows = append(cashFlows, analytics.CashFlow{
				Timestamp: tx.CreatedAt,
				Amount:    amt,
			})
			livePrincipal = livePrincipal.Add(amt)
		}

		liveAssets := map[string]decimal.Decimal{
			"stocks":      decimal.Zero,
			"bonds":       decimal.Zero,
			"cash":        decimal.Zero,
			"commodities": decimal.Zero,
		}
		liveTotal := decimal.Zero
		for i := range holdings {
			h := &holdings[i]
			if h.Value.IsZero() {
				continue
			}
			rate, err := getRate(h.Currency)
			if err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			val := h.Value.Mul(rate)
			liveAssets[h.AssetId] = liveAssets[h.AssetId].Add(val)
			liveTotal = liveTotal.Add(val)
		}

		for i := range funds {
			f := &funds[i]
			if f.Amount.IsZero() {
				continue
			}
			rate, err := getRate(f.Currency)
			if err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			liveTotal = liveTotal.Add(f.Amount.Mul(rate))
		}

		now := time.Now().UTC()
		if liveTotal.IsPositive() || len(records) > 0 {
			points = append(points, analytics.ValuationPoint{
				Timestamp: now,
				Total:     liveTotal,
				Principal: livePrincipal,
				Assets:    liveAssets,
				IsLive:    true,
			})
		}

		result, err := analytics.Compute(analytics.ComputeInput{
			Points:       points,
			CashFlows:    cashFlows,
			Range:        rng,
			Now:          now,
			RiskFreeRate: analytics.DefaultRiskFreeRate,
			Currency:     displayCurrency,
		})
		if err != nil {
			if errors.Is(err, analytics.ErrInvalidRange) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 range 参数"})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusOK, result)
	}
}
