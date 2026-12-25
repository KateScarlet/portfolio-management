package eastmoney

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"
)

func TestIsFuturesSymbol(t *testing.T) {
	tests := []struct {
		symbol string
		want   bool
	}{
		{"au9999", true},
		{"AU9999", true},
		{"agtd", true},
		{"AGTD", true},
		{"scm", true},
		{"SCM", true},
		{"cum", true},
		{"CUM", true},
		{"GC=F", false},
		{"VTI", false},
		{"BTC-USD", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.symbol, func(t *testing.T) {
			got := IsFuturesSymbol(tt.symbol)
			if got != tt.want {
				t.Errorf("IsFuturesSymbol(%q) = %v, want %v", tt.symbol, got, tt.want)
			}
		})
	}
}

func TestFetchQuote_UnknownSymbol(t *testing.T) {
	Init()
	c := &Client{}
	_, err := c.FetchQuote("UNKNOWN", "COMMODITY_CN")
	if err == nil {
		t.Fatal("expected error for unknown symbol")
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

func TestParseF43(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		wantN  int
		wantOk bool
	}{
		{"numeric", `1234`, 1234, true},
		{"zero", `0`, 0, true},
		{"negative", `-500`, -500, true},
		{"dash", `"-"`, 0, false},
		{"empty string", `""`, 0, false},
		{"string number", `"123"`, 0, false},
		{"boolean", `true`, 0, false},
		{"null", `null`, 0, true},
		{"object", `{}`, 0, false},
		{"array", `[]`, 0, false},
		{"invalid json", `notjson`, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := jsontext.Value(tt.input)
			gotN, gotOk := parseF43(raw)
			if gotN != tt.wantN || gotOk != tt.wantOk {
				t.Errorf("parseF43(%s) = (%v, %v), want (%v, %v)", tt.input, gotN, gotOk, tt.wantN, tt.wantOk)
			}
		})
	}
}

func TestEastmoneyResponse_DashF43(t *testing.T) {
	// Simulate the API response when market is closed: f43 is "-"
	body := `{"rc":0,"data":{"f43":"-","f57":"511090","f58":"银华日利","f59":0}}`
	var resp eastmoneyResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Data == nil {
		t.Fatal("expected data to be non-nil")
	}
	_, ok := parseF43(resp.Data.F43Raw)
	if ok {
		t.Error("expected parseF43 to return false for dash f43")
	}
}

func TestEastmoneyResponse_NumericF43(t *testing.T) {
	// Simulate normal API response: f43 is a number
	body := `{"rc":0,"data":{"f43":10250,"f57":"511090","f58":"银华日利","f59":3}}`
	var resp eastmoneyResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if resp.Data == nil {
		t.Fatal("expected data to be non-nil")
	}
	n, ok := parseF43(resp.Data.F43Raw)
	if !ok {
		t.Error("expected parseF43 to return true for numeric f43")
	}
	if n != 10250 {
		t.Errorf("expected f43 = 10250, got %d", n)
	}
}

func TestScaleEastmoneyPrice(t *testing.T) {
	p, err := scaleEastmoneyPrice(10250, 3)
	if err != nil || p.String() != "10.25" {
		t.Fatalf("expected 10.25, got %s, err=%v", p, err)
	}
	if _, err := scaleEastmoneyPrice(100, -1); err == nil {
		t.Fatal("expected error for negative f59 instead of divide-by-zero panic")
	}
	if _, err := scaleEastmoneyPrice(100, 20); err == nil {
		t.Fatal("expected error for oversized f59")
	}
}

func TestMatchUSQuoteID(t *testing.T) {
	if matchUSQuoteID("105.AAPL", "AAPL", "AA") {
		t.Fatal("fuzzy match 105.AAPL should not match ticker AA")
	}
	if !matchUSQuoteID("106.AA", "AA", "AA") {
		t.Fatal("exact match 106.AA should match ticker AA")
	}
	if matchUSQuoteID("116.00700", "00700", "00700") {
		t.Fatal("non-US exchange prefix 116 should not match")
	}
}

func TestResolveHistorySecid(t *testing.T) {
	cases := []struct {
		symbol  string
		market  string
		want    string
		wantErr bool
	}{
		{"000300.SH", "CN", "1.000300", false},
		{"000300.SS", "CN", "1.000300", false},
		{"000300", "CN", "1.000300", false},
		{"000300", "", "1.000300", false},
		{"000300", "US", "", true},
		{"000510.SH", "CN", "1.000510", false},
		{"000510.SS", "CN", "1.000510", false},
		{"000510", "CN", "1.000510", false},
		{"000510", "", "1.000510", false},
		{"000510", "US", "", true},
		{"^GSPC", "US", "100.SPX", false},
		{"SPX", "US", "100.SPX", false},
		{"^NDX", "US", "100.NDX", false},
		{"NDX", "US", "100.NDX", false},
		{"^HSI", "HK", "100.HSI", false},
		{"HSI", "HK", "100.HSI", false},
		{"UNKNOWN", "US", "", true},
	}
	for _, tc := range cases {
		got, err := resolveHistorySecid(tc.symbol, tc.market)
		if (err != nil) != tc.wantErr {
			t.Errorf("resolveHistorySecid(%q, %q) err = %v, wantErr %v", tc.symbol, tc.market, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveHistorySecid(%q, %q) = %q, want %q", tc.symbol, tc.market, got, tc.want)
		}
	}
}

func TestParseKlineLines(t *testing.T) {
	if _, err := parseKlineLines(nil); err == nil {
		t.Fatal("expected error for empty klines")
	}
	if _, err := parseKlineLines([]string{"bad", "2026-01-01,10,-5", "not-a-date,1,2"}); err == nil {
		t.Fatal("expected error when no valid klines exist")
	}

	points, err := parseKlineLines([]string{
		"2026-01-03,100,105.25,106,99,1000",
		"2026-01-01,95,98.5,99,94,800",
		"malformed",
		"2026-01-02,98,0,99,97,500",
		"2026-01-01,95,99.0,100,95,900",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("expected 2 valid points, got %+v", points)
	}
	if points[0].Date != "2026-01-01" || points[0].Close.String() != "99" {
		t.Fatalf("unexpected point[0]: %+v", points[0])
	}
	if points[1].Date != "2026-01-03" || points[1].Close.String() != "105.25" {
		t.Fatalf("unexpected point[1]: %+v", points[1])
	}
}

func TestParseEastmoneyPrice(t *testing.T) {
	// Numeric f43 takes precedence over f60.
	p, err := parseEastmoneyPrice(jsontext.Value(`28150`), jsontext.Value(`28038`), 2)
	if err != nil || p.String() != "281.5" {
		t.Fatalf("expected f43 price 281.5, got %s err=%v", p, err)
	}

	// Dash f43 falls back to f60 (previous close on holidays / pre-market).
	p, err = parseEastmoneyPrice(jsontext.Value(`"-"`), jsontext.Value(`28038`), 2)
	if err != nil || p.String() != "280.38" {
		t.Fatalf("expected f60 fallback 280.38, got %s err=%v", p, err)
	}

	// Zero f43 falls back to positive f60.
	p, err = parseEastmoneyPrice(jsontext.Value(`0`), jsontext.Value(`28038`), 2)
	if err != nil || p.String() != "280.38" {
		t.Fatalf("expected f60 fallback 280.38 for zero f43, got %s err=%v", p, err)
	}

	// Both invalid/non-positive returns error.
	if _, err := parseEastmoneyPrice(jsontext.Value(`"-"`), jsontext.Value(`"-"`), 2); err == nil {
		t.Fatal("expected error when both f43 and f60 are invalid")
	}
	if _, err := parseEastmoneyPrice(jsontext.Value(`0`), jsontext.Value(`0`), 2); err == nil {
		t.Fatal("expected error when both f43 and f60 are zero")
	}
}
