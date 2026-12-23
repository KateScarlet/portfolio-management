package marketsource

import (
	"fmt"
	"uuid"

	"github.com/shopspring/decimal"
)

// RateConverter caches exchange rates to a single target currency within the scope
// of one request or computation, avoiding repeated router lookups and centralizing
// same-currency short-circuiting and error formatting.
//
// RateConverter is not safe for concurrent use by multiple goroutines.
type RateConverter struct {
	router         *Router
	userID         uuid.UUID
	targetCurrency string
	cache          map[string]decimal.Decimal
}

// NewRateConverter creates a request-scoped currency converter targeting targetCurrency.
func (r *Router) NewRateConverter(userID uuid.UUID, targetCurrency string) *RateConverter {
	return &RateConverter{
		router:         r,
		userID:         userID,
		targetCurrency: targetCurrency,
		cache:          make(map[string]decimal.Decimal),
	}
}

// TargetCurrency returns the converter's destination currency.
func (c *RateConverter) TargetCurrency() string {
	return c.targetCurrency
}

// Rate returns the exchange rate from fromCurrency to the converter's target currency.
// Empty or matching currencies short-circuit to 1 without querying the router.
func (c *RateConverter) Rate(fromCurrency string) (decimal.Decimal, error) {
	if fromCurrency == "" || fromCurrency == c.targetCurrency {
		return decimal.NewFromInt(1), nil
	}
	if rate, ok := c.cache[fromCurrency]; ok {
		return rate, nil
	}
	pair := fromCurrency + c.targetCurrency
	if c.router == nil {
		return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: router is nil", pair)
	}
	rate, err := c.router.ExchangeRate(c.userID, pair)
	if err != nil {
		return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: %w", pair, err)
	}
	c.cache[fromCurrency] = rate
	return rate, nil
}

// Convert converts amount from fromCurrency to the converter's target currency.
// Zero amounts and empty/matching currencies short-circuit without querying the router.
func (c *RateConverter) Convert(amount decimal.Decimal, fromCurrency string) (decimal.Decimal, error) {
	if amount.IsZero() || fromCurrency == "" || fromCurrency == c.targetCurrency {
		return amount, nil
	}
	rate, err := c.Rate(fromCurrency)
	if err != nil {
		return decimal.Zero, err
	}
	return amount.Mul(rate), nil
}
