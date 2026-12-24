package handlers

import (
	"context"
	"errors"
	"time"

	"portfolio-management/internal/analytics"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"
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

		type holdingAgg struct {
			AssetID  string          `gorm:"column:asset_id"`
			Currency string          `gorm:"column:currency"`
			Value    decimal.Decimal `gorm:"column:value"`
		}

		type apiPrincipalAgg struct {
			Currency string          `gorm:"column:currency"`
			Amount   decimal.Decimal `gorm:"column:amount"`
		}

		var (
			records          []models.PortfolioRecord
			txs              []models.FundTransaction
			holdingAggs      []holdingAgg
			funds            []models.AvailableFund
			apiPrincipalAggs []apiPrincipalAgg
		)

		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() error {
			var qErr error
			records, qErr = gorm.G[models.PortfolioRecord](db).Where("portfolio_id = ?", portfolioID).Order("timestamp ASC").Find(gctx)
			return qErr
		})
		g.Go(func() error {
			var qErr error
			txs, qErr = gorm.G[models.FundTransaction](db).Where("portfolio_id = ? AND type IN ?", portfolioID, []string{"transfer_in", "transfer_out"}).
				Order("created_at ASC").Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT asset_id, currency, COALESCE(SUM(value), 0) AS value
				FROM holdings
				WHERE portfolio_id = ? AND value != 0
				GROUP BY asset_id, currency
			`, portfolioID).Scan(&holdingAggs).Error
		})
		g.Go(func() error {
			var qErr error
			funds, qErr = gorm.G[models.AvailableFund](db).Where("user_id = ? AND portfolio_id = ?", user.UserID, portfolioID).Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT h.currency, COALESCE(SUM(h.cost), 0) AS amount
				FROM holdings h
				INNER JOIN accounts a ON a.id = h.account_id
				WHERE h.portfolio_id = ? AND a.management_type = ? AND h.cost != 0
				GROUP BY h.currency
			`, portfolioID, models.AccountManagementAPI).Scan(&apiPrincipalAggs).Error
		})
		if err := g.Wait(); err != nil {
			writeInternalError(c, err)
			return
		}

		conv := router.NewRateConverter(user.UserID, displayCurrency)

		points := make([]analytics.ValuationPoint, 0, len(records)+1)
		for i := range records {
			r := &records[i]
			rate, err := conv.Rate(r.Currency)
			if err != nil {
				writeInternalError(c, err)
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
			amt, err := conv.Convert(tx.Amount, tx.Currency)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			if tx.Type == "transfer_out" {
				amt = amt.Neg()
			}
			cashFlows = append(cashFlows, analytics.CashFlow{
				Timestamp: tx.CreatedAt,
				Amount:    amt,
			})
			livePrincipal = livePrincipal.Add(amt)
		}
		for i := range apiPrincipalAggs {
			amt, err := conv.Convert(apiPrincipalAggs[i].Amount, apiPrincipalAggs[i].Currency)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			livePrincipal = livePrincipal.Add(amt)
		}

		liveAssets := map[string]decimal.Decimal{
			"stocks":      decimal.Zero,
			"bonds":       decimal.Zero,
			"cash":        decimal.Zero,
			"commodities": decimal.Zero,
		}
		liveTotal := decimal.Zero
		for i := range holdingAggs {
			h := &holdingAggs[i]
			if h.Value.IsZero() {
				continue
			}
			val, err := conv.Convert(h.Value, h.Currency)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			liveAssets[h.AssetID] = liveAssets[h.AssetID].Add(val)
			liveTotal = liveTotal.Add(val)
		}

		for i := range funds {
			f := &funds[i]
			amt, err := conv.Convert(f.Amount, f.Currency)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			liveTotal = liveTotal.Add(amt)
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
			writeInternalError(c, err)
			return
		}

		c.JSON(consts.StatusOK, result)
	}
}
