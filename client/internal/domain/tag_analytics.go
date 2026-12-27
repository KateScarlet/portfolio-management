package domain

import (
	"math"
	"sort"

	"portfolio-management/client/internal/api"

	"github.com/shopspring/decimal"
)

type TagBreakdownItem struct {
	Tag          api.Tag
	Value        decimal.Decimal
	ActualPct    float64
	TargetPct    float64
	DriftPct     float64
	HoldingCount int
	OverDrift    bool
}

type TagBreakdown struct {
	Items         []TagBreakdownItem
	UntaggedValue decimal.Decimal
	UntaggedPct   float64
	UntaggedCount int
	TotalValue    decimal.Decimal
}

// ComputeTagBreakdown mirrors web/src/lib/tagAnalytics.ts for portfolio holdings.
func ComputeTagBreakdown(
	holdings []api.MergedHolding,
	tags []api.Tag,
	targets []api.PortfolioTagTarget,
	displayCurrency string,
	exchangeRates map[string]string,
	driftThreshold float64,
) TagBreakdown {
	targetMap := make(map[string]float64, len(targets))
	for _, t := range targets {
		targetMap[t.TagID] = t.TargetPct
	}

	valByTag := make(map[string]decimal.Decimal, len(tags))
	cntByTag := make(map[string]int, len(tags))
	untaggedVal := decimal.Zero
	untaggedCnt := 0
	totalVal := decimal.Zero

	for _, h := range holdings {
		if h.Hidden {
			continue
		}
		rate := decimal.NewFromInt(1)
		if h.Currency != "" && h.Currency != displayCurrency {
			raw, ok := exchangeRates[h.Currency]
			if !ok {
				continue
			}
			rate = ParseDecimal(raw)
			if !rate.IsPositive() {
				continue
			}
		}
		v := SafeNonNegativeDecimal(h.Value).Mul(rate)
		totalVal = totalVal.Add(v)

		if len(h.Tags) == 0 {
			untaggedVal = untaggedVal.Add(v)
			untaggedCnt++
			continue
		}
		seen := make(map[string]bool, len(h.Tags))
		for _, tg := range h.Tags {
			if seen[tg.ID] {
				continue
			}
			seen[tg.ID] = true
			valByTag[tg.ID] = valByTag[tg.ID].Add(v)
			cntByTag[tg.ID]++
		}
	}

	items := make([]TagBreakdownItem, 0, len(tags))
	for _, tg := range tags {
		v := valByTag[tg.ID]
		tp := targetMap[tg.ID]
		if v.IsZero() && tp == 0 {
			continue
		}
		actualPct := 0.0
		if totalVal.IsPositive() {
			actualPct = v.Div(totalVal).InexactFloat64() * 100
		}
		drift := actualPct - tp
		items = append(items, TagBreakdownItem{
			Tag:          tg,
			Value:        v,
			ActualPct:    actualPct,
			TargetPct:    tp,
			DriftPct:     drift,
			HoldingCount: cntByTag[tg.ID],
			OverDrift:    tp > 0 && math.Abs(drift) >= driftThreshold,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Value.GreaterThan(items[j].Value)
	})

	untaggedPct := 0.0
	if totalVal.IsPositive() {
		untaggedPct = untaggedVal.Div(totalVal).InexactFloat64() * 100
	}

	return TagBreakdown{
		Items:         items,
		UntaggedValue: untaggedVal,
		UntaggedPct:   untaggedPct,
		UntaggedCount: untaggedCnt,
		TotalValue:    totalVal,
	}
}
