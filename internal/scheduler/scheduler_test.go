package scheduler

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/testdb"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var schedulerTestSuite = testdb.NewSuite("sched", func(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.Portfolio{},
		&models.Account{},
		&models.AccountSyncConfig{},
		&models.Holding{},
		&models.HoldingLot{},
		&models.Dividend{},
		&models.Setting{},
		&models.User{},
		&models.PortfolioRecord{},
		&models.AvailableFund{},
		&models.FundTransaction{},
	)
})

func TestMain(m *testing.M) {
	code := m.Run()
	schedulerTestSuite.Close()
	os.Exit(code)
}

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return schedulerTestSuite.DB(t)
}

func setupTestRouter(t *testing.T, db *gorm.DB) *marketsource.Router {
	t.Helper()
	r := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})
	t.Cleanup(r.Close)
	return r
}

func TestPriceScheduler_StopIdempotent(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	s.Stop()
	s.Stop()
	if !s.stopped {
		t.Error("expected scheduler to be stopped after double Stop")
	}
}

func TestPriceScheduler_TriggerSyncForPortfolio(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	t.Cleanup(s.Stop)

	if !s.TriggerSyncForPortfolio(uuid.MustParse("00000000-0000-0000-0000-000000000001"), uuid.MustParse("00000000-0000-0000-0000-000000000010")) {
		t.Error("expected first trigger to succeed")
	}
}

func TestPriceScheduler_TriggerSyncRejectedAfterStop(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	s.Stop()

	userID := uuid.New()
	portfolioID := uuid.New()
	if s.TriggerSyncForPortfolio(userID, portfolioID) {
		t.Fatal("expected TriggerSyncForPortfolio to return false after Stop")
	}
	if _, ok := s.TriggerSyncForPortfolioSync(userID, portfolioID); ok {
		t.Fatal("expected TriggerSyncForPortfolioSync to return false after Stop")
	}
	s.mu.RLock()
	count := len(s.states)
	s.mu.RUnlock()
	if count != 0 {
		t.Fatalf("expected no state created after Stop, got %d", count)
	}
}

func TestPriceScheduler_ConcurrentTriggerSync_NoDuplicateStates(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	t.Cleanup(s.Stop)

	const goroutines = 100
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			s.TriggerSyncForPortfolio(uuid.MustParse("00000000-0000-0000-0000-000000000099"), uuid.MustParse("00000000-0000-0000-0000-000000000099"))
		}()
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	_, exists := s.states[syncKey(uuid.MustParse("00000000-0000-0000-0000-000000000099"), uuid.MustParse("00000000-0000-0000-0000-000000000099"))]
	s.mu.RUnlock()

	if count != 1 {
		t.Errorf("expected exactly 1 state entry, got %d (race condition!)", count)
	}
	if !exists {
		t.Error("expected state entry to exist")
	}
}

func TestPriceScheduler_ConcurrentTriggerSyncForPortfolioSync_NoDuplicateStates(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	t.Cleanup(s.Stop)

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			s.TriggerSyncForPortfolioSync(uuid.MustParse("00000000-0000-0000-0000-000000000088"), uuid.MustParse("00000000-0000-0000-0000-000000000088"))
		}()
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	s.mu.RUnlock()

	if count != 1 {
		t.Errorf("expected exactly 1 state entry, got %d (race condition!)", count)
	}
}

func TestPriceScheduler_ConcurrentDifferentPortfolios(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	t.Cleanup(s.Stop)

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			id := uuid.MustParse(fmt.Sprintf("00000000-0000-0000-0000-%012d", idx%26+1))
			s.TriggerSyncForPortfolio(id, id)
		}(i)
	}

	wg.Wait()

	s.mu.RLock()
	count := len(s.states)
	s.mu.RUnlock()

	if count > 26 {
		t.Errorf("expected at most 26 unique entries, got %d", count)
	}
}

func TestPriceScheduler_TriggerSyncForPortfolioSync_ReturnsFalseWhenBusy(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	t.Cleanup(s.Stop)

	userID := uuid.New()
	portfolioID := uuid.New()
	key := syncKey(userID, portfolioID)

	s.mu.Lock()
	s.states[key] = &syncState{syncing: true}
	s.mu.Unlock()

	status, ok := s.TriggerSyncForPortfolioSync(userID, portfolioID)
	if ok {
		t.Fatal("expected ok=false when portfolio is already syncing")
	}
	if !status.Syncing {
		t.Fatal("expected Syncing=true in returned status")
	}
}

func TestPriceScheduler_StopPortfolioAndStopUser(t *testing.T) {
	db := setupTestDB(t)
	s := New(db, setupTestRouter(t, db))
	s.Stop()

	userA := uuid.New()
	userB := uuid.New()
	p1 := uuid.New()
	p2 := uuid.New()
	p3 := uuid.New()

	s.mu.Lock()
	s.states[syncKey(userA, p1)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.states[syncKey(userA, p2)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.states[syncKey(userB, p3)] = &syncState{timer: time.AfterFunc(time.Hour, func() {})}
	s.mu.Unlock()

	s.StopPortfolio(userA, p1)
	s.mu.RLock()
	_, p1Exists := s.states[syncKey(userA, p1)]
	_, p2Exists := s.states[syncKey(userA, p2)]
	s.mu.RUnlock()
	if p1Exists || !p2Exists {
		t.Fatalf("expected only p1 removed, p1=%v p2=%v", p1Exists, p2Exists)
	}

	s.StopUser(userA)
	s.mu.RLock()
	_, p2After := s.states[syncKey(userA, p2)]
	_, p3After := s.states[syncKey(userB, p3)]
	s.mu.RUnlock()
	if p2After || !p3After {
		t.Fatalf("expected userA states removed and userB kept, p2=%v p3=%v", p2After, p3After)
	}
	s.StopUser(userB)
}

type countingQuoteSource struct {
	prices map[string]decimal.Decimal
	calls  atomic.Int32
}

func (c *countingQuoteSource) Name() string               { return "eastmoney" }
func (c *countingQuoteSource) SupportedMarkets() []string { return []string{"US"} }
func (c *countingQuoteSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	c.calls.Add(1)
	price, ok := c.prices[symbol]
	if !ok {
		return nil, fmt.Errorf("unknown symbol %s", symbol)
	}
	return &marketsource.Quote{Symbol: symbol, Price: price, Currency: "USD"}, nil
}
func (c *countingQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, marketsource.ErrNotSupported
}

func TestPriceScheduler_SyncDeduplicatesTargetsAndBatchUpdates(t *testing.T) {
	db := setupTestDB(t)
	src := &countingQuoteSource{
		prices: map[string]decimal.Decimal{
			"AAPL": decimal.RequireFromString("200.5"),
			"MSFT": decimal.RequireFromString("400"),
		},
	}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"eastmoney": src})
	t.Cleanup(router.Close)

	s := New(db, router)
	t.Cleanup(s.Stop)

	userID := uuid.New()
	portfolioID := uuid.New()
	acc1 := uuid.New()
	acc2 := uuid.New()

	h1 := models.Holding{ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AccountID: acc1, AssetId: "stocks", Symbol: "AAPL", Name: "Apple", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(10)}
	h2 := models.Holding{ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AccountID: acc2, AssetId: "stocks", Symbol: "AAPL", Name: "Apple", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(20)}
	h3 := models.Holding{ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AccountID: acc1, AssetId: "stocks", Symbol: "MSFT", Name: "Microsoft", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(5)}
	for _, h := range []models.Holding{h1, h2, h3} {
		if err := db.Create(&h).Error; err != nil {
			t.Fatalf("create holding: %v", err)
		}
	}

	status, ok := s.TriggerSyncForPortfolioSync(userID, portfolioID)
	if !ok {
		t.Fatal("expected sync to run")
	}
	if status.LastSyncErr != "" {
		t.Fatalf("unexpected sync error: %s", status.LastSyncErr)
	}
	if got := src.calls.Load(); got != 2 {
		t.Fatalf("expected 2 deduplicated quote fetches (AAPL + MSFT), got %d", got)
	}

	var updated []models.Holding
	if err := db.Where("portfolio_id = ?", portfolioID).Find(&updated).Error; err != nil {
		t.Fatalf("query updated holdings: %v", err)
	}
	byID := make(map[uuid.UUID]models.Holding, len(updated))
	for _, h := range updated {
		byID[h.ID] = h
	}
	if !byID[h1.ID].Price.Equal(decimal.RequireFromString("200.5")) || !byID[h1.ID].Value.Equal(decimal.RequireFromString("2005")) {
		t.Fatalf("unexpected h1 after batch update: price=%s value=%s", byID[h1.ID].Price, byID[h1.ID].Value)
	}
	if !byID[h2.ID].Price.Equal(decimal.RequireFromString("200.5")) || !byID[h2.ID].Value.Equal(decimal.RequireFromString("4010")) {
		t.Fatalf("unexpected h2 after batch update: price=%s value=%s", byID[h2.ID].Price, byID[h2.ID].Value)
	}
	if !byID[h3.ID].Price.Equal(decimal.NewFromInt(400)) || !byID[h3.ID].Value.Equal(decimal.NewFromInt(2000)) {
		t.Fatalf("unexpected h3 after batch update: price=%s value=%s", byID[h3.ID].Price, byID[h3.ID].Value)
	}
}

func TestPriceScheduler_BackfillsRawSymbolNameOnly(t *testing.T) {
	db := setupTestDB(t)
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{
		"sina": &namedStubQuoteSource{
			name: "sina",
			quotes: map[string]*marketsource.Quote{
				"US|QQQM.US": {Symbol: "QQQM.US", Name: "QQQM", Price: decimal.RequireFromString("280.38"), Currency: "USD"},
				"US|AAPL.US": {Symbol: "AAPL.US", Name: "AAPL", Price: decimal.RequireFromString("230"), Currency: "USD"},
			},
		},
		"yahoo": &namedStubQuoteSource{
			name: "yahoo",
			quotes: map[string]*marketsource.Quote{
				"US|QQQM.US": {Symbol: "QQQM.US", Name: "Invesco NASDAQ 100 ETF", Price: decimal.RequireFromString("280.38"), Currency: "USD"},
				"US|AAPL.US": {Symbol: "AAPL.US", Name: "Apple Inc.", Price: decimal.RequireFromString("230"), Currency: "USD"},
			},
		},
	})
	t.Cleanup(router.Close)

	s := New(db, router)
	t.Cleanup(s.Stop)

	userID := uuid.New()
	portfolioID := uuid.New()
	accID := uuid.New()

	rawHolding := models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AccountID: accID,
		AssetId: "stocks", Symbol: "QQQM.US", Name: "QQQM", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(4),
	}
	namedHolding := models.Holding{
		ID: uuid.New(), UserID: userID, PortfolioID: portfolioID, AccountID: accID,
		AssetId: "stocks", Symbol: "AAPL.US", Name: "苹果公司自定义名", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(2),
	}
	if err := db.Create(&rawHolding).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&namedHolding).Error; err != nil {
		t.Fatal(err)
	}

	status, ok := s.TriggerSyncForPortfolioSync(userID, portfolioID)
	if !ok || status.LastSyncErr != "" {
		t.Fatalf("price sync failed: ok=%v status=%+v", ok, status)
	}

	var gotRaw, gotNamed models.Holding
	if err := db.First(&gotRaw, "id = ?", rawHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&gotNamed, "id = ?", namedHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotRaw.Name != "Invesco NASDAQ 100 ETF" || !gotRaw.Price.Equal(decimal.RequireFromString("280.38")) {
		t.Fatalf("expected raw holding upgraded with name and price, got name=%q price=%s", gotRaw.Name, gotRaw.Price)
	}
	if gotNamed.Name != "苹果公司自定义名" || !gotNamed.Price.Equal(decimal.NewFromInt(230)) {
		t.Fatalf("expected descriptive name preserved, got name=%q price=%s", gotNamed.Name, gotNamed.Price)
	}
}
