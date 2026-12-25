package analytics

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func d(v string) decimal.Decimal {
	return decimal.RequireFromString(v)
}

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestValidateRange(t *testing.T) {
	valid := map[string]string{
		"":    "ALL",
		"1m":  "1M",
		"3M":  "3M",
		"6m":  "6M",
		"ytd": "YTD",
		"1Y":  "1Y",
		"all": "ALL",
	}
	for in, want := range valid {
		got, err := ValidateRange(in)
		if err != nil || got != want {
			t.Fatalf("ValidateRange(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}
	for _, bad := range []string{"2W", "5Y", "invalid"} {
		if _, err := ValidateRange(bad); !errors.Is(err, ErrInvalidRange) {
			t.Fatalf("ValidateRange(%q) expected ErrInvalidRange, got %v", bad, err)
		}
	}
}

func TestCompute_EmptyAndSinglePoint(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	empty, err := Compute(ComputeInput{Now: now, Currency: "CNY", RiskFreeRate: DefaultRiskFreeRate})
	if err != nil {
		t.Fatal(err)
	}
	if empty.PointCount != 0 || len(empty.Series) != 0 {
		t.Fatalf("expected empty series, got %+v", empty)
	}

	single, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: now, Total: d("110000"), Principal: d("100000"), IsLive: true},
		},
		Now:          now,
		Currency:     "CNY",
		RiskFreeRate: DefaultRiskFreeRate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if single.PointCount != 1 || single.SnapshotCount != 0 {
		t.Fatalf("unexpected counts: %+v", single)
	}
	if single.Metrics.SimpleReturn == nil || !approxEqual(*single.Metrics.SimpleReturn, 0.1, 1e-9) {
		t.Fatalf("expected simple return 0.1, got %v", single.Metrics.SimpleReturn)
	}
	if single.Metrics.TWR != nil || single.Metrics.MaxDrawdown != nil || single.Metrics.Volatility != nil || single.Metrics.SharpeRatio != nil || single.Metrics.XIRR != nil {
		t.Fatalf("expected multi-point metrics to be nil for single point, got %+v", single.Metrics)
	}
}

func TestCompute_SameDayDedupPrefersLatestAndLive(t *testing.T) {
	t0 := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	res, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t1, Total: d("105"), Principal: d("100"), IsLive: true},
			{Timestamp: t1, Total: d("102"), Principal: d("100"), IsLive: false},
			{Timestamp: t0, Total: d("100"), Principal: d("100"), IsLive: false},
		},
		Now: t1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.PointCount != 1 || res.SnapshotCount != 2 {
		t.Fatalf("expected PointCount=1 SnapshotCount=2, got %d / %d", res.PointCount, res.SnapshotCount)
	}
	if !res.Series[0].Total.Equal(d("105")) || !res.Series[0].IsLive {
		t.Fatalf("expected live tie-breaker point 105, got %+v", res.Series[0])
	}
}

func TestCompute_TWRInvarianceUnderLargeDeposit(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	// Start 100k -> +10% to 110k -> deposit 200k right at t1 (immediately after prev snapshot) -> +10% on 310k = 341k.
	// Expected unit NAV: 1.0 -> 1.10 -> 1.21 (TWR = 21.00%).
	res, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t0, Total: d("100000"), Principal: d("100000")},
			{Timestamp: t1, Total: d("110000"), Principal: d("100000")},
			{Timestamp: t2, Total: d("341000"), Principal: d("300000")},
		},
		CashFlows: []CashFlow{
			{Timestamp: t0, Amount: d("100000")},
			{Timestamp: t1.Add(time.Second), Amount: d("200000")},
		},
		Now:          t2,
		RiskFreeRate: DefaultRiskFreeRate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.TWR == nil || !approxEqual(*res.Metrics.TWR, 0.21, 1e-4) {
		t.Fatalf("expected TWR ~0.21, got %v", res.Metrics.TWR)
	}
	if !approxEqual(res.Series[2].NAV, 1.21, 1e-4) {
		t.Fatalf("expected NAV ~1.21, got %f", res.Series[2].NAV)
	}
	if !res.Metrics.PeriodProfit.Equal(d("41000")) {
		t.Fatalf("expected PeriodProfit 41000, got %s", res.Metrics.PeriodProfit)
	}
}

func TestCompute_ModifiedDietzVsPrincipalFallback(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tMid := time.Date(2026, 1, 21, 0, 0, 0, 0, time.UTC) // 20/30 into period -> weight 10/30 = 1/3
	t1 := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)

	exact, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t0, Total: d("100"), Principal: d("100")},
			{Timestamp: t1, Total: d("170"), Principal: d("160")},
		},
		CashFlows: []CashFlow{
			{Timestamp: tMid, Amount: d("60")},
		},
		Now: t1,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Weighted CF = 60 * (1/3) = 20 -> denom = 120 -> return = 10/120 = 0.083333...
	if exact.Metrics.TWR == nil || !approxEqual(*exact.Metrics.TWR, 10.0/120.0, 1e-6) {
		t.Fatalf("expected Modified Dietz TWR 0.083333, got %v", exact.Metrics.TWR)
	}

	fallback, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t0, Total: d("100"), Principal: d("100")},
			{Timestamp: t1, Total: d("170"), Principal: d("160")},
		},
		Now: t1,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Fallback weighted CF = 60 * 0.5 = 30 -> denom = 130 -> return = 10/130 = 0.076923...
	if fallback.Metrics.TWR == nil || !approxEqual(*fallback.Metrics.TWR, 10.0/130.0, 1e-6) {
		t.Fatalf("expected fallback Dietz TWR 0.076923, got %v", fallback.Metrics.TWR)
	}
}

func TestCalculateXIRR_Cases(t *testing.T) {
	t0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Duration(365.25 * 24 * float64(time.Hour)))

	// Single deposit 100k -> 120k over 1 year = 20% XIRR.
	got := CalculateXIRR([]CashFlow{
		{Timestamp: t0, Amount: d("-100000")},
		{Timestamp: t1, Amount: d("120000")},
	})
	if got == nil || !approxEqual(*got, 0.20, 5e-4) {
		t.Fatalf("expected XIRR ~0.20, got %v", got)
	}

	// Multiple deposits: verify NPV at solved XIRR is near zero.
	flows := []CashFlow{
		{Timestamp: t0, Amount: d("-50000")},
		{Timestamp: t0.AddDate(0, 4, 0), Amount: d("-30000")},
		{Timestamp: t0.AddDate(0, 8, 0), Amount: d("10000")},
		{Timestamp: t0.AddDate(1, 0, 0), Amount: d("82000")},
	}
	multi := CalculateXIRR(flows)
	if multi == nil {
		t.Fatal("expected non-nil multi-flow XIRR")
	}
	npv := 0.0
	for _, f := range flows {
		years := f.Timestamp.Sub(t0).Hours() / (24.0 * 365.25)
		npv += f.Amount.InexactFloat64() / math.Pow(1+*multi, years)
	}
	if math.Abs(npv) > 1e-4 {
		t.Fatalf("expected NPV ~0 at XIRR=%f, got %f", *multi, npv)
	}

	// Loss case: -100k -> +80k over 1 year = -20%.
	loss := CalculateXIRR([]CashFlow{
		{Timestamp: t0, Amount: d("-100000")},
		{Timestamp: t1, Amount: d("80000")},
	})
	if loss == nil || !approxEqual(*loss, -0.20, 5e-4) {
		t.Fatalf("expected loss XIRR ~-0.20, got %v", loss)
	}

	// Zero return: -100k -> +100k = 0%.
	zero := CalculateXIRR([]CashFlow{
		{Timestamp: t0, Amount: d("-100000")},
		{Timestamp: t1, Amount: d("100000")},
	})
	if zero == nil || !approxEqual(*zero, 0.0, 1e-6) {
		t.Fatalf("expected zero XIRR ~0, got %v", zero)
	}

	// Span < 7 days -> nil.
	if short := CalculateXIRR([]CashFlow{
		{Timestamp: t0, Amount: d("-100000")},
		{Timestamp: t0.AddDate(0, 0, 5), Amount: d("101000")},
	}); short != nil {
		t.Fatalf("expected nil XIRR for span < 7d, got %v", *short)
	}

	// Zero snapshots in Compute, only transfer_in + live point >= 7d -> XIRR still computed.
	res, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t1, Total: d("120000"), Principal: d("100000"), IsLive: true},
		},
		CashFlows: []CashFlow{
			{Timestamp: t0, Amount: d("100000")},
		},
		Range: "ALL",
		Now:   t1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.XIRR == nil || !approxEqual(*res.Metrics.XIRR, 0.20, 5e-4) {
		t.Fatalf("expected live-only XIRR ~0.20, got %v", res.Metrics.XIRR)
	}
}

func TestCompute_DrawdownAndRiskMetrics(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	points := []ValuationPoint{
		{Timestamp: base, Total: d("100"), Principal: d("100")},
		{Timestamp: base.AddDate(0, 0, 30), Total: d("120"), Principal: d("100")}, // peak 1.2
		{Timestamp: base.AddDate(0, 0, 45), Total: d("96"), Principal: d("100")},  // trough 0.96 -> -20% from peak
		{Timestamp: base.AddDate(0, 0, 90), Total: d("126"), Principal: d("100")}, // new high -> dd=0
	}
	res, err := Compute(ComputeInput{
		Points:       points,
		Now:          base.AddDate(0, 0, 90),
		RiskFreeRate: 0.02,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.MaxDrawdown == nil || !approxEqual(*res.Metrics.MaxDrawdown, -0.20, 1e-6) {
		t.Fatalf("expected MaxDrawdown -0.20, got %v", res.Metrics.MaxDrawdown)
	}
	if res.Metrics.MaxDrawdownPeakDate != "2026-01-31" || res.Metrics.MaxDrawdownTroughDate != "2026-02-15" {
		t.Fatalf("unexpected peak/trough dates: %s -> %s", res.Metrics.MaxDrawdownPeakDate, res.Metrics.MaxDrawdownTroughDate)
	}
	if res.Metrics.CurrentDrawdown == nil || !approxEqual(*res.Metrics.CurrentDrawdown, 0, 1e-9) {
		t.Fatalf("expected CurrentDrawdown 0 at new high, got %v", res.Metrics.CurrentDrawdown)
	}
	if res.Metrics.WinRate == nil || !approxEqual(*res.Metrics.WinRate, 2.0/3.0, 1e-6) {
		t.Fatalf("expected WinRate 2/3, got %v", res.Metrics.WinRate)
	}
	if res.Metrics.Volatility == nil || *res.Metrics.Volatility <= 0 || math.IsNaN(*res.Metrics.Volatility) {
		t.Fatalf("expected positive finite Volatility, got %v", res.Metrics.Volatility)
	}
	if res.Metrics.SharpeRatio == nil || res.Metrics.SortinoRatio == nil || res.Metrics.CalmarRatio == nil {
		t.Fatalf("expected finite Sharpe/Sortino/Calmar, got %+v", res.Metrics)
	}

	// Flat constant series -> zero volatility and zero drawdown -> Sharpe/Calmar must be nil (no Inf/NaN).
	flat, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: base, Total: d("100"), Principal: d("100")},
			{Timestamp: base.AddDate(0, 0, 15), Total: d("100"), Principal: d("100")},
			{Timestamp: base.AddDate(0, 0, 30), Total: d("100"), Principal: d("100")},
		},
		Now:          base.AddDate(0, 0, 30),
		RiskFreeRate: 0.02,
	})
	if err != nil {
		t.Fatal(err)
	}
	if flat.Metrics.SharpeRatio != nil || flat.Metrics.CalmarRatio != nil || flat.Metrics.SortinoRatio != nil {
		t.Fatalf("expected nil ratios for flat series, got %+v", flat.Metrics)
	}
}

func TestCompute_RangeFilteringAndRebasing(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	points := []ValuationPoint{
		{Timestamp: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), Total: d("100"), Principal: d("100")},
		{Timestamp: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), Total: d("110"), Principal: d("100")}, // anchor for 3M (cutoff 2026-03-15)
		{Timestamp: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), Total: d("121"), Principal: d("100")},
		{Timestamp: now, Total: d("133.1"), Principal: d("100"), IsLive: true},
	}

	res3M, err := Compute(ComputeInput{Points: points, Range: "3M", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res3M.PointCount != 3 {
		t.Fatalf("expected 3 points in 3M window (including anchor), got %d", res3M.PointCount)
	}
	if !approxEqual(res3M.Series[0].NAV, 1.0, 1e-9) {
		t.Fatalf("expected rebased start NAV=1.0, got %f", res3M.Series[0].NAV)
	}
	if res3M.Metrics.TWR == nil || !approxEqual(*res3M.Metrics.TWR, 0.21, 1e-6) {
		t.Fatalf("expected 3M TWR=0.21, got %v", res3M.Metrics.TWR)
	}

	resYTD, err := Compute(ComputeInput{Points: points, Range: "YTD", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if resYTD.PointCount != 4 {
		t.Fatalf("expected 4 points in YTD window (including 2025-01-01 anchor), got %d", resYTD.PointCount)
	}
	if resYTD.Metrics.TWR == nil || !approxEqual(*resYTD.Metrics.TWR, 0.331, 1e-6) {
		t.Fatalf("expected YTD TWR=0.331, got %v", resYTD.Metrics.TWR)
	}
}

func TestCompute_MixedManualCashFlowsAndAPIPrincipal(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)

	// Initial principal = 150 (100 manual deposit + 50 API holding already present at t0).
	// Between t0 and t1: +20 manual deposit AND +30 API holding deposit, with 0% investment return (Total: 150 -> 200).
	// Between t1 and t2: +10% investment return on 200 -> 220 with no new deposits.
	points := []ValuationPoint{
		{Timestamp: t0, Total: d("150"), Principal: d("150")},
		{Timestamp: t1, Total: d("200"), Principal: d("200")},
		{Timestamp: t2, Total: d("220"), Principal: d("200"), IsLive: true},
	}
	cashFlows := []CashFlow{
		{Timestamp: t0, Amount: d("100")},
		{Timestamp: t0.AddDate(0, 1, 15), Amount: d("20")},
	}

	resAll, err := Compute(ComputeInput{
		Points:    points,
		CashFlows: cashFlows,
		Range:     "ALL",
		Now:       t2,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Sub-period 1 return must be 0% (not inflated by the +30 API principal inflow).
	// Sub-period 2 return is +10%, so overall TWR must be 0.10.
	if resAll.Metrics.TWR == nil || !approxEqual(*resAll.Metrics.TWR, 0.10, 1e-6) {
		t.Fatalf("expected ALL TWR=0.10, got %v", resAll.Metrics.TWR)
	}
	// XIRR must reflect 20 profit on 200 invested over ~0.5 years (~20-26% annualized, NOT inflated by missing 80 API principal).
	if resAll.Metrics.XIRR == nil {
		t.Fatal("expected non-nil ALL XIRR")
	}
	if *resAll.Metrics.XIRR <= 0.15 || *resAll.Metrics.XIRR >= 0.35 {
		t.Fatalf("expected ALL XIRR in (0.15, 0.35), got %f", *resAll.Metrics.XIRR)
	}

	// Windowed range (6M) with both manual CF and API principal increment inside the window.
	res6M, err := Compute(ComputeInput{
		Points:    points,
		CashFlows: cashFlows,
		Range:     "6M",
		Now:       t2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res6M.Metrics.TWR == nil || !approxEqual(*res6M.Metrics.TWR, 0.10, 1e-6) {
		t.Fatalf("expected 6M TWR=0.10, got %v", res6M.Metrics.TWR)
	}
	if res6M.Metrics.XIRR == nil {
		t.Fatal("expected non-nil 6M XIRR")
	}
	if *res6M.Metrics.XIRR <= 0.15 || *res6M.Metrics.XIRR >= 0.35 {
		t.Fatalf("expected 6M XIRR in (0.15, 0.35), got %f", *res6M.Metrics.XIRR)
	}
}

func TestAggregatePortfolioPointsWithCashFlows_MisalignedSnapshotsPreserveTWRAndXIRR(t *testing.T) {
	t0 := time.Date(2025, 1, 1, 16, 0, 0, 0, time.UTC)
	t1Deposit := time.Date(2025, 7, 1, 10, 0, 0, 0, time.UTC)
	t1SnapA := time.Date(2025, 7, 1, 16, 0, 0, 0, time.UTC)
	t2Live := time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)

	// Portfolio A starts at 100k, grows 5% by mid-year (105k), and 5% more by year-end (110.25k).
	// Portfolio B starts at 100k, receives a +200k deposit on 2025-07-01 10:00 (NO snapshot on 2025-07-01),
	// and ends the year at 315k (~5% on initial 100k + 5% on 200k? 100k*1.10 + 200k*1.05 = 320k -> ~10% annualized).
	// Aggregate live total at t2Live: 110.25k + 320k = 430.25k, principal = 400k.
	aggPoints := AggregatePortfolioPointsWithCashFlows([]PortfolioSeries{
		{
			Points: []ValuationPoint{
				{Timestamp: t0, Total: d("100000"), Principal: d("100000")},
				{Timestamp: t1SnapA, Total: d("105000"), Principal: d("100000")},
			},
			CashFlows: []CashFlow{
				{Timestamp: t0, Amount: d("100000")},
			},
		},
		{
			Points: []ValuationPoint{
				{Timestamp: t0, Total: d("100000"), Principal: d("100000")},
			},
			CashFlows: []CashFlow{
				{Timestamp: t0, Amount: d("100000")},
				{Timestamp: t1Deposit, Amount: d("200000")},
			},
		},
	})
	if len(aggPoints) != 2 {
		t.Fatalf("expected 2 historical aggregate points, got %d", len(aggPoints))
	}
	// On 2025-07-01, Portfolio B's +200k deposit must be reflected in carried-forward Total (300k) and Principal (300k),
	// so aggregate is Total=405k, Principal=400k (no fake -200k extraCF).
	if !aggPoints[1].Total.Equal(d("405000")) || !aggPoints[1].Principal.Equal(d("400000")) {
		t.Fatalf("expected 2025-07-01 aggregate total=405000 principal=400000, got total=%s principal=%s", aggPoints[1].Total, aggPoints[1].Principal)
	}

	aggPoints = append(aggPoints, ValuationPoint{
		Timestamp: t2Live,
		Total:     d("430250"),
		Principal: d("400000"),
		IsLive:    true,
	})

	res, err := Compute(ComputeInput{
		Points: aggPoints,
		CashFlows: []CashFlow{
			{Timestamp: t0, Amount: d("200000")},
			{Timestamp: t1Deposit, Amount: d("200000")},
		},
		Range: "ALL",
		Now:   t2Live,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.TWR == nil || *res.Metrics.TWR < 0.08 || *res.Metrics.TWR > 0.12 {
		t.Fatalf("expected reasonable TWR around 9%%-10%%, got %v", res.Metrics.TWR)
	}
	if res.Metrics.XIRR == nil || *res.Metrics.XIRR < 0.08 || *res.Metrics.XIRR > 0.12 {
		t.Fatalf("expected reasonable XIRR around 10%% (not distorted by fake extraCF), got %v", res.Metrics.XIRR)
	}
}
