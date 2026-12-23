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

		conv := router.NewRateConverter(user.UserID, displayCurrency)

		for _, p := range portfolios {
			assets := models.AssetMapColumn{"stocks": decimal.Zero, "bonds": decimal.Zero, "cash": decimal.Zero, "commodities": decimal.Zero}
			total := decimal.Zero
			for _, h := range holdingsByPortfolio[p.ID] {
				val, err := conv.Convert(h.Value, h.Currency)
				if err != nil {
					c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
				assets[h.AssetId] = assets[h.AssetId].Add(val)
				total = total.Add(val)
			}

			fundsTotal := decimal.Zero
			for _, f := range fundsByPortfolio[p.ID] {
				amt, err := conv.Convert(f.Amount, f.Currency)
				if err != nil {
					c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
				fundsTotal = fundsTotal.Add(amt)
			}

			principal := decimal.Zero
			for currency, amount := range principalByPortfolioCurrency[p.ID] {
				amt, err := conv.Convert(amount, currency)
				if err != nil {
					c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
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
