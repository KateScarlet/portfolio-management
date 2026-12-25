package handlers

import (
	"context"
	"encoding/json/v2"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func setupHoldingsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupTestDB(t)
	if err := db.Create(&models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "默认账户", IsDefault: true,
	}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func testRouter() *marketsource.Router {
	return emptyTestRouter
}

func newUserCtx(method, path string, body any) *app.RequestContext {
	c := app.NewContext(1)
	c.Request.SetRequestURI(path)
	c.Request.Header.SetMethod(method)
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	if body != nil {
		b, _ := json.Marshal(body)
		c.Request.SetBodyRaw(b)
	}
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}}
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})
	return c
}

// --- ListHoldings ---

func TestListHoldings_Empty(t *testing.T) {
	db := setupHoldingsTestDB(t)
	c := newUserCtx("GET", "/api/holdings", nil)

	ListHoldings(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}
	var holdings []models.Holding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 0 {
		t.Errorf("expected 0 holdings, got %d", len(holdings))
	}
}

func TestListHoldings_ReturnsUserHoldings(t *testing.T) {
	db := setupHoldingsTestDB(t)
	createTestHolding(t, db, 10, 100, 900)

	c := newUserCtx("GET", "/api/holdings", nil)
	ListHoldings(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}
	var holdings []models.Holding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 1 {
		t.Fatalf("expected 1 holding, got %d", len(holdings))
	}
	if holdings[0].Symbol != "TEST" {
		t.Errorf("expected symbol TEST, got %q", holdings[0].Symbol)
	}
}

func TestListHoldings_MergePreservesTotalDividends(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingID := createTestHolding(t, db, 10, 100, 900)
	if err := db.Model(&models.Holding{}).Where("id = ?", holdingID).
		Update("total_dividends", decimal.NewFromInt(85)).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("GET", "/api/holdings?merge=true", nil)
	ListHoldings(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var holdings []MergedHolding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 1 || !holdings[0].TotalDividends.Equal(decimal.NewFromInt(85)) {
		t.Fatalf("expected merged dividends=85, got %+v", holdings)
	}
}

func TestListHoldings_MergeDoesNotCombineDifferentMarketsOrCurrencies(t *testing.T) {
	db := setupHoldingsTestDB(t)
	firstAccount := models.Account{ID: uuid.New(), UserID: testUserID, Name: "US broker"}
	secondAccount := models.Account{ID: uuid.New(), UserID: testUserID, Name: "HK broker"}
	if err := db.Create(&firstAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&secondAccount).Error; err != nil {
		t.Fatal(err)
	}
	for _, holding := range []models.Holding{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: firstAccount.ID,
			AssetId: "stocks", Symbol: "ACME", Name: "Acme", Market: "US", Currency: "USD",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(90),
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: secondAccount.ID,
			AssetId: "stocks", Symbol: "ACME", Name: "Acme", Market: "HK", Currency: "HKD",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(90),
		},
	} {
		if err := db.Create(&holding).Error; err != nil {
			t.Fatal(err)
		}
	}

	c := newUserCtx("GET", "/api/holdings?merge=true", nil)
	ListHoldings(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var holdings []MergedHolding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 2 {
		t.Fatalf("expected separate holdings for USD/US and HKD/HK, got %+v", holdings)
	}
	for _, holding := range holdings {
		if !holding.Value.Equal(decimal.NewFromInt(100)) {
			t.Fatalf("position values must not be combined across currencies, got %s", holding.Value)
		}
	}
}

func TestListHoldings_MergePriceFallbackAndHiddenPassthrough(t *testing.T) {
	db := setupHoldingsTestDB(t)
	acc1 := models.Account{ID: uuid.New(), UserID: testUserID, Name: "账户A", ManagementType: models.AccountManagementAPI}
	acc2 := models.Account{ID: uuid.New(), UserID: testUserID, Name: "账户B", ManagementType: models.AccountManagementManual}
	if err := db.Create(&acc1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&acc2).Error; err != nil {
		t.Fatal(err)
	}

	// Deterministic UUID order so the zero-price holding is visited first by ORDER BY asset_id, id.
	idFirst := uuid.MustParse("00000000-0000-0000-0000-000000000010")
	idSecond := uuid.MustParse("00000000-0000-0000-0000-000000000020")
	idAllHidden := uuid.MustParse("00000000-0000-0000-0000-000000000030")

	for _, h := range []models.Holding{
		{
			ID: idFirst, UserID: testUserID, PortfolioID: testPortfolioID, AccountID: acc1.ID,
			AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "USD",
			Shares: decimal.NewFromInt(0), Price: decimal.Zero, Value: decimal.Zero, Cost: decimal.Zero,
			Hidden: true,
		},
		{
			ID: idSecond, UserID: testUserID, PortfolioID: testPortfolioID, AccountID: acc2.ID,
			AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Market: "US", Currency: "USD",
			Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(210), Value: decimal.NewFromInt(2100), Cost: decimal.NewFromInt(1800),
			Hidden: false,
		},
		{
			ID: idAllHidden, UserID: testUserID, PortfolioID: testPortfolioID, AccountID: acc1.ID,
			AssetId: "stocks", Symbol: "ETH.CC", Name: "ETH", Market: "CRYPTO", Currency: "USD",
			Shares: decimal.NewFromInt(2), Price: decimal.NewFromInt(3000), Value: decimal.NewFromInt(6000), Cost: decimal.NewFromInt(5000),
			Hidden: true,
		},
	} {
		if err := db.Create(&h).Error; err != nil {
			t.Fatal(err)
		}
	}

	c := newUserCtx("GET", "/api/holdings?merge=true&include_hidden=true", nil)
	ListHoldings(db, testRouter())(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var result []MergedHolding
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 merged holdings, got %d", len(result))
	}

	bySymbol := make(map[string]MergedHolding, len(result))
	for _, item := range result {
		bySymbol[item.Symbol] = item
	}

	aapl := bySymbol["AAPL.US"]
	if !aapl.Price.Equal(decimal.NewFromInt(210)) {
		t.Fatalf("expected merged AAPL price=210 when first row price=0, got %s", aapl.Price)
	}
	if aapl.Hidden {
		t.Fatalf("expected mixed hidden/visible merged AAPL to have hidden=false")
	}
	if len(aapl.Accounts) != 2 || !aapl.Accounts[0].Hidden || aapl.Accounts[1].Hidden {
		t.Fatalf("expected per-account hidden flags [true, false], got %+v", aapl.Accounts)
	}

	eth := bySymbol["ETH.CC"]
	if !eth.Hidden || len(eth.Accounts) != 1 || !eth.Accounts[0].Hidden {
		t.Fatalf("expected all-hidden merged ETH to preserve hidden=true, got %+v", eth)
	}
}

func TestListHoldings_OtherUserNotReturned(t *testing.T) {
	db := setupHoldingsTestDB(t)
	createTestHolding(t, db, 10, 100, 900)

	otherPortfolioID := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	otherUserID := uuid.MustParse("00000000-0000-0000-0000-000000000099")
	db.Create(&models.Portfolio{ID: otherPortfolioID, UserID: otherUserID, Name: "Other", IsDefault: true})

	c := app.NewContext(1)
	c.Request.SetRequestURI("/api/portfolios/" + otherPortfolioID.String() + "/holdings")
	c.Request.Header.SetMethod("GET")
	c.Params = param.Params{{Key: "pid", Value: otherPortfolioID.String()}}
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   otherUserID,
		Username: "other",
		Role:     "user",
	})

	ListHoldings(db, testRouter())(context.Background(), c)

	var holdings []models.Holding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 0 {
		t.Errorf("expected 0 holdings for other user, got %d", len(holdings))
	}
}

// --- CreateHolding ---

func TestCreateHolding_NewStockHolding(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(10000),
	})
	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "AAPL",
		"name":      "Apple",
		"shares":    10,
		"price":     150,
		"costPrice": 140,
		"cost":      1400,
		"value":     1500,
	}
	c := newUserCtx("POST", "/api/holdings", body)

	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}
	var holding models.Holding
	if err := json.Unmarshal(c.Response.Body(), &holding); err != nil {
		t.Fatal(err)
	}
	if holding.Symbol != "AAPL" {
		t.Errorf("expected symbol AAPL, got %q", holding.Symbol)
	}
	if !holding.Shares.Equal(decimal.NewFromInt(10)) {
		t.Errorf("expected shares 10, got %s", holding.Shares)
	}
}

func TestCreateHolding_RejectsHiddenAndUpdateHoldingAllowsUnhideOnManual(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(10000),
	})

	// 1. CreateHolding must reject hidden: true without deducting available_funds
	createCtx := newUserCtx("POST", "/api/holdings", map[string]any{
		"assetId":   "stocks",
		"symbol":    "GHOST",
		"name":      "Ghost Stock",
		"shares":    10,
		"price":     100,
		"costPrice": 100,
		"cost":      1000,
		"value":     1000,
		"hidden":    true,
	})
	CreateHolding(db)(context.Background(), createCtx)
	if createCtx.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when creating hidden manual holding, got %d: %s", createCtx.Response.StatusCode(), string(createCtx.Response.Body()))
	}

	var fund models.AvailableFund
	if err := db.Where("portfolio_id = ? AND currency = ?", testPortfolioID, "CNY").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("expected available fund untouched (10000), got %s", fund.Amount)
	}
	var count int64
	db.Model(&models.Holding{}).Where("symbol = ?", "GHOST").Count(&count)
	if count != 0 {
		t.Fatalf("expected no ghost holding created, got %d", count)
	}

	// 2. If a legacy manual holding is already hidden=true, UpdateHolding must allow hidden: false to recover it
	legacyID := createTestHolding(t, db, 10, 100, 1000)
	if err := db.Model(&models.Holding{}).Where("id = ?", legacyID).Update("hidden", true).Error; err != nil {
		t.Fatal(err)
	}

	unhideCtx := newUserCtx("PATCH", "/api/holdings/"+legacyID, map[string]any{
		"hidden": false,
	})
	unhideCtx.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: legacyID}}
	UpdateHolding(db)(context.Background(), unhideCtx)
	if unhideCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 when unhiding legacy manual holding, got %d: %s", unhideCtx.Response.StatusCode(), string(unhideCtx.Response.Body()))
	}

	var refreshed models.Holding
	if err := db.First(&refreshed, "id = ?", legacyID).Error; err != nil {
		t.Fatal(err)
	}
	if refreshed.Hidden {
		t.Fatalf("expected legacy manual holding to be unhidden (hidden=false)")
	}
}

func TestCreateHolding_RejectsAccountOwnedByAnotherUser(t *testing.T) {
	db := setupHoldingsTestDB(t)
	otherUserID := uuid.New()
	otherAccount := models.Account{ID: uuid.New(), UserID: otherUserID, Name: "其他用户账户"}
	if err := db.Create(&otherAccount).Error; err != nil {
		t.Fatal(err)
	}

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "AAPL",
		"accountId": otherAccount.ID,
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 403 {
		t.Fatalf("expected 403, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var count int64
	if err := db.Model(&models.Holding{}).Where("user_id = ?", testUserID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected no holding to be created, got %d", count)
	}
}

func TestCreateHolding_MergesIntoExisting(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(10000),
	})
	createTestHolding(t, db, 10, 100, 900)

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "TEST",
		"name":      "Test Stock",
		"shares":    5,
		"price":     110,
		"costPrice": 105,
		"cost":      525,
		"value":     550,
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 (merge), got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}
	var resp HoldingResponse
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Shares.Equal(decimal.NewFromInt(15)) {
		t.Errorf("expected merged shares 15, got %s", resp.Shares)
	}
	if len(resp.Lots) != 2 {
		t.Errorf("expected 2 lots, got %d", len(resp.Lots))
	}
}

func TestCreateHolding_ValidationErrors(t *testing.T) {
	db := setupHoldingsTestDB(t)

	tests := []struct {
		name string
		body map[string]any
		want int
	}{
		{"missing assetId", map[string]any{"symbol": "X"}, 400},
		{"invalid assetId", map[string]any{"assetId": "invalid"}, 400},
		{"negative shares", map[string]any{"assetId": "stocks", "shares": -1}, 400},
		{"negative cost", map[string]any{"assetId": "stocks", "cost": -1}, 400},
		{"negative costPrice", map[string]any{"assetId": "stocks", "costPrice": -1}, 400},
		{"negative fee", map[string]any{"assetId": "stocks", "fee": -1}, 400},
		{"negative price", map[string]any{"assetId": "stocks", "symbol": "AAPL", "shares": "1", "price": "-10", "cost": "10", "value": "10"}, 400},
		{"negative value", map[string]any{"assetId": "cash", "name": "Cash", "cost": "10", "value": "-5"}, 400},
		{"register only with positive value", map[string]any{"assetId": "stocks", "symbol": "AAPL", "shares": "0", "price": "100", "cost": "0", "value": "100", "fee": "0"}, 400},
		{"register only with positive fee", map[string]any{"assetId": "stocks", "symbol": "AAPL", "shares": "0", "price": "100", "cost": "0", "value": "0", "fee": "5"}, 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newUserCtx("POST", "/api/holdings", tt.body)
			CreateHolding(db)(context.Background(), c)
			if c.Response.StatusCode() != tt.want {
				t.Errorf("expected %d, got %d: %s", tt.want, c.Response.StatusCode(), c.Response.Body())
			}
		})
	}
}

func TestCreateHolding_DeductFromCash(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Currency:    "CNY",
		Amount:      decimal.NewFromInt(10000),
	})

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "VTI",
		"shares":    10,
		"price":     100,
		"costPrice": 100,
		"cost":      1000,
		"value":     1000,
		"fee":       5,
		"currency":  "CNY",
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var af models.AvailableFund
	db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "CNY").First(&af)
	expected := decimal.NewFromInt(8995) // 10000 - 1000 - 5
	if !af.Amount.Equal(expected) {
		t.Errorf("expected funds %s, got %s", expected, af.Amount)
	}
}

func TestCreateHolding_DeductFromCash_InsufficientFunds(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Currency:    "CNY",
		Amount:      decimal.NewFromInt(500),
	})

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "VTI",
		"shares":    10,
		"price":     100,
		"costPrice": 100,
		"cost":      1000,
		"value":     1000,
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400 (insufficient funds), got %d", c.Response.StatusCode())
	}
}

func TestCreateHolding_DeductFromCash_USD(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(5000),
	})

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "SPY",
		"shares":    5,
		"price":     500,
		"costPrice": 480,
		"cost":      2400,
		"value":     2500,
		"fee":       10,
		"currency":  "USD",
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var af models.AvailableFund
	db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&af)
	expected := decimal.NewFromInt(2590) // 5000 - 2400 - 10
	if !af.Amount.Equal(expected) {
		t.Errorf("expected USD funds %s, got %s", expected, af.Amount)
	}

	var cnCount int64
	db.Model(&models.AvailableFund{}).Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "CNY").Count(&cnCount)
	if cnCount != 0 {
		t.Errorf("expected no CNY fund affected, but found %d", cnCount)
	}
}

func TestCreateHolding_DeductFromCash_USD_Insufficient(t *testing.T) {
	db := setupHoldingsTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(100),
	})

	body := map[string]any{
		"assetId":   "stocks",
		"symbol":    "SPY",
		"shares":    5,
		"price":     500,
		"costPrice": 480,
		"cost":      2400,
		"value":     2500,
		"fee":       10,
		"currency":  "USD",
	}
	c := newUserCtx("POST", "/api/holdings", body)
	CreateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400 (insufficient USD funds), got %d", c.Response.StatusCode())
	}
}

// --- UpdateHolding ---

func TestUpdateHolding_ManualValueUpdate(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := uuid.New()
	h := models.Holding{
		ID:          id,
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		AccountID:   ensureTestDefaultAccount(t, db),
		AssetId:     "bonds",
		Name:        "手工债券",
		Value:       decimal.NewFromInt(5000),
		Cost:        decimal.NewFromInt(5000),
	}
	db.Create(&h)

	lot := models.HoldingLot{
		ID:         uuid.New(),
		HoldingID:  id,
		Date:       time.UnixMilli(1000),
		Cost:       decimal.NewFromInt(5000),
		ValueAdded: decimal.NewFromInt(5000),
	}
	db.Create(&lot)

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id.String()}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id.String())
	c.Request.Header.SetMethod("PATCH")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	c.Request.SetBodyRaw([]byte(`{"value": 6000}`))
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})

	UpdateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var updated HoldingResponse
	if err := json.Unmarshal(c.Response.Body(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.Value.Equal(decimal.NewFromInt(6000)) {
		t.Errorf("expected value 6000, got %s (json.Number fix)", updated.Value)
	}
}

func TestUpdateHolding_BlockAssetIdChange(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("PATCH")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	c.Request.SetBodyRaw([]byte(`{"assetId": "bonds"}`))
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})

	UpdateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400, got %d", c.Response.StatusCode())
	}
}

func TestUpdateHolding_RejectsAccountOwnedByAnotherUser(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)

	var original models.Holding
	if err := db.First(&original, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	otherAccount := models.Account{ID: uuid.New(), UserID: uuid.New(), Name: "其他用户账户"}
	if err := db.Create(&otherAccount).Error; err != nil {
		t.Fatal(err)
	}

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("PATCH")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	c.Request.SetBodyRaw([]byte(`{"accountId":"` + otherAccount.ID.String() + `"}`))
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{UserID: testUserID, Username: "testuser", Role: "user"})

	UpdateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 403 {
		t.Fatalf("expected 403, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var persisted models.Holding
	if err := db.First(&persisted, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.AccountID != original.AccountID {
		t.Fatalf("expected account to remain %s, got %s", original.AccountID, persisted.AccountID)
	}
}

func TestUpdateHolding_MovesToOwnedAccount(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)
	targetAccount := models.Account{ID: uuid.New(), UserID: testUserID, Name: "证券账户"}
	if err := db.Create(&targetAccount).Error; err != nil {
		t.Fatal(err)
	}

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("PATCH")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	c.Request.SetBodyRaw([]byte(`{"accountId":"` + targetAccount.ID.String() + `"}`))
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{UserID: testUserID, Username: "testuser", Role: "user"})

	UpdateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var persisted models.Holding
	if err := db.First(&persisted, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if persisted.AccountID != targetAccount.ID {
		t.Fatalf("expected account %s, got %s", targetAccount.ID, persisted.AccountID)
	}
}

func TestUpdateHolding_RejectsBulkLotReplacement(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)

	newLots := []map[string]any{
		{"id": uuid.New(), "date": "1970-01-01T00:00:01Z", "shares": 20, "costPrice": 50, "cost": 1000, "valueAdded": 2000},
	}
	body := map[string]any{"name": "被篡改的名称", "lots": newLots}

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("PATCH")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	b, _ := json.Marshal(body)
	c.Request.SetBodyRaw(b)
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})

	UpdateHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var persisted models.Holding
	if err := db.First(&persisted, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if !persisted.Shares.Equal(decimal.NewFromInt(10)) || !persisted.Cost.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("holding changed after rejected replacement: shares=%s cost=%s", persisted.Shares, persisted.Cost)
	}
	if persisted.Name != "Test Stock" {
		t.Fatalf("other fields must not update when lots is rejected, got name %q", persisted.Name)
	}
	var lotCount int64
	if err := db.Model(&models.HoldingLot{}).Where("holding_id = ?", id).Count(&lotCount).Error; err != nil {
		t.Fatal(err)
	}
	if lotCount != 1 {
		t.Fatalf("expected original lot to remain, got %d lots", lotCount)
	}
}

// --- DeleteHolding ---

func TestDeleteHolding_Success(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("DELETE")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})

	DeleteHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}

	var count int64
	db.Model(&models.Holding{}).Where("id = ?", id).Count(&count)
	if count != 0 {
		t.Error("expected holding to be deleted")
	}
}

func TestDeleteHolding_OtherUserCannotDelete(t *testing.T) {
	db := setupHoldingsTestDB(t)
	id := createTestHolding(t, db, 10, 100, 900)

	otherPortfolioID := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	otherUserID := uuid.MustParse("00000000-0000-0000-0000-000000000099")
	db.Create(&models.Portfolio{ID: otherPortfolioID, UserID: otherUserID, Name: "Other", IsDefault: true})

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: otherPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + otherPortfolioID.String() + "/holdings/" + id)
	c.Request.Header.SetMethod("DELETE")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   otherUserID,
		Username: "other",
		Role:     "user",
	})

	DeleteHolding(db)(context.Background(), c)

	if c.Response.StatusCode() != 404 {
		t.Errorf("expected 404 (not found for other user), got %d", c.Response.StatusCode())
	}

	var count int64
	db.Model(&models.Holding{}).Where("id = ?", id).Count(&count)
	if count != 1 {
		t.Error("holding should still exist")
	}
}

func createOtherUserHoldingLot(t *testing.T, db *gorm.DB) (uuid.UUID, uuid.UUID) {
	t.Helper()

	otherUserID := uuid.New()
	otherPortfolioID := uuid.New()
	holdingID := uuid.New()
	lotID := uuid.New()

	if err := db.Create(&models.Portfolio{
		ID: otherPortfolioID, UserID: otherUserID, Name: "Other",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: holdingID, UserID: otherUserID, PortfolioID: otherPortfolioID,
		AssetId: "stocks", Symbol: "PRIVATE", Name: "Private Holding",
		Currency: "CNY", Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100),
		Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900), CostPrice: decimal.NewFromInt(90),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingLot{
		ID: lotID, HoldingID: holdingID, Type: "buy", Date: time.Now(),
		Shares: decimal.NewFromInt(10), CostPrice: decimal.NewFromInt(90),
		Cost: decimal.NewFromInt(900), ValueAdded: decimal.NewFromInt(1000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	return holdingID, lotID
}

func TestUpdateLot_OtherUserCannotUpdate(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingID, lotID := createOtherUserHoldingLot(t, db)

	c := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+holdingID.String()+"/lots/"+lotID.String(), map[string]any{
		"cost": "800",
	})
	c.Params = append(c.Params,
		param.Param{Key: "hid", Value: holdingID.String()},
		param.Param{Key: "lid", Value: lotID.String()},
	)

	UpdateLot(db)(context.Background(), c)

	if c.Response.StatusCode() != 404 {
		t.Fatalf("expected 404 for another user's holding, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var lot models.HoldingLot
	if err := db.First(&lot, "id = ?", lotID).Error; err != nil {
		t.Fatal(err)
	}
	if !lot.Cost.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("other user's lot was modified: expected cost 900, got %s", lot.Cost)
	}
}

func TestDeleteLot_OtherUserCannotDelete(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingID, lotID := createOtherUserHoldingLot(t, db)

	c := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+holdingID.String()+"/lots/"+lotID.String(), nil)
	c.Params = append(c.Params,
		param.Param{Key: "hid", Value: holdingID.String()},
		param.Param{Key: "lid", Value: lotID.String()},
	)

	DeleteLot(db)(context.Background(), c)

	if c.Response.StatusCode() != 404 {
		t.Fatalf("expected 404 for another user's holding, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var count int64
	if err := db.Model(&models.HoldingLot{}).Where("id = ?", lotID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("other user's lot should still exist")
	}
}

func TestUpdateLot_RejectsChangeThatWouldOversell(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingID := uuid.MustParse(createTestHolding(t, db, 10, 100, 900))
	var buyLot models.HoldingLot
	if err := db.Where("holding_id = ?", holdingID).First(&buyLot).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingLot{
		ID: uuid.New(), HoldingID: holdingID, Type: "sell", Date: time.Now(),
		Shares: decimal.NewFromInt(8), Cost: decimal.NewFromInt(720), ValueAdded: decimal.NewFromInt(800),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+holdingID.String()+"/lots/"+buyLot.ID.String(), map[string]any{
		"shares": "5",
	})
	c.Params = append(c.Params,
		param.Param{Key: "hid", Value: holdingID.String()},
		param.Param{Key: "lid", Value: buyLot.ID.String()},
	)
	UpdateLot(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var persistedLot models.HoldingLot
	if err := db.First(&persistedLot, "id = ?", buyLot.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !persistedLot.Shares.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("buy lot must remain unchanged after rollback, got %s shares", persistedLot.Shares)
	}
}

func TestDeleteLot_RejectsDeleteThatWouldOversell(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingID := uuid.MustParse(createTestHolding(t, db, 10, 100, 900))
	var buyLot models.HoldingLot
	if err := db.Where("holding_id = ?", holdingID).First(&buyLot).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingLot{
		ID: uuid.New(), HoldingID: holdingID, Type: "sell", Date: time.Now(),
		Shares: decimal.NewFromInt(8), Cost: decimal.NewFromInt(720), ValueAdded: decimal.NewFromInt(800),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+holdingID.String()+"/lots/"+buyLot.ID.String(), nil)
	c.Params = append(c.Params,
		param.Param{Key: "hid", Value: holdingID.String()},
		param.Param{Key: "lid", Value: buyLot.ID.String()},
	)
	DeleteLot(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var count int64
	if err := db.Model(&models.HoldingLot{}).Where("id = ?", buyLot.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("buy lot must remain after rejected delete")
	}
}

func TestConvertHoldingsCurrency_SameCurrency_NoChange(t *testing.T) {
	holdings := []models.Holding{
		{Currency: "CNY", Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(800), Price: decimal.NewFromInt(100), CostPrice: decimal.NewFromInt(80), TotalDividends: decimal.NewFromInt(85)},
	}
	lotsMap := make(map[uuid.UUID][]models.HoldingLot)
	if err := convertHoldingsCurrency(holdings, lotsMap, "CNY", testRouter(), testUserID); err != nil {
		t.Fatal(err)
	}
	if !holdings[0].Value.Equal(decimal.NewFromInt(1000)) {
		t.Errorf("expected value unchanged at 1000, got %s", holdings[0].Value)
	}
	if holdings[0].Currency != "CNY" {
		t.Errorf("expected currency unchanged at CNY, got %s", holdings[0].Currency)
	}
	if !holdings[0].TotalDividends.Equal(decimal.NewFromInt(85)) {
		t.Errorf("expected dividends unchanged at 85, got %s", holdings[0].TotalDividends)
	}
}

func TestConvertHoldingsCurrency_EmptyCurrency_NoChange(t *testing.T) {
	holdings := []models.Holding{
		{Currency: "", Value: decimal.NewFromInt(500), Cost: decimal.NewFromInt(400), Price: decimal.NewFromInt(50), CostPrice: decimal.NewFromInt(40)},
	}
	lotsMap := make(map[uuid.UUID][]models.HoldingLot)
	if err := convertHoldingsCurrency(holdings, lotsMap, "CNY", testRouter(), testUserID); err != nil {
		t.Fatal(err)
	}
	if !holdings[0].Value.Equal(decimal.NewFromInt(500)) {
		t.Errorf("expected value unchanged at 500, got %s", holdings[0].Value)
	}
}

func TestListHoldings_WithCurrencyParam(t *testing.T) {
	db := setupHoldingsTestDB(t)
	createTestHoldingWithCurrency(t, db, "USD", 10, 100, 900)

	c := newUserCtx("GET", "/api/holdings?currency=CNY", nil)
	ListHoldings(db, testRouter())(context.Background(), c)

	// Exchange rate fetch fails in test environment (no Yahoo API), expect 500
	if c.Response.StatusCode() != 500 {
		t.Fatalf("expected 500 (exchange rate unavailable), got %d", c.Response.StatusCode())
	}
}

func TestListHoldings_WithoutCurrencyParam_OriginalValues(t *testing.T) {
	db := setupHoldingsTestDB(t)
	createTestHoldingWithCurrency(t, db, "USD", 10, 100, 900)

	c := newUserCtx("GET", "/api/holdings", nil)
	ListHoldings(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}

	var holdings []models.Holding
	if err := json.Unmarshal(c.Response.Body(), &holdings); err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 1 {
		t.Fatalf("expected 1 holding, got %d", len(holdings))
	}
	if holdings[0].Currency != "USD" {
		t.Errorf("expected original currency USD, got %s", holdings[0].Currency)
	}
	if !holdings[0].Price.Equal(decimal.NewFromInt(100)) {
		t.Errorf("expected original price 100, got %s", holdings[0].Price)
	}
}

type fixedRateSource struct {
	rate decimal.Decimal
}

func (f fixedRateSource) Name() string               { return "fixed" }
func (f fixedRateSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (f fixedRateSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	return nil, marketsource.ErrNotSupported
}
func (f fixedRateSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	return f.rate, nil
}

func TestConvertHoldingsCurrency_ConvertsPrice(t *testing.T) {
	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{
		"sina": fixedRateSource{rate: decimal.RequireFromString("7.2")},
	})
	t.Cleanup(router.Close)
	hid := uuid.New()
	holdings := []models.Holding{
		{
			ID:             hid,
			Currency:       "USD",
			Price:          decimal.NewFromInt(100),
			Value:          decimal.NewFromInt(1000),
			Cost:           decimal.NewFromInt(800),
			CostPrice:      decimal.NewFromInt(80),
			TotalDividends: decimal.NewFromInt(50),
		},
	}
	lotsMap := map[uuid.UUID][]models.HoldingLot{
		hid: {{ID: uuid.New(), HoldingID: hid, CostPrice: decimal.NewFromInt(80), Cost: decimal.NewFromInt(800), ValueAdded: decimal.NewFromInt(1000), Fee: decimal.NewFromInt(5)}},
	}

	if err := convertHoldingsCurrency(holdings, lotsMap, "CNY", router, testUserID); err != nil {
		t.Fatal(err)
	}
	if holdings[0].Currency != "CNY" {
		t.Fatalf("expected currency CNY, got %s", holdings[0].Currency)
	}
	if !holdings[0].Price.Equal(decimal.RequireFromString("720")) {
		t.Errorf("expected converted price 720, got %s", holdings[0].Price)
	}
	if !holdings[0].Value.Equal(decimal.RequireFromString("7200")) {
		t.Errorf("expected converted value 7200, got %s", holdings[0].Value)
	}
}

func TestCreateHolding_RejectsCurrencyMismatch(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "HKD", Amount: decimal.NewFromInt(10000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "ACME", Name: "Acme", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(100), Cost: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings", map[string]any{
		"assetId":   "stocks",
		"symbol":    "ACME",
		"name":      "Acme",
		"currency":  "HKD",
		"shares":    "1",
		"price":     "100",
		"costPrice": "100",
		"cost":      "100",
		"value":     "100",
		"accountId": defaultAccount.ID.String(),
	})
	CreateHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 on currency mismatch merge, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
}

func TestUpdateHolding_AtomicValueAndNameAndPriceRecalc(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Non-symbol holding: updating value + name together must update BOTH
	manualHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "cash", Symbol: "", Name: "Old Cash", Currency: "CNY",
		Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&manualHolding).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingLot{
		ID: uuid.New(), HoldingID: manualHolding.ID, Type: "buy",
		Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+manualHolding.ID.String(), map[string]any{
		"value": "1500",
		"name":  "New Cash",
	})
	c.Params = append(c.Params, param.Param{Key: "id", Value: manualHolding.ID.String()})
	UpdateHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var updatedManual models.Holding
	if err := db.First(&updatedManual, "id = ?", manualHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updatedManual.Name != "New Cash" || !updatedManual.Value.Equal(decimal.NewFromInt(1500)) {
		t.Fatalf("expected Name='New Cash' and Value=1500, got Name=%q Value=%s", updatedManual.Name, updatedManual.Value)
	}

	// 2. Symbol holding: updating price must recalculate value = shares * price
	symHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "AAPL", Name: "Apple", Currency: "USD",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000),
	}
	if err := db.Create(&symHolding).Error; err != nil {
		t.Fatal(err)
	}
	c2 := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+symHolding.ID.String(), map[string]any{
		"price": "125",
	})
	c2.Params = append(c2.Params, param.Param{Key: "id", Value: symHolding.ID.String()})
	UpdateHolding(db)(context.Background(), c2)
	if c2.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c2.Response.StatusCode(), c2.Response.Body())
	}
	var updatedSym models.Holding
	if err := db.First(&updatedSym, "id = ?", symHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updatedSym.Value.Equal(decimal.NewFromInt(1250)) {
		t.Fatalf("expected recalculated Value=1250, got %s", updatedSym.Value)
	}
}

func TestUpdateLotAndDeleteLot_RejectNegativeFieldsAndNegativeValue(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Currency: "CNY", Amount: decimal.NewFromInt(10000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	manualHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "cash", Symbol: "", Name: "Manual", Currency: "CNY",
		Value: decimal.NewFromInt(400), Cost: decimal.NewFromInt(400),
	}
	if err := db.Create(&manualHolding).Error; err != nil {
		t.Fatal(err)
	}
	buyLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: manualHolding.ID, Type: "buy",
		Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}
	sellLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: manualHolding.ID, Type: "sell",
		Cost: decimal.NewFromInt(600), ValueAdded: decimal.NewFromInt(600),
	}
	if err := db.Create(&buyLot).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&sellLot).Error; err != nil {
		t.Fatal(err)
	}

	// Negative costPrice rejected
	cNeg := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+manualHolding.ID.String()+"/lots/"+buyLot.ID.String(), map[string]any{
		"costPrice": "-5",
	})
	cNeg.Params = append(cNeg.Params, param.Param{Key: "hid", Value: manualHolding.ID.String()}, param.Param{Key: "lid", Value: buyLot.ID.String()})
	UpdateLot(db)(context.Background(), cNeg)
	if cNeg.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 for negative costPrice, got %d", cNeg.Response.StatusCode())
	}

	// Deleting buyLot would leave holding.Value = -600 -> rejected
	cDel := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+manualHolding.ID.String()+"/lots/"+buyLot.ID.String(), nil)
	cDel.Params = append(cDel.Params, param.Param{Key: "hid", Value: manualHolding.ID.String()}, param.Param{Key: "lid", Value: buyLot.ID.String()})
	DeleteLot(db)(context.Background(), cDel)
	if cDel.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when deleting buy lot causes negative manual holding value, got %d: %s", cDel.Response.StatusCode(), cDel.Response.Body())
	}
}

func TestHoldings_UnauthorizedAndNotFound(t *testing.T) {
	db := setupHoldingsTestDB(t)

	t.Run("list unauthorized", func(t *testing.T) {
		c := app.NewContext(1)
		c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings")
		c.Request.Header.SetMethod("GET")
		c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}}
		ListHoldings(db, testRouter())(context.Background(), c)
		if c.Response.StatusCode() != 401 {
			t.Fatalf("expected 401, got %d", c.Response.StatusCode())
		}
	})

	t.Run("update not found", func(t *testing.T) {
		c := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/nonexistent", map[string]any{"name": "new"})
		c.Params = append(c.Params, param.Param{Key: "id", Value: "nonexistent"})
		UpdateHolding(db)(context.Background(), c)
		if c.Response.StatusCode() != 404 {
			t.Fatalf("expected 404, got %d", c.Response.StatusCode())
		}
	})

	t.Run("delete not found", func(t *testing.T) {
		missingID := "ffffffff-ffff-ffff-ffff-ffffffffffff"
		c := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+missingID, nil)
		c.Params = append(c.Params, param.Param{Key: "id", Value: missingID})
		DeleteHolding(db)(context.Background(), c)
		if c.Response.StatusCode() != 404 {
			t.Fatalf("expected 404, got %d", c.Response.StatusCode())
		}
	})

	t.Run("delete invalid UUID", func(t *testing.T) {
		c := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/not-a-uuid", nil)
		c.Params = append(c.Params, param.Param{Key: "id", Value: "not-a-uuid"})
		DeleteHolding(db)(context.Background(), c)
		if c.Response.StatusCode() != 404 {
			t.Fatalf("expected 404 for invalid holding UUID, got %d", c.Response.StatusCode())
		}
	})
}

func TestUpdateLot_SellFeeExceedsProceeds(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Currency: "CNY", Amount: decimal.NewFromInt(10000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "AAPL", Currency: "CNY",
		Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(500), Cost: decimal.NewFromInt(500),
	}
	buyLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(10), CostPrice: decimal.NewFromInt(100), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}
	sellLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "sell", Date: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(5), CostPrice: decimal.NewFromInt(100), Cost: decimal.NewFromInt(500), ValueAdded: decimal.NewFromInt(500), Fee: decimal.NewFromInt(5),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&buyLot).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&sellLot).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+sellLot.ID.String(), map[string]any{
		"fee": "500",
	})
	c.Params = append(c.Params, param.Param{Key: "hid", Value: h.ID.String()}, param.Param{Key: "lid", Value: sellLot.ID.String()})
	UpdateLot(db)(context.Background(), c)
	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when sell fee >= proceeds, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
}

func TestUpdateHolding_ChangeAccountAndPortfolio(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}
	secondAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "二号手工账户", ManagementType: models.AccountManagementManual,
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "API账户", ManagementType: models.AccountManagementAPI,
	}
	secondPortfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "长期组合",
	}
	if err := db.Create(&secondAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&secondPortfolio).Error; err != nil {
		t.Fatal(err)
	}

	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "AAPL.US", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(200), Value: decimal.NewFromInt(2000), Cost: decimal.NewFromInt(1800),
	}
	div := models.Dividend{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, HoldingID: h.ID,
		Type: "cash", GrossAmount: decimal.NewFromInt(20), NetAmount: decimal.NewFromInt(20),
		Currency: "USD", PaymentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), FundTxID: uuid.Nil(),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&div).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Moving to API account must be rejected (403)
	cAPI := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String(), map[string]any{
		"accountId": apiAccount.ID.String(),
	})
	cAPI.Params = append(cAPI.Params, param.Param{Key: "id", Value: h.ID.String()})
	UpdateHolding(db)(context.Background(), cAPI)
	if cAPI.Response.StatusCode() != 403 {
		t.Fatalf("expected 403 moving holding into API account, got %d: %s", cAPI.Response.StatusCode(), cAPI.Response.Body())
	}

	// 2. Moving to another manual account & portfolio succeeds and cascades dividend portfolio_id
	cMove := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String(), map[string]any{
		"accountId":   secondAccount.ID.String(),
		"portfolioId": secondPortfolio.ID.String(),
	})
	cMove.Params = append(cMove.Params, param.Param{Key: "id", Value: h.ID.String()})
	UpdateHolding(db)(context.Background(), cMove)
	if cMove.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 moving holding, got %d: %s", cMove.Response.StatusCode(), cMove.Response.Body())
	}

	var updatedHolding models.Holding
	if err := db.First(&updatedHolding, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updatedHolding.AccountID != secondAccount.ID || updatedHolding.PortfolioID != secondPortfolio.ID {
		t.Fatalf("unexpected holding account/portfolio after move: %+v", updatedHolding)
	}
	var updatedDiv models.Dividend
	if err := db.First(&updatedDiv, "id = ?", div.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updatedDiv.PortfolioID != secondPortfolio.ID {
		t.Fatalf("expected dividend portfolioId to cascade to %s, got %s", secondPortfolio.ID, updatedDiv.PortfolioID)
	}

	// 3. Duplicate conflict in target portfolio/account returns 409
	dupHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "AAPL.US", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(200), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
	}
	if err := db.Create(&dupHolding).Error; err != nil {
		t.Fatal(err)
	}
	cDup := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+dupHolding.ID.String(), map[string]any{
		"accountId":   secondAccount.ID.String(),
		"portfolioId": secondPortfolio.ID.String(),
	})
	cDup.Params = append(cDup.Params, param.Param{Key: "id", Value: dupHolding.ID.String()})
	UpdateHolding(db)(context.Background(), cDup)
	if cDup.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 on duplicate target holding, got %d: %s", cDup.Response.StatusCode(), cDup.Response.Body())
	}

	// 4. API-managed holding can be reassigned to another portfolio (cascading dividends),
	//    but changing its accountId is still forbidden (403).
	apiHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAccount.ID,
		AssetId: "stocks", Symbol: "001811.CNOF", Market: "FUND", Currency: "CNY",
		Shares: decimal.NewFromInt(100), Price: decimal.NewFromInt(2), Value: decimal.NewFromInt(200), Cost: decimal.NewFromInt(180),
	}
	apiDiv := models.Dividend{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, HoldingID: apiHolding.ID,
		Type: "cash", GrossAmount: decimal.NewFromInt(10), NetAmount: decimal.NewFromInt(10),
		Currency: "CNY", PaymentDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), FundTxID: uuid.Nil(),
	}
	if err := db.Create(&apiHolding).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiDiv).Error; err != nil {
		t.Fatal(err)
	}

	cAPIReassignAcc := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+apiHolding.ID.String(), map[string]any{
		"accountId": defaultAccount.ID.String(),
	})
	cAPIReassignAcc.Params = append(cAPIReassignAcc.Params, param.Param{Key: "id", Value: apiHolding.ID.String()})
	UpdateHolding(db)(context.Background(), cAPIReassignAcc)
	if cAPIReassignAcc.Response.StatusCode() != 403 {
		t.Fatalf("expected 403 changing accountId on API holding, got %d: %s", cAPIReassignAcc.Response.StatusCode(), cAPIReassignAcc.Response.Body())
	}

	cAPIReassignPortfolio := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+apiHolding.ID.String(), map[string]any{
		"portfolioId": secondPortfolio.ID.String(),
	})
	cAPIReassignPortfolio.Params = append(cAPIReassignPortfolio.Params, param.Param{Key: "id", Value: apiHolding.ID.String()})
	UpdateHolding(db)(context.Background(), cAPIReassignPortfolio)
	if cAPIReassignPortfolio.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 moving API holding to another portfolio, got %d: %s", cAPIReassignPortfolio.Response.StatusCode(), cAPIReassignPortfolio.Response.Body())
	}

	var movedAPI models.Holding
	if err := db.First(&movedAPI, "id = ?", apiHolding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if movedAPI.PortfolioID != secondPortfolio.ID || movedAPI.AccountID != apiAccount.ID {
		t.Fatalf("unexpected moved API holding state: %+v", movedAPI)
	}
	var movedAPIDiv models.Dividend
	if err := db.First(&movedAPIDiv, "id = ?", apiDiv.ID).Error; err != nil {
		t.Fatal(err)
	}
	if movedAPIDiv.PortfolioID != secondPortfolio.ID {
		t.Fatalf("expected API dividend portfolioId to cascade to %s, got %s", secondPortfolio.ID, movedAPIDiv.PortfolioID)
	}
}

func TestUpdateHolding_CrossPortfolioMoveBalancesPrincipal(t *testing.T) {
	db := setupHoldingsTestDB(t)
	var defaultAccount models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).First(&defaultAccount).Error; err != nil {
		t.Fatal(err)
	}
	apiAccount := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "API账户", ManagementType: models.AccountManagementAPI,
	}
	secondPortfolio := models.Portfolio{
		ID: uuid.New(), UserID: testUserID, Name: "目标组合",
	}
	if err := db.Create(&apiAccount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&secondPortfolio).Error; err != nil {
		t.Fatal(err)
	}

	// Seed 2000 USD initial deposit in source portfolio.
	if err := db.Create(&models.FundTransaction{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Type:        "transfer_in",
		Amount:      decimal.NewFromInt(2000),
		Currency:    "USD",
	}).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Positive-cost manual holding (Cost = 1800 USD) moved from source -> target.
	manualPos := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "MSFT.US", Market: "US", Currency: "USD",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(210), Value: decimal.NewFromInt(2100), Cost: decimal.NewFromInt(1800),
	}
	if err := db.Create(&manualPos).Error; err != nil {
		t.Fatal(err)
	}

	cMovePos := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+manualPos.ID.String(), map[string]any{
		"portfolioId": secondPortfolio.ID.String(),
	})
	cMovePos.Params = append(cMovePos.Params, param.Param{Key: "id", Value: manualPos.ID.String()})
	UpdateHolding(db)(context.Background(), cMovePos)
	if cMovePos.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 moving positive-cost manual holding, got %d: %s", cMovePos.Response.StatusCode(), cMovePos.Response.Body())
	}

	var srcOut models.FundTransaction
	if err := db.Where("portfolio_id = ? AND holding_id = ? AND type = ?", testPortfolioID, manualPos.ID, "transfer_out").First(&srcOut).Error; err != nil {
		t.Fatalf("expected transfer_out on source portfolio: %v", err)
	}
	if !srcOut.Amount.Equal(decimal.NewFromInt(1800)) || srcOut.Currency != "USD" || srcOut.TargetPortfolioID == nil || *srcOut.TargetPortfolioID != secondPortfolio.ID {
		t.Fatalf("unexpected source transfer_out tx: %+v", srcOut)
	}
	var dstIn models.FundTransaction
	if err := db.Where("portfolio_id = ? AND holding_id = ? AND type = ?", secondPortfolio.ID, manualPos.ID, "transfer_in").First(&dstIn).Error; err != nil {
		t.Fatalf("expected transfer_in on target portfolio: %v", err)
	}
	if !dstIn.Amount.Equal(decimal.NewFromInt(1800)) || dstIn.Currency != "USD" || dstIn.TargetPortfolioID == nil || *dstIn.TargetPortfolioID != testPortfolioID {
		t.Fatalf("unexpected target transfer_in tx: %+v", dstIn)
	}

	getPrincipalByCurrency := func(pid uuid.UUID) map[string]decimal.Decimal {
		t.Helper()
		c := newUserCtx("GET", "/api/portfolios/"+pid.String()+"/funds/principal", nil)
		c.Params = param.Params{{Key: "pid", Value: pid.String()}}
		GetFundPrincipal(db)(context.Background(), c)
		if c.Response.StatusCode() != 200 {
			t.Fatalf("GetFundPrincipal failed: %d %s", c.Response.StatusCode(), c.Response.Body())
		}
		var rows []struct {
			Currency string          `json:"currency"`
			Amount   decimal.Decimal `json:"amount"`
		}
		if err := json.Unmarshal(c.Response.Body(), &rows); err != nil {
			t.Fatal(err)
		}
		res := make(map[string]decimal.Decimal, len(rows))
		for _, r := range rows {
			res[r.Currency] = r.Amount
		}
		return res
	}

	srcPrincipals := getPrincipalByCurrency(testPortfolioID)
	dstPrincipals := getPrincipalByCurrency(secondPortfolio.ID)
	if !srcPrincipals["USD"].Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected source USD principal 200, got %s", srcPrincipals["USD"])
	}
	if !dstPrincipals["USD"].Equal(decimal.NewFromInt(1800)) {
		t.Fatalf("expected target USD principal 1800, got %s", dstPrincipals["USD"])
	}

	// 2. Negative-cost manual holding (net cash already recovered > buy cost, Cost = -500 CNY)
	//    records transfer_in on source and transfer_out on target.
	manualNeg := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: defaultAccount.ID,
		AssetId: "stocks", Symbol: "510300.SH", Market: "CN", Currency: "CNY",
		Shares: decimal.NewFromInt(100), Price: decimal.NewFromInt(4), Value: decimal.NewFromInt(400), Cost: decimal.NewFromInt(-500),
	}
	if err := db.Create(&manualNeg).Error; err != nil {
		t.Fatal(err)
	}
	cMoveNeg := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+manualNeg.ID.String(), map[string]any{
		"portfolioId": secondPortfolio.ID.String(),
	})
	cMoveNeg.Params = append(cMoveNeg.Params, param.Param{Key: "id", Value: manualNeg.ID.String()})
	UpdateHolding(db)(context.Background(), cMoveNeg)
	if cMoveNeg.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 moving negative-cost manual holding, got %d: %s", cMoveNeg.Response.StatusCode(), cMoveNeg.Response.Body())
	}

	var negSrcIn models.FundTransaction
	if err := db.Where("portfolio_id = ? AND holding_id = ? AND type = ?", testPortfolioID, manualNeg.ID, "transfer_in").First(&negSrcIn).Error; err != nil {
		t.Fatalf("expected transfer_in on source for negative-cost holding: %v", err)
	}
	if !negSrcIn.Amount.Equal(decimal.NewFromInt(500)) || negSrcIn.Currency != "CNY" {
		t.Fatalf("unexpected source transfer_in tx for negative-cost holding: %+v", negSrcIn)
	}
	var negDstOut models.FundTransaction
	if err := db.Where("portfolio_id = ? AND holding_id = ? AND type = ?", secondPortfolio.ID, manualNeg.ID, "transfer_out").First(&negDstOut).Error; err != nil {
		t.Fatalf("expected transfer_out on target for negative-cost holding: %v", err)
	}
	if !negDstOut.Amount.Equal(decimal.NewFromInt(500)) || negDstOut.Currency != "CNY" {
		t.Fatalf("unexpected target transfer_out tx for negative-cost holding: %+v", negDstOut)
	}

	// 3. API-managed holding moved across portfolios must NOT create fund_transactions
	//    (its principal is already derived dynamically from holdings.cost).
	apiHolding := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAccount.ID,
		AssetId: "stocks", Symbol: "001811.CNOF", Market: "FUND", Currency: "CNY",
		Shares: decimal.NewFromInt(100), Price: decimal.NewFromInt(2), Value: decimal.NewFromInt(200), Cost: decimal.NewFromInt(180),
	}
	if err := db.Create(&apiHolding).Error; err != nil {
		t.Fatal(err)
	}
	cMoveAPI := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+apiHolding.ID.String(), map[string]any{
		"portfolioId": secondPortfolio.ID.String(),
	})
	cMoveAPI.Params = append(cMoveAPI.Params, param.Param{Key: "id", Value: apiHolding.ID.String()})
	UpdateHolding(db)(context.Background(), cMoveAPI)
	if cMoveAPI.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 moving API holding, got %d: %s", cMoveAPI.Response.StatusCode(), cMoveAPI.Response.Body())
	}

	var apiTxCount int64
	if err := db.Model(&models.FundTransaction{}).Where("holding_id = ?", apiHolding.ID).Count(&apiTxCount).Error; err != nil {
		t.Fatal(err)
	}
	if apiTxCount != 0 {
		t.Fatalf("expected 0 fund_transactions for API holding cross-portfolio move, got %d", apiTxCount)
	}
}
