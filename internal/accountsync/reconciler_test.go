package accountsync

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/testdb"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var accountsyncTestSuite = testdb.NewSuite("accountsync", func(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.Portfolio{},
		&models.Account{},
		&models.Holding{},
		&models.HoldingLot{},
		&models.Dividend{},
	)
})

func TestMain(m *testing.M) {
	code := m.Run()
	accountsyncTestSuite.Close()
	os.Exit(code)
}

func setupReconcilerDB(t *testing.T) (*gorm.DB, models.AccountSyncConfig) {
	t.Helper()
	db := accountsyncTestSuite.DB(t)
	userID := uuid.New()
	pid := uuid.New()
	accID := uuid.New()

	if err := db.Create(&models.Portfolio{ID: pid, UserID: userID, Name: "SyncPortfolio"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Account{
		ID: accID, UserID: userID, Name: "API Account", ManagementType: models.AccountManagementAPI,
	}).Error; err != nil {
		t.Fatal(err)
	}
	cfg := models.AccountSyncConfig{
		AccountID:         accID,
		UserID:            userID,
		Provider:          "mock",
		TargetPortfolioID: pid,
		SyncMode:          models.AccountSyncModeTransactions,
		Enabled:           true,
	}
	return db, cfg
}

func TestNormalizePositionIdentity(t *testing.T) {
	sym, name, market, assetID, currency := normalizePositionIdentity("aapl", "", "us", "", "")
	if sym != "AAPL.US" || name != "AAPL.US" || market != "US" || assetID != "stocks" || currency != "USD" {
		t.Fatalf("unexpected normalized identity: sym=%q name=%q market=%q assetId=%q currency=%q",
			sym, name, market, assetID, currency)
	}

	if got := holdingKey("aapl.us", "Apple", "stocks"); got != "S|AAPL.US" {
		t.Fatalf("unexpected holdingKey: %q", got)
	}
	if got := holdingKey("", "Cash Wallet", "cash"); got != "M|Cash Wallet|cash" {
		t.Fatalf("unexpected manual holdingKey: %q", got)
	}
}

func TestComputeSharesAtDate(t *testing.T) {
	t1 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	pay := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	// Historical lots: bought 100 before payDate, sold 100 after payDate (current shares = 0).
	lots := []models.HoldingLot{
		{Type: "buy", Date: t1, Shares: decimal.NewFromInt(100)},
		{Type: "sell", Date: t2, Shares: decimal.NewFromInt(100)},
	}
	if got := computeSharesAtDate(lots, pay, decimal.Zero); !got.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected 100 shares at payment date, got %s", got)
	}

	// Snapshot-only lot dated after payDate: should fall back to reconciled current shares.
	snapLots := []models.HoldingLot{
		{Type: "buy", Date: t2, Shares: decimal.NewFromInt(50)},
	}
	if got := computeSharesAtDate(snapLots, pay, decimal.NewFromInt(50)); !got.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("expected fallback 50 shares for snapshot lot, got %s", got)
	}
}

func TestReconcile_NilPayload(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	res, err := Reconcile(context.Background(), db, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error on nil payload: %v", err)
	}
	if res.Created != 0 || res.Updated != 0 || res.Cleared != 0 {
		t.Fatalf("expected empty result for nil payload, got %+v", res)
	}
}

func TestReconcile_SnapshotCreateUpdateAndPreserveCostOverride(t *testing.T) {
	db, cfg := setupReconcilerDB(t)

	// First sync: creates holding with broker-supplied cost price (90) and market price (100).
	res1, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				Symbol:    "aapl",
				Name:      "Apple Inc.",
				Market:    "US",
				AssetId:   "stocks",
				Currency:  "USD",
				Shares:    decimal.NewFromInt(10),
				Price:     decimal.NewFromInt(100),
				CostPrice: decimal.NewFromInt(90),
			},
		},
	})
	if err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}
	if res1.Created != 1 || res1.Updated != 0 || res1.Cleared != 0 {
		t.Fatalf("unexpected first result: %+v", res1)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "AAPL.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Shares.Equal(decimal.NewFromInt(10)) || !h.CostPrice.Equal(decimal.NewFromInt(90)) || !h.Value.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("unexpected holding after first sync: shares=%s costPrice=%s value=%s", h.Shares, h.CostPrice, h.Value)
	}

	// Simulate manual cost override on the snapshot lot.
	if err := db.Model(&models.HoldingLot{}).
		Where("holding_id = ?", h.ID).
		Updates(map[string]any{
			"source":     apiCostOverrideLotSource,
			"cost_price": decimal.NewFromInt(80),
			"cost":       decimal.NewFromInt(800),
		}).Error; err != nil {
		t.Fatal(err)
	}

	// Second sync with updated shares (15), new market price (120), and broker cost (95).
	// Manual override cost (80) must be preserved.
	res2, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				Symbol:    "AAPL.US",
				Name:      "Apple Inc.",
				Market:    "US",
				AssetId:   "stocks",
				Currency:  "USD",
				Shares:    decimal.NewFromInt(15),
				Price:     decimal.NewFromInt(120),
				CostPrice: decimal.NewFromInt(95),
			},
		},
	})
	if err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}
	if res2.Created != 0 || res2.Updated != 1 {
		t.Fatalf("unexpected second result: %+v", res2)
	}

	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Shares.Equal(decimal.NewFromInt(15)) || !h.CostPrice.Equal(decimal.NewFromInt(80)) || !h.Cost.Equal(decimal.NewFromInt(1200)) {
		t.Fatalf("expected override cost 80 preserved (cost=1200), got shares=%s costPrice=%s cost=%s", h.Shares, h.CostPrice, h.Cost)
	}
}

func TestReconcile_HybridTradesIdempotencyAndBalancingLots(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	t1 := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 10, 10, 0, 0, 0, time.UTC)

	// Live position is 15 shares, while tracked trades sum to 10 (buy 12, sell 2).
	// Reconciler should insert 2 tracked lots + 1 opening balancing buy lot of 5 shares before t1.
	payload := &SyncPayload{
		Positions: []SyncedPosition{
			{
				Symbol:    "MSFT",
				Name:      "Microsoft",
				Market:    "US",
				Currency:  "USD",
				Shares:    decimal.NewFromInt(15),
				Price:     decimal.NewFromInt(400),
				CostPrice: decimal.NewFromInt(350),
			},
		},
		Trades: []SyncedTrade{
			{ExternalID: "tr-1", Symbol: "MSFT", Market: "US", Currency: "USD", Type: "buy", Date: t1, Shares: decimal.NewFromInt(12), Price: decimal.NewFromInt(360), Fee: decimal.NewFromInt(1)},
			{ExternalID: "tr-2", Symbol: "MSFT", Market: "US", Currency: "USD", Type: "sell", Date: t2, Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(390), Fee: decimal.Zero},
			{ExternalID: "", Symbol: "MSFT", Market: "US", Type: "buy", Date: t2, Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(390)},       // ignored: empty external ID
			{ExternalID: "tr-bad", Symbol: "MSFT", Market: "US", Type: "split", Date: t2, Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(1)}, // ignored: unsupported type
		},
	}

	res1, err := Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatalf("hybrid reconcile failed: %v", err)
	}
	if res1.Created != 1 || res1.TradesAdded != 2 {
		t.Fatalf("expected created=1 tradesAdded=2, got %+v", res1)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "MSFT.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Shares.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected 15 reconciled shares, got %s", h.Shares)
	}

	lots, err := models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lots) != 3 {
		t.Fatalf("expected 3 lots (2 tracked + 1 balancing), got %d", len(lots))
	}

	// Re-running with the same trades must be idempotent (0 new trades added).
	res2, err := Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatalf("second hybrid reconcile failed: %v", err)
	}
	if res2.TradesAdded != 0 {
		t.Fatalf("expected 0 duplicate trades added, got %d", res2.TradesAdded)
	}

	// Now live position matches tracked net (10 shares): balancing lot should be removed.
	payload.Positions[0].Shares = decimal.NewFromInt(10)
	if _, err := Reconcile(context.Background(), db, cfg, payload); err != nil {
		t.Fatalf("third hybrid reconcile failed: %v", err)
	}
	lotsAfter, err := models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lotsAfter) != 2 {
		t.Fatalf("expected balancing lot removed leaving 2 tracked lots, got %d", len(lotsAfter))
	}
}

func TestReconcile_ClearVanishedAndPartialSnapshotProtection(t *testing.T) {
	db, cfg := setupReconcilerDB(t)

	// Seed two holdings: one pure snapshot (NVDA), one with tracked trade (TSLA).
	_, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{Symbol: "NVDA", Name: "NVIDIA", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), CostPrice: decimal.NewFromInt(90)},
			{Symbol: "TSLA", Name: "Tesla", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(4), Price: decimal.NewFromInt(200), CostPrice: decimal.NewFromInt(180)},
		},
		Trades: []SyncedTrade{
			{ExternalID: "tsla-buy-1", Symbol: "TSLA", Market: "US", Currency: "USD", Type: "buy", Date: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), Shares: decimal.NewFromInt(4), Price: decimal.NewFromInt(180)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Partial snapshot with empty positions must NOT clear existing holdings and must surface warnings.
	partialRes, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		PartialSnapshot: true,
		Warnings:        []string{"upstream timeout"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !partialRes.Partial || partialRes.Cleared != 0 || len(partialRes.Warnings) != 1 {
		t.Fatalf("unexpected partial reconcile result: %+v", partialRes)
	}

	// Full snapshot with empty positions clears both holdings:
	// - pure snapshot holding loses its lots
	// - tracked holding preserves its tracked trade lot and adds a balancing sell lot to reach 0 shares.
	clearRes, err := Reconcile(context.Background(), db, cfg, &SyncPayload{})
	if err != nil {
		t.Fatal(err)
	}
	if clearRes.Cleared != 2 {
		t.Fatalf("expected cleared=2, got %+v", clearRes)
	}

	var nvda, tsla models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "NVDA.US").First(&nvda).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "TSLA.US").First(&tsla).Error; err != nil {
		t.Fatal(err)
	}
	if !nvda.Shares.IsZero() || !tsla.Shares.IsZero() {
		t.Fatalf("expected both holdings cleared to 0, got nvda=%s tsla=%s", nvda.Shares, tsla.Shares)
	}

	nvdaLots, err := models.LoadLots(db, nvda.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(nvdaLots) != 0 {
		t.Fatalf("expected pure snapshot lots deleted, got %d", len(nvdaLots))
	}

	tslaLots, err := models.LoadLots(db, tsla.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tslaLots) != 2 {
		t.Fatalf("expected tracked buy lot + balancing sell lot preserved (2 lots), got %d", len(tslaLots))
	}
}

func TestReconcile_DividendsIdempotencyAndSharesAtPayment(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	buyDate := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	payDate := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	longNote := strings.Repeat("a", 550)

	payload := &SyncPayload{
		Positions: []SyncedPosition{
			{Symbol: "VOO", Name: "Vanguard S&P 500", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(500), CostPrice: decimal.NewFromInt(450)},
		},
		Trades: []SyncedTrade{
			{ExternalID: "voo-buy-1", Symbol: "VOO", Market: "US", Currency: "USD", Type: "buy", Date: buyDate, Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(450)},
		},
		Dividends: []SyncedDividend{
			{
				ExternalID:  "div-1",
				Symbol:      "VOO",
				Market:      "US",
				PaymentDate: payDate,
				GrossAmount: decimal.NewFromInt(50),
				TaxAmount:   decimal.NewFromInt(5),
				Currency:    "USD",
				Type:        "unknown-defaults-to-cash",
				Note:        longNote,
			},
			{
				ExternalID:  "div-zero-net",
				Symbol:      "VOO",
				Market:      "US",
				PaymentDate: payDate,
				GrossAmount: decimal.NewFromInt(10),
				TaxAmount:   decimal.NewFromInt(10), // net == 0 -> skipped
				Currency:    "USD",
			},
		},
	}

	res1, err := Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatal(err)
	}
	if res1.DividendsAdded != 1 {
		t.Fatalf("expected 1 dividend added, got %d", res1.DividendsAdded)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "VOO.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.TotalDividends.Equal(decimal.NewFromInt(45)) {
		t.Fatalf("expected TotalDividends=45, got %s", h.TotalDividends)
	}

	var div models.Dividend
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, "div-1").First(&div).Error; err != nil {
		t.Fatal(err)
	}
	if div.Type != "cash" || !div.NetAmount.Equal(decimal.NewFromInt(45)) || !div.SharesAtPayment.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("unexpected dividend row: %+v", div)
	}
	if len([]rune(div.Note)) != 500 {
		t.Fatalf("expected dividend note truncated to 500 runes, got %d", len([]rune(div.Note)))
	}

	// Re-running with same ExternalID must not duplicate the dividend.
	res2, err := Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatal(err)
	}
	if res2.DividendsAdded != 0 {
		t.Fatalf("expected 0 duplicate dividends on second run, got %d", res2.DividendsAdded)
	}
}

type stubProvider struct {
	id   string
	meta ProviderMeta
}

func (s stubProvider) ID() string         { return s.id }
func (s stubProvider) Meta() ProviderMeta { return s.meta }
func (s stubProvider) Validate(_ context.Context, creds Credentials) (Credentials, error) {
	return creds, nil
}
func (s stubProvider) Sync(_ context.Context, _ string, _ Credentials, _ string) (*SyncPayload, error) {
	return &SyncPayload{}, nil
}

func TestRegistryAndValidateRequiredCredentials(t *testing.T) {
	pB := stubProvider{id: "schwab", meta: ProviderMeta{ID: "schwab", DisplayName: "Schwab"}}
	pA := stubProvider{id: "binance", meta: ProviderMeta{
		ID:          "binance",
		DisplayName: "Binance",
		CredentialFields: []CredentialFieldSpec{
			{Key: "apiKey", Label: "API Key", Required: true},
			{Key: "note", Label: "Note", Required: false},
		},
	}}

	reg := NewRegistry(nil, pB, pA)
	if got, ok := reg.Get("binance"); !ok || got.ID() != "binance" {
		t.Fatalf("expected binance provider from registry")
	}
	if _, ok := reg.Get("unknown"); ok {
		t.Fatalf("expected unknown provider to be absent")
	}

	list := reg.ListMeta()
	if len(list) != 2 || list[0].ID != "binance" || list[1].ID != "schwab" {
		t.Fatalf("expected sorted provider metas [binance, schwab], got %+v", list)
	}

	if err := ValidateRequiredCredentials(pA.Meta(), Credentials{}); err == nil {
		t.Fatal("expected error when required credential field is missing")
	}
	if err := ValidateRequiredCredentials(pA.Meta(), Credentials{"apiKey": "k1"}); err != nil {
		t.Fatalf("expected valid credentials to pass, got %v", err)
	}
}

func TestReconcile_PreservesHiddenFlag(t *testing.T) {
	db, cfg := setupReconcilerDB(t)

	initial := &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetCrypto, Symbol: "BTC", Name: "Bitcoin", Market: "CRYPTO", Currency: "USD",
				Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(50000), CostPrice: decimal.NewFromInt(45000),
			},
		},
	}
	if _, err := Reconcile(context.Background(), db, cfg, initial); err != nil {
		t.Fatal(err)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "BTC.CC").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&h).Update("hidden", true).Error; err != nil {
		t.Fatal(err)
	}

	updated := &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetCrypto, Symbol: "BTC", Name: "Bitcoin", Market: "CRYPTO", Currency: "USD",
				Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(60000), CostPrice: decimal.NewFromInt(50000),
			},
		},
	}
	if _, err := Reconcile(context.Background(), db, cfg, updated); err != nil {
		t.Fatal(err)
	}

	var after models.Holding
	if err := db.First(&after, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !after.Hidden {
		t.Fatalf("expected Reconcile to preserve hidden=true across syncs")
	}
	if !after.Shares.Equal(decimal.NewFromInt(2)) || !after.Value.Equal(decimal.NewFromInt(120000)) {
		t.Fatalf("expected hidden holding to still sync shares/value, got shares=%s value=%s", after.Shares, after.Value)
	}
}

func TestReconcile_ClearVanishedWithNegativeSharesFromSellOnlyTrades(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	sellDate := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

	// Case 1: Vanished holding with only a sell trade (buy occurred before lookback window).
	// Step 4 temporarily leaves h.Shares = -10; Step 5 must balance it back to 0 instead of skipping.
	sellOnlyPayload := &SyncPayload{
		Trades: []SyncedTrade{
			{
				ExternalID: "meta-sell-1",
				Symbol:     "META",
				Market:     "US",
				Currency:   "USD",
				Type:       "sell",
				Date:       sellDate,
				Shares:     decimal.NewFromInt(10),
				Price:      decimal.NewFromInt(500),
				Fee:        decimal.NewFromInt(1),
			},
		},
	}

	res1, err := Reconcile(context.Background(), db, cfg, sellOnlyPayload)
	if err != nil {
		t.Fatalf("reconcile sell-only vanished holding failed: %v", err)
	}
	if res1.Cleared != 1 || res1.TradesAdded != 1 {
		t.Fatalf("expected cleared=1 tradesAdded=1, got %+v", res1)
	}

	var meta models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "META.US").First(&meta).Error; err != nil {
		t.Fatal(err)
	}
	if !meta.Shares.IsZero() || !meta.Value.IsZero() {
		t.Fatalf("expected META shares=0 value=0 after balancing, got shares=%s value=%s", meta.Shares, meta.Value)
	}

	metaLots, err := models.LoadLots(db, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(metaLots) != 2 {
		t.Fatalf("expected 2 lots (1 balancing buy + 1 tracked sell), got %d", len(metaLots))
	}
	var hasBalBuy, hasTrackedSell bool
	for _, l := range metaLots {
		if l.ExternalID == "" && l.Type == "buy" && l.Shares.Equal(decimal.NewFromInt(10)) && l.Date.Before(sellDate) {
			hasBalBuy = true
		}
		if l.ExternalID == "meta-sell-1" && l.Type == "sell" && l.Shares.Equal(decimal.NewFromInt(10)) {
			hasTrackedSell = true
		}
	}
	if !hasBalBuy || !hasTrackedSell {
		t.Fatalf("unexpected lots after balancing sell-only vanished holding: %+v", metaLots)
	}

	// Re-running with the same payload must be idempotent (0 cleared, 0 trades added).
	res2, err := Reconcile(context.Background(), db, cfg, sellOnlyPayload)
	if err != nil {
		t.Fatalf("idempotent re-reconcile failed: %v", err)
	}
	if res2.Cleared != 0 || res2.TradesAdded != 0 {
		t.Fatalf("expected cleared=0 tradesAdded=0 on re-run, got %+v", res2)
	}

	// Case 2: Existing snapshot holding (3 shares) receives a larger sell trade (5 shares) and vanishes.
	_, err = Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				Symbol:    "AMD",
				Name:      "AMD",
				Market:    "US",
				Currency:  "USD",
				Shares:    decimal.NewFromInt(3),
				Price:     decimal.NewFromInt(150),
				CostPrice: decimal.NewFromInt(120),
			},
		},
	})
	if err != nil {
		t.Fatalf("seed AMD snapshot failed: %v", err)
	}

	res3, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Trades: []SyncedTrade{
			{
				ExternalID: "amd-sell-1",
				Symbol:     "AMD",
				Market:     "US",
				Currency:   "USD",
				Type:       "sell",
				Date:       sellDate,
				Shares:     decimal.NewFromInt(5),
				Price:      decimal.NewFromInt(160),
			},
		},
	})
	if err != nil {
		t.Fatalf("reconcile oversold vanished snapshot failed: %v", err)
	}
	if res3.Cleared != 1 {
		t.Fatalf("expected cleared=1 for oversold vanished AMD, got %+v", res3)
	}

	var amd models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "AMD.US").First(&amd).Error; err != nil {
		t.Fatal(err)
	}
	if !amd.Shares.IsZero() || !amd.Value.IsZero() {
		t.Fatalf("expected AMD shares=0 value=0, got shares=%s value=%s", amd.Shares, amd.Value)
	}
}

func TestReconcile_ReinvestDividendDoesNotReduceCost(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	buyDate := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	payDate := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)

	// Sync 1: 20 shares @ 450 (cost=9000), plus 45 net cash dividend and 100 net reinvest dividend.
	_, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{Symbol: "VOO", Name: "Vanguard S&P 500", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(500), CostPrice: decimal.NewFromInt(450)},
		},
		Trades: []SyncedTrade{
			{ExternalID: "voo-buy-reinv-1", Symbol: "VOO", Market: "US", Currency: "USD", Type: "buy", Date: buyDate, Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(450)},
		},
		Dividends: []SyncedDividend{
			{
				ExternalID:  "div-cash-1",
				Symbol:      "VOO",
				Market:      "US",
				PaymentDate: payDate,
				GrossAmount: decimal.NewFromInt(50),
				TaxAmount:   decimal.NewFromInt(5),
				Currency:    "USD",
				Type:        "cash",
			},
			{
				ExternalID:        "div-reinvest-1",
				Symbol:            "VOO",
				Market:            "US",
				PaymentDate:       payDate,
				GrossAmount:       decimal.NewFromInt(100),
				TaxAmount:         decimal.Zero,
				Currency:          "USD",
				Type:              "reinvest",
				ReinvestmentPrice: decimal.NewFromInt(500),
			},
		},
	})
	if err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "VOO.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.TotalDividends.Equal(decimal.NewFromInt(145)) {
		t.Fatalf("expected TotalDividends=145, got %s", h.TotalDividends)
	}
	// Only the 45 cash dividend should reduce cost (9000 - 45 = 8955); reinvest 100 must NOT be deducted.
	if !h.Cost.Equal(decimal.NewFromInt(8955)) {
		t.Fatalf("expected Cost=8955 after cash+reinvest dividends, got %s", h.Cost)
	}

	// Sync 2: Subsequent position-only sync (price update, no dividends in payload) must keep Cost=8955.
	_, err = Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{Symbol: "VOO", Name: "Vanguard S&P 500", Market: "US", Currency: "USD", Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(520), CostPrice: decimal.NewFromInt(450)},
		},
	})
	if err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}

	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(8955)) {
		t.Fatalf("expected Cost=8955 preserved on subsequent sync, got %s", h.Cost)
	}
}

func TestReconcile_TradesDoNotOverwriteLivePositionPrice(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	buyDate := time.Date(2026, 7, 15, 14, 30, 0, 0, time.UTC)

	_, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "QQQM",
				Name:     "QQQM",
				Market:   "US",
				Currency: "USD",
				Shares:   decimal.NewFromInt(4),
				Price:    decimal.RequireFromString("279.865"),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "binance:eq_trade:qqqm-july",
				AssetId:    models.AssetStocks,
				Symbol:     "QQQM",
				Name:       "QQQM",
				Market:     "US",
				Currency:   "USD",
				Type:       "buy",
				Date:       buyDate,
				Shares:     decimal.NewFromInt(4),
				Price:      decimal.RequireFromString("295.20"),
				Fee:        decimal.RequireFromString("0.59"),
			},
		},
	})
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "QQQM.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Price.Equal(decimal.RequireFromString("279.865")) {
		t.Fatalf("expected live market price 279.865 preserved, got %s", h.Price)
	}
	if !h.Value.Equal(decimal.RequireFromString("1119.46")) {
		t.Fatalf("expected market value 1119.46, got %s", h.Value)
	}
	if !h.Cost.Equal(decimal.RequireFromString("1181.39")) {
		t.Fatalf("expected cost 1181.39, got %s", h.Cost)
	}
}

func TestReconcile_PreservesOpeningCostAndBalancingSellDate(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	tBuy := time.Date(2026, 11, 1, 14, 30, 0, 0, time.UTC)

	// 1. Initial hybrid sync: 2 opening shares + 3 tracked buy shares @ 180 = 5 shares, market price 200, no broker CostPrice.
	payload1 := &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("5"), Price: decimal.RequireFromString("200"), CostPrice: decimal.Zero,
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "binance:eq_trade:buy-1", AssetId: "stocks", Symbol: "AAPL", Name: "AAPL",
				Market: "US", Currency: "USD", Type: "buy", Date: tBuy,
				Shares: decimal.RequireFromString("3"), Price: decimal.RequireFromString("180"), Fee: decimal.Zero,
			},
		},
	}
	if _, err := Reconcile(context.Background(), db, cfg, payload1); err != nil {
		t.Fatalf("payload1 reconcile: %v", err)
	}

	// 2. Market price jumps to 260 on next sync; opening lot cost MUST NOT drift from 200 to 260.
	payload2 := &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("5"), Price: decimal.RequireFromString("260"), CostPrice: decimal.Zero,
			},
		},
	}
	if _, err := Reconcile(context.Background(), db, cfg, payload2); err != nil {
		t.Fatalf("payload2 reconcile: %v", err)
	}

	var aapl models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "AAPL.US").First(&aapl).Error; err != nil {
		t.Fatal(err)
	}
	if !aapl.Cost.Equal(decimal.RequireFromString("940")) {
		t.Fatalf("opening lot cost drifted after price jump: expected 940, got %s", aapl.Cost)
	}

	// 3. Negative diff (tracked buys = 4 @ 100, live position = 3): balancing sell lot must be placed
	// AFTER the tracked buy so RecalcSellLotCosts computes proportional cost 100 (NOT 0).
	negPayload := &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: "stocks", Symbol: "MSFT", Name: "MSFT", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("3"), Price: decimal.RequireFromString("120"), CostPrice: decimal.Zero,
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "binance:eq_trade:msft-1", AssetId: "stocks", Symbol: "MSFT", Name: "MSFT",
				Market: "US", Currency: "USD", Type: "buy", Date: tBuy,
				Shares: decimal.RequireFromString("4"), Price: decimal.RequireFromString("100"), Fee: decimal.Zero,
			},
		},
	}
	if _, err := Reconcile(context.Background(), db, cfg, negPayload); err != nil {
		t.Fatalf("negPayload reconcile: %v", err)
	}

	var msft models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "MSFT.US").First(&msft).Error; err != nil {
		t.Fatal(err)
	}
	msftLots, err := models.LoadLots(db, msft.ID)
	if err != nil {
		t.Fatal(err)
	}
	var foundSell bool
	for _, l := range msftLots {
		if l.Type == "sell" {
			foundSell = true
			if !l.Date.After(tBuy) {
				t.Fatalf("expected balancing sell lot date after tracked buy (%v), got %v", tBuy, l.Date)
			}
			if !l.Cost.Equal(decimal.RequireFromString("100")) {
				t.Fatalf("expected balancing sell lot cost 100 (proportional), got %s", l.Cost)
			}
		}
	}
	if !foundSell {
		t.Fatalf("expected a balancing sell lot for MSFT.US")
	}
	// Net investment Holding.Cost = 4*100 buy - 1*120 balancing sell proceeds = 280;
	// remaining acquisition CostBasis = 400 - 100 proportional sell cost = 300.
	if !msft.Cost.Equal(decimal.RequireFromString("280")) {
		t.Fatalf("expected remaining MSFT.US net cost 280, got %s", msft.Cost)
	}
	if gotBasis := models.CostBasis(msftLots); !gotBasis.Equal(decimal.RequireFromString("300")) {
		t.Fatalf("expected remaining MSFT.US cost basis 300, got %s", gotBasis)
	}
}

func TestReconcile_SyncedMarketsAndSafeNameMergingAndRecovery(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	buyDate := time.Date(2026, 7, 15, 14, 30, 0, 0, time.UTC)

	// Seed QQQM.US with raw name "QQQM" and a tracked buy lot (4 shares @ 295.20, fee 0.59).
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Market:   "US",
				Currency: "USD",
				Shares:   decimal.NewFromInt(4),
				Price:    decimal.RequireFromString("280.38"),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "binance:eq_trade:qqqm-july",
				AssetId:    models.AssetStocks,
				Symbol:     "QQQM.US",
				Name:       "QQQM",
				Market:     "US",
				Currency:   "USD",
				Type:       "buy",
				Date:       buyDate,
				Shares:     decimal.NewFromInt(4),
				Price:      decimal.RequireFromString("295.20"),
				Fee:        decimal.RequireFromString("0.59"),
			},
		},
	}); err != nil {
		t.Fatalf("initial reconcile failed: %v", err)
	}

	// 1. CRYPTO-only sync must NOT zero out QQQM.US or fabricate a balancing sell lot.
	resCrypto, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		SyncedMarkets: []string{"CRYPTO"},
		Positions: []SyncedPosition{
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
	})
	if err != nil {
		t.Fatalf("crypto-only reconcile failed: %v", err)
	}
	if resCrypto.Cleared != 0 {
		t.Fatalf("expected 0 cleared holdings on CRYPTO-only sync, got %+v", resCrypto)
	}

	var qqqm models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "QQQM.US").First(&qqqm).Error; err != nil {
		t.Fatal(err)
	}
	if !qqqm.Shares.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected QQQM shares preserved at 4, got %s", qqqm.Shares)
	}

	// 2. Trade update with descriptive name upgrades raw "QQQM" -> "Invesco NASDAQ 100 ETF".
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		SyncedMarkets: []string{"US", "HK"},
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Market:   "US",
				Currency: "USD",
				Shares:   decimal.NewFromInt(4),
				Price:    decimal.RequireFromString("280.38"),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "binance:eq_trade:qqqm-july",
				AssetId:    models.AssetStocks,
				Symbol:     "QQQM.US",
				Name:       "Invesco NASDAQ 100 ETF",
				Market:     "US",
				Currency:   "USD",
				Type:       "buy",
				Date:       buyDate,
				Shares:     decimal.NewFromInt(4),
				Price:      decimal.RequireFromString("295.20"),
				Fee:        decimal.RequireFromString("0.59"),
			},
		},
	}); err != nil {
		t.Fatalf("descriptive trade reconcile failed: %v", err)
	}
	if err := db.First(&qqqm, "id = ?", qqqm.ID).Error; err != nil {
		t.Fatal(err)
	}
	if qqqm.Name != "Invesco NASDAQ 100 ETF" {
		t.Fatalf("expected raw QQQM upgraded to descriptive name, got %q", qqqm.Name)
	}

	// 3. Subsequent live position with raw ticker "QQQM" must NOT clobber descriptive name.
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Market:   "US",
				Currency: "USD",
				Shares:   decimal.NewFromInt(4),
				Price:    decimal.RequireFromString("280.38"),
			},
		},
	}); err != nil {
		t.Fatalf("raw live position reconcile failed: %v", err)
	}
	if err := db.First(&qqqm, "id = ?", qqqm.ID).Error; err != nil {
		t.Fatal(err)
	}
	if qqqm.Name != "Invesco NASDAQ 100 ETF" {
		t.Fatalf("expected descriptive name preserved against raw ticker, got %q", qqqm.Name)
	}

	// 4. Recovery: simulate an existing phantom synthetic sell lot (ExternalID == ""),
	// then confirm returning QQQM.US in Positions removes it and restores 4 shares.
	phantomSell := models.HoldingLot{
		ID:         uuid.New(),
		HoldingID:  qqqm.ID,
		Type:       "sell",
		Date:       time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC),
		Shares:     decimal.NewFromInt(4),
		CostPrice:  decimal.RequireFromString("280.38"),
		Cost:       decimal.RequireFromString("1180.80"),
		ValueAdded: decimal.RequireFromString("1121.52"),
		Fee:        decimal.Zero,
		Source:     apiSyncLotSource,
	}
	if err := models.CreateLot(db, &phantomSell); err != nil {
		t.Fatal(err)
	}
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "QQQM.US",
				Name:     "QQQM",
				Market:   "US",
				Currency: "USD",
				Shares:   decimal.NewFromInt(4),
				Price:    decimal.RequireFromString("280.38"),
			},
		},
	}); err != nil {
		t.Fatalf("recovery reconcile failed: %v", err)
	}
	if err := db.First(&qqqm, "id = ?", qqqm.ID).Error; err != nil {
		t.Fatal(err)
	}
	lots, err := models.LoadLots(db, qqqm.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lots) != 1 || lots[0].Type != "buy" || !qqqm.Shares.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected phantom sell removed and 4 shares restored, got shares=%s lots=%+v", qqqm.Shares, lots)
	}
}

func TestReconcile_DividendReinvestTradeSourceAndSelfHeal(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	buyDate := time.Date(2026, 12, 19, 6, 30, 0, 0, time.UTC)
	reinvDate := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)

	// 1. Fresh sync with buy (1000 @ 2 = 2000) + dividend_reinvest (50 @ 2 = 100) + reinvest dividend event.
	res, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "001811.CNOF",
				Name:     "中欧明睿新常态混合A",
				Market:   "FUND",
				Currency: "CNY",
				Shares:   decimal.NewFromInt(1050),
				Price:    decimal.NewFromInt(2),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "thsfund:order:ORD-1",
				AssetId:    models.AssetStocks,
				Symbol:     "001811.CNOF",
				Name:       "中欧明睿新常态混合A",
				Market:     "FUND",
				Currency:   "CNY",
				Type:       "buy",
				Date:       buyDate,
				Shares:     decimal.NewFromInt(1000),
				Price:      decimal.NewFromInt(2),
			},
			{
				ExternalID: "thsfund:reinvest:ORD-REINV-1",
				AssetId:    models.AssetStocks,
				Symbol:     "001811.CNOF",
				Name:       "中欧明睿新常态混合A",
				Market:     "FUND",
				Currency:   "CNY",
				Type:       "buy",
				Source:     "dividend_reinvest",
				Date:       reinvDate,
				Shares:     decimal.NewFromInt(50),
				Price:      decimal.NewFromInt(2),
			},
		},
		Dividends: []SyncedDividend{
			{
				ExternalID:        "thsfund:div:reinvest:ORD-REINV-1",
				Symbol:            "001811.CNOF",
				Market:            "FUND",
				PaymentDate:       reinvDate,
				GrossAmount:       decimal.NewFromInt(100),
				TaxAmount:         decimal.Zero,
				Currency:          "CNY",
				Type:              "reinvest",
				ReinvestmentPrice: decimal.NewFromInt(2),
				ReinvestedShares:  decimal.NewFromInt(50),
				Note:              "同花顺爱基金红利再投资",
			},
		},
	})
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	if res.TradesAdded != 2 || res.DividendsAdded != 1 {
		t.Fatalf("unexpected reconcile counts: %+v", res)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "001811.CNOF").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Shares.Equal(decimal.NewFromInt(1050)) {
		t.Fatalf("expected Shares=1050, got %s", h.Shares)
	}
	if !h.Cost.Equal(decimal.NewFromInt(2000)) {
		t.Fatalf("expected Cost=2000 (reinvest must not inflate principal), got %s", h.Cost)
	}
	if !h.TotalDividends.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected TotalDividends=100, got %s", h.TotalDividends)
	}

	lots, err := models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	var foundReinvestLot bool
	for _, l := range lots {
		if l.ExternalID == "thsfund:reinvest:ORD-REINV-1" {
			foundReinvestLot = true
			if l.Source != "dividend_reinvest" {
				t.Fatalf("expected reinvest lot Source=dividend_reinvest, got %q", l.Source)
			}
		}
	}
	if !foundReinvestLot {
		t.Fatalf("reinvest lot not found in %+v", lots)
	}

	var divs []models.Dividend
	if err := db.Where("holding_id = ?", h.ID).Find(&divs).Error; err != nil {
		t.Fatal(err)
	}
	if len(divs) != 1 || divs[0].Type != "reinvest" || !divs[0].NetAmount.Equal(decimal.NewFromInt(100)) || !divs[0].ReinvestedShares.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("unexpected dividend_events rows: %+v", divs)
	}

	// 2. Self-heal: simulate a legacy lot previously stored with Source="api_sync" and confirm re-sync upgrades it.
	if err := db.Model(&models.HoldingLot{}).
		Where("holding_id = ? AND external_id = ?", h.ID, "thsfund:reinvest:ORD-REINV-1").
		Update("source", apiSyncLotSource).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId:  models.AssetStocks,
				Symbol:   "001811.CNOF",
				Name:     "中欧明睿新常态混合A",
				Market:   "FUND",
				Currency: "CNY",
				Shares:   decimal.NewFromInt(1050),
				Price:    decimal.NewFromInt(2),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "thsfund:reinvest:ORD-REINV-1",
				AssetId:    models.AssetStocks,
				Symbol:     "001811.CNOF",
				Name:       "中欧明睿新常态混合A",
				Market:     "FUND",
				Currency:   "CNY",
				Type:       "buy",
				Source:     "dividend_reinvest",
				Date:       reinvDate,
				Shares:     decimal.NewFromInt(50),
				Price:      decimal.NewFromInt(2),
			},
		},
	}); err != nil {
		t.Fatalf("self-heal reconcile failed: %v", err)
	}
	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(2000)) {
		t.Fatalf("expected Cost=2000 after self-heal, got %s", h.Cost)
	}
	lots, err = models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lots {
		if l.ExternalID == "thsfund:reinvest:ORD-REINV-1" && l.Source != "dividend_reinvest" {
			t.Fatalf("expected legacy lot upgraded to dividend_reinvest, got %q", l.Source)
		}
	}
}

func TestReconcile_BalancingSellDoesNotDriftWithMarketPrice(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	tBuy := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	// 1. Tracked buy 10 @ 100, live position 7 @ 120 -> balancing sell 3 @ 120 (proceeds 360, net cost 640).
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetStocks, Symbol: "NVDA", Name: "NVIDIA", Market: "US", Currency: "USD",
				Shares: decimal.NewFromInt(7), Price: decimal.NewFromInt(120),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "tr-nvda-1", AssetId: models.AssetStocks, Symbol: "NVDA", Name: "NVIDIA",
				Market: "US", Currency: "USD", Type: "buy", Date: tBuy,
				Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100),
			},
		},
	}); err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "NVDA.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(640)) {
		t.Fatalf("expected initial Cost=640, got %s", h.Cost)
	}

	// 2. Market price jumps to 200 with unchanged live shares (7): balancing sell ValueAdded & Holding.Cost MUST NOT drift.
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetStocks, Symbol: "NVDA", Name: "NVIDIA", Market: "US", Currency: "USD",
				Shares: decimal.NewFromInt(7), Price: decimal.NewFromInt(200),
			},
		},
	}); err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}
	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(640)) {
		t.Fatalf("balancing sell drifted Holding.Cost after price jump: expected 640, got %s", h.Cost)
	}

	// 3. Another 1 share leaves untracked at price 200 (live shares 6): only the incremental 1 share is priced at 200
	// -> total balancing sell ValueAdded = 360 + 200 = 560, Holding.Cost = 1000 - 560 = 440.
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetStocks, Symbol: "NVDA", Name: "NVIDIA", Market: "US", Currency: "USD",
				Shares: decimal.NewFromInt(6), Price: decimal.NewFromInt(200),
			},
		},
	}); err != nil {
		t.Fatalf("third reconcile failed: %v", err)
	}
	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(440)) {
		t.Fatalf("expected incremental balancing sell Cost=440, got %s", h.Cost)
	}
}

func TestReconcile_BalancingBuyDerivesOpeningCostAndLocksAgainstNewTrades(t *testing.T) {
	db, cfg := setupReconcilerDB(t)
	t1 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)

	// True history: 10 pre-lookback shares @ 100 + 10 tracked shares @ 200 -> 20 shares, broker blended CostPrice = 150.
	// Reconciler must derive opening lot CostPrice = 100 (NOT 150), yielding total Holding.Cost = 3000.
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetStocks, Symbol: "GOOG", Name: "Alphabet", Market: "US", Currency: "USD",
				Shares: decimal.NewFromInt(20), Price: decimal.NewFromInt(210), CostPrice: decimal.NewFromInt(150),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "tr-goog-1", AssetId: models.AssetStocks, Symbol: "GOOG", Name: "Alphabet",
				Market: "US", Currency: "USD", Type: "buy", Date: t1,
				Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(200),
			},
		},
	}); err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}

	var h models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", cfg.AccountID, "GOOG.US").First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(3000)) {
		t.Fatalf("expected total Cost=3000 (10*100 + 10*200), got %s", h.Cost)
	}
	lots, err := models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	var openingCost decimal.Decimal
	for _, l := range lots {
		if l.ExternalID == "" {
			openingCost = l.CostPrice
		}
	}
	if !openingCost.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected derived opening lot CostPrice=100, got %s", openingCost)
	}

	// Subsequent new tracked trade: buy 10 @ 300 -> 30 shares, broker blended CostPrice becomes 200 (or even a different FIFO avg 220).
	// Opening lot shares (10) are unchanged, so opening CostPrice MUST remain locked at 100 (total Cost = 1000 + 2000 + 3000 = 6000).
	if _, err := Reconcile(context.Background(), db, cfg, &SyncPayload{
		Positions: []SyncedPosition{
			{
				AssetId: models.AssetStocks, Symbol: "GOOG", Name: "Alphabet", Market: "US", Currency: "USD",
				Shares: decimal.NewFromInt(30), Price: decimal.NewFromInt(310), CostPrice: decimal.NewFromInt(220),
			},
		},
		Trades: []SyncedTrade{
			{
				ExternalID: "tr-goog-2", AssetId: models.AssetStocks, Symbol: "GOOG", Name: "Alphabet",
				Market: "US", Currency: "USD", Type: "buy", Date: t2,
				Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(300),
			},
		},
	}); err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}

	if err := db.First(&h, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !h.Cost.Equal(decimal.NewFromInt(6000)) {
		t.Fatalf("opening lot cost was retroactively altered by new trade: expected Cost=6000, got %s", h.Cost)
	}
}
