package analytics

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
)

// ErrInvalidBenchmark is returned when a requested benchmark ID is not supported.
var ErrInvalidBenchmark = errors.New("invalid benchmark")

// BenchmarkSpec describes a built-in market index benchmark.
type BenchmarkSpec struct {
	ID       string
	Name     string
	Symbol   string
	Market   string
	Currency string
}

// BenchmarkPoint represents a single daily closing price for a benchmark index.
type BenchmarkPoint struct {
	Date  string // YYYY-MM-DD (UTC)
	Close float64
}

// BenchmarkComparison holds aligned benchmark metrics relative to the portfolio series.
type BenchmarkComparison struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Symbol           string   `json:"symbol"`
	Currency         string   `json:"currency"`
	Return           *float64 `json:"return"`
	AnnualizedReturn *float64 `json:"annualizedReturn"`
	ExcessReturn     *float64 `json:"excessReturn"`
	Alpha            *float64 `json:"alpha"`
	Beta             *float64 `json:"beta"`
	MaxDrawdown      *float64 `json:"maxDrawdown"`
	Volatility       *float64 `json:"volatility"`
	InformationRatio *float64 `json:"informationRatio"`
	Error            string   `json:"error,omitempty"`
}

var builtinBenchmarks = map[string]BenchmarkSpec{
	"CSI300":  {ID: "CSI300", Name: "沪深 300", Symbol: "000300.SH", Market: "CN", Currency: "CNY"},
	"CSIA500": {ID: "CSIA500", Name: "中证 A500", Symbol: "000510.SH", Market: "CN", Currency: "CNY"},
	"SP500":   {ID: "SP500", Name: "标普 500", Symbol: "^GSPC", Market: "US", Currency: "USD"},
	"NDX":     {ID: "NDX", Name: "纳斯达克 100", Symbol: "^NDX", Market: "US", Currency: "USD"},
	"HSI":     {ID: "HSI", Name: "恒生指数", Symbol: "^HSI", Market: "HK", Currency: "HKD"},
}

// ValidateBenchmark normalizes and validates a benchmark query parameter.
// Empty string or "none" returns (zero, false, nil).
func ValidateBenchmark(raw string) (BenchmarkSpec, bool, error) {
	norm := strings.ToUpper(strings.TrimSpace(raw))
	if norm == "" || norm == "NONE" {
		return BenchmarkSpec{}, false, nil
	}
	spec, ok := builtinBenchmarks[norm]
	if !ok {
		return BenchmarkSpec{}, false, ErrInvalidBenchmark
	}
	return spec, true, nil
}

// ApplyBenchmark aligns daily benchmark closing prices to res.Series dates (using carry-back
// for weekends/holidays), populates BenchmarkNAV/BenchmarkTWR/BenchmarkDrawdown on each aligned
// point, and computes comparative metrics (Excess Return, CAPM Alpha, Beta, IR, MaxDD, Volatility).
func ApplyBenchmark(res *Result, spec BenchmarkSpec, rawPoints []BenchmarkPoint) {
	if res == nil {
		return
	}
	comp := &BenchmarkComparison{
		ID:       spec.ID,
		Name:     spec.Name,
		Symbol:   spec.Symbol,
		Currency: spec.Currency,
	}

	// Clean, sort ascending by date, and deduplicate keeping latest entry per date.
	clean := make([]BenchmarkPoint, 0, len(rawPoints))
	for _, p := range rawPoints {
		if p.Date == "" || math.IsNaN(p.Close) || math.IsInf(p.Close, 0) || p.Close <= 0 {
			continue
		}
		clean = append(clean, p)
	}
	slices.SortStableFunc(clean, func(a, b BenchmarkPoint) int {
		return strings.Compare(a.Date, b.Date)
	})
	dedup := make([]BenchmarkPoint, 0, len(clean))
	for _, p := range clean {
		if len(dedup) > 0 && dedup[len(dedup)-1].Date == p.Date {
			dedup[len(dedup)-1] = p
		} else {
			dedup = append(dedup, p)
		}
	}

	if len(res.Series) == 0 || len(dedup) == 0 {
		res.Benchmark = comp
		return
	}

	type alignedPoint struct {
		seriesIdx int
		bNav      float64
	}
	aligned := make([]alignedPoint, 0, len(res.Series))
	baseClose := 0.0
	peakNav := 0.0
	maxDD := 0.0

	for i := range res.Series {
		targetDate := res.Series[i].Date
		// Find the first index with Date > targetDate, then step back by 1 to get latest Date <= targetDate.
		pos := sort.Search(len(dedup), func(j int) bool {
			return dedup[j].Date > targetDate
		})
		if pos == 0 {
			continue
		}
		closeVal := dedup[pos-1].Close
		if baseClose == 0 {
			baseClose = closeVal
		}
		bNav := closeVal / baseClose
		if math.IsNaN(bNav) || math.IsInf(bNav, 0) || bNav <= 0 {
			continue
		}
		bTwr := bNav - 1.0
		if len(aligned) == 0 || bNav >= peakNav {
			peakNav = bNav
		}
		bDD := 0.0
		if peakNav > 0 {
			bDD = (bNav - peakNav) / peakNav
		}
		if bDD < maxDD {
			maxDD = bDD
		}

		res.Series[i].BenchmarkNAV = finitePtr(bNav)
		res.Series[i].BenchmarkTWR = finitePtr(bTwr)
		res.Series[i].BenchmarkDrawdown = finitePtr(bDD)
		aligned = append(aligned, alignedPoint{seriesIdx: i, bNav: bNav})
	}

	if len(aligned) < 2 {
		res.Benchmark = comp
		return
	}

	firstAligned := aligned[0]
	lastAligned := aligned[len(aligned)-1]
	benchRet := lastAligned.bNav - 1.0
	comp.Return = finitePtr(benchRet)
	comp.MaxDrawdown = finitePtr(maxDD)

	// Compare portfolio and benchmark strictly over the same aligned window
	// [firstAligned.seriesIdx .. lastAligned.seriesIdx], e.g. when a benchmark's
	// inception date is later than the portfolio's start date.
	firstPortNAV := res.Series[firstAligned.seriesIdx].NAV
	lastPortNAV := res.Series[lastAligned.seriesIdx].NAV
	var alignedPortRet *float64
	if firstPortNAV > 0 && lastPortNAV >= 0 {
		alignedPortRet = finitePtr(lastPortNAV/firstPortNAV - 1.0)
	}
	if alignedPortRet != nil {
		comp.ExcessReturn = finitePtr(*alignedPortRet - benchRet)
	}

	firstTS := res.Series[firstAligned.seriesIdx].Timestamp
	lastTS := res.Series[lastAligned.seriesIdx].Timestamp
	alignedSpanDays := lastTS.Sub(firstTS).Hours() / 24.0
	var alignedPortAnnRet *float64
	if alignedSpanDays >= MinAnnualizedSpanDays {
		if 1.0+benchRet <= 0 {
			negOne := -1.0
			comp.AnnualizedReturn = &negOne
		} else {
			comp.AnnualizedReturn = finitePtr(math.Pow(1.0+benchRet, 365.25/alignedSpanDays) - 1.0)
		}
		if alignedPortRet != nil {
			if 1.0+*alignedPortRet <= 0 {
				negOne := -1.0
				alignedPortAnnRet = &negOne
			} else {
				alignedPortAnnRet = finitePtr(math.Pow(1.0+*alignedPortRet, 365.25/alignedSpanDays) - 1.0)
			}
		}
	}

	type logPair struct {
		xp float64
		xb float64
		xa float64
		dt float64
	}
	pairs := make([]logPair, 0, len(aligned)-1)
	var sumXP, sumXB, sumXA, sumDT float64
	for k := 1; k < len(aligned); k++ {
		prev := aligned[k-1]
		curr := aligned[k]
		pPrev := res.Series[prev.seriesIdx]
		pCurr := res.Series[curr.seriesIdx]
		dtYears := pCurr.Timestamp.Sub(pPrev.Timestamp).Hours() / (24.0 * 365.25)
		if dtYears <= 0 || pPrev.NAV <= 0 || pCurr.NAV <= 0 || prev.bNav <= 0 || curr.bNav <= 0 {
			continue
		}
		xp := math.Log(pCurr.NAV / pPrev.NAV)
		xb := math.Log(curr.bNav / prev.bNav)
		xa := xp - xb
		pairs = append(pairs, logPair{xp: xp, xb: xb, xa: xa, dt: dtYears})
		sumXP += xp
		sumXB += xb
		sumXA += xa
		sumDT += dtYears
	}

	if len(pairs) >= 2 && alignedSpanDays >= MinAnnualizedSpanDays && sumDT > 0 {
		muP := sumXP / sumDT
		muB := sumXB / sumDT
		muA := sumXA / sumDT
		var covSum, varBSum, varASum float64
		for _, pair := range pairs {
			dp := pair.xp - muP*pair.dt
			db := pair.xb - muB*pair.dt
			da := pair.xa - muA*pair.dt
			covSum += (dp * db) / pair.dt
			varBSum += (db * db) / pair.dt
			varASum += (da * da) / pair.dt
		}
		denom := float64(len(pairs) - 1)
		covPB := covSum / denom
		varB := varBSum / denom
		varA := varASum / denom

		if varB > 1e-12 {
			volB := math.Sqrt(varB)
			comp.Volatility = finitePtr(volB)
			beta := covPB / varB
			comp.Beta = finitePtr(beta)
			if alignedPortAnnRet != nil && comp.AnnualizedReturn != nil {
				alpha := *alignedPortAnnRet - (res.RiskFreeRate + beta*(*comp.AnnualizedReturn-res.RiskFreeRate))
				comp.Alpha = finitePtr(alpha)
			}
		}

		if varA > 1e-12 && alignedPortAnnRet != nil && comp.AnnualizedReturn != nil {
			te := math.Sqrt(varA)
			if te > 1e-9 {
				comp.InformationRatio = finitePtr((*alignedPortAnnRet - *comp.AnnualizedReturn) / te)
			}
		}
	}

	res.Benchmark = comp
}
