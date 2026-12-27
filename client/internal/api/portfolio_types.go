package api

import (
	"strconv"
	"strings"
)

type AssetID string

const (
	AssetStocks      AssetID = "stocks"
	AssetBonds       AssetID = "bonds"
	AssetCash        AssetID = "cash"
	AssetCommodities AssetID = "commodities"
	AssetCrypto      AssetID = "crypto"
	AssetRealEstate  AssetID = "real_estate"
	AssetOther       AssetID = "other"
)

var AssetOrder = []AssetID{
	AssetStocks,
	AssetBonds,
	AssetCash,
	AssetCommodities,
	AssetCrypto,
	AssetRealEstate,
	AssetOther,
}

type AssetInfo struct {
	ID          AssetID
	Name        string
	Description string
	ColorHex    string
	TargetPct   float64
}

var AssetDefinitions = map[AssetID]AssetInfo{
	AssetStocks:      {ID: AssetStocks, Name: "股票", Description: "提供高增长潜力（如VTI, SPY）", ColorHex: "#1A1A1A", TargetPct: 25},
	AssetBonds:       {ID: AssetBonds, Name: "债券", Description: "提供通货紧缩保护（如TLT）", ColorHex: "#868E96", TargetPct: 25},
	AssetCash:        {ID: AssetCash, Name: "现金", Description: "提供流动性和衰退保护（如SHV, 货基）", ColorHex: "#E9ECEF", TargetPct: 25},
	AssetCommodities: {ID: AssetCommodities, Name: "商品", Description: "提供通货膨胀保护（如黄金, 能源, 农产品等）", ColorHex: "#D4AF37", TargetPct: 25},
	AssetCrypto:      {ID: AssetCrypto, Name: "加密货币", Description: "高波动数字资产（如 BTC, ETH 等）", ColorHex: "#F97316", TargetPct: 0},
	AssetRealEstate:  {ID: AssetRealEstate, Name: "房地产/REITs", Description: "公募/海外 REITs 与不动产估值", ColorHex: "#0F766E", TargetPct: 0},
	AssetOther:       {ID: AssetOther, Name: "其他", Description: "其他自定义资产", ColorHex: "#64748B", TargetPct: 0},
}

type AvailableFund struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

type Tag struct {
	ID        string `json:"id"`
	UserID    string `json:"userId,omitempty"`
	Name      string `json:"name"`
	GroupName string `json:"groupName,omitempty"`
	Color     string `json:"color,omitempty"`
	SortOrder int    `json:"sortOrder,omitempty"`
}

type PortfolioTagTarget struct {
	ID          string  `json:"id,omitempty"`
	PortfolioID string  `json:"portfolioId,omitempty"`
	TagID       string  `json:"tagId"`
	TargetPct   float64 `json:"targetPct"`
}

type HoldingLot struct {
	ID         string `json:"id"`
	Type       string `json:"type,omitempty"`
	Date       string `json:"date"`
	Shares     string `json:"shares"`
	CostPrice  string `json:"costPrice,omitempty"`
	Cost       string `json:"cost,omitempty"`
	ValueAdded string `json:"valueAdded,omitempty"`
	Fee        string `json:"fee,omitempty"`
	Source     string `json:"source,omitempty"`
}

type Holding struct {
	ID             string       `json:"id,omitempty"`
	PortfolioID    string       `json:"portfolioId,omitempty"`
	AssetID        AssetID      `json:"assetId"`
	Symbol         string       `json:"symbol"`
	Name           string       `json:"name,omitempty"`
	Market         string       `json:"market,omitempty"`
	Currency       string       `json:"currency"`
	Shares         string       `json:"shares"`
	Price          string       `json:"price"`
	CostPrice      string       `json:"costPrice,omitempty"`
	Value          string       `json:"value"`
	Cost           string       `json:"cost,omitempty"`
	TotalDividends string       `json:"totalDividends,omitempty"`
	Hidden         bool         `json:"hidden,omitempty"`
	Date           string       `json:"date,omitempty"`
	Fee            string       `json:"fee,omitempty"`
	Lots           []HoldingLot `json:"lots,omitempty"`
	Tags           []Tag        `json:"tags,omitempty"`
	TagIDs         []string     `json:"tagIds,omitempty"`
	AccountID      string       `json:"accountId"`
}

type MergedHoldingAccount struct {
	HoldingID   string       `json:"holdingId"`
	AccountID   string       `json:"accountId"`
	AccountName string       `json:"accountName"`
	Shares      string       `json:"shares"`
	Cost        string       `json:"cost"`
	Value       string       `json:"value"`
	Hidden      bool         `json:"hidden,omitempty"`
	Lots        []HoldingLot `json:"lots,omitempty"`
	Tags        []Tag        `json:"tags,omitempty"`
}

type MergedHolding struct {
	Holding
	Accounts []MergedHoldingAccount `json:"accounts,omitempty"`
}

type SellHoldingRequest struct {
	Shares string `json:"shares"`
	Price  string `json:"price"`
	Fee    string `json:"fee"`
	Value  string `json:"value"`
	Date   string `json:"date,omitempty"`
}

type SellHoldingResponse struct {
	SoldHolding    Holding `json:"soldHolding"`
	AvailableFunds string  `json:"availableFunds"`
}

type RecordDividendRequest struct {
	HoldingID         string `json:"holdingId"`
	GrossAmount       string `json:"grossAmount"`
	TaxAmount         string `json:"taxAmount"`
	Type              string `json:"type"` // "cash" | "reinvest"
	PaymentDate       string `json:"paymentDate"`
	ReinvestmentPrice string `json:"reinvestmentPrice"`
	Note              string `json:"note,omitempty"`
}

type Dividend struct {
	ID                string `json:"id"`
	HoldingID         string `json:"holdingId"`
	GrossAmount       string `json:"grossAmount"`
	TaxAmount         string `json:"taxAmount"`
	NetAmount         string `json:"netAmount"`
	Type              string `json:"type"`
	PaymentDate       string `json:"paymentDate"`
	ReinvestmentPrice string `json:"reinvestmentPrice,omitempty"`
	Note              string `json:"note,omitempty"`
}

type PriceQuote struct {
	Symbol           string  `json:"symbol"`
	Name             string  `json:"name"`
	Price            float64 `json:"price"`
	OriginalPrice    float64 `json:"originalPrice"`
	Currency         string  `json:"currency"`
	OriginalCurrency string  `json:"originalCurrency"`
	Unit             string  `json:"unit"`
}

type ExchangeRateResponse struct {
	Rate string `json:"rate"`
}

type CardLayoutItem struct {
	ID    string `json:"id"`
	Width string `json:"width"` // "compact" | "full"
}

type CardLayoutResponse struct {
	Layout     []CardLayoutItem `json:"layout"`
	Customized bool             `json:"customized"`
}

type SyncStatus struct {
	Syncing     bool   `json:"syncing"`
	LastSyncAt  string `json:"lastSyncAt,omitempty"`
	LastSyncErr string `json:"lastSyncErr,omitempty"`
}

type HoldingPriceUpdate struct {
	HoldingID string `json:"holdingId,omitempty"`
	Symbol    string `json:"symbol"`
	Market    string `json:"market,omitempty"`
	Currency  string `json:"currency,omitempty"`
	Price     string `json:"price"`
	Value     string `json:"value"`
}

type PriceUpdatedPayload struct {
	PortfolioID string               `json:"portfolioId"`
	Holdings    []HoldingPriceUpdate `json:"holdings"`
}

type SyncCompletedPayload struct {
	PortfolioID string `json:"portfolioId"`
	LastSyncAt  string `json:"lastSyncAt"`
	SyncedCount int    `json:"syncedCount"`
	FailedCount int    `json:"failedCount"`
}

type SyncFailedPayload struct {
	PortfolioID string `json:"portfolioId"`
	Error       string `json:"error"`
}

// PortfolioSettings holds parsed portfolio-level settings.
type PortfolioSettings struct {
	DriftThreshold  float64
	SyncInterval    int
	ColorScheme     string // "green-up" | "red-up"
	DisplayCurrency string
	TargetPcts      map[AssetID]float64
}

func DefaultPortfolioSettings() PortfolioSettings {
	return PortfolioSettings{
		DriftThreshold:  5,
		SyncInterval:    30,
		ColorScheme:     "green-up",
		DisplayCurrency: "CNY",
		TargetPcts: map[AssetID]float64{
			AssetStocks:      25,
			AssetBonds:       25,
			AssetCash:        25,
			AssetCommodities: 25,
			AssetCrypto:      0,
			AssetRealEstate:  0,
			AssetOther:       0,
		},
	}
}

func firstSetting(raw map[string]string, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := raw[k]; ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// ParsePortfolioSettings decodes /api/portfolios/:pid/settings map into PortfolioSettings.
func ParsePortfolioSettings(raw map[string]string) PortfolioSettings {
	cfg := DefaultPortfolioSettings()
	if raw == nil {
		return cfg
	}
	if str, ok := firstSetting(raw, "driftThreshold", "drift_threshold"); ok {
		if v, err := strconv.ParseFloat(str, 64); err == nil && v >= 0 {
			cfg.DriftThreshold = v
		}
	}
	if str, ok := firstSetting(raw, "syncInterval", "sync_interval"); ok {
		if v, err := strconv.Atoi(str); err == nil && v >= 0 {
			cfg.SyncInterval = v
		}
	}
	if cs, ok := firstSetting(raw, "colorScheme", "color_scheme"); ok && (cs == "red-up" || cs == "green-up") {
		cfg.ColorScheme = cs
	}
	if cur, ok := firstSetting(raw, "displayCurrency", "display_currency"); ok {
		cfg.DisplayCurrency = cur
	}

	targetKeys := map[AssetID][]string{
		AssetStocks:      {"targetStocks", "target_stocks"},
		AssetBonds:       {"targetBonds", "target_bonds"},
		AssetCash:        {"targetCash", "target_cash"},
		AssetCommodities: {"targetCommodities", "targetGold", "target_commodities"},
		AssetCrypto:      {"targetCrypto", "target_crypto"},
		AssetRealEstate:  {"targetRealEstate", "target_real_estate"},
		AssetOther:       {"targetOther", "target_other"},
	}
	for id, keys := range targetKeys {
		if str, ok := firstSetting(raw, keys...); ok {
			if v, err := strconv.ParseFloat(str, 64); err == nil && v >= 0 {
				cfg.TargetPcts[id] = v
			}
		}
	}
	return cfg
}
