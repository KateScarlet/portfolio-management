package domain

import (
	"math"

	"portfolio-management/client/internal/api"

	"github.com/shopspring/decimal"
)

type RebalanceMode string

const (
	RebalanceStandard RebalanceMode = "standard"
	RebalanceBuyOnly  RebalanceMode = "buy-only"
	RebalanceSellOnly RebalanceMode = "sell-only"
)

type RebalanceAction string

const (
	ActionBuy  RebalanceAction = "buy"
	ActionSell RebalanceAction = "sell"
	ActionKeep RebalanceAction = "keep"
)

type HoldingTradeSuggestion struct {
	HoldingID       string
	Symbol          string
	Name            string
	Currency        string
	Action          RebalanceAction
	AmountDisplay   decimal.Decimal
	AmountNative    decimal.Decimal
	EstimatedShares decimal.Decimal
	RateMissing     bool
}

type RebalanceItem struct {
	ID                 api.AssetID
	Info               api.AssetInfo
	TargetPct          float64
	CurrentPct         float64 // 0..100
	CurrentValue       decimal.Decimal
	TargetValue        decimal.Decimal
	Difference         decimal.Decimal
	DriftPct           float64 // percentage points
	IsBalanced         bool
	Action             RebalanceAction
	SuggestedDelta     decimal.Decimal
	ProjectedValue     decimal.Decimal
	ProjectedPct       float64 // 0..100
	ProjectedDriftPct  float64
	HoldingSuggestions []HoldingTradeSuggestion
}

type RebalancePlan struct {
	Mode                    RebalanceMode
	InvestedTotal           decimal.Decimal
	UnallocatedCash         decimal.Decimal
	CashInput               decimal.Decimal
	ProjectedTotal          decimal.Decimal
	Items                   []RebalanceItem
	AllBalanced             bool
	MaxDriftPct             float64
	ProjectedMaxDriftPct    float64
	TotalBuy                decimal.Decimal
	TotalSell               decimal.Decimal
	TotalTurnover           decimal.Decimal
	FullRebalanceCashNeeded decimal.Decimal
	HasTargetMismatch       bool
}

type ComputeRebalanceInput struct {
	Assets              map[api.AssetID]decimal.Decimal
	Total               decimal.Decimal
	AvailableFundsTotal decimal.Decimal
	DriftThreshold      float64
	TargetPcts          map[api.AssetID]float64
	Mode                RebalanceMode
	CashAmount          string
	Holdings            []api.MergedHolding
	DisplayCurrency     string
	ExchangeRates       map[string]string
}

var dustThreshold = decimal.RequireFromString("0.01")
var hundred = decimal.NewFromInt(100)

// ComputeRebalancePlan mirrors web/src/components/rebalance/engine.ts using exact shopspring/decimal math.
func ComputeRebalancePlan(in ComputeRebalanceInput) RebalancePlan {
	values := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))
	investedTotal := decimal.Zero
	for _, id := range api.AssetOrder {
		v := in.Assets[id]
		if v.IsNegative() {
			v = decimal.Zero
		}
		values[id] = v
		investedTotal = investedTotal.Add(v)
	}

	totalD := in.Total
	if totalD.IsNegative() {
		totalD = decimal.Zero
	}
	unallocatedCash := in.AvailableFundsTotal
	if unallocatedCash.IsNegative() {
		unallocatedCash = decimal.Zero
	}

	targetSum := 0.0
	for _, id := range api.AssetOrder {
		if pct := in.TargetPcts[id]; pct > 0 {
			targetSum += pct
		}
	}
	hasTargetMismatch := math.Abs(targetSum-100) > 0.01

	weights := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))
	if targetSum > 0 {
		sumD := decimal.NewFromFloat(targetSum)
		for _, id := range api.AssetOrder {
			p := in.TargetPcts[id]
			if p < 0 {
				p = 0
			}
			weights[id] = decimal.NewFromFloat(p).Div(sumD)
		}
	}

	maxImpliedTotal := decimal.Zero
	if targetSum > 0 {
		for _, id := range api.AssetOrder {
			if weights[id].IsPositive() {
				implied := values[id].Div(weights[id])
				if implied.GreaterThan(maxImpliedTotal) {
					maxImpliedTotal = implied
				}
			}
		}
	}
	fullCashNeeded := decimal.Max(decimal.Zero, maxImpliedTotal.Sub(investedTotal))

	parsedCash := SafeNonNegativeDecimal(in.CashAmount)
	deltas := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))
	targetValues := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))
	actions := make(map[api.AssetID]RebalanceAction, len(api.AssetOrder))
	balancedFlags := make(map[api.AssetID]bool, len(api.AssetOrder))

	var cashInputUsed decimal.Decimal
	projectedTotal := totalD

	switch in.Mode {
	case RebalanceBuyOnly:
		budget := parsedCash
		cashInputUsed = budget
		projectedTotal = investedTotal.Add(budget)
		buys := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))

		if budget.IsPositive() && targetSum > 0 {
			var active []api.AssetID
			for _, id := range api.AssetOrder {
				if weights[id].IsPositive() {
					active = append(active, id)
				}
			}
			for len(active) > 0 {
				va := decimal.Zero
				wa := decimal.Zero
				for _, id := range active {
					va = va.Add(values[id])
					wa = wa.Add(weights[id])
				}
				if wa.IsZero() {
					break
				}
				targetPool := va.Add(budget)
				var nextActive []api.AssetID
				for _, id := range active {
					if values[id].LessThan(targetPool.Mul(weights[id]).Div(wa)) {
						nextActive = append(nextActive, id)
					}
				}
				if len(nextActive) == len(active) {
					for _, id := range active {
						target := targetPool.Mul(weights[id]).Div(wa)
						buys[id] = decimal.Max(decimal.Zero, target.Sub(values[id]))
					}
					break
				}
				active = nextActive
			}
		}

		for _, id := range api.AssetOrder {
			tp := in.TargetPcts[id]
			curPct := 0.0
			if investedTotal.IsPositive() {
				curPct = values[id].Div(investedTotal).InexactFloat64() * 100
			}
			drift := curPct - tp
			rawBuy := decimal.Zero
			act := ActionKeep
			if buys[id].GreaterThanOrEqual(dustThreshold) {
				rawBuy = buys[id]
				act = ActionBuy
			}
			targetValues[id] = projectedTotal.Mul(decimal.NewFromFloat(tp)).Div(hundred)
			deltas[id] = rawBuy
			actions[id] = act
			balancedFlags[id] = act == ActionKeep && math.Abs(drift) < in.DriftThreshold
		}

	case RebalanceSellOnly:
		withdraw := decimal.Min(parsedCash, investedTotal)
		cashInputUsed = withdraw
		projectedTotal = decimal.Max(decimal.Zero, investedTotal.Sub(withdraw))
		sells := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))

		if withdraw.IsPositive() {
			rem := withdraw
			var zeroTarget []api.AssetID
			zeroTotal := decimal.Zero
			for _, id := range api.AssetOrder {
				if weights[id].IsZero() && values[id].IsPositive() {
					zeroTarget = append(zeroTarget, id)
					zeroTotal = zeroTotal.Add(values[id])
				}
			}
			if zeroTotal.IsPositive() {
				if zeroTotal.LessThanOrEqual(rem) {
					for _, id := range zeroTarget {
						sells[id] = values[id]
					}
					rem = rem.Sub(zeroTotal)
				} else {
					for _, id := range zeroTarget {
						sells[id] = rem.Mul(values[id]).Div(zeroTotal)
					}
					rem = decimal.Zero
				}
			}
			if rem.IsPositive() {
				var active []api.AssetID
				for _, id := range api.AssetOrder {
					if weights[id].IsPositive() && values[id].IsPositive() {
						active = append(active, id)
					}
				}
				for len(active) > 0 {
					va := decimal.Zero
					wa := decimal.Zero
					for _, id := range active {
						va = va.Add(values[id])
						wa = wa.Add(weights[id])
					}
					if wa.IsZero() {
						break
					}
					targetPool := va.Sub(rem)
					if !targetPool.IsPositive() {
						for _, id := range active {
							sells[id] = values[id]
						}
						break
					}
					var nextActive []api.AssetID
					for _, id := range active {
						if values[id].GreaterThan(targetPool.Mul(weights[id]).Div(wa)) {
							nextActive = append(nextActive, id)
						}
					}
					if len(nextActive) == len(active) {
						for _, id := range active {
							target := targetPool.Mul(weights[id]).Div(wa)
							sells[id] = decimal.Max(decimal.Zero, values[id].Sub(target))
						}
						break
					}
					active = nextActive
				}
			}
		}

		for _, id := range api.AssetOrder {
			tp := in.TargetPcts[id]
			curPct := 0.0
			if investedTotal.IsPositive() {
				curPct = values[id].Div(investedTotal).InexactFloat64() * 100
			}
			drift := curPct - tp
			rawSell := decimal.Zero
			act := ActionKeep
			if sells[id].GreaterThanOrEqual(dustThreshold) {
				rawSell = sells[id]
				act = ActionSell
			}
			targetValues[id] = projectedTotal.Mul(decimal.NewFromFloat(tp)).Div(hundred)
			deltas[id] = rawSell.Neg()
			actions[id] = act
			balancedFlags[id] = act == ActionKeep && math.Abs(drift) < in.DriftThreshold
		}

	default: // standard
		cashInputUsed = parsedCash
		projectedTotal = decimal.Max(decimal.Zero, totalD.Add(cashInputUsed))
		for _, id := range api.AssetOrder {
			tp := in.TargetPcts[id]
			curVal := values[id]
			curPct := 0.0
			if totalD.IsPositive() {
				curPct = curVal.Div(totalD).InexactFloat64() * 100
			}
			targetVal := projectedTotal.Mul(decimal.NewFromFloat(tp)).Div(hundred)
			diff := targetVal.Sub(curVal)
			drift := curPct - tp
			isBalanced := false
			if cashInputUsed.IsZero() {
				isBalanced = math.Abs(drift) < in.DriftThreshold
			} else {
				isBalanced = diff.Abs().LessThan(dustThreshold)
			}
			act := ActionKeep
			if !isBalanced {
				if diff.IsPositive() {
					act = ActionBuy
				} else if diff.IsNegative() {
					act = ActionSell
				}
			}
			targetValues[id] = targetVal
			balancedFlags[id] = isBalanced
			actions[id] = act
			if act != ActionKeep {
				deltas[id] = diff
			}
		}
	}

	totalBuy := decimal.Zero
	totalSell := decimal.Zero
	maxDrift := 0.0
	projectedMaxDrift := 0.0
	allBalanced := true
	currentDenom := totalD
	if in.Mode != RebalanceStandard {
		currentDenom = investedTotal
	}

	items := make([]RebalanceItem, 0, len(api.AssetOrder))
	for _, id := range api.AssetOrder {
		tp := in.TargetPcts[id]
		curVal := values[id]
		// Skip unused optional categories (target == 0 and value == 0)
		if tp == 0 && curVal.IsZero() && deltas[id].IsZero() {
			continue
		}
		curPct := 0.0
		if currentDenom.IsPositive() {
			curPct = curVal.Div(currentDenom).InexactFloat64() * 100
		}
		drift := curPct - tp
		delta := deltas[id]
		projVal := decimal.Max(decimal.Zero, curVal.Add(delta))
		projPct := 0.0
		if projectedTotal.IsPositive() {
			projPct = projVal.Div(projectedTotal).InexactFloat64() * 100
		}
		projDrift := projPct - tp

		if delta.IsPositive() {
			totalBuy = totalBuy.Add(delta)
		} else if delta.IsNegative() {
			totalSell = totalSell.Add(delta.Abs())
		}
		if math.Abs(drift) > maxDrift {
			maxDrift = math.Abs(drift)
		}
		if math.Abs(projDrift) > projectedMaxDrift {
			projectedMaxDrift = math.Abs(projDrift)
		}
		if !balancedFlags[id] {
			allBalanced = false
		}

		items = append(items, RebalanceItem{
			ID:                 id,
			Info:               api.AssetDefinitions[id],
			TargetPct:          tp,
			CurrentPct:         curPct,
			CurrentValue:       curVal,
			TargetValue:        targetValues[id],
			Difference:         targetValues[id].Sub(curVal),
			DriftPct:           drift,
			IsBalanced:         balancedFlags[id],
			Action:             actions[id],
			SuggestedDelta:     delta,
			ProjectedValue:     projVal,
			ProjectedPct:       projPct,
			ProjectedDriftPct:  projDrift,
			HoldingSuggestions: computeHoldingSuggestions(id, actions[id], delta.Abs(), in.Holdings, in.DisplayCurrency, in.ExchangeRates),
		})
	}

	return RebalancePlan{
		Mode:                    in.Mode,
		InvestedTotal:           investedTotal,
		UnallocatedCash:         unallocatedCash,
		CashInput:               cashInputUsed,
		ProjectedTotal:          projectedTotal,
		Items:                   items,
		AllBalanced:             allBalanced,
		MaxDriftPct:             maxDrift,
		ProjectedMaxDriftPct:    projectedMaxDrift,
		TotalBuy:                totalBuy,
		TotalSell:               totalSell,
		TotalTurnover:           totalBuy.Add(totalSell),
		FullRebalanceCashNeeded: fullCashNeeded,
		HasTargetMismatch:       hasTargetMismatch,
	}
}

func computeHoldingSuggestions(
	assetID api.AssetID,
	action RebalanceAction,
	absDelta decimal.Decimal,
	holdings []api.MergedHolding,
	displayCurrency string,
	exchangeRates map[string]string,
) []HoldingTradeSuggestion {
	if len(holdings) == 0 || action == ActionKeep || absDelta.LessThan(dustThreshold) {
		return nil
	}
	type entry struct {
		h           api.MergedHolding
		currency    string
		rate        decimal.Decimal
		rateMissing bool
		valDisplay  decimal.Decimal
		shares      decimal.Decimal
		unitPrice   decimal.Decimal
	}
	var pool []entry
	totalWeight := decimal.Zero
	for _, h := range holdings {
		if h.Hidden || h.AssetID != assetID {
			continue
		}
		cur := h.Currency
		if cur == "" {
			cur = "CNY"
		}
		rate := decimal.NewFromInt(1)
		missing := false
		if displayCurrency != "" && cur != displayCurrency {
			if raw, ok := exchangeRates[cur]; ok && raw != "" {
				r := ParseDecimal(raw)
				if r.IsPositive() {
					rate = r
				} else {
					missing = true
				}
			} else {
				missing = true
			}
		}
		valNative := SafeNonNegativeDecimal(h.Value)
		valDisp := decimal.Zero
		if !missing {
			valDisp = valNative.Mul(rate)
		}
		if action == ActionSell && (!valDisp.IsPositive() || missing) {
			continue
		}
		sh := SafeNonNegativeDecimal(h.Shares)
		pr := SafeNonNegativeDecimal(h.Price)
		if !pr.IsPositive() && sh.IsPositive() && valNative.IsPositive() {
			pr = valNative.Div(sh)
		}
		pool = append(pool, entry{h: h, currency: cur, rate: rate, rateMissing: missing, valDisplay: valDisp, shares: sh, unitPrice: pr})
		totalWeight = totalWeight.Add(valDisp)
	}
	if len(pool) == 0 {
		return nil
	}
	out := make([]HoldingTradeSuggestion, 0, len(pool))
	for _, e := range pool {
		var amtDisp decimal.Decimal
		if totalWeight.IsZero() {
			amtDisp = absDelta.Div(decimal.NewFromInt(int64(len(pool))))
		} else {
			amtDisp = absDelta.Mul(e.valDisplay).Div(totalWeight)
		}
		if action == ActionSell && amtDisp.GreaterThan(e.valDisplay) {
			amtDisp = e.valDisplay
		}
		if len(pool) > 1 && amtDisp.LessThan(dustThreshold) {
			continue
		}
		var amtNative, estShares decimal.Decimal
		if !e.rateMissing && e.rate.IsPositive() {
			amtNative = amtDisp.Div(e.rate)
			if e.unitPrice.IsPositive() {
				estShares = amtNative.Div(e.unitPrice)
				if action == ActionSell && e.shares.IsPositive() && estShares.GreaterThan(e.shares) {
					estShares = e.shares
				}
			}
		}
		name := e.h.Name
		if name == "" {
			name = e.h.Symbol
		}
		if name == "" {
			name = "手工资产"
		}
		out = append(out, HoldingTradeSuggestion{
			HoldingID:       e.h.ID,
			Symbol:          e.h.Symbol,
			Name:            name,
			Currency:        e.currency,
			Action:          action,
			AmountDisplay:   amtDisp,
			AmountNative:    amtNative,
			EstimatedShares: estShares,
			RateMissing:     e.rateMissing,
		})
	}
	return out
}
