package models

import (
	"slices"

	"github.com/shopspring/decimal"
)

const (
	AssetStocks      = "stocks"
	AssetBonds       = "bonds"
	AssetCash        = "cash"
	AssetCommodities = "commodities"
)

// AssetOrder defines the canonical display order for asset classes.
var AssetOrder = []string{AssetStocks, AssetBonds, AssetCash, AssetCommodities}

// AssetLabels maps asset class IDs to full localized labels (e.g., CSV export).
var AssetLabels = map[string]string{
	AssetStocks:      "股票",
	AssetBonds:       "长期债券",
	AssetCash:        "现金",
	AssetCommodities: "商品",
}

// AssetShortNames maps asset class IDs to concise localized names (e.g., alerts and summaries).
var AssetShortNames = map[string]string{
	AssetStocks:      "股票",
	AssetBonds:       "债券",
	AssetCash:        "现金",
	AssetCommodities: "商品",
}

// IsValidAssetID reports whether id is a supported asset class identifier.
func IsValidAssetID(id string) bool {
	return slices.Contains(AssetOrder, id)
}

// NewZeroAssetMap returns a fresh map with every asset class initialized to zero.
func NewZeroAssetMap() map[string]decimal.Decimal {
	m := make(map[string]decimal.Decimal, len(AssetOrder))
	for _, id := range AssetOrder {
		m[id] = decimal.Zero
	}
	return m
}

// NewZeroAssetMapColumn returns a fresh AssetMapColumn with every asset class initialized to zero.
func NewZeroAssetMapColumn() AssetMapColumn {
	return AssetMapColumn(NewZeroAssetMap())
}

// AssetLabel returns the full localized label for id, or id itself if unknown.
func AssetLabel(id string) string {
	if label, ok := AssetLabels[id]; ok {
		return label
	}
	return id
}
