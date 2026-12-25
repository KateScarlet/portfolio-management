package analytics

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestValidateBenchmark(t *testing.T) {
	for _, empty := range []string{"", " ", "none", "NONE"} {
		spec, ok, err := ValidateBenchmark(empty)
		if err != nil || ok || spec.ID != "" {
			t.Fatalf("ValidateBenchmark(%q) = (%+v, %v, %v), want zero/false/nil", empty, spec, ok, err)
		}
	}

	valid := map[string]string{
		"csi300":  "000300.SH",
		"csia500": "000510.SH",
		"SP500":   "^GSPC",
		"ndx":     "^NDX",
		"Hsi":     "^HSI",
	}
	for raw, wantSym := range valid {
		spec, ok, err := ValidateBenchmark(raw)
		if err != nil || !ok || spec.Symbol != wantSym {
			t.Fatalf("ValidateBenchmark(%q) = (%+v, %v, %v), want symbol %q", raw, spec, ok, err, wantSym)
		}
	}

	if _, _, err := ValidateBenchmark("INVALID"); !errors.Is(err, ErrInvalidBenchmark) {
		t.Fatalf("expected ErrInvalidBenchmark, got %v", err)
	}
}

func TestApplyBenchmark_IdenticalCurveAndCarryBack(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC) // Mon
	t1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC) // Sun -> carries back to Fri 2026-01-30
	t2 := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC) // Mon
	t3 := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC) // Wed

	res, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t0, Total: d("100"), Principal: d("100")},
			{Timestamp: t1, Total: d("110"), Principal: d("100")},
			{Timestamp: t2, Total: d("105"), Principal: d("100")},
			{Timestamp: t3, Total: d("120"), Principal: d("100")},
		},
		Now:          t3,
		RiskFreeRate: DefaultRiskFreeRate,
		Currency:     "USD",
	})
	if err != nil {
		t.Fatal(err)
	}

	spec, _, _ := ValidateBenchmark("SP500")
	// 2026-01-30 Friday close matches 2026-02-01 Sunday via carry-back.
	ApplyBenchmark(&res, spec, []BenchmarkPoint{
		{Date: "2026-01-05", Close: 5000},
		{Date: "2026-01-30", Close: 5500},
		{Date: "2026-03-02", Close: 5250},
		{Date: "2026-04-01", Close: 6000},
	})

	if res.Benchmark == nil {
		t.Fatal("expected benchmark comparison to be populated")
	}
	if res.Series[1].BenchmarkNAV == nil || !approxEqual(*res.Series[1].BenchmarkNAV, 1.1, 1e-9) {
		t.Fatalf("expected Sunday point to carry back Friday close (1.1), got %v", res.Series[1].BenchmarkNAV)
	}
	if res.Benchmark.Return == nil || !approxEqual(*res.Benchmark.Return, 0.2, 1e-9) {
		t.Fatalf("expected benchmark return 0.2, got %v", res.Benchmark.Return)
	}
	if res.Benchmark.ExcessReturn == nil || !approxEqual(*res.Benchmark.ExcessReturn, 0.0, 1e-9) {
		t.Fatalf("expected excess return 0.0, got %v", res.Benchmark.ExcessReturn)
	}
	if res.Benchmark.Beta == nil || !approxEqual(*res.Benchmark.Beta, 1.0, 1e-6) {
		t.Fatalf("expected beta ~1.0 for identical curves, got %v", res.Benchmark.Beta)
	}
	if res.Benchmark.Alpha == nil || !approxEqual(*res.Benchmark.Alpha, 0.0, 1e-6) {
		t.Fatalf("expected alpha ~0.0 for identical curves, got %v", res.Benchmark.Alpha)
	}
	wantDD := (105.0 - 110.0) / 110.0
	if res.Benchmark.MaxDrawdown == nil || !approxEqual(*res.Benchmark.MaxDrawdown, wantDD, 1e-6) {
		t.Fatalf("expected benchmark max drawdown %f, got %v", wantDD, res.Benchmark.MaxDrawdown)
	}
}

func TestApplyBenchmark_OutperformanceAndFlatEdgeCases(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)

	res, err := Compute(ComputeInput{
		Points: []ValuationPoint{
			{Timestamp: t0, Total: d("100"), Principal: d("100")},
			{Timestamp: t1, Total: d("112"), Principal: d("100")},
			{Timestamp: t2, Total: d("108"), Principal: d("100")},
			{Timestamp: t3, Total: d("130"), Principal: d("100")},
		},
		Now:          t3,
		RiskFreeRate: DefaultRiskFreeRate,
	})
	if err != nil {
		t.Fatal(err)
	}

	spec, _, _ := ValidateBenchmark("CSI300")
	ApplyBenchmark(&res, spec, []BenchmarkPoint{
		{Date: "2026-01-01", Close: 4000},
		{Date: "2026-02-01", Close: 4200},
		{Date: "2026-03-01", Close: 4120},
		{Date: "2026-04-01", Close: 4400},
	})
	if res.Benchmark.ExcessReturn == nil || !approxEqual(*res.Benchmark.ExcessReturn, 0.2, 1e-6) {
		t.Fatalf("expected excess return 0.2, got %v", res.Benchmark.ExcessReturn)
	}
	if res.Benchmark.Alpha == nil || *res.Benchmark.Alpha <= 0 {
		t.Fatalf("expected positive alpha, got %v", res.Benchmark.Alpha)
	}
	if res.Benchmark.Beta == nil || math.IsNaN(*res.Benchmark.Beta) || *res.Benchmark.Beta <= 0 {
		t.Fatalf("expected positive finite beta, got %v", res.Benchmark.Beta)
	}
	if res.Benchmark.InformationRatio == nil || *res.Benchmark.InformationRatio <= 0 {
		t.Fatalf("expected positive IR, got %v", res.Benchmark.InformationRatio)
	}

	// Flat benchmark -> zero variance -> Beta/Alpha nil, Return 0.
	resFlat := res
	resFlat.Series = append([]SeriesPoint(nil), res.Series...)
	ApplyBenchmark(&resFlat, spec, []BenchmarkPoint{
		{Date: "2026-01-01", Close: 4000},
		{Date: "2026-02-01", Close: 4000},
		{Date: "2026-03-01", Close: 4000},
		{Date: "2026-04-01", Close: 4000},
	})
	if resFlat.Benchmark.Return == nil || *resFlat.Benchmark.Return != 0 {
		t.Fatalf("expected flat return 0, got %v", resFlat.Benchmark.Return)
	}
	if resFlat.Benchmark.Beta != nil || resFlat.Benchmark.Alpha != nil {
		t.Fatalf("expected nil Beta/Alpha for zero-variance benchmark, got beta=%v alpha=%v",
			resFlat.Benchmark.Beta, resFlat.Benchmark.Alpha)
	}

	// Sparse < 2 aligned points -> safe nil metrics.
	resSparse := res
	resSparse.Series = res.Series[:1]
	ApplyBenchmark(&resSparse, spec, []BenchmarkPoint{
		{Date: "2026-01-01", Close: 4000},
	})
	if resSparse.Benchmark.Return != nil || resSparse.Benchmark.ExcessReturn != nil {
		t.Fatalf("expected nil metrics for <2 aligned points, got %+v", resSparse.Benchmark)
	}
}

func TestAggregatePortfolioPoints_LOCFAndLateStart(t *testing.T) {
	if got := AggregatePortfolioPoints(nil); len(got) != 0 {
		t.Fatalf("expected empty result for nil input, got %+v", got)
	}

	d1 := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 1, 20, 8, 0, 0, 0, time.UTC)
	d4 := time.Date(2026, 1, 30, 8, 0, 0, 0, time.UTC)

	p1 := []ValuationPoint{
		{Timestamp: d1, Total: d("100000"), Principal: d("100000"), Assets: map[string]decimal.Decimal{"stocks": d("100000")}},
		{Timestamp: d3, Total: d("110000"), Principal: d("100000"), Assets: map[string]decimal.Decimal{"stocks": d("110000")}},
	}
	// p2 starts later (d2) and has a snapshot at d4 (where p1 is carried forward at 110k).
	p2 := []ValuationPoint{
		{Timestamp: d2, Total: d("50000"), Principal: d("50000"), Assets: map[string]decimal.Decimal{"bonds": d("50000")}},
		{Timestamp: d4, Total: d("55000"), Principal: d("50000"), Assets: map[string]decimal.Decimal{"bonds": d("55000")}},
	}

	agg := AggregatePortfolioPoints([][]ValuationPoint{p1, p2})
	if len(agg) != 4 {
		t.Fatalf("expected 4 union dates, got %d: %+v", len(agg), agg)
	}
	if !agg[0].Total.Equal(d("100000")) || !agg[0].Principal.Equal(d("100000")) {
		t.Fatalf("unexpected d1 point: %+v", agg[0])
	}
	if !agg[1].Total.Equal(d("150000")) || !agg[1].Principal.Equal(d("150000")) {
		t.Fatalf("expected LOCF d2 total=150000 principal=150000, got %+v", agg[1])
	}
	if !agg[2].Total.Equal(d("160000")) || !agg[2].Principal.Equal(d("150000")) {
		t.Fatalf("expected LOCF d3 total=160000 principal=150000, got %+v", agg[2])
	}
	if !agg[3].Total.Equal(d("165000")) || !agg[3].Principal.Equal(d("150000")) {
		t.Fatalf("expected LOCF d4 total=165000 principal=150000, got %+v", agg[3])
	}

	// Verify TWR computed with explicit external cash flows ignores p2's initial 50k deposit.
	// d1: 100k -> d2: 100k (+50k inflow) = 150k (0%) -> d3: 160k (+6.67%) -> d4: 165k (+3.125%)
	// Expected TWR ≈ (160/150) * (165/160) - 1 = 165/150 - 1 = 0.10.
	res, err := Compute(ComputeInput{
		Points: agg,
		CashFlows: []CashFlow{
			{Timestamp: d1, Amount: d("100000")},
			{Timestamp: d2, Amount: d("50000")},
		},
		Now: d4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.TWR == nil || !approxEqual(*res.Metrics.TWR, 0.10, 1e-4) {
		t.Fatalf("expected aggregate TWR ~0.10, got %v", res.Metrics.TWR)
	}
}
