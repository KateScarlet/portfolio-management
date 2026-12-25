package analytics

import (
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	// DefaultRiskFreeRate is the default annual risk-free rate (2.0%) used for Sharpe and Sortino.
	DefaultRiskFreeRate = 0.02
	// MinAnnualizedSpanDays is the minimum day span required before annualizing returns or volatility.
	MinAnnualizedSpanDays = 7.0
)

var (
	// ErrInvalidRange is returned when a requested analytics time range is not supported.
	ErrInvalidRange = errors.New("invalid analytics range")

	validRanges = map[string]bool{
		"1M":  true,
		"3M":  true,
		"6M":  true,
		"YTD": true,
		"1Y":  true,
		"ALL": true,
	}
)

// ValidateRange normalizes and validates a range query parameter.
// Empty string defaults to "ALL".
func ValidateRange(r string) (string, error) {
	norm := strings.ToUpper(strings.TrimSpace(r))
	if norm == "" {
		return "ALL", nil
	}
	if !validRanges[norm] {
		return "", ErrInvalidRange
	}
	return norm, nil
}

// ValuationPoint represents a portfolio valuation observation at a point in time.
type ValuationPoint struct {
	Timestamp time.Time
	Total     decimal.Decimal
	Principal decimal.Decimal
	Assets    map[string]decimal.Decimal
	IsLive    bool
}

// CashFlow represents an external cash flow (positive = inflow/transfer_in, negative = outflow/transfer_out).
type CashFlow struct {
	Timestamp time.Time
	Amount    decimal.Decimal
}

// ComputeInput holds all inputs needed to compute a portfolio's net value curve and metrics.
type ComputeInput struct {
	Points       []ValuationPoint
	CashFlows    []CashFlow
	Range        string
	Now          time.Time
	RiskFreeRate float64
	Currency     string
}

// SeriesPoint represents a single point in the returned chart series.
type SeriesPoint struct {
	Timestamp         time.Time                  `json:"timestamp"`
	Date              string                     `json:"date"`
	Total             decimal.Decimal            `json:"total"`
	Principal         decimal.Decimal            `json:"principal"`
	Profit            decimal.Decimal            `json:"profit"`
	NAV               float64                    `json:"nav"`
	TWR               float64                    `json:"twr"`
	Drawdown          float64                    `json:"drawdown"`
	BenchmarkNAV      *float64                   `json:"benchmarkNav,omitempty"`
	BenchmarkTWR      *float64                   `json:"benchmarkTwr,omitempty"`
	BenchmarkDrawdown *float64                   `json:"benchmarkDrawdown,omitempty"`
	Assets            map[string]decimal.Decimal `json:"assets,omitempty"`
	IsLive            bool                       `json:"isLive"`
}

// Metrics contains institutional-style performance and risk metrics over the selected window.
type Metrics struct {
	CurrentTotal          decimal.Decimal `json:"currentTotal"`
	CurrentPrincipal      decimal.Decimal `json:"currentPrincipal"`
	NetProfit             decimal.Decimal `json:"netProfit"`
	PeriodProfit          decimal.Decimal `json:"periodProfit"`
	SimpleReturn          *float64        `json:"simpleReturn"`
	TWR                   *float64        `json:"twr"`
	AnnualizedReturn      *float64        `json:"annualizedReturn"`
	XIRR                  *float64        `json:"xirr"`
	MaxDrawdown           *float64        `json:"maxDrawdown"`
	MaxDrawdownPeakDate   string          `json:"maxDrawdownPeakDate,omitempty"`
	MaxDrawdownTroughDate string          `json:"maxDrawdownTroughDate,omitempty"`
	CurrentDrawdown       *float64        `json:"currentDrawdown"`
	Volatility            *float64        `json:"volatility"`
	SharpeRatio           *float64        `json:"sharpeRatio"`
	SortinoRatio          *float64        `json:"sortinoRatio"`
	CalmarRatio           *float64        `json:"calmarRatio"`
	WinRate               *float64        `json:"winRate"`
}

// Result is the complete analytics payload returned to API callers.
type Result struct {
	Currency      string               `json:"currency"`
	Range         string               `json:"range"`
	RiskFreeRate  float64              `json:"riskFreeRate"`
	PointCount    int                  `json:"pointCount"`
	SnapshotCount int                  `json:"snapshotCount"`
	SpanDays      float64              `json:"spanDays"`
	Series        []SeriesPoint        `json:"series"`
	Metrics       Metrics              `json:"metrics"`
	Benchmark     *BenchmarkComparison `json:"benchmark,omitempty"`
}

// Compute builds the time-weighted unit NAV curve, drawdown series, and performance metrics.
func Compute(input ComputeInput) (Result, error) {
	rng, err := ValidateRange(input.Range)
	if err != nil {
		return Result{}, err
	}

	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	rf := input.RiskFreeRate
	if rf < 0 {
		rf = 0
	}

	snapshotCount := 0
	validPoints := make([]ValuationPoint, 0, len(input.Points))
	for _, p := range input.Points {
		if !p.IsLive {
			snapshotCount++
		}
		if p.Total.IsNegative() {
			continue
		}
		p.Timestamp = p.Timestamp.UTC()
		validPoints = append(validPoints, p)
	}

	slices.SortFunc(validPoints, func(a, b ValuationPoint) int {
		if cmp := a.Timestamp.Compare(b.Timestamp); cmp != 0 {
			return cmp
		}
		if a.IsLive == b.IsLive {
			return 0
		}
		if a.IsLive {
			return 1
		}
		return -1
	})

	// Collapse same UTC calendar day observations, keeping the latest timestamp (preferring live on ties).
	dedup := make([]ValuationPoint, 0, len(validPoints))
	for _, p := range validPoints {
		dayKey := p.Timestamp.Format("2006-01-02")
		if len(dedup) > 0 && dedup[len(dedup)-1].Timestamp.Format("2006-01-02") == dayKey {
			dedup[len(dedup)-1] = p
		} else {
			dedup = append(dedup, p)
		}
	}

	sortedCF := make([]CashFlow, 0, len(input.CashFlows))
	for _, cf := range input.CashFlows {
		if cf.Amount.IsZero() {
			continue
		}
		sortedCF = append(sortedCF, CashFlow{
			Timestamp: cf.Timestamp.UTC(),
			Amount:    cf.Amount,
		})
	}
	slices.SortFunc(sortedCF, func(a, b CashFlow) int {
		return a.Timestamp.Compare(b.Timestamp)
	})

	res := Result{
		Currency:      input.Currency,
		Range:         rng,
		RiskFreeRate:  rf,
		SnapshotCount: snapshotCount,
		Series:        []SeriesPoint{},
	}

	if len(dedup) == 0 {
		return res, nil
	}

	// Compute full-history chain-linked unit NAV using Modified Dietz sub-period returns.
	n := len(dedup)
	fullNav := make([]float64, n)
	subReturns := make([]float64, n)
	subCF := make([]decimal.Decimal, n)
	subExtraCF := make([]decimal.Decimal, n)
	fullNav[0] = 1.0

	half := decimal.NewFromFloat(0.5)
	cfIdx := 0
	for cfIdx < len(sortedCF) && !sortedCF[cfIdx].Timestamp.After(dedup[0].Timestamp) {
		cfIdx++
	}
	for i := 1; i < n; i++ {
		prev := dedup[i-1]
		curr := dedup[i]
		totalSec := curr.Timestamp.Sub(prev.Timestamp).Seconds()

		cfSum := decimal.Zero
		wcf := decimal.Zero
		for cfIdx < len(sortedCF) && !sortedCF[cfIdx].Timestamp.After(curr.Timestamp) {
			cf := sortedCF[cfIdx]
			cfIdx++
			cfSum = cfSum.Add(cf.Amount)
			w := 0.5
			if totalSec > 0 {
				w = curr.Timestamp.Sub(cf.Timestamp).Seconds() / totalSec
				w = math.Max(0, math.Min(1, w))
			}
			wcf = wcf.Add(cf.Amount.Mul(decimal.NewFromFloat(w)))
		}

		// Reconcile any principal change not explained by explicit cash flows (e.g. API-synced holdings).
		principalDelta := curr.Principal.Sub(prev.Principal)
		extraCF := principalDelta.Sub(cfSum)
		if !extraCF.IsZero() {
			cfSum = cfSum.Add(extraCF)
			wcf = wcf.Add(extraCF.Mul(half))
			subExtraCF[i] = extraCF
		}

		vPrev := prev.Total.InexactFloat64()
		vCurr := curr.Total.InexactFloat64()
		cfF := cfSum.InexactFloat64()
		wcfF := wcf.InexactFloat64()
		denom := vPrev + wcfF

		var r float64
		switch {
		case vPrev > 0 && denom > 0:
			r = (vCurr - vPrev - cfF) / denom
		case vPrev <= 0 && cfF > 0:
			r = (vCurr - cfF) / cfF
		default:
			r = 0
		}
		if math.IsNaN(r) || math.IsInf(r, 0) {
			r = 0
		}
		if r < -1.0 {
			r = -1.0
		}

		subCF[i] = cfSum
		subReturns[i] = r
		fullNav[i] = fullNav[i-1] * (1.0 + r)
	}

	// Determine start index for the requested range, preserving one anchor point right before cutoff.
	startIdx := 0
	if rng != "ALL" {
		cutoff := rangeCutoff(rng, now)
		idx := len(dedup)
		for i, p := range dedup {
			if !p.Timestamp.Before(cutoff) {
				idx = i
				break
			}
		}
		switch {
		case idx == len(dedup):
			startIdx = len(dedup) - 1
		case idx > 0:
			startIdx = idx - 1
		default:
			startIdx = 0
		}
	}

	window := dedup[startIdx:]
	baseNav := fullNav[startIdx]
	if baseNav <= 0 {
		baseNav = 1.0
	}

	series := make([]SeriesPoint, 0, len(window))
	peakNav := 0.0
	peakDate := ""
	maxDD := 0.0
	maxDDPeakDate := ""
	maxDDTroughDate := ""

	for j, p := range window {
		nav := fullNav[startIdx+j] / baseNav
		if math.IsNaN(nav) || math.IsInf(nav, 0) {
			nav = 1.0
		}
		twr := nav - 1.0
		dateStr := p.Timestamp.Format("2006-01-02")

		if j == 0 || nav >= peakNav {
			peakNav = nav
			peakDate = dateStr
		}
		dd := 0.0
		if peakNav > 0 {
			dd = (nav - peakNav) / peakNav
		}
		if dd < maxDD {
			maxDD = dd
			maxDDPeakDate = peakDate
			maxDDTroughDate = dateStr
		}

		series = append(series, SeriesPoint{
			Timestamp: p.Timestamp,
			Date:      dateStr,
			Total:     p.Total,
			Principal: p.Principal,
			Profit:    p.Total.Sub(p.Principal),
			NAV:       nav,
			TWR:       twr,
			Drawdown:  dd,
			Assets:    p.Assets,
			IsLive:    p.IsLive,
		})
	}

	res.Series = series
	res.PointCount = len(series)

	last := window[len(window)-1]
	metrics := Metrics{
		CurrentTotal:     last.Total,
		CurrentPrincipal: last.Principal,
		NetProfit:        last.Total.Sub(last.Principal),
	}
	if last.Principal.IsPositive() {
		metrics.SimpleReturn = finitePtr(metrics.NetProfit.InexactFloat64() / last.Principal.InexactFloat64())
	}

	if len(window) >= 2 {
		start := window[0]
		end := window[len(window)-1]

		cfTotal := decimal.Zero
		for i := startIdx + 1; i < n; i++ {
			cfTotal = cfTotal.Add(subCF[i])
		}
		metrics.PeriodProfit = end.Total.Sub(start.Total).Sub(cfTotal)

		spanDays := end.Timestamp.Sub(start.Timestamp).Hours() / 24.0
		res.SpanDays = spanDays

		twr := series[len(series)-1].TWR
		metrics.TWR = finitePtr(twr)

		if spanDays >= MinAnnualizedSpanDays {
			if 1.0+twr <= 0 {
				negOne := -1.0
				metrics.AnnualizedReturn = &negOne
			} else {
				metrics.AnnualizedReturn = finitePtr(math.Pow(1.0+twr, 365.25/spanDays) - 1.0)
			}
		}

		metrics.MaxDrawdown = finitePtr(maxDD)
		if maxDD < 0 {
			metrics.MaxDrawdownPeakDate = maxDDPeakDate
			metrics.MaxDrawdownTroughDate = maxDDTroughDate
		}
		metrics.CurrentDrawdown = finitePtr(series[len(series)-1].Drawdown)

		type logInterval struct {
			x  float64
			dt float64
		}
		winCount := 0
		winPositive := 0
		logIntervals := make([]logInterval, 0, n-startIdx-1)

		for i := startIdx + 1; i < n; i++ {
			winCount++
			if subReturns[i] > 0 {
				winPositive++
			}
			dtYears := dedup[i].Timestamp.Sub(dedup[i-1].Timestamp).Hours() / (24.0 * 365.25)
			if dtYears > 0 && fullNav[i-1] > 0 && fullNav[i] > 0 {
				logIntervals = append(logIntervals, logInterval{
					x:  math.Log(fullNav[i] / fullNav[i-1]),
					dt: dtYears,
				})
			}
		}

		if winCount >= 2 {
			metrics.WinRate = finitePtr(float64(winPositive) / float64(winCount))
		}

		if len(logIntervals) >= 2 && spanDays >= MinAnnualizedSpanDays {
			var sumX, sumDT float64
			for _, iv := range logIntervals {
				sumX += iv.x
				sumDT += iv.dt
			}
			if sumDT > 0 {
				mu := sumX / sumDT
				var sumSq float64
				for _, iv := range logIntervals {
					diff := iv.x - mu*iv.dt
					sumSq += (diff * diff) / iv.dt
				}
				varAnn := sumSq / float64(len(logIntervals)-1)
				if varAnn >= 0 {
					vol := math.Sqrt(varAnn)
					metrics.Volatility = finitePtr(vol)
					if metrics.AnnualizedReturn != nil && vol > 1e-9 {
						metrics.SharpeRatio = finitePtr((*metrics.AnnualizedReturn - rf) / vol)
					}
				}

				// Guard against zero-volatility flat series where (0 - rf*dt)^2/dt would yield a sampling-dependent ratio.
				if metrics.AnnualizedReturn != nil && metrics.Volatility != nil && *metrics.Volatility > 1e-9 {
					var downSum float64
					for _, iv := range logIntervals {
						excess := iv.x - rf*iv.dt
						if excess < 0 {
							downSum += (excess * excess) / iv.dt
						}
					}
					downVar := downSum / float64(len(logIntervals))
					if downVar > 1e-12 {
						metrics.SortinoRatio = finitePtr((*metrics.AnnualizedReturn - rf) / math.Sqrt(downVar))
					}
				}
			}
		}

		if metrics.AnnualizedReturn != nil && metrics.MaxDrawdown != nil && math.Abs(*metrics.MaxDrawdown) > 1e-9 {
			metrics.CalmarRatio = finitePtr(*metrics.AnnualizedReturn / math.Abs(*metrics.MaxDrawdown))
		}
	} else {
		metrics.PeriodProfit = metrics.NetProfit
	}

	// Build investor-perspective cash flows for XIRR (inflow into portfolio = negative, terminal value = positive).
	var xirrFlows []CashFlow
	if rng == "ALL" && len(sortedCF) > 0 {
		end := window[len(window)-1]
		cfUpToFirst := decimal.Zero
		for _, cf := range sortedCF {
			if !cf.Timestamp.After(end.Timestamp) {
				xirrFlows = append(xirrFlows, CashFlow{
					Timestamp: cf.Timestamp,
					Amount:    cf.Amount.Neg(),
				})
				if !cf.Timestamp.After(dedup[0].Timestamp) {
					cfUpToFirst = cfUpToFirst.Add(cf.Amount)
				}
			}
		}
		if initialExtra := dedup[0].Principal.Sub(cfUpToFirst); !initialExtra.IsZero() {
			xirrFlows = append(xirrFlows, CashFlow{
				Timestamp: dedup[0].Timestamp,
				Amount:    initialExtra.Neg(),
			})
		}
		for i := 1; i < n; i++ {
			if !subExtraCF[i].IsZero() {
				xirrFlows = append(xirrFlows, CashFlow{
					Timestamp: dedup[i].Timestamp,
					Amount:    subExtraCF[i].Neg(),
				})
			}
		}
		xirrFlows = append(xirrFlows, CashFlow{
			Timestamp: end.Timestamp,
			Amount:    end.Total,
		})
	} else if len(window) >= 2 {
		start := window[0]
		end := window[len(window)-1]
		xirrFlows = append(xirrFlows, CashFlow{
			Timestamp: start.Timestamp,
			Amount:    start.Total.Neg(),
		})
		for _, cf := range sortedCF {
			if cf.Timestamp.After(start.Timestamp) && !cf.Timestamp.After(end.Timestamp) {
				xirrFlows = append(xirrFlows, CashFlow{
					Timestamp: cf.Timestamp,
					Amount:    cf.Amount.Neg(),
				})
			}
		}
		for i := startIdx + 1; i < n; i++ {
			if !subExtraCF[i].IsZero() {
				xirrFlows = append(xirrFlows, CashFlow{
					Timestamp: dedup[i].Timestamp,
					Amount:    subExtraCF[i].Neg(),
				})
			}
		}
		xirrFlows = append(xirrFlows, CashFlow{
			Timestamp: end.Timestamp,
			Amount:    end.Total,
		})
	}
	metrics.XIRR = CalculateXIRR(xirrFlows)

	res.Metrics = metrics
	return res, nil
}

func rangeCutoff(rng string, now time.Time) time.Time {
	switch rng {
	case "1M":
		return now.AddDate(0, -1, 0)
	case "3M":
		return now.AddDate(0, -3, 0)
	case "6M":
		return now.AddDate(0, -6, 0)
	case "YTD":
		return time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	case "1Y":
		return now.AddDate(-1, 0, 0)
	default:
		return time.Time{}
	}
}

func finitePtr(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

// CalculateXIRR solves for the annualized internal rate of return where NPV == 0.
// Cash flows use investor perspective: portfolio deposits are negative, withdrawals and terminal value are positive.
func CalculateXIRR(flows []CashFlow) *float64 {
	if len(flows) < 2 {
		return nil
	}

	type parsedFlow struct {
		amount float64
		years  float64
	}

	minT := flows[0].Timestamp
	maxT := flows[0].Timestamp
	hasPos := false
	hasNeg := false
	for _, f := range flows {
		if f.Timestamp.Before(minT) {
			minT = f.Timestamp
		}
		if f.Timestamp.After(maxT) {
			maxT = f.Timestamp
		}
		a := f.Amount.InexactFloat64()
		if a > 0 {
			hasPos = true
		} else if a < 0 {
			hasNeg = true
		}
	}
	if !hasPos || !hasNeg {
		return nil
	}
	if maxT.Sub(minT).Hours()/24.0 < MinAnnualizedSpanDays {
		return nil
	}

	pf := make([]parsedFlow, 0, len(flows))
	for _, f := range flows {
		a := f.Amount.InexactFloat64()
		if a == 0 || math.IsNaN(a) || math.IsInf(a, 0) {
			continue
		}
		pf = append(pf, parsedFlow{
			amount: a,
			years:  f.Timestamp.Sub(minT).Hours() / (24.0 * 365.25),
		})
	}
	if len(pf) < 2 {
		return nil
	}

	const (
		minRate = -0.9999
		maxRate = 100.0
		tol     = 1e-9
		maxIter = 100
	)

	npv := func(rate float64) float64 {
		base := 1.0 + rate
		if base <= 0 {
			return math.NaN()
		}
		sum := 0.0
		for _, f := range pf {
			sum += f.amount / math.Pow(base, f.years)
		}
		return sum
	}
	dnpv := func(rate float64) float64 {
		base := 1.0 + rate
		if base <= 0 {
			return math.NaN()
		}
		sum := 0.0
		for _, f := range pf {
			if f.years == 0 {
				continue
			}
			sum -= f.years * f.amount / math.Pow(base, f.years+1.0)
		}
		return sum
	}

	// Newton-Raphson from multiple starting guesses.
	for _, guess := range []float64{0.1, 0.0, -0.1, 0.5} {
		r := guess
		for range maxIter {
			f := npv(r)
			if math.IsNaN(f) || math.IsInf(f, 0) {
				break
			}
			if math.Abs(f) < tol {
				return finitePtr(r)
			}
			df := dnpv(r)
			if df == 0 || math.IsNaN(df) || math.IsInf(df, 0) {
				break
			}
			next := r - f/df
			if math.IsNaN(next) || math.IsInf(next, 0) || next <= minRate || next > maxRate {
				break
			}
			if math.Abs(next-r) < tol {
				if math.Abs(npv(next)) < 1e-5 {
					return finitePtr(next)
				}
				break
			}
			r = next
		}
	}

	// Fallback: bracketed bisection across a wide logarithmic grid.
	grid := []float64{-0.999, -0.95, -0.9, -0.75, -0.5, -0.25, -0.1, 0.0, 0.05, 0.1, 0.2, 0.5, 1.0, 2.0, 5.0, 10.0, 50.0, 100.0}
	for i := range len(grid) - 1 {
		lo, hi := grid[i], grid[i+1]
		fLo, fHi := npv(lo), npv(hi)
		if math.IsNaN(fLo) || math.IsInf(fLo, 0) || math.IsNaN(fHi) || math.IsInf(fHi, 0) {
			continue
		}
		if math.Abs(fLo) < tol {
			return finitePtr(lo)
		}
		if math.Abs(fHi) < tol {
			return finitePtr(hi)
		}
		if fLo*fHi > 0 {
			continue
		}
		for range maxIter {
			mid := (lo + hi) / 2.0
			fMid := npv(mid)
			if math.IsNaN(fMid) || math.IsInf(fMid, 0) {
				break
			}
			if math.Abs(fMid) < tol || math.Abs(hi-lo) < tol {
				return finitePtr(mid)
			}
			if fLo*fMid < 0 {
				hi = mid
			} else {
				lo = mid
				fLo = fMid
			}
		}
	}

	return nil
}
