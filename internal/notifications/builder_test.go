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
	return db.AutoMigrate(&models.Portfolio{}, &models.Account{}, &models.Holding{}, &models.AvailableFund{}, &models.FundTransaction{}, &models.Setting{})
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
		want := decimal.Zero
		if models.IsCoreDefaultAsset(id) {
			want = decimal.NewFromInt(25)
		}
		if !defaults[id].Equal(want) {
			t.Fatalf("expected default %s for %s, got %s", want, id, defaults[id])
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

	extended := ParseTargetPcts(map[string]string{
		"targetStocks":     "40",
		"targetBonds":      "20",
		"targetCash":       "10",
		"targetGold":       "10",
		"targetCrypto":     "10",
		"targetRealEstate": "5",
		"targetOther":      "5",
	})
	if !extended["commodities"].Equal(decimal.NewFromInt(10)) ||
		!extended["crypto"].Equal(decimal.NewFromInt(10)) ||
		!extended["real_estate"].Equal(decimal.NewFromInt(5)) ||
		!extended["other"].Equal(decimal.NewFromInt(5)) {
		t.Fatalf("unexpected extended target percentages: %+v", extended)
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
	t.Cleanup(router.Close)
	snap, err := BuildDriftSnapshot(db, router, userID, pid, map[string]string{"displayCurrency": "CNY"}, true)
	if err != nil {
		t.Fatalf("BuildDriftSnapshot failed: %v", err)
	}
	// Total = 100*7 + 300 = 1000; stocks = 700 (70% vs target 25% => diff +45%)
	if !snap.Total.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("expected total 1000, got %s", snap.Total)
	}
	if len(snap.Items) != 4 {
		t.Fatalf("expected 4 asset items when optional classes are zero/untargeted, got %d", len(snap.Items))
	}
	if snap.Items[0].Alert.AssetName != "股票" || snap.Items[0].Alert.Pct != "70.0" || snap.Items[0].Alert.Diff != "45.0" {
		t.Fatalf("unexpected stocks drift item: %+v", snap.Items[0])
	}

	// Adding a crypto holding should include crypto in drift snapshot.
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: pid,
		AssetId: models.AssetCrypto, Symbol: "BTC.CC", Name: "Bitcoin", Currency: "USD",
		Value: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}
	snap2, err := BuildDriftSnapshot(db, router, userID, pid, map[string]string{"displayCurrency": "CNY", "targetCrypto": "10"}, true)
	if err != nil {
		t.Fatalf("BuildDriftSnapshot with crypto failed: %v", err)
	}
	if len(snap2.Items) != 5 {
		t.Fatalf("expected 5 asset items when crypto is held/targeted, got %d", len(snap2.Items))
	}
	if snap2.Items[4].Alert.AssetName != "加密货币" {
		t.Fatalf("expected 加密货币 item, got %+v", snap2.Items[4])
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
	t.Cleanup(failRouter.Close)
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
	t.Cleanup(okRouter.Close)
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

func TestBuildSummaryData_ExcludesLiquidatedHoldings(t *testing.T) {
	db := setupNotificationTestDB(t)
	userID := uuid.New()
	pid := uuid.New()
	router := marketsource.NewRouter(db, nil)
	t.Cleanup(router.Close)

	holdings := []models.Holding{
		{
			ID: uuid.New(), UserID: userID, PortfolioID: pid,
			AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Currency: "CNY",
			Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1200), Cost: decimal.NewFromInt(1000),
		},
		{
			// Liquidated at a loss: shares=0, value=0, residual net-investment cost=300.
			ID: uuid.New(), UserID: userID, PortfolioID: pid,
			AssetId: "stocks", Symbol: "LOSS.US", Name: "ClosedLoss", Currency: "CNY",
			Shares: decimal.Zero, Value: decimal.Zero, Cost: decimal.NewFromInt(300),
		},
	}

	data, err := BuildSummaryData(db, router, userID, pid, map[string]string{"displayCurrency": "CNY"}, holdings, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), true, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(data.Assets) == 0 || len(data.Assets[0].Holdings) != 1 {
		t.Fatalf("expected only 1 active holding in summary, got %+v", data.Assets)
	}
	if data.Assets[0].Holdings[0].Name != "Apple" {
		t.Fatalf("expected active holding Apple, got %+v", data.Assets[0].Holdings[0])
	}
}
