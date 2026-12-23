package notifications

import (
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/testdb"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubFXSource struct {
	rate decimal.Decimal
	err  error
}

func (s stubFXSource) Name() string               { return "stub" }
func (s stubFXSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (s stubFXSource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, errors.New("not implemented")
}
func (s stubFXSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	if s.err != nil {
		return decimal.Zero, s.err
	}
	return s.rate, nil
}

var notifTestSuite = testdb.NewSuite("notif", func(db *gorm.DB) error {
	return db.AutoMigrate(&models.Portfolio{}, &models.Holding{}, &models.AvailableFund{}, &models.FundTransaction{}, &models.Setting{})
})

func TestMain(m *testing.M) {
	code := m.Run()
	notifTestSuite.Close()
	os.Exit(code)
}

func setupNotificationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return notifTestSuite.DB(t)
}

func TestParseTargetPcts_DefaultsAndNormalization(t *testing.T) {
	defaults := ParseTargetPcts(nil)
	for _, id := range AssetOrder {
		if !defaults[id].Equal(decimal.NewFromInt(25)) {
			t.Fatalf("expected default 25 for %s, got %s", id, defaults[id])
		}
	}

	normalized := ParseTargetPcts(map[string]string{
		"targetStocks":      "60",
		"targetBonds":       "60",
		"targetCash":        "0",
		"targetCommodities": "0",
	})
	if !normalized["stocks"].Equal(decimal.NewFromInt(50)) || !normalized["bonds"].Equal(decimal.NewFromInt(50)) {
		t.Fatalf("expected 50/50 normalized target, got %+v", normalized)
	}
}

func TestBuildDriftSnapshot_WithFXAndFunds(t *testing.T) {
	db := setupNotificationTestDB(t)
	userID := uuid.New()
	pid := uuid.New()
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: pid,
		AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
		Value: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: userID, PortfolioID: pid,
		Currency: "CNY", Amount: decimal.NewFromInt(300),
	}).Error; err != nil {
		t.Fatal(err)
	}

	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{
		"sina": stubFXSource{rate: decimal.NewFromInt(7)},
	})
	snap, err := BuildDriftSnapshot(db, router, userID, pid, map[string]string{"displayCurrency": "CNY"}, true)
	if err != nil {
		t.Fatalf("BuildDriftSnapshot failed: %v", err)
	}
	// Total = 100*7 + 300 = 1000; stocks = 700 (70% vs target 25% => diff +45%)
	if !snap.Total.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("expected total 1000, got %s", snap.Total)
	}
	if len(snap.Items) != 4 {
		t.Fatalf("expected 4 asset items, got %d", len(snap.Items))
	}
	if snap.Items[0].Alert.AssetName != "股票" || snap.Items[0].Alert.Pct != "70.0" || snap.Items[0].Alert.Diff != "45.0" {
		t.Fatalf("unexpected stocks drift item: %+v", snap.Items[0])
	}
}

func TestBuildSummaryData_NonMutatingAndStrictFX(t *testing.T) {
	db := setupNotificationTestDB(t)
	userID := uuid.New()
	pid := uuid.New()
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: userID, PortfolioID: pid,
		Type: "transfer_in", Amount: decimal.NewFromInt(500), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}

	holdings := []models.Holding{{
		ID: uuid.New(), UserID: userID, PortfolioID: pid,
		AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
		Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(80),
	}}

	failRouter := marketsource.NewRouter(db, map[string]marketsource.MarketSource{
		"sina": stubFXSource{err: errors.New("fx down")},
	})
	if _, err := BuildSummaryData(db, failRouter, userID, pid, map[string]string{"displayCurrency": "CNY"}, holdings, time.Now(), true, true); err == nil {
		t.Fatal("expected error when strictFX=true and FX fails")
	}

	// strictFX=false should succeed without mutating caller's slice.
	nonStrict, err := BuildSummaryData(db, failRouter, userID, pid, map[string]string{"displayCurrency": "CNY"}, holdings, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), false, false)
	if err != nil {
		t.Fatalf("expected non-strict summary to succeed, got %v", err)
	}
	if nonStrict.Total != "100.00" || nonStrict.Principal != "500.00" || nonStrict.PnL != "-80.00" {
		t.Fatalf("unexpected non-strict summary values: %+v", nonStrict)
	}
	if len(nonStrict.Assets[0].Holdings) != 0 {
		t.Fatalf("expected no nested holdings when includeHoldings=false")
	}

	okRouter := marketsource.NewRouter(db, map[string]marketsource.MarketSource{
		"sina": stubFXSource{rate: decimal.NewFromInt(7)},
	})
	data, err := BuildSummaryData(db, okRouter, userID, pid, map[string]string{"displayCurrency": "CNY"}, holdings, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), true, true)
	if err != nil {
		t.Fatalf("unexpected strict summary error: %v", err)
	}
	if data.Total != "700.00" || data.PnL != "40.00" || len(data.Assets[0].Holdings) != 1 {
		t.Fatalf("unexpected strict summary data: %+v", data)
	}
	if !holdings[0].Value.Equal(decimal.NewFromInt(100)) || !holdings[0].Cost.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("caller holdings slice was mutated: value=%s cost=%s", holdings[0].Value, holdings[0].Cost)
	}
}

func TestClientCache_ReuseInvalidateAndDelete(t *testing.T) {
	cache := NewClientCache[string, int]()
	builds := 0
	build := func() (int, error) {
		builds++
		return builds, nil
	}

	v1, err := cache.GetOrCreate("k", "tok1", build)
	if err != nil || v1 != 1 {
		t.Fatalf("expected build 1, got %d (%v)", v1, err)
	}
	v2, err := cache.GetOrCreate("k", "tok1", build)
	if err != nil || v2 != 1 || builds != 1 {
		t.Fatalf("expected cache hit returning 1 with builds=1, got %d builds=%d (%v)", v2, builds, err)
	}
	v3, err := cache.GetOrCreate("k", "tok2", build)
	if err != nil || v3 != 2 || builds != 2 {
		t.Fatalf("expected rebuild on new credKey, got %d builds=%d (%v)", v3, builds, err)
	}
	cache.Delete("k")
	v4, err := cache.GetOrCreate("k", "tok2", build)
	if err != nil || v4 != 3 || builds != 3 {
		t.Fatalf("expected rebuild after Delete, got %d builds=%d (%v)", v4, builds, err)
	}
}
