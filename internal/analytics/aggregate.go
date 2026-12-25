package analytics

import (
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// AggregatePortfolioPoints merges valuation series from multiple portfolios across the union
// of their UTC snapshot dates using Last Observation Carried Forward (LOCF).
// Portfolios that have not yet started as of a given date contribute zero until their first point.
func AggregatePortfolioPoints(seriesByPortfolio [][]ValuationPoint) []ValuationPoint {
	type dailyPoint struct {
		date  string
		point ValuationPoint
	}

	cleaned := make([][]dailyPoint, 0, len(seriesByPortfolio))
	dateSet := make(map[string]struct{})

	for _, raw := range seriesByPortfolio {
		valid := make([]ValuationPoint, 0, len(raw))
		for _, p := range raw {
			if p.Total.IsNegative() {
				continue
			}
			p.Timestamp = p.Timestamp.UTC()
			valid = append(valid, p)
		}
		if len(valid) == 0 {
			continue
		}
		slices.SortFunc(valid, func(a, b ValuationPoint) int {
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

		dedup := make([]dailyPoint, 0, len(valid))
		for _, p := range valid {
			day := p.Timestamp.Format("2006-01-02")
			if len(dedup) > 0 && dedup[len(dedup)-1].date == day {
				dedup[len(dedup)-1] = dailyPoint{date: day, point: p}
			} else {
				dedup = append(dedup, dailyPoint{date: day, point: p})
				dateSet[day] = struct{}{}
			}
		}
		cleaned = append(cleaned, dedup)
	}

	if len(dateSet) == 0 {
		return []ValuationPoint{}
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	slices.SortFunc(dates, strings.Compare)

	cursors := make([]int, len(cleaned))
	for i := range cursors {
		cursors[i] = -1
	}

	result := make([]ValuationPoint, 0, len(dates))
	for _, d := range dates {
		total := decimal.Zero
		principal := decimal.Zero
		assets := make(map[string]decimal.Decimal)
		var maxTS time.Time

		for pIdx, series := range cleaned {
			for cursors[pIdx]+1 < len(series) && series[cursors[pIdx]+1].date <= d {
				cursors[pIdx]++
				if series[cursors[pIdx]].date == d && series[cursors[pIdx]].point.Timestamp.After(maxTS) {
					maxTS = series[cursors[pIdx]].point.Timestamp
				}
			}
			if cursors[pIdx] < 0 {
				continue
			}
			pt := series[cursors[pIdx]].point
			total = total.Add(pt.Total)
			principal = principal.Add(pt.Principal)
			for k, v := range pt.Assets {
				assets[k] = assets[k].Add(v)
			}
		}

		if maxTS.IsZero() {
			parsed, _ := time.Parse("2006-01-02", d)
			maxTS = parsed.UTC()
		}

		result = append(result, ValuationPoint{
			Timestamp: maxTS,
			Total:     total,
			Principal: principal,
			Assets:    assets,
			IsLive:    false,
		})
	}

	return result
}
