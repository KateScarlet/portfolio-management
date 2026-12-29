package marketsource

import (
	"fmt"
	"strings"
	"uuid"

	"github.com/shopspring/decimal"
)

func normalizeCurrencyCode(currency string) string {
	return strings.ToUpper(strings.TrimSpace(currency))
}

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
	target := normalizeCurrencyCode(targetCurrency)
	if target == "" {
		target = "CNY"
	}
	return &RateConverter{
		router:         r,
		userID:         userID,
		targetCurrency: target,
		cache:          make(map[string]decimal.Decimal),
	}
}

// TargetCurrency returns the converter's destination currency.
func (c *RateConverter) TargetCurrency() string {
	return c.targetCurrency
}

// Rate returns the exchange rate from fromCurrency to the converter's target currency.
// Empty fromCurrency defaults to CNY to match write-path conventions.
func (c *RateConverter) Rate(fromCurrency string) (decimal.Decimal, error) {
	from := normalizeCurrencyCode(fromCurrency)
	if from == "" {
		from = "CNY"
	}
	if from == c.targetCurrency {
		return decimal.NewFromInt(1), nil
	}
	if rate, ok := c.cache[from]; ok {
		return rate, nil
	}
	pair := from + c.targetCurrency
	if c.router == nil {
		return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: router is nil", pair)
	}
	rate, err := c.router.ExchangeRate(c.userID, pair)
	if err != nil {
		return decimal.Zero, fmt.Errorf("获取 %s 汇率失败: %w", pair, err)
	}
	c.cache[from] = rate
	return rate, nil
}

// Convert converts amount from fromCurrency to the converter's target currency.
// Zero amounts and matching currencies short-circuit without querying the router.
// Empty fromCurrency defaults to CNY to match write-path conventions.
func (c *RateConverter) Convert(amount decimal.Decimal, fromCurrency string) (decimal.Decimal, error) {
	if amount.IsZero() {
		return amount, nil
	}
	from := normalizeCurrencyCode(fromCurrency)
	if from == "" {
		from = "CNY"
	}
	if from == c.targetCurrency {
		return amount, nil
	}
	rate, err := c.Rate(from)
	if err != nil {
		return decimal.Zero, err
	}
	return amount.Mul(rate), nil
}
