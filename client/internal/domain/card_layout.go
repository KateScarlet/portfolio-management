package domain

import "portfolio-management/client/internal/api"

const (
	CardDashboard   = "dashboard"
	CardRebalance   = "rebalance"
	CardPerformance = "performance"
	CardHoldings    = "holdings"
	CardHistory     = "history"

	CardWidthCompact = "compact"
	CardWidthFull    = "full"
)

type CardMeta struct {
	Label        string
	DefaultWidth string
}

var PortfolioCardMeta = map[string]CardMeta{
	CardDashboard:   {Label: "资产概览", DefaultWidth: CardWidthCompact},
	CardRebalance:   {Label: "再平衡配置", DefaultWidth: CardWidthCompact},
	CardPerformance: {Label: "收益走势", DefaultWidth: CardWidthFull},
	CardHoldings:    {Label: "资产明细", DefaultWidth: CardWidthFull},
	CardHistory:     {Label: "历史快照", DefaultWidth: CardWidthFull},
}

func DefaultCardLayout() []api.CardLayoutItem {
	return []api.CardLayoutItem{
		{ID: CardDashboard, Width: CardWidthCompact},
		{ID: CardRebalance, Width: CardWidthCompact},
		{ID: CardPerformance, Width: CardWidthFull},
		{ID: CardHoldings, Width: CardWidthFull},
		{ID: CardHistory, Width: CardWidthFull},
	}
}

// NormalizeCardLayout mirrors web/src/lib/cardLayout.ts normalizeCardLayout.
func NormalizeCardLayout(raw []api.CardLayoutItem) []api.CardLayoutItem {
	if len(raw) == 0 {
		return DefaultCardLayout()
	}
	seen := make(map[string]bool, len(PortfolioCardMeta))
	out := make([]api.CardLayoutItem, 0, len(PortfolioCardMeta))
	for _, entry := range raw {
		meta, ok := PortfolioCardMeta[entry.ID]
		if !ok || seen[entry.ID] {
			continue
		}
		seen[entry.ID] = true
		w := entry.Width
		if w != CardWidthCompact && w != CardWidthFull {
			w = meta.DefaultWidth
		}
		out = append(out, api.CardLayoutItem{ID: entry.ID, Width: w})
	}
	for _, def := range DefaultCardLayout() {
		if !seen[def.ID] {
			out = append(out, def)
		}
	}
	return out
}

func MoveCardByOffset(layout []api.CardLayoutItem, id string, delta int) []api.CardLayoutItem {
	idx := -1
	for i, item := range layout {
		if item.ID == id {
			idx = i
			break
		}
	}
	target := idx + delta
	if idx < 0 || target < 0 || target >= len(layout) {
		return layout
	}
	next := make([]api.CardLayoutItem, len(layout))
	copy(next, layout)
	moved := next[idx]
	next = append(next[:idx], next[idx+1:]...)
	next = append(next[:target], append([]api.CardLayoutItem{moved}, next[target:]...)...)
	return next
}

func ReorderCardLayout(layout []api.CardLayoutItem, fromID, toID string) []api.CardLayoutItem {
	if fromID == "" || toID == "" || fromID == toID {
		return layout
	}
	fromIdx, toIdx := -1, -1
	for i, item := range layout {
		if item.ID == fromID {
			fromIdx = i
		}
		if item.ID == toID {
			toIdx = i
		}
	}
	if fromIdx < 0 || toIdx < 0 {
		return layout
	}
	next := make([]api.CardLayoutItem, len(layout))
	copy(next, layout)
	moved := next[fromIdx]
	next = append(next[:fromIdx], next[fromIdx+1:]...)
	next = append(next[:toIdx], append([]api.CardLayoutItem{moved}, next[toIdx:]...)...)
	return next
}

func ToggleCardWidth(layout []api.CardLayoutItem, id string) []api.CardLayoutItem {
	next := make([]api.CardLayoutItem, len(layout))
	for i, item := range layout {
		if item.ID == id {
			if item.Width == CardWidthFull {
				item.Width = CardWidthCompact
			} else {
				item.Width = CardWidthFull
			}
		}
		next[i] = item
	}
	return next
}

// CardColSpan returns the 12-column desktop span matching getCardColSpanClass in cardLayout.ts.
func CardColSpan(layout []api.CardLayoutItem, index int) int {
	if index < 0 || index >= len(layout) {
		return 12
	}
	item := layout[index]
	if item.Width == CardWidthFull {
		return 12
	}
	adjacentCompact := func(idx int, expectedID string) bool {
		if idx < 0 || idx >= len(layout) {
			return false
		}
		return layout[idx].Width == CardWidthCompact && layout[idx].ID == expectedID
	}
	if item.ID == CardDashboard && (adjacentCompact(index-1, CardRebalance) || adjacentCompact(index+1, CardRebalance)) {
		return 5
	}
	if item.ID == CardRebalance && (adjacentCompact(index-1, CardDashboard) || adjacentCompact(index+1, CardDashboard)) {
		return 7
	}
	return 6
}
