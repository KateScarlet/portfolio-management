package domain

import (
	"fmt"
	"math"
	"strings"

	"github.com/shopspring/decimal"
)

var currencySymbols = map[string]string{
	"CNY": "¥",
	"USD": "$",
	"HKD": "HK$",
	"EUR": "€",
	"GBP": "£",
	"JPY": "¥",
}

func CurrencySymbol(code string) string {
	if sym, ok := currencySymbols[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return sym
	}
	if code == "" {
		return "¥"
	}
	return code + " "
}

func ParseDecimal(raw string) decimal.Decimal {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func SafeNonNegativeDecimal(raw string) decimal.Decimal {
	d := ParseDecimal(raw)
	if d.IsNegative() {
		return decimal.Zero
	}
	return d
}

// FormatCurrency formats a decimal string with thousands separators and currency symbol.
func FormatCurrency(raw, currency string) string {
	d := ParseDecimal(raw)
	return FormatCurrencyDecimal(d, currency)
}

func FormatCurrencyDecimal(d decimal.Decimal, currency string) string {
	neg := d.IsNegative()
	abs := d.Abs()
	fixed := abs.StringFixed(2)
	parts := strings.SplitN(fixed, ".", 2)
	intPart := addCommas(parts[0])
	sym := CurrencySymbol(currency)
	prefix := ""
	if neg {
		prefix = "-"
	}
	if len(parts) == 2 {
		return prefix + sym + intPart + "." + parts[1]
	}
	return prefix + sym + intPart
}

// FormatSignedCurrency formats a currency delta with explicit '+' or '-' sign.
func FormatSignedCurrency(d decimal.Decimal, currency string) string {
	if d.IsPositive() {
		return "+" + FormatCurrencyDecimal(d, currency)
	}
	return FormatCurrencyDecimal(d, currency)
}

// FormatPercent formats a ratio (e.g. 0.25 -> "25.0%") or percentage points when isPoints=true.
func FormatPercent(pct float64, decimals int) string {
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		pct = 0
	}
	return fmt.Sprintf("%.*f%%", decimals, pct)
}

func FormatSignedPercent(pct float64, decimals int) string {
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		pct = 0
	}
	if pct > 0 {
		return fmt.Sprintf("+%.*f%%", decimals, pct)
	}
	return fmt.Sprintf("%.*f%%", decimals, pct)
}

func FormatShares(raw string) string {
	d := ParseDecimal(raw)
	if d.IsZero() {
		return "0"
	}
	s := d.StringFixed(4)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

func addCommas(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < n; i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
