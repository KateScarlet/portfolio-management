package handlers

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/scheduler"
	"portfolio-management/internal/snapshot"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func createTestRecord(t *testing.T, db *gorm.DB, timestamp time.Time) string {
	t.Helper()
	id := uuid.New()
	r := models.PortfolioRecord{
		ID:          id,
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Timestamp:   timestamp,
		Assets:      models.AssetMapColumn{"stocks": decimal.NewFromInt(1000), "bonds": decimal.NewFromInt(500)},
		Total:       decimal.NewFromInt(1500),
		Principal:   decimal.NewFromInt(1400),
	}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	return id.String()
}

// --- ListRecords ---

func TestListRecords_Empty(t *testing.T) {
	db := setupTestDB(t)
	c := newUserCtx("GET", "/api/records", nil)

	ListRecords(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}
	var records []models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestListRecords_ReturnsUserRecords(t *testing.T) {
	db := setupTestDB(t)
	createTestRecord(t, db, time.Unix(1, 0))
	createTestRecord(t, db, time.Unix(2, 0))

	c := newUserCtx("GET", "/api/records", nil)
	ListRecords(db)(context.Background(), c)

	var records []models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}
	// Should be ordered by timestamp DESC
	if records[0].Timestamp.Before(records[1].Timestamp) {
		t.Error("expected descending order by timestamp")
	}
}

func TestListRecords_Unauthorized(t *testing.T) {
	db := setupTestDB(t)
	c := app.NewContext(1)
	c.Request.SetRequestURI("/api/records")

	ListRecords(db)(context.Background(), c)

	if c.Response.StatusCode() != 401 {
		t.Errorf("expected 401, got %d", c.Response.StatusCode())
	}
}

// --- CreateRecord ---

func TestCreateRecord_FromHoldings(t *testing.T) {
	db := setupTestDB(t)
	// Need holdings for CreateRecord to work
	holdingID := uuid.New()
	db.Create(&models.Holding{
		ID: holdingID, UserID: testUserID, PortfolioID: testPortfolioID, AssetId: "stocks",
		Symbol: "AAPL", Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
	})
	db.Create(&models.HoldingLot{
		ID: uuid.New(), HoldingID: holdingID, Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(900), ValueAdded: decimal.NewFromInt(1000),
	})

	c := newUserCtx("POST", "/api/records", nil)
	CreateRecord(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var record models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &record); err != nil {
		t.Fatal(err)
	}
	if !record.Total.Equal(decimal.NewFromInt(1000)) {
		t.Errorf("expected total 1000, got %s", record.Total)
	}
	if !record.Assets["stocks"].Equal(decimal.NewFromInt(1000)) {
		t.Errorf("expected stocks 1000, got %s", record.Assets["stocks"])
	}
	if len(record.Holdings) != 1 {
		t.Fatalf("expected 1 holding snapshot, got %d", len(record.Holdings))
	}
	if record.Holdings[0].Symbol != "AAPL" {
		t.Errorf("expected symbol AAPL, got %s", record.Holdings[0].Symbol)
	}
	if !record.Holdings[0].Value.Equal(decimal.NewFromInt(1000)) {
		t.Errorf("expected holding value 1000, got %s", record.Holdings[0].Value)
	}
	if !record.Holdings[0].Cost.Equal(decimal.NewFromInt(900)) {
		t.Errorf("expected holding cost 900, got %s", record.Holdings[0].Cost)
	}
	if record.Currency != "CNY" {
		t.Errorf("expected default record currency CNY, got %q", record.Currency)
	}
	if record.Source != snapshot.SourceManual {
		t.Errorf("expected record source %q, got %q", snapshot.SourceManual, record.Source)
	}
}

func TestCreateRecord_NoHoldings(t *testing.T) {
	db := setupTestDB(t)

	c := newUserCtx("POST", "/api/records", nil)
	CreateRecord(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400, got %d", c.Response.StatusCode())
	}
}

type mockExchangeSource struct {
	rates map[string]decimal.Decimal
}

func (m *mockExchangeSource) Name() string               { return "sina" }
func (m *mockExchangeSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (m *mockExchangeSource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, fmt.Errorf("not implemented")
}
func (m *mockExchangeSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	rate, ok := m.rates[pair]
	if !ok {
		return decimal.Zero, fmt.Errorf("rate not found for %s", pair)
	}
	return rate, nil
}

func TestCreateRecord_IncludesAvailableFunds(t *testing.T) {
	db := setupTestDB(t)
	holdingID := uuid.New()
	if err := db.Create(&models.Holding{
		ID: holdingID, UserID: testUserID, PortfolioID: testPortfolioID, AssetId: "stocks",
		Symbol: "AAPL", Currency: "CNY", Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(650),
		Value: decimal.NewFromInt(6500), Cost: decimal.NewFromInt(6000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(4000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	// Zero-balance foreign currency fund should not require an FX lookup.
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.Zero,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(10000), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/records", nil)
	CreateRecord(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var record models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &record); err != nil {
		t.Fatal(err)
	}
	if !record.Total.Equal(decimal.NewFromInt(10500)) {
		t.Errorf("expected total 10500 (6500 holding + 4000 available funds), got %s", record.Total)
	}
	if !record.Principal.Equal(decimal.NewFromInt(10000)) {
		t.Errorf("expected principal 10000, got %s", record.Principal)
	}
	if !record.Assets["stocks"].Equal(decimal.NewFromInt(6500)) {
		t.Errorf("expected stocks 6500, got %s", record.Assets["stocks"])
	}
}

func TestCreateRecord_AvailableFundsOnly(t *testing.T) {
	db := setupTestDB(t)
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(5000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(5000), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/records", nil)
	CreateRecord(db, testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var record models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &record); err != nil {
		t.Fatal(err)
	}
	if !record.Total.Equal(decimal.NewFromInt(5000)) {
		t.Errorf("expected total 5000, got %s", record.Total)
	}
	if !record.Principal.Equal(decimal.NewFromInt(5000)) {
		t.Errorf("expected principal 5000, got %s", record.Principal)
	}
}

func TestCreateRecord_ConvertsAvailableFundsCurrency(t *testing.T) {
	db := setupTestDB(t)
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(1000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "USD",
	}).Error; err != nil {
		t.Fatal(err)
	}

	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{
		"sina": &mockExchangeSource{rates: map[string]decimal.Decimal{"USDCNY": decimal.NewFromFloat(7.2)}},
	})

	c := newUserCtx("POST", "/api/records", nil)
	CreateRecord(db, router)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var record models.PortfolioRecord
	if err := json.Unmarshal(c.Response.Body(), &record); err != nil {
		t.Fatal(err)
	}
	expected := decimal.NewFromInt(7200)
	if !record.Total.Equal(expected) {
		t.Errorf("expected total %s, got %s", expected, record.Total)
	}
	if !record.Principal.Equal(expected) {
		t.Errorf("expected principal %s, got %s", expected, record.Principal)
	}
}

// --- DeleteRecord ---

func TestDeleteRecord_Success(t *testing.T) {
	db := setupTestDB(t)
	id := createTestRecord(t, db, time.Unix(1, 0))

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/records/" + id)
	c.Request.Header.SetMethod("DELETE")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID: testUserID, Username: "testuser", Role: "user",
	})

	DeleteRecord(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}

	var count int64
	db.Model(&models.PortfolioRecord{}).Where("id = ?", id).Count(&count)
	if count != 0 {
		t.Error("expected record to be deleted")
	}
}

func TestDeleteRecord_NotFound(t *testing.T) {
	db := setupTestDB(t)
	missingID := "ffffffff-ffff-ffff-ffff-ffffffffffff"

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: missingID}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/records/" + missingID)
	c.Request.Header.SetMethod("DELETE")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID: testUserID, Username: "testuser", Role: "user",
	})

	DeleteRecord(db)(context.Background(), c)

	if c.Response.StatusCode() != 404 {
		t.Errorf("expected 404, got %d", c.Response.StatusCode())
	}
}

// --- Settings ---

func TestListSettings_Empty(t *testing.T) {
	db := setupTestDB(t)
	c := newUserCtx("GET", "/api/settings", nil)

	ListSettings(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}
	var result map[string]string
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty settings, got %v", result)
	}
}

func TestListSettings_ReturnsUserSettings(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.Setting{Key: "syncInterval", Value: "5", UserID: testUserID, PortfolioID: testPortfolioID})
	db.Create(&models.Setting{Key: "driftThreshold", Value: "10", UserID: testUserID, PortfolioID: testPortfolioID})

	c := newUserCtx("GET", "/api/settings", nil)
	ListSettings(db)(context.Background(), c)

	var result map[string]string
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatal(err)
	}
	if result["syncInterval"] != "5" {
		t.Errorf("expected syncInterval=5, got %s", result["syncInterval"])
	}
	if result["driftThreshold"] != "10" {
		t.Errorf("expected driftThreshold=10, got %s", result["driftThreshold"])
	}
}

func TestGetAvailableFunds_Default(t *testing.T) {
	db := setupTestDB(t)
	c := newUserCtx("GET", "/api/funds", nil)

	GetAvailableFunds(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}
	var result []map[string]any
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty funds array, got %v", result)
	}
}

func TestGetAvailableFunds_WithValue(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.AvailableFund{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Currency:    "CNY",
		Amount:      decimal.NewFromFloat(50000.50),
	})

	c := newUserCtx("GET", "/api/funds", nil)
	GetAvailableFunds(db)(context.Background(), c)

	var result []map[string]any
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 fund entry, got %d", len(result))
	}
	if result[0]["currency"] != "CNY" {
		t.Errorf("expected currency 'CNY', got %q", result[0]["currency"])
	}
}

func TestGetAvailableFunds_MultipleCurrencies(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(10000),
	})
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(5000),
	})

	c := newUserCtx("GET", "/api/funds", nil)
	GetAvailableFunds(db)(context.Background(), c)

	var result []map[string]any
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 fund entries, got %d", len(result))
	}
}

func TestGetAvailableFunds_HidesZeroAmount(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.Zero,
	})
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(100),
	})

	c := newUserCtx("GET", "/api/funds", nil)
	GetAvailableFunds(db)(context.Background(), c)

	var result []map[string]any
	if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 fund entry (zero hidden), got %d", len(result))
	}
	if result[0]["currency"] != "USD" {
		t.Errorf("expected USD, got %q", result[0]["currency"])
	}
}

func TestTransferIn_Success(t *testing.T) {
	db := setupTestDB(t)

	c := newUserCtx("POST", "/api/funds/transfer-in", map[string]any{"currency": "USD", "amount": 3000, "note": "test"})
	TransferIn(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var af models.AvailableFund
	db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&af)
	if !af.Amount.Equal(decimal.NewFromInt(3000)) {
		t.Errorf("expected 3000, got %s", af.Amount)
	}

	var tx models.FundTransaction
	db.Where("portfolio_id = ? AND type = ?", testPortfolioID, "transfer_in").First(&tx)
	if !tx.Amount.Equal(decimal.NewFromInt(3000)) || tx.Currency != "USD" {
		t.Errorf("expected transaction 3000 USD, got %s %s", tx.Amount, tx.Currency)
	}
}

func TestTransferOut_InsufficientFunds(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "HKD", Amount: decimal.NewFromInt(100),
	})

	c := newUserCtx("POST", "/api/funds/transfer-out", map[string]any{"currency": "HKD", "amount": 200})
	TransferOut(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400 for insufficient funds, got %d", c.Response.StatusCode())
	}
}

func TestTransferOut_Success(t *testing.T) {
	db := setupTestDB(t)
	db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "HKD", Amount: decimal.NewFromInt(100),
	})

	c := newUserCtx("POST", "/api/funds/transfer-out", map[string]any{"currency": "HKD", "amount": 50, "note": "withdraw"})
	TransferOut(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var af models.AvailableFund
	db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "HKD").First(&af)
	if !af.Amount.Equal(decimal.NewFromInt(50)) {
		t.Errorf("expected 50, got %s", af.Amount)
	}
}

func TestAddAvailableFund_ConcurrentCreditsDoNotLoseUpdates(t *testing.T) {
	db := setupTestDB(t)
	const workers = 24

	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			<-start
			errs <- db.Transaction(func(tx *gorm.DB) error {
				return addAvailableFund(tx, testUserID, testPortfolioID, "USD", decimal.NewFromInt(1))
			})
		})
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent credit failed: %v", err)
		}
	}

	var fund models.AvailableFund
	if err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(workers)) {
		t.Fatalf("expected all %d credits to be retained, got %s", workers, fund.Amount)
	}
}

func TestDeductAvailableFund_ConcurrentDebitsCannotOverspend(t *testing.T) {
	db := setupTestDB(t)
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}

	const workers = 10
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			<-start
			results <- db.Transaction(func(tx *gorm.DB) error {
				return deductAvailableFund(tx, testUserID, testPortfolioID, "USD", decimal.NewFromInt(15))
			})
		})
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
			continue
		}
		var httpErr *httpError
		if !errors.As(err, &httpErr) || httpErr.status != 400 {
			t.Fatalf("unexpected concurrent debit error: %v", err)
		}
	}
	if succeeded != 6 {
		t.Fatalf("expected exactly 6 successful debits, got %d", succeeded)
	}

	var fund models.AvailableFund
	if err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected 10 USD remaining, got %s", fund.Amount)
	}
}

func TestTransferBetween_SuccessAndTransactionHistory(t *testing.T) {
	db := setupTestDB(t)
	targetPortfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID: targetPortfolioID, UserID: testUserID, Name: "Target",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(1000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/funds/transfer-between", map[string]any{
		"currency": "USD", "amount": 250,
		"targetPortfolioId": targetPortfolioID.String(), "note": "rebalance",
	})
	TransferBetween(db)(context.Background(), c)
	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	assertFundAmount := func(portfolioID uuid.UUID, want decimal.Decimal) {
		t.Helper()
		var fund models.AvailableFund
		if err := db.Where("portfolio_id = ? AND currency = ?", portfolioID, "USD").First(&fund).Error; err != nil {
			t.Fatal(err)
		}
		if !fund.Amount.Equal(want) {
			t.Fatalf("portfolio %s: expected %s USD, got %s", portfolioID, want, fund.Amount)
		}
	}
	assertFundAmount(testPortfolioID, decimal.NewFromInt(750))
	assertFundAmount(targetPortfolioID, decimal.NewFromInt(250))

	listCtx := newUserCtx("GET", "/api/funds/transactions?type=transfer_out", nil)
	ListFundTransactions(db)(context.Background(), listCtx)
	if listCtx.Response.StatusCode() != 200 {
		t.Fatalf("list: expected 200, got %d: %s", listCtx.Response.StatusCode(), listCtx.Response.Body())
	}
	var transactions []models.FundTransaction
	if err := json.Unmarshal(listCtx.Response.Body(), &transactions); err != nil {
		t.Fatal(err)
	}
	if len(transactions) != 1 || transactions[0].Type != "transfer_out" ||
		transactions[0].TargetPortfolioID == nil || *transactions[0].TargetPortfolioID != targetPortfolioID ||
		transactions[0].Note != "rebalance" {
		t.Fatalf("unexpected source transaction history: %+v", transactions)
	}

	var targetTx models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type = ?", targetPortfolioID, "transfer_in").First(&targetTx).Error; err != nil {
		t.Fatal(err)
	}
	if targetTx.TargetPortfolioID == nil || *targetTx.TargetPortfolioID != testPortfolioID || !targetTx.Amount.Equal(decimal.NewFromInt(250)) {
		t.Fatalf("unexpected target transaction: %+v", targetTx)
	}
}

func TestTransferBetween_InsufficientFundsRollsBack(t *testing.T) {
	db := setupTestDB(t)
	targetPortfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID: targetPortfolioID, UserID: testUserID, Name: "Target",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/funds/transfer-between", map[string]any{
		"currency": "CNY", "amount": 200, "targetPortfolioId": targetPortfolioID.String(),
	})
	TransferBetween(db)(context.Background(), c)
	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var source models.AvailableFund
	if err := db.Where("portfolio_id = ? AND currency = ?", testPortfolioID, "CNY").First(&source).Error; err != nil {
		t.Fatal(err)
	}
	if !source.Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected source balance unchanged, got %s", source.Amount)
	}
	var targetFunds, transactionCount int64
	db.Model(&models.AvailableFund{}).Where("portfolio_id = ?", targetPortfolioID).Count(&targetFunds)
	db.Model(&models.FundTransaction{}).Where("portfolio_id IN ?", []uuid.UUID{testPortfolioID, targetPortfolioID}).Count(&transactionCount)
	if targetFunds != 0 || transactionCount != 0 {
		t.Fatalf("expected complete rollback, target funds=%d transactions=%d", targetFunds, transactionCount)
	}
}

func TestTransferBetween_ValidatesTargetOwnership(t *testing.T) {
	db := setupTestDB(t)
	otherPortfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID: otherPortfolioID, UserID: uuid.New(), Name: "Other user's portfolio",
	}).Error; err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		target string
		want   int
	}{
		{name: "missing target", target: "", want: 400},
		{name: "malformed target", target: "not-a-uuid", want: 400},
		{name: "same portfolio", target: testPortfolioID.String(), want: 400},
		{name: "other user's portfolio", target: otherPortfolioID.String(), want: 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newUserCtx("POST", "/api/funds/transfer-between", map[string]any{
				"currency": "USD", "amount": 1, "targetPortfolioId": tt.target,
			})
			TransferBetween(db)(context.Background(), c)
			if c.Response.StatusCode() != tt.want {
				t.Fatalf("expected %d, got %d: %s", tt.want, c.Response.StatusCode(), c.Response.Body())
			}
		})
	}
}

func TestTransferIn_MissingCurrency(t *testing.T) {
	db := setupTestDB(t)

	c := newUserCtx("POST", "/api/funds/transfer-in", map[string]any{"amount": 100})
	TransferIn(db)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Errorf("expected 400 for missing currency, got %d", c.Response.StatusCode())
	}
}

func TestConvertCurrency_AllowsTinyNonZeroRemainder(t *testing.T) {
	db := setupTestDB(t)
	fromAmount := decimal.RequireFromString("0.00000002")
	toAmount := decimal.RequireFromString("0.00000014")
	rate := decimal.RequireFromString("7")

	if err := db.Create(&models.AvailableFund{
		ID:          uuid.New(),
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		Currency:    "USD",
		Amount:      decimal.RequireFromString("0.00000003"),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c := newUserCtx("POST", "/api/funds/convert", map[string]any{
		"fromCurrency": "USD",
		"toCurrency":   "CNY",
		"fromAmount":   fromAmount,
		"toAmount":     toAmount,
		"exchangeRate": rate,
	})
	ConvertCurrency(db)(context.Background(), c)

	if c.Response.StatusCode() != 201 {
		t.Fatalf("expected 201, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var usd models.AvailableFund
	if err := db.Where("portfolio_id = ? AND currency = ?", testPortfolioID, "USD").First(&usd).Error; err != nil {
		t.Fatal(err)
	}
	expectedRemainder := decimal.RequireFromString("0.00000001")
	if !usd.Amount.Equal(expectedRemainder) {
		t.Fatalf("expected tiny USD remainder %s, got %s", expectedRemainder, usd.Amount)
	}

	var cny models.AvailableFund
	if err := db.Where("portfolio_id = ? AND currency = ?", testPortfolioID, "CNY").First(&cny).Error; err != nil {
		t.Fatal(err)
	}
	if !cny.Amount.Equal(toAmount) {
		t.Fatalf("expected CNY amount %s, got %s", toAmount, cny.Amount)
	}
}

type mockSSEWriter struct {
	buf bytes.Buffer
}

func (m *mockSSEWriter) Write(p []byte) (int, error) { return m.buf.Write(p) }
func (m *mockSSEWriter) Flush() error                { return nil }
func (m *mockSSEWriter) Finalize() error             { return nil }

func TestMarketSources_EmptyJobsSendsCompleteSSE(t *testing.T) {
	c := newUserCtx("POST", "/api/settings/market-sources/test", map[string][]string{})
	w := &mockSSEWriter{}
	c.Response.HijackWriter(w)
	TestMarketSources(testRouter())(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), w.buf.String())
	}
	contentType := string(c.Response.Header.ContentType())
	if !strings.Contains(contentType, "text/event-stream") {
		t.Fatalf("expected text/event-stream content type, got %q", contentType)
	}
	body := w.buf.String()
	if !strings.Contains(body, "event: source-test-complete") || !strings.Contains(body, `"total":0`) {
		t.Fatalf("expected SSE source-test-complete with total:0, got %q", body)
	}
}

type stubMarketSource struct {
	name    string
	release <-chan struct{}
}

func (s *stubMarketSource) Name() string               { return s.name }
func (s *stubMarketSource) SupportedMarkets() []string { return []string{"US"} }
func (s *stubMarketSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	if s.release != nil {
		<-s.release
	}
	return &marketsource.Quote{
		Symbol:   symbol,
		Name:     s.name,
		Price:    decimal.NewFromInt(100),
		Currency: "USD",
	}, nil
}
func (s *stubMarketSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	return decimal.NewFromFloat(7.2), nil
}

type streamingMockSSEWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	flushed chan string
}

func (m *streamingMockSSEWriter) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.buf.Write(p)
}

func (m *streamingMockSSEWriter) Flush() error {
	m.mu.Lock()
	snapshot := m.buf.String()
	m.mu.Unlock()
	select {
	case m.flushed <- snapshot:
	default:
	}
	return nil
}

func (m *streamingMockSSEWriter) Finalize() error { return nil }

func TestMarketSources_StreamsResultsBeforeAllJobsComplete(t *testing.T) {
	releaseCh := make(chan struct{})
	var releaseOnce sync.Once
	releaseSlow := func() { releaseOnce.Do(func() { close(releaseCh) }) }
	defer releaseSlow()

	router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{
		"fast": &stubMarketSource{name: "fast"},
		"slow": &stubMarketSource{name: "slow", release: releaseCh},
	})

	// 7 jobs (> maxConcurrentTest=5): 1 fast + 6 slow.
	// Fast job must stream immediately before slow jobs are released.
	c := newUserCtx("POST", "/api/settings/market-sources/test", map[string][]string{
		"US": {"fast", "slow", "slow", "slow", "slow", "slow", "slow"},
	})
	w := &streamingMockSSEWriter{flushed: make(chan string, 16)}
	c.Response.HijackWriter(w)

	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		TestMarketSources(router)(context.Background(), c)
	}()

	select {
	case chunk := <-w.flushed:
		if !strings.Contains(chunk, "event: source-test-result") || !strings.Contains(chunk, `"key":"fast-US"`) {
			t.Fatalf("expected fast-US SSE event streamed immediately, got %q", chunk)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fast-US SSE event while slow jobs are still running")
	}

	releaseSlow()

	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for TestMarketSources to complete")
	}

	w.mu.Lock()
	body := w.buf.String()
	w.mu.Unlock()

	if got := strings.Count(body, "event: source-test-result"); got != 7 {
		t.Fatalf("expected 7 source-test-result events, got %d: %q", got, body)
	}
	if !strings.Contains(body, "event: source-test-complete") || !strings.Contains(body, `"total":7`) || !strings.Contains(body, `"success":7`) {
		t.Fatalf("expected source-test-complete with total:7 and success:7, got %q", body)
	}
}

func TestUpdateSetting_ValidatesSnapshotSettings(t *testing.T) {
	db := setupTestDB(t)
	s := scheduler.New(db, testRouter())
	defer s.Stop()

	invalidCases := []struct {
		key   string
		value string
	}{
		{snapshot.KeyFrequency, "hourly"},
		{snapshot.KeyTime, "25:00"},
		{snapshot.KeyTime, "9:00"},
		{snapshot.KeyWeekday, "7"},
		{snapshot.KeyDayOfMonth, "32"},
		{snapshot.KeyTimezone, "Mars/Olympus"},
		{snapshot.KeySyncBefore, "yes"},
	}

	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.key+"_"+tc.value, func(t *testing.T) {
			c := newResourceCtx("PUT", "/api/settings/"+tc.key, map[string]string{"value": tc.value})
			c.Params = append(c.Params, param.Param{Key: "key", Value: tc.key})
			UpdateSetting(db, s)(context.Background(), c)
			bodyStr := string(c.Response.Body())
			if c.Response.StatusCode() != 400 || strings.Contains(bodyStr, "value 不能为空") {
				t.Fatalf("expected 400 validation error for %s=%q, got %d: %s", tc.key, tc.value, c.Response.StatusCode(), bodyStr)
			}
		})
	}

	c := newResourceCtx("PUT", "/api/settings/"+snapshot.KeyFrequency, map[string]string{"value": "daily"})
	c.Params = append(c.Params, param.Param{Key: "key", Value: snapshot.KeyFrequency})
	UpdateSetting(db, s)(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for valid snapshotFrequency=daily, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	status := s.GetSnapshotStatus(testUserID, testPortfolioID)
	if !status.Enabled || status.Frequency != snapshot.FrequencyDaily || status.NextRunAt == nil {
		t.Fatalf("expected scheduled daily snapshot status, got %+v", status)
	}
}

func TestBatchUpdateSettings_ValidatesAndSchedulesSnapshots(t *testing.T) {
	db := setupTestDB(t)
	s := scheduler.New(db, testRouter())
	defer s.Stop()

	badCtx := newResourceCtx("PUT", "/api/settings", map[string]string{
		snapshot.KeyFrequency: "weekly",
		snapshot.KeyTime:      "99:00",
	})
	BatchUpdateSettings(db, s)(context.Background(), badCtx)
	if badCtx.Response.StatusCode() != 400 || strings.Contains(string(badCtx.Response.Body()), "value 不能为空") {
		t.Fatalf("expected 400 validation error for invalid batch snapshotTime, got %d: %s", badCtx.Response.StatusCode(), badCtx.Response.Body())
	}

	goodCtx := newResourceCtx("PUT", "/api/settings", map[string]string{
		snapshot.KeyFrequency:  "monthly",
		snapshot.KeyTime:       "16:30",
		snapshot.KeyDayOfMonth: "31",
		snapshot.KeyTimezone:   "Asia/Shanghai",
		snapshot.KeySyncBefore: "true",
	})
	BatchUpdateSettings(db, s)(context.Background(), goodCtx)
	if goodCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for valid batch snapshot settings, got %d: %s", goodCtx.Response.StatusCode(), goodCtx.Response.Body())
	}

	statusCtx := newUserCtx("GET", "/api/snapshot/status", nil)
	GetSnapshotStatus(db, s)(context.Background(), statusCtx)
	if statusCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 from GetSnapshotStatus, got %d: %s", statusCtx.Response.StatusCode(), statusCtx.Response.Body())
	}
	var status scheduler.SnapshotStatus
	if err := json.Unmarshal(statusCtx.Response.Body(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || status.Frequency != snapshot.FrequencyMonthly || status.NextRunAt == nil {
		t.Fatalf("expected enabled monthly snapshot status with nextRunAt, got %+v", status)
	}
}

func TestGetCardLayout_Default(t *testing.T) {
	db := setupTestDB(t)
	c := newUserCtx("GET", "/api/settings/card-layout", nil)

	GetCardLayout(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}
	var resp struct {
		Layout     []CardLayoutItem `json:"layout"`
		Customized bool             `json:"customized"`
	}
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Customized {
		t.Fatalf("expected customized=false by default")
	}
	if len(resp.Layout) != 5 || resp.Layout[0].ID != "dashboard" || resp.Layout[1].ID != "rebalance" {
		t.Fatalf("unexpected default layout: %+v", resp.Layout)
	}
}

func TestUpdateCardLayout_SaveAndGet(t *testing.T) {
	db := setupTestDB(t)
	reqBody := map[string]any{
		"layout": []CardLayoutItem{
			{ID: "holdings", Width: "full"},
			{ID: "dashboard", Width: "compact"},
			{ID: "performance", Width: "compact"},
		},
	}
	c := newUserCtx("PUT", "/api/settings/card-layout", reqBody)
	UpdateCardLayout(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var saved models.Setting
	if err := db.Where(`"key" = ? AND user_id = ? AND portfolio_id = ?`, cardLayoutSettingKey, testUserID, uuid.Nil()).First(&saved).Error; err != nil {
		t.Fatalf("expected user-level cardLayout setting in DB, got err: %v", err)
	}

	getCtx := newUserCtx("GET", "/api/settings/card-layout", nil)
	GetCardLayout(db)(context.Background(), getCtx)
	if getCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", getCtx.Response.StatusCode(), getCtx.Response.Body())
	}
	var resp struct {
		Layout     []CardLayoutItem `json:"layout"`
		Customized bool             `json:"customized"`
	}
	if err := json.Unmarshal(getCtx.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Customized {
		t.Fatalf("expected customized=true after save")
	}
	if len(resp.Layout) != 5 {
		t.Fatalf("expected missing cards auto-appended to 5 items, got %d", len(resp.Layout))
	}
	if resp.Layout[0].ID != "holdings" || resp.Layout[1].ID != "dashboard" || resp.Layout[2].ID != "performance" || resp.Layout[2].Width != "compact" {
		t.Fatalf("unexpected saved layout: %+v", resp.Layout)
	}
}

func TestUpdateCardLayout_Validation(t *testing.T) {
	db := setupTestDB(t)
	cases := []struct {
		name   string
		layout []CardLayoutItem
	}{
		{"empty", []CardLayoutItem{}},
		{"unknown_id", []CardLayoutItem{{ID: "unknown", Width: "full"}}},
		{"duplicate_id", []CardLayoutItem{{ID: "dashboard", Width: "compact"}, {ID: "dashboard", Width: "full"}}},
		{"invalid_width", []CardLayoutItem{{ID: "dashboard", Width: "half"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newUserCtx("PUT", "/api/settings/card-layout", map[string]any{"layout": tc.layout})
			UpdateCardLayout(db)(context.Background(), c)
			if c.Response.StatusCode() != 400 {
				t.Fatalf("expected 400 for %s, got %d: %s", tc.name, c.Response.StatusCode(), c.Response.Body())
			}
		})
	}
}
