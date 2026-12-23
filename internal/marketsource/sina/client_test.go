package sina

import (
	"slices"
	"testing"

	"github.com/shopspring/decimal"
)

func TestParseQuote(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		symbol  string
		market  string
		wantErr bool
	}{
		{
			name:   "valid A-share",
			body:   `var hq_str_sh600519="贵州茅台,1800.000,1790.000,1800.000,1805.000,1795.000,1799.900,1800.000,1234567,2000000000.000,100,1799.900,200,1799.800,300,1799.700,400,1799.600,500,1799.500,2026-01-02,15:00:00,00";`,
			symbol: "600519.SH",
			market: "CN",
		},
		{
			name:   "valid HK",
			body:   `var hq_str_hk00700="TENCENT,腾讯控股,380.000,378.000,382.000,380.400,378.000,0.000,0,0,0";`,
			symbol: "00700.HK",
			market: "HK",
		},
		{
			name:   "valid US",
			body:   `var hq_str_gb_aapl="Apple Inc.,195.500,194.800,195.800";`,
			symbol: "AAPL.US",
			market: "US",
		},
		{
			name:    "empty response",
			body:    "",
			symbol:  "600519.SH",
			market:  "CN",
			wantErr: true,
		},
		{
			name:    "no match",
			body:    `var hq_str_=""`,
			symbol:  "999999.SH",
			market:  "CN",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := parseQuote(tt.body, tt.symbol, tt.market)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if q == nil {
				t.Errorf("expected quote, got nil")
				return
			}
			if !q.Price.IsPositive() {
				t.Errorf("expected positive price, got %s", q.Price)
			}
			if q.Name == "" {
				t.Errorf("expected non-empty name")
			}
			if q.Symbol != tt.symbol {
				t.Errorf("expected symbol %q, got %q", tt.symbol, q.Symbol)
			}
		})
	}
}

func TestSupportedMarkets_IncludesExchange(t *testing.T) {
	c := &Client{}
	markets := c.SupportedMarkets()

	found := slices.Contains(markets, "EXCHANGE")
	if !found {
		t.Error("expected EXCHANGE in supported markets")
	}
}

func TestFetchExchangeRate_NotInitialized(t *testing.T) {
	// Reset httpClient to nil to test initialization check
	originalClient := httpClient
	httpClient = nil
	defer func() { httpClient = originalClient }()

	c := &Client{}
	_, err := c.FetchExchangeRate("USDCNY")
	if err == nil {
		t.Fatal("expected error when client not initialized")
	}
}

func TestParseExchangeRate(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		pair    string
		want    string
		wantErr bool
	}{
		{
			name: "valid rate",
			body: `var hq_str_fx_susdcny="美元兑人民币,7.2450,7.2400,7.2500";`,
			pair: "USDCNY",
			want: "7.245",
		},
		{
			name:    "empty body",
			body:    "",
			pair:    "USDCNY",
			wantErr: true,
		},
		{
			name:    "empty quote string",
			body:    `var hq_str_=""`,
			pair:    "INVALIDPAIR",
			wantErr: true,
		},
		{
			name:    "unexpected format",
			body:    `unexpected response`,
			pair:    "USDCNY",
			wantErr: true,
		},
		{
			name:    "too few fields",
			body:    `var hq_str_fx_susdcny="美元兑人民币";`,
			pair:    "USDCNY",
			wantErr: true,
		},
		{
			name:    "non-numeric rate",
			body:    `var hq_str_fx_susdcny="美元兑人民币,abc,0";`,
			pair:    "USDCNY",
			wantErr: true,
		},
		{
			name:    "zero rate",
			body:    `var hq_str_fx_susdcny="美元兑人民币,0,0";`,
			pair:    "USDCNY",
			wantErr: true,
		},
		{
			name:    "negative rate",
			body:    `var hq_str_fx_susdcny="美元兑人民币,-7.2,0";`,
			pair:    "USDCNY",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseExchangeRate(tt.body, tt.pair)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseExchangeRate(%q, %q) expected error, got %s", tt.body, tt.pair, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseExchangeRate(%q, %q) unexpected error: %v", tt.body, tt.pair, err)
			}
			wantDec := decimal.RequireFromString(tt.want)
			if !got.Equal(wantDec) {
				t.Fatalf("parseExchangeRate(%q, %q) = %s, want %s", tt.body, tt.pair, got, wantDec)
			}
		})
	}
}
