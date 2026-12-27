package domain

import (
	"testing"

	"portfolio-management/client/internal/api"

	"github.com/shopspring/decimal"
)

func TestCardLayoutClassic57SplitAndNormalize(t *testing.T) {
	def := DefaultCardLayout()
	if got := CardColSpan(def, 0); got != 5 {
		t.Fatalf("expected dashboard span 5, got %d", got)
	}
	if got := CardColSpan(def, 1); got != 7 {
		t.Fatalf("expected rebalance span 7, got %d", got)
	}
	if got := CardColSpan(def, 2); got != 12 {
		t.Fatalf("expected performance span 12, got %d", got)
	}

	toggled := ToggleCardWidth(def, CardDashboard)
	if toggled[0].Width != CardWidthFull {
		t.Fatalf("expected dashboard full width, got %s", toggled[0].Width)
	}
	if got := CardColSpan(toggled, 1); got != 6 {
		t.Fatalf("expected rebalance span 6 when dashboard is full, got %d", got)
	}

	moved := MoveCardByOffset(def, CardRebalance, -1)
	if moved[0].ID != CardRebalance || moved[1].ID != CardDashboard {
		t.Fatalf("unexpected move result: %+v", moved)
	}

	normalized := NormalizeCardLayout([]api.CardLayoutItem{
		{ID: CardHoldings, Width: CardWidthCompact},
		{ID: "unknown", Width: CardWidthFull},
		{ID: CardHoldings, Width: CardWidthFull},
	})
	if len(normalized) != 5 || normalized[0].ID != CardHoldings {
		t.Fatalf("unexpected normalized layout: %+v", normalized)
	}
}

func TestRebalanceStandardAndBuyOnly(t *testing.T) {
	targets := map[api.AssetID]float64{
		api.AssetStocks:      25,
		api.AssetBonds:       25,
		api.AssetCash:        25,
		api.AssetCommodities: 25,
	}
	assets := map[api.AssetID]decimal.Decimal{
		api.AssetStocks:      decimal.NewFromInt(40000),
		api.AssetBonds:       decimal.NewFromInt(20000),
		api.AssetCash:        decimal.NewFromInt(20000),
		api.AssetCommodities: decimal.NewFromInt(20000),
	}

	std := ComputeRebalancePlan(ComputeRebalanceInput{
		Assets:         assets,
		Total:          decimal.NewFromInt(100000),
		DriftThreshold: 5,
		TargetPcts:     targets,
		Mode:           RebalanceStandard,
	})
	if std.AllBalanced {
		t.Fatal("expected imbalanced portfolio in standard mode")
	}
	if !std.TotalSell.Equal(decimal.NewFromInt(15000)) {
		t.Fatalf("expected sell 15000, got %s", std.TotalSell)
	}
	if !std.FullRebalanceCashNeeded.Equal(decimal.NewFromInt(60000)) {
		t.Fatalf("expected full rebalance cash needed 60000, got %s", std.FullRebalanceCashNeeded)
	}

	buyOnly := ComputeRebalancePlan(ComputeRebalanceInput{
		Assets:         assets,
		Total:          decimal.NewFromInt(100000),
		DriftThreshold: 5,
		TargetPcts:     targets,
		Mode:           RebalanceBuyOnly,
		CashAmount:     "30000",
	})
	if !buyOnly.TotalSell.IsZero() {
		t.Fatalf("expected 0 sell in buy-only mode, got %s", buyOnly.TotalSell)
	}
	if !buyOnly.TotalBuy.Equal(decimal.NewFromInt(30000)) {
		t.Fatalf("expected 30000 buy in buy-only mode, got %s", buyOnly.TotalBuy)
	}
}

func TestFormatCurrency(t *testing.T) {
	if got := FormatCurrency("123456.789", "CNY"); got != "¥123,456.79" {
		t.Fatalf("unexpected CNY format: %s", got)
	}
	if got := FormatCurrency("-42.5", "USD"); got != "-$42.50" {
		t.Fatalf("unexpected USD format: %s", got)
	}
}

func TestTagBreakdownAnalytics(t *testing.T) {
	tags := []api.Tag{{ID: "t1", Name: "核心宽基", Color: "#4F46E5"}}
	targets := []api.PortfolioTagTarget{{TagID: "t1", TargetPct: 50}}
	holdings := []api.MergedHolding{
		{Holding: api.Holding{ID: "h1", Value: "70000", Currency: "CNY", Tags: tags}},
		{Holding: api.Holding{ID: "h2", Value: "30000", Currency: "CNY"}},
	}
	bd := ComputeTagBreakdown(holdings, tags, targets, "CNY", map[string]string{"CNY": "1"}, 5)
	if len(bd.Items) != 1 || !bd.Items[0].OverDrift || bd.UntaggedCount != 1 {
		t.Fatalf("unexpected tag breakdown: %+v", bd)
	}
}

func TestRebalanceHoldingSuggestions(t *testing.T) {
	holdings := []api.MergedHolding{
		{Holding: api.Holding{ID: "h1", AssetID: api.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY", Shares: "10000", Price: "4", Value: "40000"}},
	}
	plan := ComputeRebalancePlan(ComputeRebalanceInput{
		Assets:          map[api.AssetID]decimal.Decimal{api.AssetStocks: decimal.NewFromInt(40000), api.AssetBonds: decimal.NewFromInt(20000)},
		Total:           decimal.NewFromInt(60000),
		DriftThreshold:  5,
		TargetPcts:      map[api.AssetID]float64{api.AssetStocks: 50, api.AssetBonds: 50},
		Mode:            RebalanceStandard,
		Holdings:        holdings,
		DisplayCurrency: "CNY",
	})
	if len(plan.Items) == 0 || len(plan.Items[0].HoldingSuggestions) != 1 {
		t.Fatalf("expected 1 holding suggestion for stocks, got %+v", plan.Items)
	}
	if !plan.Items[0].HoldingSuggestions[0].AmountDisplay.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("expected sell 10000, got %s", plan.Items[0].HoldingSuggestions[0].AmountDisplay)
	}
}

func TestReorderCardLayout(t *testing.T) {
	layout := DefaultCardLayout()
	next := ReorderCardLayout(layout, CardHistory, CardDashboard)
	if next[0].ID != CardHistory || next[1].ID != CardDashboard {
		t.Fatalf("expected history moved before dashboard, got %+v", next)
	}
	if len(next) != len(layout) {
		t.Fatalf("expected length preserved (%d), got %d", len(layout), len(next))
	}
}

