package snapshot

import (
	"context"
	"errors"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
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

	conv := router.NewRateConverter(input.UserID, displayCurrency)

	holdings, err := gorm.G[models.Holding](db).Where("portfolio_id = ?", input.PortfolioID).Find(ctx)
	if err != nil {
		return nil, err
	}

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

	funds, err := gorm.G[models.AvailableFund](db).
		Where("user_id = ? AND portfolio_id = ?", input.UserID, input.PortfolioID).
		Find(ctx)
	if err != nil {
		return nil, err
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

	txs, err := gorm.G[models.FundTransaction](db).
		Where("portfolio_id = ? AND type IN ?", input.PortfolioID, []string{"transfer_in", "transfer_out"}).
		Find(ctx)
	if err != nil {
		return nil, err
	}

	byCurrency := make(map[string]decimal.Decimal)
	for i := range txs {
		if txs[i].Type == "transfer_in" {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Add(txs[i].Amount)
		} else {
			byCurrency[txs[i].Currency] = byCurrency[txs[i].Currency].Sub(txs[i].Amount)
		}
	}

	principal := decimal.Zero
	for currency, amount := range byCurrency {
		amt, err := conv.Convert(amount, currency)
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
