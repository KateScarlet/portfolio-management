package analytics

import (
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// PortfolioSeries pairs one portfolio's valuation snapshots with all of its
// transfer_in / transfer_out cash flows (both external and internal) so LOCF
// aggregation can reflect intervening capital movements when snapshot dates
// across portfolios are misaligned.
type PortfolioSeries struct {
	Points    []ValuationPoint
	CashFlows []CashFlow
}

// AggregatePortfolioPoints merges valuation series from multiple portfolios across the union
// of their UTC snapshot dates using Last Observation Carried Forward (LOCF).
// Portfolios that have not yet started as of a given date contribute zero until their first point.
func AggregatePortfolioPoints(seriesByPortfolio [][]ValuationPoint) []ValuationPoint {
	portfolios := make([]PortfolioSeries, len(seriesByPortfolio))
	for i, pts := range seriesByPortfolio {
		portfolios[i] = PortfolioSeries{Points: pts}
	}
	return AggregatePortfolioPointsWithCashFlows(portfolios)
}

// AggregatePortfolioPointsWithCashFlows merges valuation series across portfolios using
// cash-flow-adjusted LOCF: when portfolio B has no snapshot on a date d where portfolio A
// was snapped (at timestamp maxTS), any cash flow on portfolio B strictly after B's latest
// snapshot (or at/before maxTS if B has not been snapped yet) is added to B's carried-forward
// Total and Principal so aggregate principalDelta stays synchronized with explicit cash flows.
func AggregatePortfolioPointsWithCashFlows(portfolios []PortfolioSeries) []ValuationPoint {
	type dailyPoint struct {
		date  string
		point ValuationPoint
	}
	type cleanedPortfolio struct {
		points    []dailyPoint
		cashFlows []CashFlow
	}

	cleaned := make([]cleanedPortfolio, 0, len(portfolios))
	dateSet := make(map[string]struct{})

	for _, raw := range portfolios {
		valid := make([]ValuationPoint, 0, len(raw.Points))
		for _, p := range raw.Points {
			if p.Total.IsNegative() {
				continue
			}
			p.Timestamp = p.Timestamp.UTC()
			valid = append(valid, p)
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

		cfs := make([]CashFlow, 0, len(raw.CashFlows))
		for _, cf := range raw.CashFlows {
			if cf.Amount.IsZero() {
				continue
			}
			cf.Timestamp = cf.Timestamp.UTC()
			cfs = append(cfs, cf)
		}
		slices.SortFunc(cfs, func(a, b CashFlow) int {
			return a.Timestamp.Compare(b.Timestamp)
		})

		if len(dedup) == 0 && len(cfs) == 0 {
			continue
		}
		cleaned = append(cleaned, cleanedPortfolio{points: dedup, cashFlows: cfs})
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
		var maxTS time.Time
		for pIdx, p := range cleaned {
			for cursors[pIdx]+1 < len(p.points) && p.points[cursors[pIdx]+1].date <= d {
				cursors[pIdx]++
				if p.points[cursors[pIdx]].date == d && p.points[cursors[pIdx]].point.Timestamp.After(maxTS) {
					maxTS = p.points[cursors[pIdx]].point.Timestamp
				}
			}
		}
		if maxTS.IsZero() {
			parsed, _ := time.Parse("2006-01-02", d)
			maxTS = parsed.UTC()
		}

		total := decimal.Zero
		principal := decimal.Zero
		assets := make(map[string]decimal.Decimal)

		for pIdx, p := range cleaned {
			baseTotal := decimal.Zero
			basePrincipal := decimal.Zero
			var baseTS time.Time
			hasSnap := cursors[pIdx] >= 0
			if hasSnap {
				pt := p.points[cursors[pIdx]].point
				baseTotal = pt.Total
				basePrincipal = pt.Principal
				baseTS = pt.Timestamp
				for k, v := range pt.Assets {
					assets[k] = assets[k].Add(v)
				}
			}

			cfDelta := decimal.Zero
			for _, cf := range p.cashFlows {
				if cf.Timestamp.After(maxTS) {
					break
				}
				if hasSnap && !cf.Timestamp.After(baseTS) {
					continue
				}
				cfDelta = cfDelta.Add(cf.Amount)
			}

			if !hasSnap && cfDelta.IsZero() {
				continue
			}

			adjTotal := baseTotal.Add(cfDelta)
			if adjTotal.IsNegative() {
				adjTotal = decimal.Zero
			}
			total = total.Add(adjTotal)
			principal = principal.Add(basePrincipal.Add(cfDelta))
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
