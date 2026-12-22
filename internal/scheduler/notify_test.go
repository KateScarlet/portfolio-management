package scheduler

import (
	"fmt"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/notifications"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type fakeChannel struct {
	name          string
	enabled       bool
	priceEnabled  bool
	driftEnabled  bool
	summaryOn     bool
	threshold     decimal.Decimal
	priceAlerts   [][]notifications.PriceAlert
	driftAlerts   [][]notifications.DriftAlert
	summaries     []notifications.SummaryData
	summaryChecks []time.Time
}

func (f *fakeChannel) Name() string { return f.name }
func (f *fakeChannel) IsEnabled(userID, portfolioID uuid.UUID, db *gorm.DB) bool {
	return f.enabled
}
func (f *fakeChannel) IsPriceAlertEnabled(settings map[string]string) bool {
	if settings[f.name+"PriceAlert"] == "false" {
		return false
	}
	return f.priceEnabled
}
func (f *fakeChannel) IsDriftAlertEnabled(settings map[string]string) bool {
	if settings[f.name+"DriftAlert"] == "false" {
		return false
	}
	return f.driftEnabled
}
func (f *fakeChannel) PriceThreshold(settings map[string]string) decimal.Decimal {
	if v := settings[f.name+"PriceThreshold"]; v != "" {
		if d, err := decimal.NewFromString(v); err == nil {
			return d
		}
	}
	return f.threshold
}
func (f *fakeChannel) ShouldSendSummary(userID, portfolioID uuid.UUID, lastTime, now time.Time, db *gorm.DB) bool {
	f.summaryChecks = append(f.summaryChecks, lastTime)
	return f.summaryOn && lastTime.IsZero()
}
func (f *fakeChannel) SendPriceAlert(userID, portfolioID uuid.UUID, portfolioName string, alerts []notifications.PriceAlert, db *gorm.DB) error {
	f.priceAlerts = append(f.priceAlerts, alerts)
	return nil
}
func (f *fakeChannel) SendDriftAlert(userID, portfolioID uuid.UUID, portfolioName string, alerts []notifications.DriftAlert, db *gorm.DB) error {
	f.driftAlerts = append(f.driftAlerts, alerts)
	return nil
}
func (f *fakeChannel) SendSummary(userID, portfolioID uuid.UUID, portfolioName string, data notifications.SummaryData, db *gorm.DB) error {
	f.summaries = append(f.summaries, data)
	return nil
}

type failingFXSource struct{}

func (failingFXSource) Name() string               { return "fail" }
func (failingFXSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (failingFXSource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, fmt.Errorf("not supported")
}
func (failingFXSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, fmt.Errorf("fx unavailable")
}

func TestNotifier_PerChannelTogglesThresholdsAndSummaryTimestamps(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&models.AvailableFund{}, &models.FundTransaction{}); err != nil {
		t.Fatal(err)
	}

	userID := uuid.New()
	portfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{ID: portfolioID, UserID: userID, Name: "USD组合"}).Error; err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"displayCurrency":        "USD",
		"telegramPriceAlert":     "false",
		"telegramPriceThreshold": "10",
		"barkPriceAlert":         "true",
		"barkPriceThreshold":     "3",
	} {
		if err := db.Create(&models.Setting{Key: k, Value: v, UserID: userID, PortfolioID: portfolioID}).Error; err != nil {
			t.Fatal(err)
		}
	}

	tg := &fakeChannel{name: "telegram", enabled: true, priceEnabled: true, driftEnabled: true, summaryOn: true, threshold: decimal.NewFromInt(10)}
	bk := &fakeChannel{name: "bark", enabled: true, priceEnabled: true, driftEnabled: true, summaryOn: false, threshold: decimal.NewFromInt(3)}

	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": failingFXSource{}})
	n := NewNotifier(db, router)
	n.channels = []notifications.Channel{tg, bk}

	holdings := []models.Holding{{
		ID:          uuid.New(),
		UserID:      userID,
		PortfolioID: portfolioID,
		AssetId:     "stocks",
		Symbol:      "AAPL.US",
		Name:        "Apple",
		Currency:    "USD",
		Shares:      decimal.NewFromInt(1),
		Price:       decimal.NewFromInt(100),
		Value:       decimal.NewFromInt(100),
		Cost:        decimal.NewFromInt(80),
	}}

	// First sync seeds prevPrices and sends summary to telegram only (bark summaryOn=false)
	n.NotifyAfterSync(userID, portfolioID, holdings, map[string]decimal.Decimal{"AAPL.US": decimal.NewFromInt(100)})
	if len(tg.summaries) != 1 {
		t.Fatalf("expected telegram summary once, got %d", len(tg.summaries))
	}
	if tg.summaries[0].CurrencySymbol != "$" {
		t.Fatalf("expected USD currency symbol '$', got %q", tg.summaries[0].CurrencySymbol)
	}
	if len(bk.summaries) != 0 {
		t.Fatalf("expected no bark summary yet, got %d", len(bk.summaries))
	}

	// Enable bark summary later: telegram's lastSummaryTime must NOT block bark!
	bk.summaryOn = true
	// +5% price move: exceeds bark threshold (3%), blocked by telegramPriceAlert=false
	n.NotifyAfterSync(userID, portfolioID, holdings, map[string]decimal.Decimal{"AAPL.US": decimal.NewFromInt(105)})
	if len(tg.priceAlerts) != 0 {
		t.Fatalf("expected telegram price alert disabled, got %d", len(tg.priceAlerts))
	}
	if len(bk.priceAlerts) != 1 {
		t.Fatalf("expected bark price alert once, got %d", len(bk.priceAlerts))
	}
	if len(bk.summaries) != 1 {
		t.Fatalf("expected bark summary independently of telegram timestamp, got %d", len(bk.summaries))
	}
	if len(tg.summaries) != 1 {
		t.Fatalf("expected telegram summary not resent, got %d", len(tg.summaries))
	}
}

func TestNotifier_AbortsSummaryOnFXFailure(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&models.AvailableFund{}, &models.FundTransaction{}); err != nil {
		t.Fatal(err)
	}

	userID := uuid.New()
	portfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{ID: portfolioID, UserID: userID, Name: "MultiFX"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Setting{Key: "displayCurrency", Value: "CNY", UserID: userID, PortfolioID: portfolioID}).Error; err != nil {
		t.Fatal(err)
	}

	tg := &fakeChannel{name: "telegram", enabled: true, priceEnabled: false, driftEnabled: false, summaryOn: true}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": failingFXSource{}})
	n := NewNotifier(db, router)
	n.channels = []notifications.Channel{tg}

	holdings := []models.Holding{{
		ID:          uuid.New(),
		UserID:      userID,
		PortfolioID: portfolioID,
		AssetId:     "stocks",
		Symbol:      "AAPL.US",
		Name:        "Apple",
		Currency:    "USD",
		Value:       decimal.NewFromInt(100),
		Cost:        decimal.NewFromInt(80),
	}}

	n.NotifyAfterSync(userID, portfolioID, holdings, map[string]decimal.Decimal{})
	if len(tg.summaries) != 0 {
		t.Fatalf("expected summary aborted when FX conversion fails, got %d", len(tg.summaries))
	}
	if !holdings[0].Value.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected caller holdings slice not to be mutated, got %s", holdings[0].Value)
	}
}
