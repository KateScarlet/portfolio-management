package handlers

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/accountsync/binance"
	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/scheduler"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

func TestAPIAccount_CreateReadOnlyProtectionAndConvert(t *testing.T) {
	db := setupTestDB(t)
	cipher, err := accountsync.NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	reg := accountsync.NewRegistry(binance.New())
	sched := scheduler.NewAccountSyncScheduler(db, reg, cipher, nil)
	defer sched.Stop()

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	defaultAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "默认账户", ManagementType: models.AccountManagementManual, IsDefault: true,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}

	// Create an API-managed Binance account
	createCtx := newResourceCtx("POST", "/api/accounts", map[string]any{
		"name":           "Binance Spot",
		"broker":         "Binance",
		"managementType": "api",
		"syncConfig": map[string]any{
			"provider":            "binance",
			"targetPortfolioId":   portfolio.ID,
			"syncIntervalMinutes": 0,
			"credentials": map[string]string{
				"apiKey":    "abcdefgh12345678",
				"apiSecret": "secret-12345678",
			},
		},
	})
	CreateAccount(db, sched)(context.Background(), createCtx)
	if createCtx.Response.StatusCode() != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createCtx.Response.StatusCode(), createCtx.Response.Body())
	}
	var created AccountResponse
	if err := json.Unmarshal(createCtx.Response.Body(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ManagementType != models.AccountManagementAPI {
		t.Fatalf("expected managementType=api, got %s", created.ManagementType)
	}
	if created.SyncConfig == nil || created.SyncConfig.Provider != "binance" || created.SyncConfig.CredentialsHint != "abcd****5678" {
		t.Fatalf("unexpected syncConfig: %+v", created.SyncConfig)
	}

	// 1. Creating a manual holding in the API account must be rejected (403)
	addHoldingCtx := newResourceCtx("POST", "/api/portfolios/"+portfolio.ID.String()+"/holdings", map[string]any{
		"assetId":   "stocks",
		"symbol":    "BTC.CC",
		"market":    "CRYPTO",
		"currency":  "USD",
		"shares":    "1",
		"price":     "90000",
		"costPrice": "80000",
		"accountId": created.ID,
	})
	addHoldingCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}}
	CreateHolding(db)(context.Background(), addHoldingCtx)
	if addHoldingCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 when creating holding in API account, got %d: %s", addHoldingCtx.Response.StatusCode(), addHoldingCtx.Response.Body())
	}

	// Seed a synced holding directly (as reconciler does) to verify edit/delete/sell/lot/dividend protection
	apiHolding := models.Holding{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: portfolio.ID,
		AccountID:   created.ID,
		AssetId:     "stocks",
		Symbol:      "BTC.CC",
		Name:        "BTC",
		Market:      "CRYPTO",
		Currency:    "USD",
		Shares:      decimal.NewFromInt(1),
		Price:       decimal.NewFromInt(90000),
		CostPrice:   decimal.NewFromInt(80000),
		Cost:        decimal.NewFromInt(80000),
		Value:       decimal.NewFromInt(90000),
		Date:        time.Now(),
	}
	apiLot := models.HoldingLot{
		ID:         uuid.New(),
		HoldingID:  apiHolding.ID,
		Type:       "buy",
		Date:       time.Now(),
		Shares:     decimal.NewFromInt(1),
		CostPrice:  decimal.NewFromInt(80000),
		Cost:       decimal.NewFromInt(80000),
		ValueAdded: decimal.NewFromInt(90000),
		Source:     "api_sync",
	}
	if err := db.Create(&apiHolding).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiLot).Error; err != nil {
		t.Fatal(err)
	}

	// 2. UpdateHolding must return 403
	updCtx := newResourceCtx("PATCH", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+apiHolding.ID.String(), map[string]any{
		"name": "Hacked",
	})
	updCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: apiHolding.ID.String()}}
	UpdateHolding(db)(context.Background(), updCtx)
	if updCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 on UpdateHolding, got %d", updCtx.Response.StatusCode())
	}

	// 3. SellHolding must return 403
	sellCtx := newResourceCtx("POST", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+apiHolding.ID.String()+"/sell", map[string]any{
		"shares": "0.5", "price": "95000",
	})
	sellCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: apiHolding.ID.String()}}
	SellHolding(db)(context.Background(), sellCtx)
	if sellCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 on SellHolding, got %d", sellCtx.Response.StatusCode())
	}

	// 4. DeleteLot must return 403
	delLotCtx := newResourceCtx("DELETE", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+apiHolding.ID.String()+"/lots/"+apiLot.ID.String(), nil)
	delLotCtx.Params = param.Params{
		{Key: "pid", Value: portfolio.ID.String()},
		{Key: "hid", Value: apiHolding.ID.String()},
		{Key: "lid", Value: apiLot.ID.String()},
	}
	DeleteLot(db)(context.Background(), delLotCtx)
	if delLotCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 on DeleteLot, got %d", delLotCtx.Response.StatusCode())
	}

	// 5. RecordDividend must return 403
	divCtx := newResourceCtx("POST", "/api/portfolios/"+portfolio.ID.String()+"/dividends", map[string]any{
		"holdingId":   apiHolding.ID,
		"grossAmount": "100",
		"taxAmount":   "0",
		"type":        "cash",
		"paymentDate": time.Now().Format(time.RFC3339),
	})
	divCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}}
	RecordDividend(db)(context.Background(), divCtx)
	if divCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 on RecordDividend, got %d", divCtx.Response.StatusCode())
	}

	// 6. DeleteHolding must return 403
	delHoldCtx := newResourceCtx("DELETE", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+apiHolding.ID.String(), nil)
	delHoldCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: apiHolding.ID.String()}}
	DeleteHolding(db)(context.Background(), delHoldCtx)
	if delHoldCtx.Response.StatusCode() != http.StatusForbidden {
		t.Fatalf("expected 403 on DeleteHolding, got %d", delHoldCtx.Response.StatusCode())
	}

	// 7. ConvertAccountToManual detaches API sync and allows editing afterwards
	convCtx := newResourceCtx("POST", "/api/accounts/"+created.ID.String()+"/convert-to-manual", nil)
	convCtx.Params = param.Params{{Key: "id", Value: created.ID.String()}}
	ConvertAccountToManual(db, sched)(context.Background(), convCtx)
	if convCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 on ConvertAccountToManual, got %d: %s", convCtx.Response.StatusCode(), convCtx.Response.Body())
	}
	var converted AccountResponse
	if err := json.Unmarshal(convCtx.Response.Body(), &converted); err != nil {
		t.Fatal(err)
	}
	if converted.ManagementType != models.AccountManagementManual || converted.SyncConfig != nil {
		t.Fatalf("expected manual account without syncConfig, got %+v", converted)
	}

	// Now UpdateHolding succeeds
	updCtx2 := newResourceCtx("PATCH", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+apiHolding.ID.String(), map[string]any{
		"name": "Bitcoin",
	})
	updCtx2.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: apiHolding.ID.String()}}
	UpdateHolding(db)(context.Background(), updCtx2)
	if updCtx2.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 on UpdateHolding after conversion, got %d: %s", updCtx2.Response.StatusCode(), updCtx2.Response.Body())
	}

	// Verify ListAccountProviders returns Binance
	provCtx := newResourceCtx("GET", "/api/account-providers", nil)
	ListAccountProviders(reg)(context.Background(), provCtx)
	if provCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 on ListAccountProviders, got %d", provCtx.Response.StatusCode())
	}
	var metas []accountsync.ProviderMeta
	if err := json.Unmarshal(provCtx.Response.Body(), &metas); err != nil {
		t.Fatal(err)
	}
	if len(metas) == 0 || metas[0].ID != "binance" {
		t.Fatalf("expected binance provider, got %+v", metas)
	}

	// Keep httptest imported/used if needed for future end-to-end sync test
	_ = httptest.NewRecorder()
}

func TestReconcile_TradesDividendsAndSnapshotHybridIdempotency(t *testing.T) {
	db := setupTestDB(t)

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "Binance Stocks", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}

	cfg := models.AccountSyncConfig{
		AccountID:         apiAccount.ID,
		UserID:            testUserID,
		TargetPortfolioID: portfolio.ID,
		Provider:          "binance",
		SyncMode:          models.AccountSyncModeTransactions,
	}

	t1 := time.Date(2026, 11, 1, 14, 30, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	tDiv := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)

	payload := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId:   "stocks",
				Symbol:    "AAPL",
				Name:      "AAPL",
				Market:    "US",
				Currency:  "USD",
				Shares:    decimal.RequireFromString("5"), // 2 opening balance + 4 bought - 1 sold = 5
				Price:     decimal.RequireFromString("200"),
				CostPrice: decimal.RequireFromString("200"),
			},
		},
		Trades: []accountsync.SyncedTrade{
			{
				ExternalID: "binance:eq_trade:exec-1",
				AssetId:    "stocks",
				Symbol:     "AAPL",
				Name:       "AAPL",
				Market:     "US",
				Currency:   "USD",
				Type:       "buy",
				Date:       t1,
				Shares:     decimal.RequireFromString("4"),
				Price:      decimal.RequireFromString("180"),
				Fee:        decimal.RequireFromString("0.5"),
			},
			{
				ExternalID: "binance:eq_trade:exec-2",
				AssetId:    "stocks",
				Symbol:     "AAPL",
				Name:       "AAPL",
				Market:     "US",
				Currency:   "USD",
				Type:       "sell",
				Date:       t2,
				Shares:     decimal.RequireFromString("1"),
				Price:      decimal.RequireFromString("195"),
				Fee:        decimal.RequireFromString("0.2"),
			},
		},
		Dividends: []accountsync.SyncedDividend{
			{
				ExternalID:  "binance:corp_action:9001",
				Symbol:      "AAPL",
				Market:      "US",
				Currency:    "USD",
				PaymentDate: tDiv,
				GrossAmount: decimal.RequireFromString("2.50"),
				TaxAmount:   decimal.Zero,
				Type:        "cash",
				Note:        "Binance 公司行动现金分红 (EQ_AAPL)",
			},
		},
	}

	res1, err := accountsync.Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatalf("first Reconcile failed: %v", err)
	}
	if res1.Created != 1 || res1.TradesAdded != 2 || res1.DividendsAdded != 1 {
		t.Fatalf("unexpected first reconcile result: %+v", res1)
	}

	var holdings []models.Holding
	if err := db.Where("account_id = ?", cfg.AccountID).Find(&holdings).Error; err != nil {
		t.Fatalf("query holdings: %v", err)
	}
	if len(holdings) != 1 {
		t.Fatalf("expected 1 holding, got %d", len(holdings))
	}
	h := holdings[0]
	if h.Symbol != "AAPL.US" || !h.Shares.Equal(decimal.RequireFromString("5")) {
		t.Fatalf("unexpected holding: symbol=%s shares=%s", h.Symbol, h.Shares)
	}
	if !h.TotalDividends.Equal(decimal.RequireFromString("2.50")) {
		t.Fatalf("expected TotalDividends 2.50, got %s", h.TotalDividends)
	}

	lots, err := models.LoadLots(db, h.ID)
	if err != nil {
		t.Fatalf("load lots: %v", err)
	}
	// Expect 3 lots: 2 tracked trades + 1 balancing opening lot (+2 shares)
	if len(lots) != 3 {
		t.Fatalf("expected 3 lots (2 trades + 1 balancing), got %d: %+v", len(lots), lots)
	}

	// Second reconcile with exact same payload must be 100% idempotent.
	res2, err := accountsync.Reconcile(context.Background(), db, cfg, payload)
	if err != nil {
		t.Fatalf("second Reconcile failed: %v", err)
	}
	if res2.TradesAdded != 0 || res2.DividendsAdded != 0 || res2.Created != 0 || res2.Updated != 1 {
		t.Fatalf("expected idempotent second reconcile, got %+v", res2)
	}
}

func TestReconcile_PartialSnapshotDoesNotZeroMissingHoldings(t *testing.T) {
	db := setupTestDB(t)

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "Binance Partial", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}

	cfg := models.AccountSyncConfig{
		AccountID:         apiAccount.ID,
		UserID:            testUserID,
		TargetPortfolioID: portfolio.ID,
		Provider:          "binance",
		SyncMode:          models.AccountSyncModeSnapshot,
	}

	// Initial full snapshot with BTC and AAPL.
	fullPayload := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "BTC", Name: "BTC", Market: "CRYPTO", Currency: "USD",
				Shares: decimal.RequireFromString("0.5"), Price: decimal.RequireFromString("90000"), CostPrice: decimal.RequireFromString("90000"),
			},
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("3"), Price: decimal.RequireFromString("200"), CostPrice: decimal.RequireFromString("200"),
			},
		},
	}
	if _, err := accountsync.Reconcile(context.Background(), db, cfg, fullPayload); err != nil {
		t.Fatalf("initial full Reconcile failed: %v", err)
	}

	// Partial snapshot missing AAPL (e.g. Funding/Tokenized endpoint failed): AAPL must NOT be zeroed out.
	partialPayload := &accountsync.SyncPayload{
		PartialSnapshot: true,
		Warnings:        []string{"资金账户(Funding)拉取失败，已跳过缺失持仓清零"},
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "BTC", Name: "BTC", Market: "CRYPTO", Currency: "USD",
				Shares: decimal.RequireFromString("0.5"), Price: decimal.RequireFromString("91000"), CostPrice: decimal.RequireFromString("90000"),
			},
		},
	}
	partialRes, err := accountsync.Reconcile(context.Background(), db, cfg, partialPayload)
	if err != nil {
		t.Fatalf("partial Reconcile failed: %v", err)
	}
	if partialRes.Cleared != 0 || !partialRes.Partial || len(partialRes.Warnings) != 1 {
		t.Fatalf("expected Partial=true, Cleared=0, 1 warning; got %+v", partialRes)
	}

	var aapl models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", apiAccount.ID, "AAPL.US").First(&aapl).Error; err != nil {
		t.Fatalf("query AAPL.US after partial reconcile: %v", err)
	}
	if !aapl.Shares.Equal(decimal.RequireFromString("3")) {
		t.Fatalf("expected AAPL.US shares to remain 3 after partial snapshot, got %s", aapl.Shares)
	}

	// Full snapshot missing AAPL (PartialSnapshot=false): AAPL should be zeroed out as vanished.
	completeMissingPayload := &accountsync.SyncPayload{
		PartialSnapshot: false,
		Positions:       partialPayload.Positions,
	}
	clearRes, err := accountsync.Reconcile(context.Background(), db, cfg, completeMissingPayload)
	if err != nil {
		t.Fatalf("complete Reconcile failed: %v", err)
	}
	if clearRes.Cleared != 1 {
		t.Fatalf("expected Cleared=1 on complete snapshot, got %+v", clearRes)
	}
	if err := db.Where("account_id = ? AND symbol = ?", apiAccount.ID, "AAPL.US").First(&aapl).Error; err != nil {
		t.Fatalf("query AAPL.US after complete reconcile: %v", err)
	}
	if !aapl.Shares.IsZero() {
		t.Fatalf("expected AAPL.US shares to be 0 after complete snapshot, got %s", aapl.Shares)
	}
}

func TestReconcile_PreservesOpeningCost_BalancingSellDate_AndManualCostOverride(t *testing.T) {
	db := setupTestDB(t)

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "Binance Cost", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}

	cfg := models.AccountSyncConfig{
		AccountID:         apiAccount.ID,
		UserID:            testUserID,
		TargetPortfolioID: portfolio.ID,
		Provider:          "binance",
		SyncMode:          models.AccountSyncModeTransactions,
	}

	tBuy := time.Date(2026, 11, 1, 14, 30, 0, 0, time.UTC)

	// 1. Initial hybrid sync: 2 opening shares + 3 tracked buy shares @ 180 = 5 shares, market price 200, no broker CostPrice.
	payload1 := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("5"), Price: decimal.RequireFromString("200"), CostPrice: decimal.Zero,
			},
		},
		Trades: []accountsync.SyncedTrade{
			{
				ExternalID: "binance:eq_trade:buy-1", AssetId: "stocks", Symbol: "AAPL", Name: "AAPL",
				Market: "US", Currency: "USD", Type: "buy", Date: tBuy,
				Shares: decimal.RequireFromString("3"), Price: decimal.RequireFromString("180"), Fee: decimal.Zero,
			},
		},
	}
	if _, err := accountsync.Reconcile(context.Background(), db, cfg, payload1); err != nil {
		t.Fatalf("payload1 reconcile: %v", err)
	}

	// 2. Market price jumps to 260 on next sync; opening lot cost MUST NOT drift from 200 to 260.
	payload2 := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("5"), Price: decimal.RequireFromString("260"), CostPrice: decimal.Zero,
			},
		},
	}
	if _, err := accountsync.Reconcile(context.Background(), db, cfg, payload2); err != nil {
		t.Fatalf("payload2 reconcile: %v", err)
	}

	var aapl models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", apiAccount.ID, "AAPL.US").First(&aapl).Error; err != nil {
		t.Fatal(err)
	}
	// Total cost should stay 2*200 + 3*180 = 940 (not 2*260 + 3*180 = 1060).
	if !aapl.Cost.Equal(decimal.RequireFromString("940")) {
		t.Fatalf("opening lot cost drifted after price jump: expected 940, got %s", aapl.Cost)
	}

	// 3. User manually overrides API holding costPrice to 150 via UpdateHolding.
	costCtx := newResourceCtx("PATCH", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+aapl.ID.String(), map[string]any{
		"costPrice": "150",
	})
	costCtx.Params = param.Params{
		{Key: "pid", Value: portfolio.ID.String()},
		{Key: "id", Value: aapl.ID.String()},
	}
	UpdateHolding(db)(context.Background(), costCtx)
	if costCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 on API costPrice override, got %d: %s", costCtx.Response.StatusCode(), costCtx.Response.Body())
	}

	// 4. Subsequent sync (even with broker CostPrice=220) must preserve user's 150 override.
	payload3 := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "AAPL", Name: "AAPL", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("5"), Price: decimal.RequireFromString("270"), CostPrice: decimal.RequireFromString("220"),
			},
		},
	}
	if _, err := accountsync.Reconcile(context.Background(), db, cfg, payload3); err != nil {
		t.Fatalf("payload3 reconcile: %v", err)
	}
	if err := db.Where("id = ?", aapl.ID).First(&aapl).Error; err != nil {
		t.Fatal(err)
	}
	// Total cost should be 2*150 + 3*180 = 840.
	if !aapl.Cost.Equal(decimal.RequireFromString("840")) {
		t.Fatalf("manual cost override was not preserved after sync: expected 840, got %s", aapl.Cost)
	}

	// 5. Negative diff (tracked buys = 4 @ 100, live position = 3): balancing sell lot must be placed
	// AFTER the tracked buy so RecalcSellLotCosts computes proportional cost 100 (NOT 0).
	negPayload := &accountsync.SyncPayload{
		Positions: []accountsync.SyncedPosition{
			{
				AssetId: "stocks", Symbol: "MSFT", Name: "MSFT", Market: "US", Currency: "USD",
				Shares: decimal.RequireFromString("3"), Price: decimal.RequireFromString("120"), CostPrice: decimal.Zero,
			},
		},
		Trades: []accountsync.SyncedTrade{
			{
				ExternalID: "binance:eq_trade:msft-1", AssetId: "stocks", Symbol: "MSFT", Name: "MSFT",
				Market: "US", Currency: "USD", Type: "buy", Date: tBuy,
				Shares: decimal.RequireFromString("4"), Price: decimal.RequireFromString("100"), Fee: decimal.Zero,
			},
		},
	}
	if _, err := accountsync.Reconcile(context.Background(), db, cfg, negPayload); err != nil {
		t.Fatalf("negPayload reconcile: %v", err)
	}
	var msft models.Holding
	if err := db.Where("account_id = ? AND symbol = ?", apiAccount.ID, "MSFT.US").First(&msft).Error; err != nil {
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
	if !msft.Cost.Equal(decimal.RequireFromString("300")) {
		t.Fatalf("expected remaining MSFT.US cost 300, got %s", msft.Cost)
	}
}

func TestAccountSyncScheduler_RecoverStaleSyncingOnStart(t *testing.T) {
	db := setupTestDB(t)
	cipher, err := accountsync.NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "Stuck Sync Account", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}

	enc, err := cipher.EncryptCredentials(accountsync.Credentials{"apiKey": "k", "apiSecret": "s"})
	if err != nil {
		t.Fatal(err)
	}
	stuckCfg := models.AccountSyncConfig{
		AccountID:            apiAccount.ID,
		UserID:               testUserID,
		Provider:             "binance",
		TargetPortfolioID:    portfolio.ID,
		EncryptedCredentials: enc,
		SyncMode:             models.AccountSyncModeSnapshot,
		SyncIntervalMinutes:  0,
		Enabled:              false,
		Status:               models.AccountSyncStatusSyncing,
	}
	if err := db.Create(&stuckCfg).Error; err != nil {
		t.Fatal(err)
	}

	reg := accountsync.NewRegistry(binance.New())
	sched := scheduler.NewAccountSyncScheduler(db, reg, cipher, nil)
	defer sched.Stop()

	var recovered models.AccountSyncConfig
	if err := db.First(&recovered, "account_id = ?", apiAccount.ID).Error; err != nil {
		t.Fatal(err)
	}
	if recovered.Status != models.AccountSyncStatusError {
		t.Fatalf("expected stale syncing status to recover to error, got %q", recovered.Status)
	}
	if recovered.LastError == "" {
		t.Fatalf("expected recovery last_error message to be populated")
	}
}

func TestAPIAccount_HideAndUnhideHolding(t *testing.T) {
	db := setupTestDB(t)
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})
	cipher, err := accountsync.NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	reg := accountsync.NewRegistry(binance.New())
	sched := scheduler.NewAccountSyncScheduler(db, reg, cipher, nil)
	defer sched.Stop()

	portfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true,
	}
	manualAcc := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "手工账户", ManagementType: models.AccountManagementManual, IsDefault: true,
	}
	apiAcc := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "Binance", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&manualAcc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAcc).Error; err != nil {
		t.Fatal(err)
	}
	enc, err := cipher.EncryptCredentials(accountsync.Credentials{"apiKey": "k", "apiSecret": "s"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AccountSyncConfig{
		AccountID:            apiAcc.ID,
		UserID:               testUserID,
		Provider:             "binance",
		TargetPortfolioID:    portfolio.ID,
		EncryptedCredentials: enc,
		SyncMode:             models.AccountSyncModeSnapshot,
		SyncIntervalMinutes:  0,
		Enabled:              false,
		Status:               models.AccountSyncStatusIdle,
	}).Error; err != nil {
		t.Fatal(err)
	}

	manualHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolio.ID, AccountID: manualAcc.ID,
		AssetId: models.AssetStocks, Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), CostPrice: decimal.NewFromInt(80),
		Cost: decimal.NewFromInt(800), Value: decimal.NewFromInt(1000), Date: time.Now(),
	}
	btcHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolio.ID, AccountID: apiAcc.ID,
		AssetId: models.AssetCrypto, Symbol: "BTC.CC", Name: "BTC", Market: "CRYPTO", Currency: "CNY",
		Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(500), CostPrice: decimal.NewFromInt(400),
		Cost: decimal.NewFromInt(400), Value: decimal.NewFromInt(500), Date: time.Now(),
	}
	ethHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolio.ID, AccountID: apiAcc.ID,
		AssetId: models.AssetCrypto, Symbol: "ETH.CC", Name: "ETH", Market: "CRYPTO", Currency: "CNY",
		Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(300), CostPrice: decimal.NewFromInt(200),
		Cost: decimal.NewFromInt(400), Value: decimal.NewFromInt(600), Date: time.Now(),
	}
	if err := db.Create(&[]models.Holding{manualHolding, btcHolding, ethHolding}).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Manual account holding cannot be hidden
	manualHideCtx := newResourceCtx("PATCH", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+manualHolding.ID.String(), map[string]any{
		"hidden": true,
	})
	manualHideCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: manualHolding.ID.String()}}
	UpdateHolding(db)(context.Background(), manualHideCtx)
	if manualHideCtx.Response.StatusCode() != http.StatusBadRequest {
		t.Fatalf("expected 400 when hiding manual holding, got %d: %s", manualHideCtx.Response.StatusCode(), manualHideCtx.Response.Body())
	}

	// 2. Hide ETH.CC on API account
	hideCtx := newResourceCtx("PATCH", "/api/portfolios/"+portfolio.ID.String()+"/holdings/"+ethHolding.ID.String(), map[string]any{
		"hidden": true,
	})
	hideCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}, {Key: "id", Value: ethHolding.ID.String()}}
	UpdateHolding(db)(context.Background(), hideCtx)
	if hideCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 when hiding API holding, got %d: %s", hideCtx.Response.StatusCode(), hideCtx.Response.Body())
	}
	var updated HoldingResponse
	if err := json.Unmarshal(hideCtx.Response.Body(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.Hidden {
		t.Fatalf("expected updated holding to have hidden=true")
	}

	// 3. ListHoldings excludes hidden by default, includes with include_hidden=true
	listCtx := newResourceCtx("GET", "/api/portfolios/"+portfolio.ID.String()+"/holdings?merge=true", nil)
	listCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}}
	ListHoldings(db, router)(context.Background(), listCtx)
	if listCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("ListHoldings status=%d", listCtx.Response.StatusCode())
	}
	var visibleMerged []MergedHolding
	if err := json.Unmarshal(listCtx.Response.Body(), &visibleMerged); err != nil {
		t.Fatal(err)
	}
	if len(visibleMerged) != 2 {
		t.Fatalf("expected 2 visible holdings, got %d", len(visibleMerged))
	}

	listAllCtx := newResourceCtx("GET", "/api/portfolios/"+portfolio.ID.String()+"/holdings?include_hidden=true", nil)
	listAllCtx.Params = param.Params{{Key: "pid", Value: portfolio.ID.String()}}
	ListHoldings(db, router)(context.Background(), listAllCtx)
	var allHoldings []HoldingResponse
	if err := json.Unmarshal(listAllCtx.Response.Body(), &allHoldings); err != nil {
		t.Fatal(err)
	}
	if len(allHoldings) != 3 {
		t.Fatalf("expected 3 holdings with include_hidden=true, got %d", len(allHoldings))
	}

	// 4. Account holdings endpoints exclude hidden by default, include with include_hidden=true
	accHoldingsCtx := newResourceCtx("GET", "/api/accounts/"+apiAcc.ID.String()+"/holdings", nil)
	accHoldingsCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	ListAccountHoldings(db, router)(context.Background(), accHoldingsCtx)
	var accVisible []HoldingResponse
	if err := json.Unmarshal(accHoldingsCtx.Response.Body(), &accVisible); err != nil {
		t.Fatal(err)
	}
	if len(accVisible) != 1 || accVisible[0].Symbol != "BTC.CC" {
		t.Fatalf("expected only BTC.CC visible in account holdings, got %+v", accVisible)
	}

	accAllCtx := newResourceCtx("GET", "/api/accounts/"+apiAcc.ID.String()+"/holdings?include_hidden=true", nil)
	accAllCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	ListAccountHoldings(db, router)(context.Background(), accAllCtx)
	var accAll []HoldingResponse
	if err := json.Unmarshal(accAllCtx.Response.Body(), &accAll); err != nil {
		t.Fatal(err)
	}
	if len(accAll) != 2 {
		t.Fatalf("expected 2 account holdings with include_hidden=true, got %d", len(accAll))
	}

	// 5. Summary & Principal exclude hidden ETH.CC (value=600, cost=400)
	sumCtx := newResourceCtx("GET", "/api/summary?currency=CNY", nil)
	GetSummary(db, router)(context.Background(), sumCtx)
	if sumCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("GetSummary status=%d: %s", sumCtx.Response.StatusCode(), sumCtx.Response.Body())
	}
	var sumResp SummaryResponse
	if err := json.Unmarshal(sumCtx.Response.Body(), &sumResp); err != nil {
		t.Fatal(err)
	}
	// Visible total = AAPL(1000) + BTC(500) = 1500; API principal = BTC(400)
	if !sumResp.Total.Equal(decimal.NewFromInt(1500)) {
		t.Fatalf("expected summary total=1500 excluding hidden ETH, got %s", sumResp.Total)
	}
	if !sumResp.Principal.Equal(decimal.NewFromInt(400)) {
		t.Fatalf("expected summary principal=400 excluding hidden ETH, got %s", sumResp.Principal)
	}

	// 6. Converting API account to manual automatically unhides hidden holdings
	convCtx := newResourceCtx("POST", "/api/accounts/"+apiAcc.ID.String()+"/convert-to-manual", nil)
	convCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	ConvertAccountToManual(db, sched)(context.Background(), convCtx)
	if convCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("ConvertAccountToManual status=%d: %s", convCtx.Response.StatusCode(), convCtx.Response.Body())
	}
	var afterConvert models.Holding
	if err := db.First(&afterConvert, "id = ?", ethHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if afterConvert.Hidden {
		t.Fatalf("expected hidden holding to be unhidden after converting account to manual")
	}
}

func TestUpdateAccount_TargetPortfolioConflictReturns409(t *testing.T) {
	db := setupTestDB(t)
	cipher, err := accountsync.NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	reg := accountsync.NewRegistry(binance.New())
	sched := scheduler.NewAccountSyncScheduler(db, reg, cipher, nil)
	defer sched.Stop()

	portfolioA := models.Portfolio{ID: uuid.New(), UserID: testUserID, Name: "组合A", IsDefault: true}
	portfolioB := models.Portfolio{ID: uuid.New(), UserID: testUserID, Name: "组合B"}
	apiAcc := models.Account{ID: uuid.New(), UserID: testUserID, Name: "Binance API", ManagementType: models.AccountManagementAPI}
	if err := db.Create(&portfolioA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&portfolioB).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAcc).Error; err != nil {
		t.Fatal(err)
	}
	cfg := models.AccountSyncConfig{
		AccountID:         apiAcc.ID,
		UserID:            testUserID,
		Provider:          "binance",
		TargetPortfolioID: portfolioA.ID,
		SyncMode:          "snapshot",
		Enabled:           true,
	}
	if err := db.Create(&cfg).Error; err != nil {
		t.Fatal(err)
	}

	// Seed conflicting symbol holding (BTC.CC) in both portfolioA and portfolioB under the same API account,
	// plus a non-conflicting ETH.CC in portfolioA.
	btcA := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolioA.ID, AccountID: apiAcc.ID,
		AssetId: "stocks", Symbol: "BTC.CC", Name: "BTC", Market: "CRYPTO", Currency: "USD",
		Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(90000), Value: decimal.NewFromInt(90000), Cost: decimal.NewFromInt(80000),
	}
	btcB := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolioB.ID, AccountID: apiAcc.ID,
		AssetId: "stocks", Symbol: "BTC.CC", Name: "BTC", Market: "CRYPTO", Currency: "USD",
		Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(90000), Value: decimal.NewFromInt(180000), Cost: decimal.NewFromInt(160000),
	}
	ethA := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolioA.ID, AccountID: apiAcc.ID,
		AssetId: "stocks", Symbol: "ETH.CC", Name: "ETH", Market: "CRYPTO", Currency: "USD",
		Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(3000), Value: decimal.NewFromInt(15000), Cost: decimal.NewFromInt(12000),
	}
	if err := db.Create(&btcA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&btcB).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ethA).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Switching targetPortfolioId to portfolioB must return 409 Conflict and roll back.
	conflictCtx := newResourceCtx("PUT", "/api/accounts/"+apiAcc.ID.String(), map[string]any{
		"syncConfig": map[string]any{
			"targetPortfolioId": portfolioB.ID,
		},
	})
	conflictCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	UpdateAccount(db, sched)(context.Background(), conflictCtx)
	if conflictCtx.Response.StatusCode() != http.StatusConflict {
		t.Fatalf("expected 409 on target portfolio symbol conflict, got %d: %s", conflictCtx.Response.StatusCode(), conflictCtx.Response.Body())
	}

	var unchangedCfg models.AccountSyncConfig
	if err := db.Where("account_id = ?", apiAcc.ID).First(&unchangedCfg).Error; err != nil {
		t.Fatal(err)
	}
	if unchangedCfg.TargetPortfolioID != portfolioA.ID {
		t.Fatalf("expected targetPortfolioId to remain %s after 409, got %s", portfolioA.ID, unchangedCfg.TargetPortfolioID)
	}
	var unchangedETH models.Holding
	if err := db.First(&unchangedETH, "id = ?", ethA.ID).Error; err != nil {
		t.Fatal(err)
	}
	if unchangedETH.PortfolioID != portfolioA.ID {
		t.Fatalf("expected ETH holding to stay in portfolioA after 409, got %s", unchangedETH.PortfolioID)
	}

	// 2. Remove symbol conflict, add non-symbol (assetId + name) conflict -> also 409.
	if err := db.Delete(&btcA).Error; err != nil {
		t.Fatal(err)
	}
	cashA := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolioA.ID, AccountID: apiAcc.ID,
		AssetId: "cash", Symbol: "", Name: "USDT 活期", Currency: "USD",
		Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	cashB := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: portfolioB.ID, AccountID: apiAcc.ID,
		AssetId: "cash", Symbol: "", Name: "USDT 活期", Currency: "USD",
		Value: decimal.NewFromInt(500), Cost: decimal.NewFromInt(500),
	}
	if err := db.Create(&cashA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&cashB).Error; err != nil {
		t.Fatal(err)
	}

	noSymCtx := newResourceCtx("PUT", "/api/accounts/"+apiAcc.ID.String(), map[string]any{
		"syncConfig": map[string]any{
			"targetPortfolioId": portfolioB.ID,
		},
	})
	noSymCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	UpdateAccount(db, sched)(context.Background(), noSymCtx)
	if noSymCtx.Response.StatusCode() != http.StatusConflict {
		t.Fatalf("expected 409 on non-symbol holding conflict, got %d: %s", noSymCtx.Response.StatusCode(), noSymCtx.Response.Body())
	}

	// 3. Once conflicts are cleared, switching targetPortfolioId succeeds (200) and moves ETH.CC to portfolioB.
	if err := db.Delete(&cashA).Error; err != nil {
		t.Fatal(err)
	}
	okCtx := newResourceCtx("PUT", "/api/accounts/"+apiAcc.ID.String(), map[string]any{
		"syncConfig": map[string]any{
			"targetPortfolioId": portfolioB.ID,
		},
	})
	okCtx.Params = param.Params{{Key: "id", Value: apiAcc.ID.String()}}
	UpdateAccount(db, sched)(context.Background(), okCtx)
	if okCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 after clearing conflicts, got %d: %s", okCtx.Response.StatusCode(), okCtx.Response.Body())
	}
	var movedETH models.Holding
	if err := db.First(&movedETH, "id = ?", ethA.ID).Error; err != nil {
		t.Fatal(err)
	}
	if movedETH.PortfolioID != portfolioB.ID {
		t.Fatalf("expected ETH holding to move to portfolioB, got %s", movedETH.PortfolioID)
	}
}

type stubOAuthProvider struct {
	id string
}

func (s stubOAuthProvider) ID() string { return s.id }
func (s stubOAuthProvider) Meta() accountsync.ProviderMeta {
	return accountsync.ProviderMeta{
		ID:          s.id,
		DisplayName: "Stub OAuth",
		CredentialFields: []accountsync.CredentialFieldSpec{
			{Key: "refreshToken", Label: "Refresh Token", Required: true, Secret: true},
		},
	}
}
func (s stubOAuthProvider) Validate(_ context.Context, creds accountsync.Credentials) (accountsync.Credentials, error) {
	return creds, nil
}
func (s stubOAuthProvider) Sync(_ context.Context, _ string, _ accountsync.Credentials, _ string) (*accountsync.SyncPayload, error) {
	return &accountsync.SyncPayload{}, nil
}
func (s stubOAuthProvider) BuildAuthURL(_ accountsync.Credentials) (string, error) {
	return "https://example.test/oauth", nil
}
func (s stubOAuthProvider) ExchangeCode(_ context.Context, creds accountsync.Credentials, code string) (accountsync.Credentials, error) {
	updated := make(accountsync.Credentials, len(creds)+1)
	for k, v := range creds {
		updated[k] = v
	}
	updated["refreshToken"] = "new-token-" + code
	return updated, nil
}

func TestExchangeProviderOAuthCode_ResetsErrorStatusToIdle(t *testing.T) {
	db := setupTestDB(t)
	cipher, err := accountsync.NewCipher("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	reg := accountsync.NewRegistry(stubOAuthProvider{id: "stub-oauth"})
	sched := scheduler.NewAccountSyncScheduler(db, reg, cipher, nil)
	defer sched.Stop()

	portfolio := models.Portfolio{ID: uuid.New(), UserID: testUserID, Name: "主组合", IsDefault: true}
	apiAcc := models.Account{ID: uuid.New(), UserID: testUserID, Name: "OAuth Account", ManagementType: models.AccountManagementAPI}
	if err := db.Create(&portfolio).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAcc).Error; err != nil {
		t.Fatal(err)
	}
	enc, err := cipher.EncryptCredentials(accountsync.Credentials{"refreshToken": "expired-token"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := models.AccountSyncConfig{
		AccountID:            apiAcc.ID,
		UserID:               testUserID,
		Provider:             "stub-oauth",
		TargetPortfolioID:    portfolio.ID,
		EncryptedCredentials: enc,
		SyncMode:             models.AccountSyncModeSnapshot,
		Enabled:              true,
		Status:               models.AccountSyncStatusError,
		LastError:            "token expired",
	}
	if err := db.Create(&cfg).Error; err != nil {
		t.Fatal(err)
	}

	reqCtx := newResourceCtx("POST", "/api/account-sync/oauth/exchange", map[string]any{
		"provider":    "stub-oauth",
		"accountId":   apiAcc.ID.String(),
		"callbackUrl": "code-123",
	})
	ExchangeProviderOAuthCode(db, sched)(context.Background(), reqCtx)
	if reqCtx.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", reqCtx.Response.StatusCode(), reqCtx.Response.Body())
	}

	var resp struct {
		Success    bool                      `json:"success"`
		SyncConfig models.AccountSyncSummary `json:"syncConfig"`
	}
	if err := json.Unmarshal(reqCtx.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Success || resp.SyncConfig.Status != models.AccountSyncStatusIdle || resp.SyncConfig.LastError != "" {
		t.Fatalf("expected idle status and empty lastError in response, got %+v", resp.SyncConfig)
	}

	var saved models.AccountSyncConfig
	if err := db.First(&saved, "account_id = ?", apiAcc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != models.AccountSyncStatusIdle || saved.LastError != "" {
		t.Fatalf("expected DB status=idle and lastError='', got status=%q lastError=%q", saved.Status, saved.LastError)
	}

	// Non-error status (e.g. success) should be preserved across re-authorization.
	if err := db.Model(&models.AccountSyncConfig{}).Where("account_id = ?", apiAcc.ID).
		Update("status", models.AccountSyncStatusSuccess).Error; err != nil {
		t.Fatal(err)
	}
	reqCtx2 := newResourceCtx("POST", "/api/account-sync/oauth/exchange", map[string]any{
		"provider":    "stub-oauth",
		"accountId":   apiAcc.ID.String(),
		"callbackUrl": "code-456",
	})
	ExchangeProviderOAuthCode(db, sched)(context.Background(), reqCtx2)
	if reqCtx2.Response.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200 on second exchange, got %d: %s", reqCtx2.Response.StatusCode(), reqCtx2.Response.Body())
	}
	if err := db.First(&saved, "account_id = ?", apiAcc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != models.AccountSyncStatusSuccess {
		t.Fatalf("expected success status preserved, got %q", saved.Status)
	}
}
