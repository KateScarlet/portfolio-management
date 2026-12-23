package marketsource

import (
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"
)

func TestRateConverter_SameOrEmptyCurrencyShortCircuits(t *testing.T) {
	var nilRouter *Router
	conv := nilRouter.NewRateConverter(uuid.UUID{}, "CNY")

	if conv.TargetCurrency() != "CNY" {
		t.Fatalf("expected target currency CNY, got %q", conv.TargetCurrency())
	}

	for _, from := range []string{"", "CNY"} {
		rate, err := conv.Rate(from)
		if err != nil {
			t.Fatalf("Rate(%q) unexpected error: %v", from, err)
		}
		if !rate.Equal(decimal.NewFromInt(1)) {
			t.Fatalf("Rate(%q) = %s, want 1", from, rate)
		}

		converted, err := conv.Convert(decimal.NewFromInt(123), from)
		if err != nil {
			t.Fatalf("Convert(123, %q) unexpected error: %v", from, err)
		}
		if !converted.Equal(decimal.NewFromInt(123)) {
			t.Fatalf("Convert(123, %q) = %s, want 123", from, converted)
		}
	}
}

func TestRateConverter_ZeroAmountShortCircuits(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)
	conv := r.NewRateConverter(uuid.UUID{}, "CNY")

	got, err := conv.Convert(decimal.Zero, "USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("expected 0, got %s", got)
	}
	if src.exchangeCalls.Load() != 0 {
		t.Fatalf("expected 0 router calls for zero amount, got %d", src.exchangeCalls.Load())
	}
}

func TestRateConverter_CachesRatesPerRequest(t *testing.T) {
	src := &mockSource{name: "sina", markets: []string{"EXCHANGE"}}
	r := newTestRouter(t, src)
	conv := r.NewRateConverter(uuid.UUID{}, "CNY")

	rate1, err := conv.Rate("USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Clear router cache to prove RateConverter serves from its own request-level cache.
	r.ClearAllCaches()

	rate2, err := conv.Rate("USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	converted, err := conv.Convert(decimal.NewFromInt(10), "USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !rate1.Equal(rate2) {
		t.Fatalf("expected cached rate %s, got %s", rate1, rate2)
	}
	if !converted.Equal(decimal.RequireFromString("72")) {
		t.Fatalf("expected 72, got %s", converted)
	}
	if src.exchangeCalls.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", src.exchangeCalls.Load())
	}
}

func TestRateConverter_WrapsErrorWithPair(t *testing.T) {
	r := NewRouter(nil, map[string]MarketSource{
		"sina": &failingSource{name: "sina", markets: []string{"EXCHANGE"}},
	})
	t.Cleanup(r.Close)
	conv := r.NewRateConverter(uuid.UUID{}, "CNY")

	_, err := conv.Rate("USD")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "USDCNY") {
		t.Fatalf("expected error to mention USDCNY, got %q", err.Error())
	}
}
