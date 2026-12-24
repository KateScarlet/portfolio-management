package snapshot

import (
	"context"
	"errors"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

const (
	SourceManual = "manual"
	SourceAuto   = "auto"
)

// ErrEmptyPortfolio is returned when a portfolio has zero total value across holdings and available funds.
var ErrEmptyPortfolio = errors.New("没有数据可记录")

// CreateInput configures a portfolio snapshot capture.
type CreateInput struct {
	UserID          uuid.UUID
	PortfolioID     uuid.UUID
	DisplayCurrency string
	Source          string
	Timestamp       time.Time
}

// Create computes holdings, available funds, and net principal in the target display currency,
// persists a PortfolioRecord snapshot, and returns the saved record.
func Create(ctx context.Context, db *gorm.DB, router *marketsource.Router, input CreateInput) (*models.PortfolioRecord, error) {
	displayCurrency := input.DisplayCurrency
	if displayCurrency == "" {
		displayCurrency = "CNY"
	}

	source := input.Source
	if source == "" {
		source = SourceManual
	}

	ts := input.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}

	type principalRow struct {
		Currency string          `gorm:"column:currency"`
		Amount   decimal.Decimal `gorm:"column:amount"`
	}

	var (
		holdings      []models.Holding
		funds         []models.AvailableFund
		principalRows []principalRow
	)

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var qErr error
		holdings, qErr = gorm.G[models.Holding](db).Where("portfolio_id = ?", input.PortfolioID).Find(gctx)
		return qErr
	})
	g.Go(func() error {
		var qErr error
		funds, qErr = gorm.G[models.AvailableFund](db).
			Where("user_id = ? AND portfolio_id = ?", input.UserID, input.PortfolioID).
			Find(gctx)
		return qErr
	})
	g.Go(func() error {
		return db.WithContext(gctx).Raw(`
			SELECT currency, COALESCE(SUM(amount), 0) AS amount
			FROM (
				SELECT currency,
				       CASE WHEN type = 'transfer_in' THEN amount WHEN type = 'transfer_out' THEN -amount ELSE 0 END AS amount
				FROM fund_transactions
				WHERE portfolio_id = ? AND type IN ('transfer_in', 'transfer_out')
				UNION ALL
				SELECT h.currency, h.cost AS amount
				FROM holdings h
				INNER JOIN accounts a ON a.id = h.account_id
				WHERE h.portfolio_id = ? AND a.management_type = ? AND h.cost != 0
			) t
			GROUP BY currency
		`, input.PortfolioID, input.PortfolioID, models.AccountManagementAPI).Scan(&principalRows).Error
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	conv := router.NewRateConverter(input.UserID, displayCurrency)

	snapshotHoldings := make(models.HoldingSnapshotColumn, 0, len(holdings))
	assets := models.AssetMapColumn{
		"stocks":      decimal.Zero,
		"bonds":       decimal.Zero,
		"cash":        decimal.Zero,
		"commodities": decimal.Zero,
	}
	total := decimal.Zero

	for i := range holdings {
		h := &holdings[i]
		if h.Value.IsPositive() {
			snapshotHoldings = append(snapshotHoldings, models.HoldingSnapshot{
				AssetId:   h.AssetId,
				Symbol:    h.Symbol,
				Name:      h.Name,
				Currency:  h.Currency,
				Shares:    h.Shares,
				Price:     h.Price,
				CostPrice: h.CostPrice,
				Value:     h.Value,
				Cost:      h.Cost,
			})
		}
		if h.Value.IsZero() {
			continue
		}
		convertedVal, err := conv.Convert(h.Value, h.Currency)
		if err != nil {
			return nil, err
		}
		assets[h.AssetId] = assets[h.AssetId].Add(convertedVal)
		total = total.Add(convertedVal)
	}

	for i := range funds {
		f := &funds[i]
		amt, err := conv.Convert(f.Amount, f.Currency)
		if err != nil {
			return nil, err
		}
		total = total.Add(amt)
	}

	if total.IsZero() {
		return nil, ErrEmptyPortfolio
	}

	principal := decimal.Zero
	for _, r := range principalRows {
		amt, err := conv.Convert(r.Amount, r.Currency)
		if err != nil {
			return nil, err
		}
		principal = principal.Add(amt)
	}

	record := models.PortfolioRecord{
		ID:          uuid.New(),
		UserID:      input.UserID,
		PortfolioID: input.PortfolioID,
		Timestamp:   ts,
		Assets:      assets,
		Holdings:    snapshotHoldings,
		Total:       total,
		Principal:   principal,
		Currency:    displayCurrency,
		Source:      source,
	}

	if err := gorm.G[models.PortfolioRecord](db).Create(ctx, &record); err != nil {
		return nil, err
	}
	return &record, nil
}
