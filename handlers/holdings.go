package handlers

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func convertHoldingsCurrency(holdings []models.Holding, lotsMap map[uuid.UUID][]models.HoldingLot, targetCurrency string, router *marketsource.Router, userID uuid.UUID) error {
	conv := router.NewRateConverter(userID, targetCurrency)
	target := conv.TargetCurrency()
	for i := range holdings {
		h := &holdings[i]
		from := normalizeCurrency(h.Currency)
		if from == "" {
			from = "CNY"
		}
		if from == target {
			continue
		}
		rate, err := conv.Rate(from)
		if err != nil {
			return err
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
		h.Currency = target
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
	Hidden      bool                `json:"hidden"`
	Lots        []models.HoldingLot `json:"lots"`
	Tags        []models.Tag        `json:"tags,omitempty"`
}

// MergedHolding is a holding merged across accounts by symbol.
type MergedHolding struct {
	models.Holding
	Accounts []MergedHoldingAccount `json:"accounts"`
	Lots     []models.HoldingLot    `json:"lots"`
	Tags     []models.Tag           `json:"tags,omitempty"`
}

// HoldingResponse is a holding with lots and tags attached for API responses.
type HoldingResponse struct {
	models.Holding
	Lots []models.HoldingLot `json:"lots"`
	Tags []models.Tag        `json:"tags,omitempty"`
}

func ListHoldings(db *gorm.DB, router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		includeHidden := c.Query("include_hidden") == "true"
		query := gorm.G[models.Holding](db).Where("portfolio_id = ?", portfolioID)
		if !includeHidden {
			query = query.Where("hidden = ?", false)
		}
		holdings, err := query.Order("asset_id, id").Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		// Load lots and tags for all holdings
		holdingIDs := make([]uuid.UUID, len(holdings))
		for i := range holdings {
			holdingIDs[i] = holdings[i].ID
		}
		lotsMap, err := models.LoadLotsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		tagsMap, err := models.LoadTagsByHoldingIDs(db.WithContext(ctx), holdingIDs)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		if displayCurrency := normalizeCurrency(c.Query("currency")); displayCurrency != "" {
			if err := convertHoldingsCurrency(holdings, lotsMap, displayCurrency, router, user.UserID); err != nil {
				writeInternalError(c, err)
				return
			}
		}

		// Merge mode: group by symbol, aggregate across accounts
		if c.Query("merge") == "true" {
			// Load accounts for name lookup
			accounts, err := gorm.G[models.Account](db).Where("user_id = ?", user.UserID).Find(ctx)
			if err != nil {
				writeInternalError(c, err)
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
			mergedTagSets := make(map[mergeKey]map[uuid.UUID]models.Tag)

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
						Hidden:      h.Hidden,
						Accounts:    make([]MergedHoldingAccount, 0),
					}
					merged[key] = mh
					mergedTagSets[key] = make(map[uuid.UUID]models.Tag)
				} else {
					if !mh.Price.IsPositive() && h.Price.IsPositive() {
						mh.Price = h.Price
					}
					mh.Hidden = mh.Hidden && h.Hidden
				}

				hTags := tagsMap[h.ID]
				for _, tg := range hTags {
					mergedTagSets[key][tg.ID] = tg
				}

				accountName := accountNameMap[h.AccountID]
				mh.Accounts = append(mh.Accounts, MergedHoldingAccount{
					HoldingID:   h.ID.String(),
					AccountID:   h.AccountID.String(),
					AccountName: accountName,
					Shares:      h.Shares,
					Cost:        h.Cost,
					Value:       h.Value,
					Hidden:      h.Hidden,
					Lots:        lotsMap[h.ID],
					Tags:        hTags,
				})

				mh.Shares = mh.Shares.Add(h.Shares)
				mh.Cost = mh.Cost.Add(h.Cost)
				mh.Value = mh.Value.Add(h.Value)
				mh.TotalDividends = mh.TotalDividends.Add(h.TotalDividends)
			}

			// Compute merged CostPrice/Price fallback and append all lots & deduplicated tags
			result := make([]MergedHolding, 0, len(merged))
			for key, mh := range merged {
				if mh.Shares.IsPositive() {
					mh.CostPrice = mh.Cost.Div(mh.Shares)
					if !mh.Price.IsPositive() && mh.Symbol != "" && mh.Value.IsPositive() {
						mh.Price = mh.Value.Div(mh.Shares)
					}
				}
				// Collect all lots from all accounts
				var allLots []models.HoldingLot
				for _, acc := range mh.Accounts {
					allLots = append(allLots, acc.Lots...)
				}
				mh.Lots = allLots
				if tagSet := mergedTagSets[key]; len(tagSet) > 0 {
					allTags := make([]models.Tag, 0, len(tagSet))
					for _, tg := range tagSet {
						allTags = append(allTags, tg)
					}
					models.SortTags(allTags)
					mh.Tags = allTags
				}
				result = append(result, *mh)
			}
			slices.SortFunc(result, func(a, b MergedHolding) int {
				return cmp.Or(
					cmp.Compare(a.AssetId, b.AssetId),
					cmp.Compare(a.ID.String(), b.ID.String()),
				)
			})

			c.JSON(consts.StatusOK, result)
			return
		}

		// Non-merge mode: attach lots and tags to each holding
		resp := make([]HoldingResponse, len(holdings))
		for i := range holdings {
			resp[i] = HoldingResponse{
				Holding: holdings[i],
				Lots:    lotsMap[holdings[i].ID],
				Tags:    tagsMap[holdings[i].ID],
			}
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
