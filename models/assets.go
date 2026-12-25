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
	AssetCrypto      = "crypto"
	AssetRealEstate  = "real_estate"
	AssetOther       = "other"
)

// AssetOrder defines the canonical display order for asset classes.
var AssetOrder = []string{
	AssetStocks,
	AssetBonds,
	AssetCash,
	AssetCommodities,
	AssetCrypto,
	AssetRealEstate,
	AssetOther,
}

// AssetLabels maps asset class IDs to full localized labels (e.g., CSV export).
var AssetLabels = map[string]string{
	AssetStocks:      "股票",
	AssetBonds:       "债券",
	AssetCash:        "现金",
	AssetCommodities: "商品",
	AssetCrypto:      "加密货币",
	AssetRealEstate:  "房地产/REITs",
	AssetOther:       "其他",
}

// AssetShortNames maps asset class IDs to concise localized names (e.g., alerts and summaries).
var AssetShortNames = map[string]string{
	AssetStocks:      "股票",
	AssetBonds:       "债券",
	AssetCash:        "现金",
	AssetCommodities: "商品",
	AssetCrypto:      "加密货币",
	AssetRealEstate:  "房地产/REITs",
	AssetOther:       "其他",
}

// AssetTargetKeys maps asset class IDs to their portfolio setting keys.
var AssetTargetKeys = map[string]string{
	AssetStocks:      "targetStocks",
	AssetBonds:       "targetBonds",
	AssetCash:        "targetCash",
	AssetCommodities: "targetCommodities",
	AssetCrypto:      "targetCrypto",
	AssetRealEstate:  "targetRealEstate",
	AssetOther:       "targetOther",
}

// DefaultAssetTargetPcts maps asset class IDs to default target allocation percentages.
// The classic 4 classes default to 25% each to preserve backwards compatibility (sum = 100%).
var DefaultAssetTargetPcts = map[string]int64{
	AssetStocks:      25,
	AssetBonds:       25,
	AssetCash:        25,
	AssetCommodities: 25,
	AssetCrypto:      0,
	AssetRealEstate:  0,
	AssetOther:       0,
}

// IsValidAssetID reports whether id is a supported asset class identifier.
func IsValidAssetID(id string) bool {
	return slices.Contains(AssetOrder, id)
}

// IsCoreDefaultAsset reports whether id belongs to the classic 4-asset allocation set.
func IsCoreDefaultAsset(id string) bool {
	switch id {
	case AssetStocks, AssetBonds, AssetCash, AssetCommodities:
		return true
	default:
		return false
	}
}

// AssetTargetKey returns the portfolio settings key for id's target allocation percentage.
func AssetTargetKey(id string) string {
	return AssetTargetKeys[id]
}

// DefaultAssetTargetPct returns the default target allocation percentage for id.
func DefaultAssetTargetPct(id string) decimal.Decimal {
	return decimal.NewFromInt(DefaultAssetTargetPcts[id])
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
