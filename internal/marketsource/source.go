package marketsource

import (
	"time"

	"github.com/shopspring/decimal"
)

type MarketSource interface {
	Name() string
	SupportedMarkets() []string
	FetchQuote(symbol string, market string) (*Quote, error)
	FetchExchangeRate(pair string) (decimal.Decimal, error)
}

// HistoricalPoint represents a daily closing price observation.
type HistoricalPoint struct {
	Date  string          `json:"date"` // YYYY-MM-DD (UTC)
	Close decimal.Decimal `json:"close"`
}

// HistoricalSource is optionally implemented by market sources that provide daily price history.
type HistoricalSource interface {
	FetchHistory(symbol string, market string, start, end time.Time) ([]HistoricalPoint, error)
}
