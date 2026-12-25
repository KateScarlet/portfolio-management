package scheduler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const testAccountSyncKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type mockSyncProvider struct {
	id     string
	meta   accountsync.ProviderMeta
	syncFn func(ctx context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error)
}

func (m *mockSyncProvider) ID() string { return m.id }
func (m *mockSyncProvider) Meta() accountsync.ProviderMeta {
	if m.meta.ID != "" {
		return m.meta
	}
	return accountsync.ProviderMeta{
		ID:          m.id,
		DisplayName: "Mock Provider",
		CredentialFields: []accountsync.CredentialFieldSpec{
			{Key: "apiKey", Label: "API Key", Required: true, Secret: false},
			{Key: "apiSecret", Label: "API Secret", Required: true, Secret: true},
		},
	}
}
func (m *mockSyncProvider) Validate(_ context.Context, creds accountsync.Credentials) (accountsync.Credentials, error) {
	return creds, nil
}
func (m *mockSyncProvider) Sync(ctx context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error) {
	if m.syncFn != nil {
		return m.syncFn(ctx, mode, creds, cursor)
	}
	return &accountsync.SyncPayload{}, nil
}

func mustTestCipher(t *testing.T) *accountsync.Cipher {
	t.Helper()
	c, err := accountsync.NewCipher(testAccountSyncKeyHex)
	if err != nil {
		t.Fatalf("NewCipher failed: %v", err)
	}
	return c
}

func seedAPIAccount(t *testing.T, db *gorm.DB, cipher *accountsync.Cipher, providerID string, creds accountsync.Credentials, status string, interval int, enabled bool) (uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	userID := uuid.New()
	pid := uuid.New()
	accID := uuid.New()

	if err := db.Create(&models.User{ID: userID, Username: "sync_" + userID.String()[:8]}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Portfolio{ID: pid, UserID: userID, Name: "Main"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Account{
		ID: accID, UserID: userID, Name: "Broker API", ManagementType: models.AccountManagementAPI,
	}).Error; err != nil {
		t.Fatal(err)
	}
	enc, err := cipher.EncryptCredentials(creds)
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.AccountSyncConfig{
		AccountID:            accID,
		UserID:               userID,
		Provider:             providerID,
		TargetPortfolioID:    pid,
		EncryptedCredentials: enc,
		CredentialsHint:      "init****hint",
		SyncMode:             models.AccountSyncModeSnapshot,
		SyncIntervalMinutes:  interval,
		Enabled:              enabled,
		Status:               status,
	}
	if err := db.Create(&cfg).Error; err != nil {
		t.Fatal(err)
	}
	return userID, pid, accID
}

func TestAccountSyncScheduler_StartRecoversStaleSyncing(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	_, _, accID := seedAPIAccount(t, db, cipher, "mock", accountsync.Credentials{"apiKey": "k1"}, models.AccountSyncStatusSyncing, 60, true)

	reg := accountsync.NewRegistry(&mockSyncProvider{id: "mock"})
	sched := NewAccountSyncScheduler(db, reg, cipher, nil)
	t.Cleanup(sched.Stop)

	var cfg models.AccountSyncConfig
	if err := db.First(&cfg, "account_id = ?", accID).Error; err != nil {
		t.Fatal(err)
	}
	if cfg.Status != models.AccountSyncStatusError || !strings.Contains(cfg.LastError, "服务重启中断") {
		t.Fatalf("expected stale syncing config recovered to error, got status=%q lastError=%q", cfg.Status, cfg.LastError)
	}

	sched.mu.RLock()
	_, scheduled := sched.entries[accID]
	sched.mu.RUnlock()
	if !scheduled {
		t.Fatal("expected enabled config with positive interval to be scheduled on Start")
	}
}

func TestAccountSyncScheduler_SyncNow_SuccessWithCursorAndCredentialRotation(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	eb := NewEventBus()
	t.Cleanup(eb.Close)

	userID, pid, accID := seedAPIAccount(t, db, cipher, "mock", accountsync.Credentials{
		"apiKey":    "oldkey12345678",
		"apiSecret": "oldsecret",
	}, models.AccountSyncStatusIdle, 0, false)

	eventsCh, unsub := eb.Subscribe(userID)
	defer unsub()

	provider := &mockSyncProvider{
		id: "mock",
		syncFn: func(_ context.Context, mode string, creds accountsync.Credentials, cursor string) (*accountsync.SyncPayload, error) {
			if creds["apiKey"] != "oldkey12345678" {
				return nil, errors.New("unexpected credentials")
			}
			return &accountsync.SyncPayload{
				Positions: []accountsync.SyncedPosition{
					{Symbol: "AAPL", Name: "Apple", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(200), CostPrice: decimal.NewFromInt(180)},
				},
				NextCursor: "cursor-v2",
				UpdatedCredentials: accountsync.Credentials{
					"apiKey":    "newkey98765432",
					"apiSecret": "newsecret",
				},
			}, nil
		},
	}

	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(provider), cipher, eb)
	t.Cleanup(sched.Stop)

	res, err := sched.SyncNow(context.Background(), userID, accID)
	if err != nil {
		t.Fatalf("SyncNow failed: %v", err)
	}
	if res.Created != 1 || res.Updated != 0 || res.Cleared != 0 {
		t.Fatalf("unexpected reconcile result: %+v", res)
	}

	var cfg models.AccountSyncConfig
	if err := db.First(&cfg, "account_id = ?", accID).Error; err != nil {
		t.Fatal(err)
	}
	if cfg.Status != models.AccountSyncStatusSuccess || cfg.Cursor != "cursor-v2" || cfg.LastSyncedAt == nil || cfg.LastError != "" {
		t.Fatalf("unexpected persisted config: %+v", cfg)
	}
	if cfg.CredentialsHint != "newk****5432" {
		t.Fatalf("expected rotated credentials hint newk****5432, got %q", cfg.CredentialsHint)
	}
	rotated, err := cipher.DecryptCredentials(cfg.EncryptedCredentials)
	if err != nil || rotated["apiKey"] != "newkey98765432" {
		t.Fatalf("expected rotated credentials persisted, got %+v err=%v", rotated, err)
	}

	// Verify SSE events: syncing -> success.
	ev1 := <-eventsCh
	ev2 := <-eventsCh
	d1, ok1 := ev1.Data.(AccountSyncUpdatedData)
	d2, ok2 := ev2.Data.(AccountSyncUpdatedData)
	if !ok1 || !ok2 || ev1.PortfolioID != pid.String() || d1.Status != models.AccountSyncStatusSyncing || d2.Status != models.AccountSyncStatusSuccess || d2.Created != 1 {
		t.Fatalf("unexpected SSE events: ev1=%+v ev2=%+v", ev1, ev2)
	}
}

func TestAccountSyncScheduler_SyncNow_PartialWarningsAndProviderFailure(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	userID, _, accID := seedAPIAccount(t, db, cipher, "mock", accountsync.Credentials{"apiKey": "k1"}, models.AccountSyncStatusIdle, 0, false)

	// Partial sync with warnings marks status as partial.
	partialProvider := &mockSyncProvider{
		id: "mock",
		syncFn: func(_ context.Context, _ string, _ accountsync.Credentials, _ string) (*accountsync.SyncPayload, error) {
			return &accountsync.SyncPayload{
				PartialSnapshot: true,
				Warnings:        []string{"margin API unavailable"},
			}, nil
		},
	}
	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(partialProvider), cipher, nil)
	t.Cleanup(sched.Stop)

	if _, err := sched.SyncNow(context.Background(), userID, accID); err != nil {
		t.Fatalf("expected partial sync to succeed without error, got %v", err)
	}
	var cfg models.AccountSyncConfig
	if err := db.First(&cfg, "account_id = ?", accID).Error; err != nil {
		t.Fatal(err)
	}
	if cfg.Status != models.AccountSyncStatusPartial || !strings.Contains(cfg.LastError, "margin API unavailable") {
		t.Fatalf("expected partial status with warning, got status=%q lastError=%q", cfg.Status, cfg.LastError)
	}

	// Provider error persists error status.
	partialProvider.syncFn = func(_ context.Context, _ string, _ accountsync.Credentials, _ string) (*accountsync.SyncPayload, error) {
		return nil, errors.New("upstream 503")
	}
	if _, err := sched.SyncNow(context.Background(), userID, accID); err == nil {
		t.Fatal("expected error when provider fails")
	}
	if err := db.First(&cfg, "account_id = ?", accID).Error; err != nil {
		t.Fatal(err)
	}
	if cfg.Status != models.AccountSyncStatusError || !strings.Contains(cfg.LastError, "upstream 503") {
		t.Fatalf("expected error status persisted, got status=%q lastError=%q", cfg.Status, cfg.LastError)
	}
}

func TestAccountSyncScheduler_SyncNow_ConcurrencyGuardAndAccountConvertedToManual(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	userID, _, accID := seedAPIAccount(t, db, cipher, "mock", accountsync.Credentials{"apiKey": "k1"}, models.AccountSyncStatusIdle, 0, false)

	started := make(chan struct{})
	release := make(chan struct{})
	provider := &mockSyncProvider{
		id: "mock",
		syncFn: func(_ context.Context, _ string, _ accountsync.Credentials, _ string) (*accountsync.SyncPayload, error) {
			close(started)
			<-release
			return &accountsync.SyncPayload{
				Positions: []accountsync.SyncedPosition{
					{Symbol: "VOO", Name: "VOO", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(500)},
				},
			}, nil
		},
	}

	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(provider), cipher, nil)
	t.Cleanup(sched.Stop)

	errCh := make(chan error, 1)
	go func() {
		_, err := sched.SyncNow(context.Background(), userID, accID)
		errCh <- err
	}()

	<-started

	// Concurrent SyncNow on same account must be rejected immediately.
	if _, err := sched.SyncNow(context.Background(), userID, accID); err == nil || !strings.Contains(err.Error(), "正在同步中") {
		t.Fatalf("expected in-flight sync rejection, got %v", err)
	}

	// Convert account to manual while sync is in flight: commit must abort with errSyncAccountUnavailable.
	if err := db.Model(&models.Account{}).Where("id = ?", accID).Update("management_type", models.AccountManagementManual).Error; err != nil {
		t.Fatal(err)
	}
	close(release)

	err := <-errCh
	if !errors.Is(err, errSyncAccountUnavailable) {
		t.Fatalf("expected errSyncAccountUnavailable when account turned manual, got %v", err)
	}

	var holdingCount int64
	if err := db.Model(&models.Holding{}).Where("account_id = ?", accID).Count(&holdingCount).Error; err != nil {
		t.Fatal(err)
	}
	if holdingCount != 0 {
		t.Fatalf("expected 0 holdings written after cancellation, got %d", holdingCount)
	}
}

func TestAccountSyncScheduler_UninitializedAndStopIdempotent(t *testing.T) {
	var nilSched *AccountSyncScheduler
	if _, err := nilSched.SyncNow(context.Background(), uuid.New(), uuid.New()); err == nil {
		t.Fatal("expected error from nil scheduler")
	}

	db := setupTestDB(t)
	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(), mustTestCipher(t), nil)
	sched.Stop()
	sched.Stop()
	if !sched.stopped {
		t.Fatal("expected scheduler to remain stopped")
	}

	// Missing config returns error cleanly.
	if _, err := sched.SyncNow(context.Background(), uuid.New(), uuid.New()); err == nil {
		t.Fatal("expected error for missing account sync config")
	}
}

type stubSyncQuoteSource struct {
	quotes map[string]*marketsource.Quote
}

func (s *stubSyncQuoteSource) Name() string               { return "eastmoney" }
func (s *stubSyncQuoteSource) SupportedMarkets() []string { return []string{"US", "HK"} }
func (s *stubSyncQuoteSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	if q, ok := s.quotes[market+"|"+symbol]; ok {
		return q, nil
	}
	return nil, errors.New("not found")
}
func (s *stubSyncQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, marketsource.ErrNotSupported
}

func TestAccountSyncScheduler_EnrichesRawTickerNameFromRouter(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	userID, _, accID := seedAPIAccount(
		t, db, cipher, "binance",
		accountsync.Credentials{"apiKey": "k1", "apiSecret": "s1"},
		models.AccountSyncStatusIdle, 0, true,
	)
	if err := db.Model(&models.AccountSyncConfig{}).
		Where("account_id = ?", accID).
		Update("sync_mode", models.AccountSyncModeTransactions).Error; err != nil {
		t.Fatal(err)
	}

	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{
		"eastmoney": &stubSyncQuoteSource{
			quotes: map[string]*marketsource.Quote{
				"US|QQQM.US": {
					Symbol: "QQQM.US",
					Name:   "纳指100ETF-Invesco",
					Price:  decimal.RequireFromString("279.865"),
				},
				"HK|0700.HK": {
					Symbol: "0700.HK",
					Name:   "腾讯控股",
					Price:  decimal.RequireFromString("420.5"),
				},
			},
		},
	})
	t.Cleanup(router.Close)

	provider := &mockSyncProvider{
		id: "binance",
		syncFn: func(context.Context, string, accountsync.Credentials, string) (*accountsync.SyncPayload, error) {
			return &accountsync.SyncPayload{
				Positions: []accountsync.SyncedPosition{
					{
						AssetId:  models.AssetStocks,
						Symbol:   "QQQM.US",
						Name:     "QQQM",
						Market:   "US",
						Currency: "USD",
						Shares:   decimal.NewFromInt(4),
						Price:    decimal.RequireFromString("279.865"),
					},
					{
						AssetId:  models.AssetStocks,
						Symbol:   "00700.HK",
						Name:     "00700（含代币化）",
						Market:   "HK",
						Currency: "HKD",
						Shares:   decimal.NewFromInt(10),
						Price:    decimal.Zero,
					},
					{
						AssetId:  models.AssetStocks,
						Symbol:   "AAPL.US",
						Name:     "Apple Inc.",
						Market:   "US",
						Currency: "USD",
						Shares:   decimal.NewFromInt(2),
						Price:    decimal.NewFromInt(200),
					},
					{
						AssetId:  models.AssetCrypto,
						Symbol:   "BTC.CC",
						Name:     "BTC",
						Market:   "CRYPTO",
						Currency: "USD",
						Shares:   decimal.NewFromInt(1),
						Price:    decimal.NewFromInt(90000),
					},
				},
				Trades: []accountsync.SyncedTrade{
					{
						ExternalID: "binance:eq:qqqm-1",
						AssetId:    models.AssetStocks,
						Symbol:     "QQQM.US",
						Name:       "QQQM",
						Market:     "US",
						Currency:   "USD",
						Type:       "buy",
						Shares:     decimal.NewFromInt(4),
						Price:      decimal.RequireFromString("270"),
					},
				},
			}, nil
		},
	}

	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(provider), cipher, nil, WithAccountSyncRouter(router))
	t.Cleanup(sched.Stop)

	if _, err := sched.SyncNow(context.Background(), userID, accID); err != nil {
		t.Fatalf("SyncNow failed: %v", err)
	}

	var holdings []models.Holding
	if err := db.Where("account_id = ?", accID).Find(&holdings).Error; err != nil {
		t.Fatal(err)
	}
	bySymbol := make(map[string]models.Holding, len(holdings))
	for _, h := range holdings {
		bySymbol[h.Symbol] = h
	}

	if got := bySymbol["QQQM.US"].Name; got != "纳指100ETF-Invesco" {
		t.Fatalf("expected enriched US display name, got %q", got)
	}
	hk := bySymbol["0700.HK"]
	if hk.Name != "腾讯控股（含代币化）" || !hk.Price.Equal(decimal.RequireFromString("420.5")) {
		t.Fatalf("expected tokenized suffix preserved and zero price filled, got name=%q price=%s", hk.Name, hk.Price)
	}
	if got := bySymbol["AAPL.US"].Name; got != "Apple Inc." {
		t.Fatalf("expected existing descriptive name preserved, got %q", got)
	}
	if got := bySymbol["BTC.CC"].Name; got != "BTC" {
		t.Fatalf("expected CRYPTO market skipped, got %q", got)
	}

	// Verify trade name enrichment via enrichPayloadMetadata directly.
	payload := &accountsync.SyncPayload{
		Trades: []accountsync.SyncedTrade{
			{Symbol: "QQQM.US", Market: "US", Name: "QQQM"},
			{Symbol: "BTC.CC", Market: "CRYPTO", Name: "BTC"},
		},
	}
	sched.enrichPayloadMetadata(userID, payload)
	if payload.Trades[0].Name != "纳指100ETF-Invesco" {
		t.Fatalf("expected enriched trade name, got %q", payload.Trades[0].Name)
	}
	if payload.Trades[1].Name != "BTC" {
		t.Fatalf("expected CRYPTO trade name unchanged, got %q", payload.Trades[1].Name)
	}
}

type namedStubQuoteSource struct {
	name   string
	quotes map[string]*marketsource.Quote
}

func (s *namedStubQuoteSource) Name() string               { return s.name }
func (s *namedStubQuoteSource) SupportedMarkets() []string { return []string{"US", "HK"} }
func (s *namedStubQuoteSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	if q, ok := s.quotes[market+"|"+symbol]; ok {
		cp := *q
		return &cp, nil
	}
	return nil, errors.New("not found")
}
func (s *namedStubQuoteSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, marketsource.ErrNotSupported
}

func TestAccountSyncScheduler_FallbackNameAndExistingHoldingBackfill(t *testing.T) {
	db := setupTestDB(t)
	cipher := mustTestCipher(t)
	userID, pid, accID := seedAPIAccount(
		t, db, cipher, "binance",
		accountsync.Credentials{"apiKey": "k1", "apiSecret": "s1"},
		models.AccountSyncStatusIdle, 0, true,
	)

	// Seed an existing holding with raw name "QQQM" that will NOT appear in payload.Positions/Trades.
	existingQQQM := models.Holding{
		ID:          uuid.New(),
		UserID:      userID,
		PortfolioID: pid,
		AccountID:   accID,
		AssetId:     models.AssetStocks,
		Symbol:      "QQQM.US",
		Name:        "QQQM",
		Market:      "US",
		Currency:    "USD",
		Shares:      decimal.NewFromInt(4),
		Price:       decimal.RequireFromString("280.38"),
		Value:       decimal.RequireFromString("1121.52"),
	}
	if err := db.Create(&existingQQQM).Error; err != nil {
		t.Fatal(err)
	}

	// Sina returns raw ticker "QQQM"; Yahoo returns descriptive name.
	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{
		"sina": &namedStubQuoteSource{
			name: "sina",
			quotes: map[string]*marketsource.Quote{
				"US|QQQM.US": {Symbol: "QQQM.US", Name: "QQQM", Price: decimal.RequireFromString("280.38")},
				"US|VOO.US":  {Symbol: "VOO.US", Name: "VOO", Price: decimal.RequireFromString("520.00")},
			},
		},
		"yahoo": &namedStubQuoteSource{
			name: "yahoo",
			quotes: map[string]*marketsource.Quote{
				"US|QQQM.US": {Symbol: "QQQM.US", Name: "Invesco NASDAQ 100 ETF", Price: decimal.RequireFromString("280.38")},
				"US|VOO.US":  {Symbol: "VOO.US", Name: "Vanguard S&P 500 ETF", Price: decimal.RequireFromString("520.00")},
			},
		},
	})
	t.Cleanup(router.Close)

	provider := &mockSyncProvider{
		id: "binance",
		syncFn: func(context.Context, string, accountsync.Credentials, string) (*accountsync.SyncPayload, error) {
			return &accountsync.SyncPayload{
				PartialSnapshot: true, // keep existing QQQM absent from Positions
				Positions: []accountsync.SyncedPosition{
					{
						AssetId:  models.AssetStocks,
						Symbol:   "VOO.US",
						Name:     "VOO",
						Market:   "US",
						Currency: "USD",
						Shares:   decimal.NewFromInt(2),
						Price:    decimal.RequireFromString("520.00"),
					},
				},
			}, nil
		},
	}

	sched := NewAccountSyncScheduler(db, accountsync.NewRegistry(provider), cipher, nil, WithAccountSyncRouter(router))
	t.Cleanup(sched.Stop)

	if _, err := sched.SyncNow(context.Background(), userID, accID); err != nil {
		t.Fatalf("SyncNow failed: %v", err)
	}

	var qqqm, voo models.Holding
	if err := db.First(&qqqm, "id = ?", existingQQQM.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("account_id = ? AND symbol = ?", accID, "VOO.US").First(&voo).Error; err != nil {
		t.Fatal(err)
	}
	if qqqm.Name != "Invesco NASDAQ 100 ETF" {
		t.Fatalf("expected existing absent QQQM name backfilled, got %q", qqqm.Name)
	}
	if voo.Name != "Vanguard S&P 500 ETF" {
		t.Fatalf("expected payload VOO name enriched via yahoo fallback, got %q", voo.Name)
	}
}
