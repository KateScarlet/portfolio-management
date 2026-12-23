package handlers

import (
	"context"
	"fmt"
	"sort"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func convertHoldingsCurrency(holdings []models.Holding, lotsMap map[uuid.UUID][]models.HoldingLot, targetCurrency string, router *marketsource.Router, userID uuid.UUID) error {
	for i := range holdings {
		h := &holdings[i]
		if h.Currency == "" || h.Currency == targetCurrency {
			continue
		}
		pair := h.Currency + targetCurrency
		rate, err := router.ExchangeRate(userID, pair)
		if err != nil {
			return fmt.Errorf("获取 %s 汇率失败: %w", pair, err)
		}
		h.Price = h.Price.Mul(rate)
		h.Value = h.Value.Mul(rate)
		h.Cost = h.Cost.Mul(rate)
		h.CostPrice = h.CostPrice.Mul(rate)
		h.TotalDividends = h.TotalDividends.Mul(rate)
		lots := lotsMap[h.ID]
		for j := range lots {
			lots[j].Fee = lots[j].Fee.Mul(rate)
			lots[j].Cost = lots[j].Cost.Mul(rate)
			lots[j].CostPrice = lots[j].CostPrice.Mul(rate)
			lots[j].ValueAdded = lots[j].ValueAdded.Mul(rate)
		}
		h.Currency = targetCurrency
	}
	return nil
}

// MergedHoldingAccount is one account's position within a merged holding.
type MergedHoldingAccount struct {
	HoldingID   string              `json:"holdingId"`
	AccountID   string              `json:"accountId"`
	AccountName string              `json:"accountName"`
	Shares      decimal.Decimal     `json:"shares"`
	Cost        decimal.Decimal     `json:"cost"`
	Value       decimal.Decimal     `json:"value"`
	Lots        []models.HoldingLot `json:"lots"`
}

// MergedHolding is a holding merged across accounts by symbol.
type MergedHolding struct {
	models.Holding
	Accounts []MergedHoldingAccount `json:"accounts"`
	Lots     []models.HoldingLot    `json:"lots"`
}

// HoldingResponse is a holding with lots attached for API responses.
type HoldingResponse struct {
	models.Holding
	Lots []models.HoldingLot `json:"lots"`
}

func ListHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var holdings []models.Holding
		if err := db.Where("portfolio_id = ?", portfolioID).Order("asset_id, id").Find(&holdings).Error; err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Load lots for all holdings
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db, holdingIDs)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if displayCurrency := c.Query("currency"); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		// Merge mode: group by symbol, aggregate across accounts
		if c.Query("merge") == "true" {
			// Load accounts for name lookup
			accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Find(ctx)
			if err != nil {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			accountNameMap := make(map[uuid.UUID]string, len(accounts))
			for _, a := range accounts {
				accountNameMap[a.ID] = a.Name
			}

			type mergeKey struct {
				Symbol   string
				Name     string
				AssetId  string
				Market   string
				Currency string
			}
			merged := make(map[mergeKey]*MergedHolding)

			for i := range holdings {
				h := &holdings[i]
				// Values can only be added when they describe the same traded
				// instrument in the same currency.  In particular, callers that
				// do not request a display currency receive native values, so
				// USD and HKD positions must remain separate.
				key := mergeKey{
					Symbol: h.Symbol, Name: h.Name, AssetId: h.AssetId,
					Market: h.Market, Currency: h.Currency,
				}
				mh, exists := merged[key]
				if !exists {
					mh = &MergedHolding{
						ID:          h.ID,
						UserID:      h.UserID,
						PortfolioID: h.PortfolioID,
						AccountID:   h.AccountID,
						AssetId:     h.AssetId,
						Symbol:      h.Symbol,
						Name:        h.Name,
						Market:      h.Market,
						Currency:    h.Currency,
						Price:       h.Price,
						Date:        h.Date,
						Accounts:    make([]MergedHoldingAccount, 0),
					}
					merged[key] = mh
				}

				accountName := accountNameMap[h.AccountID]
				mh.Accounts = append(mh.Accounts, MergedHoldingAccount{
					HoldingID:   h.ID.String(),
					AccountID:   h.AccountID.String(),
					AccountName: accountName,
					Shares:      h.Shares,
					Cost:        h.Cost,
					Value:       h.Value,
					Lots:        lotsMap[h.ID],
				})

				mh.Shares = mh.Shares.Add(h.Shares)
				mh.Cost = mh.Cost.Add(h.Cost)
				mh.Value = mh.Value.Add(h.Value)
				mh.TotalDividends = mh.TotalDividends.Add(h.TotalDividends)
			}

			// Compute merged CostPrice and append all lots
			result := make([]MergedHolding, 0, len(merged))
			for _, mh := range merged {
				if mh.Shares.IsPositive() {
					mh.CostPrice = mh.Cost.Div(mh.Shares)
				}
				// Collect all lots from all accounts
				var allLots []models.HoldingLot
				for _, acc := range mh.Accounts {
					allLots = append(allLots, acc.Lots...)
				}
				mh.Lots = allLots
				result = append(result, *mh)
			}
			sort.Slice(result, func(i, j int) bool {
				if result[i].AssetId != result[j].AssetId {
					return result[i].AssetId < result[j].AssetId
				}
				return result[i].ID.String() < result[j].ID.String()
			})

			c.JSON(consts.StatusOK, result)
			return
		}

		// Non-merge mode: attach lots to each holding
		resp := make([]HoldingResponse, len(holdings))
		for i := range holdings {
			resp[i] = HoldingResponse{Holding: holdings[i], Lots: lotsMap[holdings[i].ID]}
		}
		c.JSON(consts.StatusOK, resp)
	}
}

func parseDecimalAny(v any) (decimal.Decimal, error) {
	switch val := v.(type) {
	case string:
		return decimal.NewFromString(val)
	case float64:
		return decimal.NewFromFloat(val), nil
	default:
		return decimal.NewFromString(fmt.Sprint(v))
	}
}
