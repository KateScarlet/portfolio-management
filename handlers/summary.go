package handlers

import (
	"context"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

type PortfolioSummaryItem struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Total     decimal.Decimal       `json:"total"`
	Principal decimal.Decimal       `json:"principal"`
	Assets    models.AssetMapColumn `json:"assets"`
}

type SummaryResponse struct {
	Total      decimal.Decimal        `json:"total"`
	Principal  decimal.Decimal        `json:"principal"`
	Assets     models.AssetMapColumn  `json:"assets"`
	Portfolios []PortfolioSummaryItem `json:"portfolios"`
}

func GetSummary(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		portfolios, err := gorm.G[models.Portfolio](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		summary := SummaryResponse{
			Assets:     models.AssetMapColumn{"stocks": decimal.Zero, "bonds": decimal.Zero, "cash": decimal.Zero, "commodities": decimal.Zero},
			Portfolios: make([]PortfolioSummaryItem, 0, len(portfolios)),
		}
		if len(portfolios) == 0 {
			c.JSON(consts.StatusOK, summary)
			return
		}

		displayCurrency := c.Query("currency")
		if displayCurrency == "" {
			displayCurrency = "CNY"
		}

		portfolioIDs := make([]uuid.UUID, len(portfolios))
		for i, p := range portfolios {
			portfolioIDs[i] = p.ID
		}

		type holdingAgg struct {
			PortfolioID uuid.UUID       `gorm:"column:portfolio_id"`
			AssetID     string          `gorm:"column:asset_id"`
			Currency    string          `gorm:"column:currency"`
			Value       decimal.Decimal `gorm:"column:value"`
		}
		type principalAgg struct {
			PortfolioID uuid.UUID       `gorm:"column:portfolio_id"`
			Currency    string          `gorm:"column:currency"`
			Amount      decimal.Decimal `gorm:"column:amount"`
		}

		var (
			holdingAggs   []holdingAgg
			allFunds      []models.AvailableFund
			principalAggs []principalAgg
		)

		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT portfolio_id, asset_id, currency, COALESCE(SUM(value), 0) AS value
				FROM holdings
				WHERE portfolio_id IN ?
				GROUP BY portfolio_id, asset_id, currency
			`, portfolioIDs).Scan(&holdingAggs).Error
		})
		g.Go(func() error {
			var qErr error
			allFunds, qErr = gorm.G[models.AvailableFund](db).Where("user_id = ? AND portfolio_id IN ?", user.UserID, portfolioIDs).Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT portfolio_id, currency, COALESCE(SUM(amount), 0) AS amount
				FROM (
					SELECT portfolio_id, currency,
					       CASE WHEN type = 'transfer_in' THEN amount WHEN type = 'transfer_out' THEN -amount ELSE 0 END AS amount
					FROM fund_transactions
					WHERE portfolio_id IN ? AND type IN ('transfer_in', 'transfer_out')
					UNION ALL
					SELECT h.portfolio_id, h.currency, h.cost AS amount
					FROM holdings h
					INNER JOIN accounts a ON a.id = h.account_id
					WHERE h.portfolio_id IN ? AND a.management_type = ? AND h.cost != 0
				) t
				GROUP BY portfolio_id, currency
			`, portfolioIDs, portfolioIDs, models.AccountManagementAPI).Scan(&principalAggs).Error
		})
		if err := g.Wait(); err != nil {
			writeInternalError(c, err)
			return
		}

		holdingsByPortfolio := make(map[uuid.UUID][]holdingAgg, len(portfolios))
		for i := range holdingAggs {
			pid := holdingAggs[i].PortfolioID
			holdingsByPortfolio[pid] = append(holdingsByPortfolio[pid], holdingAggs[i])
		}

		fundsByPortfolio := make(map[uuid.UUID][]models.AvailableFund, len(portfolios))
		for i := range allFunds {
			pid := allFunds[i].PortfolioID
			fundsByPortfolio[pid] = append(fundsByPortfolio[pid], allFunds[i])
		}

		principalByPortfolio := make(map[uuid.UUID][]principalAgg, len(portfolios))
		for i := range principalAggs {
			pid := principalAggs[i].PortfolioID
			principalByPortfolio[pid] = append(principalByPortfolio[pid], principalAggs[i])
		}

		conv := router.NewRateConverter(user.UserID, displayCurrency)

		for _, p := range portfolios {
			assets := models.AssetMapColumn{"stocks": decimal.Zero, "bonds": decimal.Zero, "cash": decimal.Zero, "commodities": decimal.Zero}
			total := decimal.Zero
			for _, h := range holdingsByPortfolio[p.ID] {
				val, err := conv.Convert(h.Value, h.Currency)
				if err != nil {
					writeInternalError(c, err)
					return
				}
				assets[h.AssetID] = assets[h.AssetID].Add(val)
				total = total.Add(val)
			}

			fundsTotal := decimal.Zero
			for _, f := range fundsByPortfolio[p.ID] {
				amt, err := conv.Convert(f.Amount, f.Currency)
				if err != nil {
					writeInternalError(c, err)
					return
				}
				fundsTotal = fundsTotal.Add(amt)
			}

			principal := decimal.Zero
			for _, row := range principalByPortfolio[p.ID] {
				amt, err := conv.Convert(row.Amount, row.Currency)
				if err != nil {
					writeInternalError(c, err)
					return
				}
				principal = principal.Add(amt)
			}

			portfolioTotal := total.Add(fundsTotal)
			summary.Total = summary.Total.Add(portfolioTotal)
			summary.Principal = summary.Principal.Add(principal)
			for k, v := range assets {
				summary.Assets[k] = summary.Assets[k].Add(v)
			}

			summary.Portfolios = append(summary.Portfolios, PortfolioSummaryItem{
				ID:        p.ID.String(),
				Name:      p.Name,
				Total:     portfolioTotal,
				Principal: principal,
				Assets:    assets,
			})
		}

		c.JSON(consts.StatusOK, summary)
	}
}
