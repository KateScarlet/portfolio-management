package handlers

import (
	"context"
	"fmt"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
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
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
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

		var allHoldings []models.Holding
		if err := db.Where("portfolio_id IN ?", portfolioIDs).Find(&allHoldings).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		holdingsByPortfolio := make(map[uuid.UUID][]models.Holding, len(portfolios))
		for i := range allHoldings {
			pid := allHoldings[i].PortfolioID
			holdingsByPortfolio[pid] = append(holdingsByPortfolio[pid], allHoldings[i])
		}

		var allFunds []models.AvailableFund
		if err := db.Where("user_id = ? AND portfolio_id IN ?", user.UserID, portfolioIDs).Find(&allFunds).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		fundsByPortfolio := make(map[uuid.UUID][]models.AvailableFund, len(portfolios))
		for i := range allFunds {
			pid := allFunds[i].PortfolioID
			fundsByPortfolio[pid] = append(fundsByPortfolio[pid], allFunds[i])
		}

		var allTxs []models.FundTransaction
		if err := db.Where("portfolio_id IN ? AND type IN ?", portfolioIDs, []string{"transfer_in", "transfer_out"}).Find(&allTxs).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		principalByPortfolioCurrency := make(map[uuid.UUID]map[string]decimal.Decimal, len(portfolios))
		for i := range allTxs {
			tx := &allTxs[i]
			byCur := principalByPortfolioCurrency[tx.PortfolioID]
			if byCur == nil {
				byCur = make(map[string]decimal.Decimal)
				principalByPortfolioCurrency[tx.PortfolioID] = byCur
			}
			if tx.Type == "transfer_in" {
				byCur[tx.Currency] = byCur[tx.Currency].Add(tx.Amount)
			} else {
				byCur[tx.Currency] = byCur[tx.Currency].Sub(tx.Amount)
			}
		}

		rateCache := make(map[string]decimal.Decimal)
		getRate := func(currency string) (decimal.Decimal, error) {
			if currency == "" || currency == displayCurrency {
				return decimal.NewFromInt(1), nil
			}
			pair := currency + displayCurrency
			if rate, ok := rateCache[pair]; ok {
				return rate, nil
			}
			rate, err := router.ExchangeRate(user.UserID, pair)
			if err != nil {
				return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: %w", pair, err)
			}
			rateCache[pair] = rate
			return rate, nil
		}

		for _, p := range portfolios {
			assets := models.AssetMapColumn{"stocks": decimal.Zero, "bonds": decimal.Zero, "cash": decimal.Zero, "commodities": decimal.Zero}
			total := decimal.Zero
			for _, h := range holdingsByPortfolio[p.ID] {
				val := h.Value
				if h.Currency != "" && h.Currency != displayCurrency && !h.Value.IsZero() {
					rate, err := getRate(h.Currency)
					if err != nil {
						c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
						return
					}
					val = val.Mul(rate)
				}
				assets[h.AssetId] = assets[h.AssetId].Add(val)
				total = total.Add(val)
			}

			fundsTotal := decimal.Zero
			for _, f := range fundsByPortfolio[p.ID] {
				if f.Amount.IsZero() {
					continue
				}
				amt := f.Amount
				if f.Currency != "" && f.Currency != displayCurrency {
					rate, err := getRate(f.Currency)
					if err != nil {
						c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
						return
					}
					amt = amt.Mul(rate)
				}
				fundsTotal = fundsTotal.Add(amt)
			}

			principal := decimal.Zero
			for currency, amount := range principalByPortfolioCurrency[p.ID] {
				if currency == displayCurrency || amount.IsZero() {
					principal = principal.Add(amount)
					continue
				}
				rate, err := getRate(currency)
				if err != nil {
					c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
				principal = principal.Add(amount.Mul(rate))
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
