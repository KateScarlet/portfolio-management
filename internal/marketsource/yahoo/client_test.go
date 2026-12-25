package yahoo

import (
	"math"
	"testing"
	"time"
)

//go:fix inline
func f64Ptr(v float64) *float64 { return new(v) }

func TestResolveHistorySymbol(t *testing.T) {
	cases := []struct {
		symbol string
		market string
		want   string
	}{
		{"000300.SH", "CN", "000300.SS"},
		{"000510.SH", "CN", "000510.SS"},
		{"^GSPC", "US", "^GSPC"},
		{"^NDX", "US", "^NDX"},
		{"^HSI", "HK", "^HSI"},
		{"AAPL.US", "US", "AAPL"},
	}
	for _, tc := range cases {
		if got := resolveHistorySymbol(tc.symbol, tc.market); got != tc.want {
			t.Errorf("resolveHistorySymbol(%q, %q) = %q, want %q", tc.symbol, tc.market, got, tc.want)
		}
	}
}

func TestParseHistoryResponse(t *testing.T) {
	if _, err := parseHistoryResponse(nil); err == nil {
		t.Fatal("expected error for nil response")
	}

	t1 := time.Date(2026, 1, 2, 16, 0, 0, 0, time.UTC).Unix()
	t2Early := time.Date(2026, 1, 3, 10, 0, 0, 0, time.UTC).Unix()
	t2Late := time.Date(2026, 1, 3, 16, 0, 0, 0, time.UTC).Unix()
	t3 := time.Date(2026, 1, 4, 16, 0, 0, 0, time.UTC).Unix()

	var resp yahooHistoryResponse
	resp.Chart.Result = append(resp.Chart.Result, struct {
		Timestamp  []int64 `json:"timestamp"`
		Indicators struct {
			Quote []struct {
				Close []*float64 `json:"close"`
			} `json:"quote"`
			AdjClose []struct {
				AdjClose []*float64 `json:"adjclose"`
			} `json:"adjclose"`
		} `json:"indicators"`
	}{
		Timestamp: []int64{t3, t1, t2Early, t2Late},
	})
	resp.Chart.Result[0].Indicators.Quote = []struct {
		Close []*float64 `json:"close"`
	}{{Close: []*float64{new(float64(100)), new(float64(90)), new(float64(95)), new(float64(96))}}}
	resp.Chart.Result[0].Indicators.AdjClose = []struct {
		AdjClose []*float64 `json:"adjclose"`
	}{{AdjClose: []*float64{new(float64(101)), nil, new(float64(0)), new(97.5)}}}

	points, err := parseHistoryResponse(&resp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("expected 2 valid points (preferring adjclose), got %+v", points)
	}
	if points[0].Date != "2026-01-03" || points[0].Close.String() != "97.5" {
		t.Fatalf("unexpected point[0]: %+v", points[0])
	}
	if points[1].Date != "2026-01-04" || points[1].Close.String() != "101" {
		t.Fatalf("unexpected point[1]: %+v", points[1])
	}

	// Fallback to Quote close when adjclose is missing or mismatched length
	resp.Chart.Result[0].Indicators.AdjClose = nil
	resp.Chart.Result[0].Indicators.Quote[0].Close = []*float64{new(math.NaN()), new(float64(90)), new(float64(95)), new(float64(98))}
	pts, err := parseHistoryResponse(&resp)
	if err != nil {
		t.Fatalf("unexpected fallback error: %v", err)
	}
	if len(pts) != 2 || pts[0].Date != "2026-01-02" || pts[1].Date != "2026-01-03" || pts[1].Close.String() != "98" {
		t.Fatalf("unexpected fallback points: %+v", pts)
	}
}
