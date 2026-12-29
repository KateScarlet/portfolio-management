package handlers

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"portfolio-management/internal/analytics"
	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

func attachBenchmark(router *marketsource.Router, userID uuid.UUID, spec analytics.BenchmarkSpec, result *analytics.Result) {
	if result == nil {
		return
	}
	if len(result.Series) < 2 || router == nil {
		result.Benchmark = &analytics.BenchmarkComparison{
			ID:       spec.ID,
			Name:     spec.Name,
			Symbol:   spec.Symbol,
			Currency: spec.Currency,
		}
		return
	}

	start := result.Series[0].Timestamp.UTC().AddDate(0, 0, -14)
	end := result.Series[len(result.Series)-1].Timestamp.UTC()
	hist, err := router.FetchHistory(userID, spec.Symbol, spec.Market, start, end)
	if err != nil || len(hist) == 0 {
		if err != nil {
			slog.Warn("benchmark history fetch failed", "benchmark", spec.ID, "symbol", spec.Symbol, "error", err)
		}
		result.Benchmark = &analytics.BenchmarkComparison{
			ID:       spec.ID,
			Name:     spec.Name,
			Symbol:   spec.Symbol,
			Currency: spec.Currency,
			Error:    "基准历史行情暂不可用",
		}
		return
	}

	benchPoints := make([]analytics.BenchmarkPoint, 0, len(hist))
	for _, pt := range hist {
		benchPoints = append(benchPoints, analytics.BenchmarkPoint{
			Date:  pt.Date,
			Close: pt.Close.InexactFloat64(),
		})
	}
	analytics.ApplyBenchmark(result, spec, benchPoints)
}

func parseAnalyticsParams(c *app.RequestContext) (rng, displayCurrency string, benchSpec analytics.BenchmarkSpec, hasBenchmark, ok bool) {
	rng, err := analytics.ValidateRange(c.Query("range"))
	if err != nil {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 range 参数，支持 1M/3M/6M/YTD/1Y/ALL"})
		return "", "", analytics.BenchmarkSpec{}, false, false
	}

	benchSpec, hasBenchmark, err = analytics.ValidateBenchmark(c.Query("benchmark"))
	if err != nil {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 benchmark 参数，支持 CSI300/CSIA500/SP500/NDX/HSI"})
		return "", "", analytics.BenchmarkSpec{}, false, false
	}

	displayCurrency = normalizeCurrency(c.Query("currency"))
	if displayCurrency == "" {
		displayCurrency = "CNY"
	}
	return rng, displayCurrency, benchSpec, hasBenchmark, true
}

// GetPortfolioAnalytics computes the net value curve and institutional performance metrics
// for a single portfolio using historical snapshots, external cash flows, and live valuation.
func GetPortfolioAnalytics(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		rng, displayCurrency, benchSpec, hasBenchmark, ok := parseAnalyticsParams(c)
		if !ok {
			return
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
				WHERE portfolio_id = ? AND hidden = FALSE AND value != 0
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
				WHERE h.portfolio_id = ? AND a.management_type = ? AND h.hidden = FALSE AND h.cost != 0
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

		liveAssets := models.NewZeroAssetMap()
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

		if hasBenchmark {
			attachBenchmark(router, user.UserID, benchSpec, &result)
		}

		c.JSON(consts.StatusOK, result)
	}
}

// GetSummaryAnalytics aggregates historical snapshots, external cash flows (excluding
// internal cross-portfolio transfers), and live valuation across all portfolios owned by the user.
func GetSummaryAnalytics(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		rng, displayCurrency, benchSpec, hasBenchmark, ok := parseAnalyticsParams(c)
		if !ok {
			return
		}

		portfolios, err := gorm.G[models.Portfolio](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		if len(portfolios) == 0 {
			empty := analytics.Result{
				Currency:     displayCurrency,
				Range:        rng,
				RiskFreeRate: analytics.DefaultRiskFreeRate,
				Series:       []analytics.SeriesPoint{},
			}
			if hasBenchmark {
				attachBenchmark(router, user.UserID, benchSpec, &empty)
			}
			c.JSON(consts.StatusOK, empty)
			return
		}

		portfolioIDs := make([]uuid.UUID, len(portfolios))
		ownedPortfolioSet := make(map[uuid.UUID]bool, len(portfolios))
		for i, p := range portfolios {
			portfolioIDs[i] = p.ID
			ownedPortfolioSet[p.ID] = true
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
			records, qErr = gorm.G[models.PortfolioRecord](db).Where("portfolio_id IN ?", portfolioIDs).Order("timestamp ASC").Find(gctx)
			return qErr
		})
		g.Go(func() error {
			var qErr error
			txs, qErr = gorm.G[models.FundTransaction](db).Where("portfolio_id IN ? AND type IN ?", portfolioIDs, []string{"transfer_in", "transfer_out"}).
				Order("created_at ASC").Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT asset_id, currency, COALESCE(SUM(value), 0) AS value
				FROM holdings
				WHERE portfolio_id IN ? AND hidden = FALSE AND value != 0
				GROUP BY asset_id, currency
			`, portfolioIDs).Scan(&holdingAggs).Error
		})
		g.Go(func() error {
			var qErr error
			funds, qErr = gorm.G[models.AvailableFund](db).Where("user_id = ? AND portfolio_id IN ?", user.UserID, portfolioIDs).Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT h.currency, COALESCE(SUM(h.cost), 0) AS amount
				FROM holdings h
				INNER JOIN accounts a ON a.id = h.account_id
				WHERE h.portfolio_id IN ? AND a.management_type = ? AND h.hidden = FALSE AND h.cost != 0
				GROUP BY h.currency
			`, portfolioIDs, models.AccountManagementAPI).Scan(&apiPrincipalAggs).Error
		})
		if err := g.Wait(); err != nil {
			writeInternalError(c, err)
			return
		}

		conv := router.NewRateConverter(user.UserID, displayCurrency)

		pointsByPortfolio := make(map[uuid.UUID][]analytics.ValuationPoint, len(portfolios))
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
			pointsByPortfolio[r.PortfolioID] = append(pointsByPortfolio[r.PortfolioID], analytics.ValuationPoint{
				Timestamp: r.Timestamp,
				Total:     r.Total.Mul(rate),
				Principal: r.Principal.Mul(rate),
				Assets:    assets,
				IsLive:    false,
			})
		}

		cashFlows := make([]analytics.CashFlow, 0, len(txs))
		cashFlowsByPortfolio := make(map[uuid.UUID][]analytics.CashFlow, len(portfolios))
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
			livePrincipal = livePrincipal.Add(amt)
			cf := analytics.CashFlow{
				Timestamp: tx.CreatedAt,
				Amount:    amt,
			}
			cashFlowsByPortfolio[tx.PortfolioID] = append(cashFlowsByPortfolio[tx.PortfolioID], cf)
			if tx.TargetPortfolioID == nil || !ownedPortfolioSet[*tx.TargetPortfolioID] {
				cashFlows = append(cashFlows, cf)
			}
		}

		portfolioSeries := make([]analytics.PortfolioSeries, 0, len(portfolios))
		for _, p := range portfolios {
			portfolioSeries = append(portfolioSeries, analytics.PortfolioSeries{
				Points:    pointsByPortfolio[p.ID],
				CashFlows: cashFlowsByPortfolio[p.ID],
			})
		}
		points := analytics.AggregatePortfolioPointsWithCashFlows(portfolioSeries)
		for i := range apiPrincipalAggs {
			amt, err := conv.Convert(apiPrincipalAggs[i].Amount, apiPrincipalAggs[i].Currency)
			if err != nil {
				writeInternalError(c, err)
				return
			}
			livePrincipal = livePrincipal.Add(amt)
		}

		liveAssets := models.NewZeroAssetMap()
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
		if liveTotal.IsPositive() || len(points) > 0 {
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

		if hasBenchmark {
			attachBenchmark(router, user.UserID, benchSpec, &result)
		}

		c.JSON(consts.StatusOK, result)
	}
}
