package marketsource

import (
	"io"
	"time"

	"github.com/shopspring/decimal"
)

// CloseBody drains a bounded portion of an HTTP response body and closes it so
// resty v3 releases its per-request timeout context and returns the underlying
// connection to the transport pool (especially on 4xx/5xx JSON without
// SetResultError or 204 responses).
func CloseBody(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 64<<10))
	_ = body.Close()
}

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
