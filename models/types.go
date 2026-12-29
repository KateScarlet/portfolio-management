package models

import (
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

type HoldingLot struct {
	ID         uuid.UUID       `gorm:"type:uuid;primaryKey;comment:批次唯一ID" json:"id"`
	HoldingID  uuid.UUID       `gorm:"type:uuid;index;not null;comment:关联持仓ID" json:"holdingId"`
	Type       string          `gorm:"size:10;default:'';comment:交易类型(buy/sell)" json:"type,omitempty"`
	Date       time.Time       `gorm:"comment:交易日期" json:"date"`
	Shares     decimal.Decimal `gorm:"type:decimal;default:0;comment:交易股数" json:"shares"`
	CostPrice  decimal.Decimal `gorm:"type:decimal;default:0;comment:成本单价" json:"costPrice"`
	Cost       decimal.Decimal `gorm:"type:decimal;default:0;comment:交易成本(买入为成本增加,卖出为成本减少)" json:"cost"`
	ValueAdded decimal.Decimal `gorm:"type:decimal;default:0;comment:市值变动(买入为购买时市值,卖出为卖出时市值)" json:"valueAdded"`
	Fee        decimal.Decimal `gorm:"type:decimal;default:0;comment:交易手续费" json:"fee"`
	Source     string          `gorm:"size:30;default:'trade';comment:批次来源(trade/dividend_reinvest/api_sync)" json:"source,omitempty"`
	ExternalID string          `gorm:"size:128;not null;default:'';comment:外部同步唯一ID" json:"externalId,omitempty"`
}

type AssetMapColumn map[string]decimal.Decimal

func (a *AssetMapColumn) Scan(value any) error {
	if value == nil {
		*a = AssetMapColumn{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("AssetMapColumn.Scan: expected []byte or string, got %T", value)
	}
	var parsed AssetMapColumn
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		return err
	}
	*a = parsed
	return nil
}

func (a AssetMapColumn) Value() (driver.Value, error) {
	if a == nil {
		return "{}", nil
	}
	return json.Marshal(a)
}

type Portfolio struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;comment:组合唯一ID" json:"id"`
	UserID      uuid.UUID `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	Name        string    `gorm:"size:100;not null;comment:组合名称" json:"name"`
	Description string    `gorm:"size:500;default:'';comment:组合描述" json:"description,omitempty"`
	IsDefault   bool      `gorm:"default:false;comment:是否为默认组合" json:"isDefault"`
	CreatedAt   time.Time `gorm:"autoCreateTime;timestamptz;comment:创建时间" json:"createdAt"`
}

const (
	AccountManagementManual = "manual"
	AccountManagementAPI    = "api"

	AccountSyncModeSnapshot     = "snapshot"
	AccountSyncModeTransactions = "transactions"

	AccountSyncStatusIdle    = "idle"
	AccountSyncStatusSyncing = "syncing"
	AccountSyncStatusSuccess = "success"
	AccountSyncStatusPartial = "partial"
	AccountSyncStatusError   = "error"
)

type Account struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey;comment:账户唯一ID" json:"id"`
	UserID         uuid.UUID `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	Name           string    `gorm:"size:100;not null;comment:账户名称" json:"name"`
	Description    string    `gorm:"size:500;default:'';comment:账户描述" json:"description,omitempty"`
	Broker         string    `gorm:"size:100;default:'';comment:券商名称" json:"broker,omitempty"`
	ManagementType string    `gorm:"size:20;not null;default:'manual';comment:管理方式(manual/api)" json:"managementType"`
	IsDefault      bool      `gorm:"default:false;comment:是否为默认账户" json:"isDefault"`
	CreatedAt      time.Time `gorm:"autoCreateTime;timestamptz;comment:创建时间" json:"createdAt"`
}

func (a Account) IsAPIManaged() bool {
	return a.ManagementType == AccountManagementAPI
}

// MaxSyncIntervalMinutes caps automatic sync intervals (7 days) to prevent
// time.Duration int64 overflow and runaway scheduling loops.
const MaxSyncIntervalMinutes = 10080

type AccountSyncConfig struct {
	AccountID            uuid.UUID  `gorm:"type:uuid;primaryKey;comment:关联账户ID" json:"accountId"`
	UserID               uuid.UUID  `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	Provider             string     `gorm:"size:50;not null;comment:外部接入平台标识" json:"provider"`
	TargetPortfolioID    uuid.UUID  `gorm:"type:uuid;index;not null;comment:同步持仓归属组合ID" json:"targetPortfolioId"`
	EncryptedCredentials []byte     `gorm:"type:bytea;not null;comment:AES-256-GCM加密后的凭证JSON" json:"-"`
	CredentialsHint      string     `gorm:"size:100;not null;default:'';comment:脱敏凭证提示" json:"credentialsHint,omitempty"`
	SyncMode             string     `gorm:"size:20;not null;default:'snapshot';comment:同步模式(snapshot/transactions)" json:"syncMode"`
	SyncIntervalMinutes  int        `gorm:"not null;default:60;comment:自动同步间隔(分钟,0为关闭)" json:"syncIntervalMinutes"`
	Enabled              bool       `gorm:"not null;default:true;comment:是否启用自动同步" json:"enabled"`
	Status               string     `gorm:"size:20;not null;default:'idle';comment:同步状态(idle/syncing/success/error)" json:"status"`
	LastSyncedAt         *time.Time `gorm:"type:timestamptz;comment:最近成功同步时间" json:"lastSyncedAt,omitempty"`
	LastError            string     `gorm:"type:text;not null;default:'';comment:最近同步错误信息" json:"lastError,omitempty"`
	Cursor               string     `gorm:"type:text;not null;default:'';comment:增量同步游标" json:"-"`
	CreatedAt            time.Time  `gorm:"autoCreateTime;timestamptz" json:"createdAt"`
	UpdatedAt            time.Time  `gorm:"autoUpdateTime;timestamptz" json:"updatedAt"`
}

type AccountSyncSummary struct {
	Provider            string            `json:"provider"`
	TargetPortfolioID   uuid.UUID         `json:"targetPortfolioId"`
	CredentialsHint     string            `json:"credentialsHint,omitempty"`
	SyncMode            string            `json:"syncMode"`
	SyncIntervalMinutes int               `json:"syncIntervalMinutes"`
	Enabled             bool              `json:"enabled"`
	Status              string            `json:"status"`
	LastSyncedAt        *time.Time        `json:"lastSyncedAt,omitempty"`
	LastError           string            `json:"lastError,omitempty"`
	OptionValues        map[string]string `json:"optionValues,omitempty"`
}

func (c AccountSyncConfig) ToSummary() *AccountSyncSummary {
	return &AccountSyncSummary{
		Provider:            c.Provider,
		TargetPortfolioID:   c.TargetPortfolioID,
		CredentialsHint:     c.CredentialsHint,
		SyncMode:            c.SyncMode,
		SyncIntervalMinutes: c.SyncIntervalMinutes,
		Enabled:             c.Enabled,
		Status:              c.Status,
		LastSyncedAt:        c.LastSyncedAt,
		LastError:           c.LastError,
	}
}

type Holding struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;comment:持仓唯一ID" json:"id"`
	UserID         uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	PortfolioID    uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属组合ID" json:"portfolioId"`
	AccountID      uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属账户ID" json:"accountId"`
	AssetId        string          `gorm:"size:20;not null;comment:资产类型(stock/bond/fund等)" json:"assetId"`
	Symbol         string          `gorm:"size:20;default:'';comment:资产代码(如AAPL)" json:"symbol"`
	Name           string          `gorm:"size:200;default:'';comment:资产名称" json:"name,omitempty"`
	Market         string          `gorm:"size:20;default:'';comment:市场代码(如US/HK)" json:"market,omitempty"`
	Currency       string          `gorm:"size:10;default:'CNY';comment:计价货币" json:"currency"`
	Shares         decimal.Decimal `gorm:"type:decimal;default:0;comment:持有份额/股数" json:"shares"`
	Price          decimal.Decimal `gorm:"type:decimal;default:0;comment:当前价格" json:"price"`
	CostPrice      decimal.Decimal `gorm:"type:decimal;default:0;comment:成本单价" json:"costPrice"`
	Value          decimal.Decimal `gorm:"type:decimal;default:0;comment:当前市值(shares*price)" json:"value"`
	Cost           decimal.Decimal `gorm:"type:decimal;default:0;comment:净投入(买入支出-卖出净回款-现金分红)" json:"cost"`
	TotalDividends decimal.Decimal `gorm:"type:decimal;default:0;comment:累计已收分红" json:"totalDividends"`
	Hidden         bool            `gorm:"not null;default:false;comment:是否隐藏(仅API托管账户支持)" json:"hidden"`
	Date           time.Time       `gorm:"comment:建仓日期" json:"date"`
	Fee            decimal.Decimal `gorm:"-" json:"fee"`
}

type HoldingSnapshot struct {
	AssetId   string          `json:"assetId"`
	Symbol    string          `json:"symbol"`
	Name      string          `json:"name"`
	Currency  string          `json:"currency"`
	Shares    decimal.Decimal `json:"shares"`
	Price     decimal.Decimal `json:"price"`
	CostPrice decimal.Decimal `json:"costPrice"`
	Value     decimal.Decimal `json:"value"`
	Cost      decimal.Decimal `json:"cost"`
}

type HoldingSnapshotColumn []HoldingSnapshot

func (h *HoldingSnapshotColumn) Scan(value any) error {
	if value == nil {
		*h = HoldingSnapshotColumn{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("HoldingSnapshotColumn.Scan: expected []byte or string, got %T", value)
	}
	var parsed HoldingSnapshotColumn
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		return err
	}
	*h = parsed
	return nil
}

func (h HoldingSnapshotColumn) Value() (driver.Value, error) {
	if h == nil {
		return "[]", nil
	}
	return json.Marshal(h)
}

type PortfolioRecord struct {
	ID          uuid.UUID             `gorm:"type:uuid;primaryKey;comment:记录唯一ID" json:"id"`
	UserID      uuid.UUID             `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	PortfolioID uuid.UUID             `gorm:"type:uuid;index;not null;comment:所属组合ID" json:"portfolioId"`
	Timestamp   time.Time             `gorm:"type:timestamptz;index;not null;comment:快照时间" json:"timestamp"`
	Assets      AssetMapColumn        `gorm:"type:text;not null;default:'{}';comment:各资产类型市值(JSON)" json:"assets"`
	Holdings    HoldingSnapshotColumn `gorm:"type:text;not null;default:'[]';comment:持仓快照(JSON数组)" json:"holdings"`
	Total       decimal.Decimal       `gorm:"type:decimal;default:0;comment:组合总资产" json:"total"`
	Principal   decimal.Decimal       `gorm:"type:decimal;default:0;comment:投入本金(买入成本+买入手续费)" json:"principal"`
	Currency    string                `gorm:"size:10;default:'CNY';comment:快照计价货币" json:"currency"`
	Source      string                `gorm:"size:20;not null;default:'manual';comment:快照来源(manual/auto)" json:"source,omitempty"`
}

type Setting struct {
	Key         string    `gorm:"primaryKey;size:100;comment:配置键" json:"key"`
	Value       string    `gorm:"not null;comment:配置值" json:"value"`
	UserID      uuid.UUID `gorm:"primaryKey;type:uuid;comment:所属用户ID" json:"userId,omitempty"`
	PortfolioID uuid.UUID `gorm:"primaryKey;type:uuid;comment:所属组合ID" json:"portfolioId,omitempty"`
}

type AvailableFund struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey;comment:记录唯一ID" json:"id"`
	UserID      uuid.UUID       `gorm:"type:uuid;index;uniqueIndex:idx_available_funds_unique;not null;comment:所属用户ID" json:"userId"`
	PortfolioID uuid.UUID       `gorm:"type:uuid;index;uniqueIndex:idx_available_funds_unique;not null;comment:所属组合ID" json:"portfolioId"`
	Currency    string          `gorm:"size:10;uniqueIndex:idx_available_funds_unique;not null;comment:货币代码(如CNY/USD)" json:"currency"`
	Amount      decimal.Decimal `gorm:"type:decimal;default:0;comment:可用金额" json:"amount"`
}

type FundTransaction struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey;comment:交易唯一ID" json:"id"`
	UserID            uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属用户ID" json:"userId"`
	PortfolioID       uuid.UUID       `gorm:"type:uuid;index;not null;comment:所属组合ID" json:"portfolioId"`
	Type              string          `gorm:"size:20;not null;comment:交易类型(deposit/withdraw/transfer_in/transfer_out/dividend_cash/dividend_reinvest)" json:"type"`
	Amount            decimal.Decimal `gorm:"type:decimal;not null;comment:交易金额" json:"amount"`
	Currency          string          `gorm:"size:10;not null;comment:货币代码" json:"currency"`
	TargetPortfolioID *uuid.UUID      `gorm:"type:uuid;comment:划转目标组合ID(仅transfer类型)" json:"targetPortfolioId,omitempty"`
	TargetAmount      decimal.Decimal `gorm:"type:decimal;default:0;comment:划转目标金额(汇率换算后)" json:"targetAmount"`
	TargetCurrency    string          `gorm:"size:10;default:'';comment:划转目标货币" json:"targetCurrency,omitempty"`
	ExchangeRate      decimal.Decimal `gorm:"type:decimal;default:0;comment:汇率" json:"exchangeRate"`
	HoldingID         *uuid.UUID      `gorm:"type:uuid;comment:关联持仓ID(仅分红类型)" json:"holdingId,omitempty"`
	Note              string          `gorm:"size:500;default:'';comment:备注" json:"note,omitempty"`
	CreatedAt         time.Time       `gorm:"autoCreateTime;timestamptz;comment:创建时间" json:"createdAt"`
}

type User struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Username    string    `gorm:"uniqueIndex;size:50;not null" json:"username"`
	Password    string    `gorm:"size:200;default:''" json:"-"`
	Role        string    `gorm:"size:20;default:'user'" json:"role"`
	SSOProvider string    `gorm:"size:20;default:''" json:"ssoProvider,omitempty"`
	SSOId       string    `gorm:"size:200;default:''" json:"-"`
	CreatedAt   time.Time `gorm:"autoCreateTime;timestamptz" json:"createdAt"`
}

// WebAuthnCredential stores a registered WebAuthn (passkey) credential for a user.
type WebAuthnCredential struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	UserID       uuid.UUID `gorm:"type:uuid;index;not null" json:"userId"`
	Name         string    `gorm:"size:100;default:''" json:"name"`
	CredentialID []byte    `gorm:"type:bytes;uniqueIndex;not null" json:"-"`
	PublicKey    []byte    `gorm:"type:bytes;not null" json:"-"`
	Flags        uint8     `gorm:"default:0" json:"-"`
	SignCount    uint64    `gorm:"default:0" json:"-"`
	CreatedAt    time.Time `gorm:"autoCreateTime;timestamptz" json:"createdAt"`
	LastUsedAt   time.Time `gorm:"timestamptz" json:"lastUsedAt"`
}

type WebAuthnSession struct {
	ID        string    `gorm:"primaryKey"`
	Data      string    `gorm:"type:text;not null"`
	ExpiresAt time.Time `gorm:"type:timestamptz;not null"`
}

// RecalcFromLots recalculates holding fields from its lots.
// This is the single source of truth for financial calculations.
//
// Convention:
//   - Buy lot: Cost = raw cost (shares * costPrice, NO fee); ValueAdded = market value at purchase; Fee = transaction fee
//   - Sell lot: Cost = proportional cost reduction; ValueAdded = value removed from holding; Fee = transaction fee
//   - Holding: Cost is net investment: trade buys including fees, minus net
//     sale proceeds and cash dividends. Dividend reinvestment is an internal
//     transfer and therefore contributes zero net investment.
//   - Lot Cost remains the acquisition-cost basis used to calculate realized
//     gains when selling; it is deliberately separate from Holding.Cost.
func RecalcFromLots(h *Holding, lots []HoldingLot) {
	recalcFromLots(h, lots, nil)
}

// RecalcFromLotsWithCashDividends recalculates holding fields from its lots using
// an explicit cash-dividend total rather than inferring cash dividends from
// h.TotalDividends minus dividend_reinvest lots. Use this when reinvested dividends
// are stored in the dividends table without synthetic dividend_reinvest lots (such
// as API-synced accounts).
func RecalcFromLotsWithCashDividends(h *Holding, lots []HoldingLot, cashDividends decimal.Decimal) {
	recalcFromLots(h, lots, &cashDividends)
}

func recalcFromLots(h *Holding, lots []HoldingLot, explicitCashDividends *decimal.Decimal) {
	var totalBuyShares, totalSellShares decimal.Decimal
	var netInvestment, reinvestedDividends decimal.Decimal
	var totalBuyValue, totalSellValue decimal.Decimal

	for i := range lots {
		if lots[i].Type == "sell" {
			totalSellShares = totalSellShares.Add(lots[i].Shares)
			totalSellValue = totalSellValue.Add(lots[i].ValueAdded)
			netInvestment = netInvestment.Sub(lots[i].ValueAdded.Sub(lots[i].Fee))
		} else {
			totalBuyShares = totalBuyShares.Add(lots[i].Shares)
			totalBuyValue = totalBuyValue.Add(lots[i].ValueAdded)
			if lots[i].Source == "dividend_reinvest" {
				reinvestedDividends = reinvestedDividends.Add(lots[i].Cost)
			} else {
				netInvestment = netInvestment.Add(lots[i].Cost).Add(lots[i].Fee)
			}
		}
	}
	var cashDividends decimal.Decimal
	if explicitCashDividends != nil {
		cashDividends = *explicitCashDividends
	} else {
		cashDividends = h.TotalDividends.Sub(reinvestedDividends)
	}
	if cashDividends.IsPositive() {
		netInvestment = netInvestment.Sub(cashDividends)
	}

	if h.Symbol != "" {
		h.Shares = totalBuyShares.Sub(totalSellShares)
		h.Cost = netInvestment
		if h.Shares.IsPositive() {
			h.CostPrice = h.Cost.Div(h.Shares)
		} else {
			h.CostPrice = decimal.Zero
		}
		h.Value = h.Shares.Mul(h.Price)
	} else {
		h.Shares = totalBuyShares.Sub(totalSellShares)
		h.Value = totalBuyValue.Sub(totalSellValue)
		h.Cost = netInvestment
		if h.Shares.IsPositive() {
			h.CostPrice = h.Cost.Div(h.Shares)
		} else {
			h.CostPrice = decimal.Zero
		}
	}
}

// CostBasis returns the remaining acquisition-cost basis represented by lots.
// Unlike Holding.Cost (net investment), it includes dividend-reinvestment lots
// and is reduced by the basis allocated to prior sales.
func CostBasis(lots []HoldingLot) decimal.Decimal {
	total := decimal.Zero
	for i := range lots {
		if lots[i].Type == "sell" {
			total = total.Sub(lots[i].Cost)
		} else {
			total = total.Add(lots[i].Cost)
		}
	}
	return total
}

func sortLotIndicesChronologically(lots []HoldingLot) []int {
	indices := make([]int, len(lots))
	for i := range lots {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		a := lots[indices[i]]
		b := lots[indices[j]]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		aSell := a.Type == "sell"
		bSell := b.Type == "sell"
		if aSell != bSell {
			return !aSell
		}
		return false
	})
	return indices
}

// ValidateLotsTimeline verifies that running shares (and running value for manual holdings)
// never become negative at any point along the chronological lot timeline.
func ValidateLotsTimeline(symbol string, lots []HoldingLot) error {
	indices := sortLotIndicesChronologically(lots)
	runningShares := decimal.Zero
	runningValue := decimal.Zero

	for _, idx := range indices {
		lot := lots[idx]
		if lot.Type == "sell" {
			runningShares = runningShares.Sub(lot.Shares)
			if runningShares.IsNegative() {
				return errors.New("交易时间线上存在卖出股数超过当时持仓的情况")
			}
			if symbol == "" {
				runningValue = runningValue.Sub(lot.ValueAdded)
				if runningValue.IsNegative() {
					return errors.New("交易时间线上存在卖出金额超过当时持仓市值的情况")
				}
			}
		} else {
			runningShares = runningShares.Add(lot.Shares)
			runningValue = runningValue.Add(lot.ValueAdded)
			if symbol == "" && runningValue.IsNegative() {
				return errors.New("交易时间线上存在持仓市值为负数的情况")
			}
		}
	}
	return nil
}

// RecalcSellLotCosts recalculates proportional cost basis on sell lots in chronological order.
// If preserveCostLotID is non-nil, that lot's existing Cost is preserved.
// Returns the subset of lots whose Cost changed.
func RecalcSellLotCosts(symbol string, lots []HoldingLot, preserveCostLotID uuid.UUID) []HoldingLot {
	indices := sortLotIndicesChronologically(lots)
	runningBasis := decimal.Zero
	runningShares := decimal.Zero
	runningValue := decimal.Zero
	var changed []HoldingLot

	for _, idx := range indices {
		lot := &lots[idx]
		if lot.Type == "sell" {
			var newCost decimal.Decimal
			switch {
			case preserveCostLotID != uuid.Nil() && lot.ID == preserveCostLotID:
				newCost = lot.Cost
			case lot.Shares.IsPositive() && runningShares.IsPositive():
				if lot.Shares.GreaterThanOrEqual(runningShares) {
					newCost = runningBasis
				} else {
					newCost = runningBasis.Div(runningShares).Mul(lot.Shares)
				}
			case symbol == "" && lot.ValueAdded.IsPositive() && runningValue.IsPositive():
				if lot.ValueAdded.GreaterThanOrEqual(runningValue) {
					newCost = runningBasis
				} else {
					newCost = runningBasis.Div(runningValue).Mul(lot.ValueAdded)
				}
			default:
				newCost = decimal.Zero
			}
			if !lot.Cost.Equal(newCost) {
				lot.Cost = newCost
				changed = append(changed, *lot)
			}
			runningBasis = runningBasis.Sub(newCost)
			runningShares = runningShares.Sub(lot.Shares)
			runningValue = runningValue.Sub(lot.ValueAdded)
		} else {
			runningBasis = runningBasis.Add(lot.Cost)
			runningShares = runningShares.Add(lot.Shares)
			runningValue = runningValue.Add(lot.ValueAdded)
		}
	}
	return changed
}

// TotalFees returns the sum of all lot fees for this holding.
func TotalFees(lots []HoldingLot) decimal.Decimal {
	total := decimal.Zero
	for i := range lots {
		total = total.Add(lots[i].Fee)
	}
	return total
}

// BuyFees returns the sum of buy lot fees only (excludes sell lot fees).
// Sell fees are already deducted from realizedValue, so including them
// in principal would double-count the cost.
func BuyFees(lots []HoldingLot) decimal.Decimal {
	total := decimal.Zero
	for i := range lots {
		if lots[i].Type != "sell" {
			total = total.Add(lots[i].Fee)
		}
	}
	return total
}

// SellFees returns the sum of sell lot fees only (excludes buy lot fees).
func SellFees(lots []HoldingLot) decimal.Decimal {
	total := decimal.Zero
	for i := range lots {
		if lots[i].Type == "sell" {
			total = total.Add(lots[i].Fee)
		}
	}
	return total
}

type Dividend struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	UserID            uuid.UUID       `gorm:"type:uuid;index;not null" json:"userId"`
	PortfolioID       uuid.UUID       `gorm:"type:uuid;index;not null" json:"portfolioId"`
	HoldingID         uuid.UUID       `gorm:"type:uuid;index;not null" json:"holdingId"`
	Type              string          `gorm:"size:16;not null" json:"type"`
	GrossAmount       decimal.Decimal `gorm:"type:decimal;not null" json:"grossAmount"`
	TaxAmount         decimal.Decimal `gorm:"type:decimal;not null;default:0" json:"taxAmount"`
	NetAmount         decimal.Decimal `gorm:"type:decimal;not null" json:"netAmount"`
	Currency          string          `gorm:"size:10;not null" json:"currency"`
	PaymentDate       time.Time       `gorm:"timestamptz;not null;index" json:"paymentDate"`
	SharesAtPayment   decimal.Decimal `gorm:"type:decimal;not null;default:0" json:"sharesAtPayment"`
	ReinvestmentPrice decimal.Decimal `gorm:"type:decimal;not null;default:0" json:"reinvestmentPrice"`
	ReinvestedShares  decimal.Decimal `gorm:"type:decimal;not null;default:0" json:"reinvestedShares"`
	HoldingLotID      *uuid.UUID      `gorm:"type:uuid" json:"holdingLotId,omitempty"`
	FundTxID          uuid.UUID       `gorm:"type:uuid;not null" json:"fundTxId"`
	Note              string          `gorm:"size:500;not null;default:''" json:"note,omitempty"`
	ExternalID        string          `gorm:"size:128;not null;default:'';comment:外部同步唯一ID" json:"externalId,omitempty"`
	CreatedAt         time.Time       `gorm:"autoCreateTime;timestamptz" json:"createdAt"`
	UpdatedAt         time.Time       `gorm:"autoUpdateTime;timestamptz" json:"updatedAt"`
}

func (Dividend) TableName() string { return "dividend_events" }
