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

// TagSummaryItem aggregates holdings across all portfolios for a single tag.
type TagSummaryItem struct {
	Tag          models.Tag      `json:"tag"`
	Value        decimal.Decimal `json:"value"`
	Cost         decimal.Decimal `json:"cost"`
	Profit       decimal.Decimal `json:"profit"`
	ReturnRate   *float64        `json:"returnRate"`
	Weight       float64         `json:"weight"`
	HoldingCount int             `json:"holdingCount"`
}

// TagUntaggedSummary aggregates holdings without tags (globally or within a group dimension).
type TagUntaggedSummary struct {
	Value        decimal.Decimal `json:"value"`
	Cost         decimal.Decimal `json:"cost"`
	Profit       decimal.Decimal `json:"profit"`
	ReturnRate   *float64        `json:"returnRate"`
	Weight       float64         `json:"weight"`
	HoldingCount int             `json:"holdingCount"`
}

type PortfolioSummaryItem struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Total     decimal.Decimal       `json:"total"`
	Principal decimal.Decimal       `json:"principal"`
	Assets    models.AssetMapColumn `json:"assets"`
}

type SummaryResponse struct {
	Total         decimal.Decimal               `json:"total"`
	Principal     decimal.Decimal               `json:"principal"`
	HoldingsTotal decimal.Decimal               `json:"holdingsTotal"`
	Assets        models.AssetMapColumn         `json:"assets"`
	Portfolios    []PortfolioSummaryItem        `json:"portfolios"`
	Tags          []TagSummaryItem              `json:"tags,omitempty"`
	Untagged      *TagUntaggedSummary           `json:"untagged,omitempty"`
	GroupUntagged map[string]TagUntaggedSummary `json:"groupUntagged,omitempty"`
}

func computeReturnRate(profit, cost decimal.Decimal) *float64 {
	if !cost.IsPositive() {
		return nil
	}
	r := profit.Div(cost).InexactFloat64()
	return &r
}

func computeWeight(val, total decimal.Decimal) float64 {
	if !total.IsPositive() {
		return 0
	}
	return val.Div(total).InexactFloat64()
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
			Assets:     models.NewZeroAssetMapColumn(),
			Portfolios: make([]PortfolioSummaryItem, 0, len(portfolios)),
		}
		if len(portfolios) == 0 {
			c.JSON(consts.StatusOK, summary)
			return
		}

		displayCurrency := normalizeCurrency(c.Query("currency"))
		if displayCurrency == "" {
			displayCurrency = "CNY"
		}

		portfolioIDs := make([]uuid.UUID, len(portfolios))
		for i, p := range portfolios {
			portfolioIDs[i] = p.ID
		}

		type holdingRow struct {
			ID          uuid.UUID       `gorm:"column:id"`
			PortfolioID uuid.UUID       `gorm:"column:portfolio_id"`
			AssetID     string          `gorm:"column:asset_id"`
			Currency    string          `gorm:"column:currency"`
			Value       decimal.Decimal `gorm:"column:value"`
			Cost        decimal.Decimal `gorm:"column:cost"`
		}
		type principalAgg struct {
			PortfolioID uuid.UUID       `gorm:"column:portfolio_id"`
			Currency    string          `gorm:"column:currency"`
			Amount      decimal.Decimal `gorm:"column:amount"`
		}

		var (
			holdingRows   []holdingRow
			allFunds      []models.AvailableFund
			principalAggs []principalAgg
			userTags      []models.Tag
			holdingTags   []models.HoldingTag
		)

		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT id, portfolio_id, asset_id, currency, value, cost
				FROM holdings
				WHERE portfolio_id IN ? AND hidden = FALSE
			`, portfolioIDs).Scan(&holdingRows).Error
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
					WHERE h.portfolio_id IN ? AND a.management_type = ? AND h.hidden = FALSE AND h.cost != 0
				) t
				GROUP BY portfolio_id, currency
			`, portfolioIDs, portfolioIDs, models.AccountManagementAPI).Scan(&principalAggs).Error
		})
		g.Go(func() error {
			var qErr error
			userTags, qErr = gorm.G[models.Tag](db).Where("user_id = ?", user.UserID).Find(gctx)
			return qErr
		})
		g.Go(func() error {
			return db.WithContext(gctx).Raw(`
				SELECT ht.holding_id, ht.tag_id
				FROM holding_tags ht
				INNER JOIN holdings h ON h.id = ht.holding_id
				WHERE h.portfolio_id IN ? AND h.hidden = FALSE
			`, portfolioIDs).Scan(&holdingTags).Error
		})
		if err := g.Wait(); err != nil {
			writeInternalError(c, err)
			return
		}

		holdingsByPortfolio := make(map[uuid.UUID][]holdingRow, len(portfolios))
		for i := range holdingRows {
			pid := holdingRows[i].PortfolioID
			holdingsByPortfolio[pid] = append(holdingsByPortfolio[pid], holdingRows[i])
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

		tagByID := make(map[uuid.UUID]models.Tag, len(userTags))
		groupSet := make(map[string]bool)
		models.SortTags(userTags)
		for _, tg := range userTags {
			tagByID[tg.ID] = tg
			groupSet[tg.GroupName] = true
		}

		tagsByHolding := make(map[uuid.UUID][]models.Tag, len(holdingRows))
		for _, ht := range holdingTags {
			if tg, ok := tagByID[ht.TagID]; ok {
				tagsByHolding[ht.HoldingID] = append(tagsByHolding[ht.HoldingID], tg)
			}
		}

		type bucket struct {
			value decimal.Decimal
			cost  decimal.Decimal
			count int
		}
		tagBuckets := make(map[uuid.UUID]*bucket, len(userTags))
		for _, tg := range userTags {
			tagBuckets[tg.ID] = &bucket{}
		}
		var untaggedBucket bucket
		groupUntaggedBuckets := make(map[string]*bucket, len(groupSet))
		for grp := range groupSet {
			groupUntaggedBuckets[grp] = &bucket{}
		}

		conv := router.NewRateConverter(user.UserID, displayCurrency)
		holdingsTotal := decimal.Zero

		for _, p := range portfolios {
			assets := models.NewZeroAssetMapColumn()
			total := decimal.Zero
			for _, h := range holdingsByPortfolio[p.ID] {
				val, err := conv.Convert(h.Value, h.Currency)
				if err != nil {
					writeInternalError(c, err)
					return
				}
				cost, err := conv.Convert(h.Cost, h.Currency)
				if err != nil {
					writeInternalError(c, err)
					return
				}
				assets[h.AssetID] = assets[h.AssetID].Add(val)
				total = total.Add(val)
				holdingsTotal = holdingsTotal.Add(val)

				if len(userTags) > 0 {
					hTags := tagsByHolding[h.ID]
					if len(hTags) == 0 {
						untaggedBucket.value = untaggedBucket.value.Add(val)
						untaggedBucket.cost = untaggedBucket.cost.Add(cost)
						untaggedBucket.count++
					}
					presentGroups := make(map[string]bool, len(hTags))
					seenTagIDs := make(map[uuid.UUID]bool, len(hTags))
					for _, tg := range hTags {
						if seenTagIDs[tg.ID] {
							continue
						}
						seenTagIDs[tg.ID] = true
						b := tagBuckets[tg.ID]
						b.value = b.value.Add(val)
						b.cost = b.cost.Add(cost)
						b.count++
						presentGroups[tg.GroupName] = true
					}
					for grp := range groupSet {
						if !presentGroups[grp] {
							gb := groupUntaggedBuckets[grp]
							gb.value = gb.value.Add(val)
							gb.cost = gb.cost.Add(cost)
							gb.count++
						}
					}
				}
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

		summary.HoldingsTotal = holdingsTotal
		if len(userTags) > 0 {
			items := make([]TagSummaryItem, 0, len(userTags))
			for _, tg := range userTags {
				b := tagBuckets[tg.ID]
				profit := b.value.Sub(b.cost)
				items = append(items, TagSummaryItem{
					Tag:          tg,
					Value:        b.value,
					Cost:         b.cost,
					Profit:       profit,
					ReturnRate:   computeReturnRate(profit, b.cost),
					Weight:       computeWeight(b.value, holdingsTotal),
					HoldingCount: b.count,
				})
			}
			summary.Tags = items

			uProfit := untaggedBucket.value.Sub(untaggedBucket.cost)
			summary.Untagged = &TagUntaggedSummary{
				Value:        untaggedBucket.value,
				Cost:         untaggedBucket.cost,
				Profit:       uProfit,
				ReturnRate:   computeReturnRate(uProfit, untaggedBucket.cost),
				Weight:       computeWeight(untaggedBucket.value, holdingsTotal),
				HoldingCount: untaggedBucket.count,
			}

			groupUntagged := make(map[string]TagUntaggedSummary, len(groupUntaggedBuckets))
			for grp, gb := range groupUntaggedBuckets {
				gProfit := gb.value.Sub(gb.cost)
				groupUntagged[grp] = TagUntaggedSummary{
					Value:        gb.value,
					Cost:         gb.cost,
					Profit:       gProfit,
					ReturnRate:   computeReturnRate(gProfit, gb.cost),
					Weight:       computeWeight(gb.value, holdingsTotal),
					HoldingCount: gb.count,
				}
			}
			summary.GroupUntagged = groupUntagged
		}

		c.JSON(consts.StatusOK, summary)
	}
}
