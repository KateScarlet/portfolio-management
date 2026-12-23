package snapshot

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type countingFXSource struct {
	rates map[string]decimal.Decimal
	calls atomic.Int64
}

func (c *countingFXSource) Name() string               { return "sina" }
func (c *countingFXSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (c *countingFXSource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, errors.New("not implemented")
}
func (c *countingFXSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	c.calls.Add(1)
	rate, ok := c.rates[pair]
	if !ok {
		return decimal.Zero, fmt.Errorf("missing rate for %s", pair)
	}
	return rate, nil
}

func setupSnapshotTestDB(t *testing.T) (*gorm.DB, uuid.UUID, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		dsn = "postgres://localhost:5432/portfolio_test?sslmode=disable"
	}
	adminDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	adminSQLDB, err := adminDB.DB()
	if err != nil {
		t.Fatal(err)
	}

	schema := "test_snap_" + uuid.New().String()
	if err := adminDB.Exec(fmt.Sprintf(`CREATE SCHEMA %q`, schema)).Error; err != nil {
		adminSQLDB.Close() //nolint:errcheck // best effort
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort
		adminSQLDB.Close()                                          //nolint:errcheck // best effort
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{})
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort
		adminSQLDB.Close()                                          //nolint:errcheck // best effort
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // best effort
		adminSQLDB.Close()                                          //nolint:errcheck // best effort
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB.Close()                                               //nolint:errcheck // test cleanup
		adminDB.Exec(fmt.Sprintf(`DROP SCHEMA %q CASCADE`, schema)) //nolint:errcheck // test cleanup
		adminSQLDB.Close()                                          //nolint:errcheck // test cleanup
	})

	if err := db.AutoMigrate(
		&models.User{},
		&models.Portfolio{},
		&models.Holding{},
		&models.AvailableFund{},
		&models.FundTransaction{},
		&models.PortfolioRecord{},
		&models.Setting{},
	); err != nil {
		t.Fatal(err)
	}

	userID := uuid.New()
	portfolioID := uuid.New()
	if err := db.Create(&models.User{ID: userID, Username: "snap_" + userID.String()[:8]}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Portfolio{ID: portfolioID, UserID: userID, Name: "Main"}).Error; err != nil {
		t.Fatal(err)
	}
	return db, userID, portfolioID
}

func TestCreate_EmptyPortfolio(t *testing.T) {
	db, userID, portfolioID := setupSnapshotTestDB(t)
	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{})

	_, err := Create(context.Background(), db, router, CreateInput{
		UserID:      userID,
		PortfolioID: portfolioID,
		Source:      SourceAuto,
	})
	if !errors.Is(err, ErrEmptyPortfolio) {
		t.Fatalf("expected ErrEmptyPortfolio, got %v", err)
	}
}

func TestCreate_MultiCurrencyFXCachingAndSources(t *testing.T) {
	db, userID, portfolioID := setupSnapshotTestDB(t)

	// Two USD holdings, one zero-value EUR holding (must skip FX), USD available funds, and USD transfer_in/out.
	holdings := []models.Holding{
		{
			ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "stocks",
			Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
			Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(800),
		},
		{
			ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "bonds",
			Symbol: "TLT.US", Name: "Treasury", Currency: "USD",
			Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(500), Cost: decimal.NewFromInt(450),
		},
		{
			ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AssetId: "stocks",
			Symbol: "SAP.DE", Name: "ZeroEUR", Currency: "EUR",
			Shares: decimal.Zero, Price: decimal.Zero, Value: decimal.Zero, Cost: decimal.Zero,
		},
	}
	for i := range holdings {
		if err := db.Create(&holdings[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, Currency: "USD", Amount: decimal.NewFromInt(200),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, Type: "transfer_in", Currency: "USD", Amount: decimal.NewFromInt(1500),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, Type: "transfer_out", Currency: "USD", Amount: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}

	fx := &countingFXSource{rates: map[string]decimal.Decimal{"USDCNY": decimal.NewFromInt(7)}}
	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{"sina": fx})

	fixedTime := time.Date(2026, 6, 15, 21, 0, 0, 0, time.UTC)
	rec, err := Create(context.Background(), db, router, CreateInput{
		UserID:          userID,
		PortfolioID:     portfolioID,
		DisplayCurrency: "CNY",
		Source:          SourceAuto,
		Timestamp:       fixedTime,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if rec.Source != SourceAuto {
		t.Errorf("expected source=%q, got %q", SourceAuto, rec.Source)
	}
	if rec.Currency != "CNY" {
		t.Errorf("expected currency CNY, got %q", rec.Currency)
	}
	if !rec.Timestamp.Equal(fixedTime) {
		t.Errorf("expected timestamp %s, got %s", fixedTime, rec.Timestamp)
	}
	// Total = (1000 + 500 + 200) * 7 = 11900
	if !rec.Total.Equal(decimal.NewFromInt(11900)) {
		t.Errorf("expected total 11900, got %s", rec.Total)
	}
	// Principal = (1500 - 100) * 7 = 9800
	if !rec.Principal.Equal(decimal.NewFromInt(9800)) {
		t.Errorf("expected principal 9800, got %s", rec.Principal)
	}
	if !rec.Assets["stocks"].Equal(decimal.NewFromInt(7000)) || !rec.Assets["bonds"].Equal(decimal.NewFromInt(3500)) {
		t.Errorf("unexpected assets breakdown: %+v", rec.Assets)
	}
	// Only positive-value holdings captured in original currency
	if len(rec.Holdings) != 2 {
		t.Fatalf("expected 2 positive holding snapshots, got %d", len(rec.Holdings))
	}
	for _, h := range rec.Holdings {
		if h.Currency != "USD" {
			t.Errorf("expected original currency USD in holding snapshot, got %q", h.Currency)
		}
	}
	if calls := fx.calls.Load(); calls != 1 {
		t.Errorf("expected FX rate source to be called exactly once due to caching, got %d", calls)
	}

	// Default source should be manual
	manualRec, err := Create(context.Background(), db, router, CreateInput{
		UserID:      userID,
		PortfolioID: portfolioID,
	})
	if err != nil {
		t.Fatalf("manual Create failed: %v", err)
	}
	if manualRec.Source != SourceManual {
		t.Errorf("expected default source=%q, got %q", SourceManual, manualRec.Source)
	}
}
