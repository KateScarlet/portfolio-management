package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

type countingFXSource struct {
	rate  decimal.Decimal
	calls atomic.Int64
}

func (s *countingFXSource) Name() string               { return "counting" }
func (s *countingFXSource) SupportedMarkets() []string { return []string{"EXCHANGE"} }
func (s *countingFXSource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, errors.New("not implemented")
}
func (s *countingFXSource) FetchExchangeRate(string) (decimal.Decimal, error) {
	s.calls.Add(1)
	return s.rate, nil
}

func makeAuthedContext(userID uuid.UUID, params param.Params, query string) *app.RequestContext {
	c := app.NewContext(1)
	c.Params = params
	uri := "/api/test"
	if query != "" {
		uri += "?" + query
	}
	c.Request.SetRequestURI(uri)
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID: userID, Username: "tester", Role: "user",
	})
	return c
}

func TestGetSummary_EmptyPortfolios(t *testing.T) {
	db := setupTestDB(t)
	otherUser := uuid.New()
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})

	c := makeAuthedContext(otherUser, nil, "currency=CNY")
	GetSummary(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var resp SummaryResponse
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Portfolios) != 0 || !resp.Total.IsZero() || !resp.Principal.IsZero() {
		t.Fatalf("expected empty summary, got %+v", resp)
	}
}

func TestGetSummary_MultiPortfolioBatchAndFXCache(t *testing.T) {
	db := setupTestDB(t)
	p2ID := uuid.New()
	if err := db.Create(&models.Portfolio{ID: p2ID, UserID: testUserID, Name: "美股组合"}).Error; err != nil {
		t.Fatal(err)
	}

	// Portfolio 1: 100 USD holding + 50 USD fund + 200 CNY transfer_in
	// Portfolio 2: 200 USD holding + 100 CNY holding + 100 USD transfer_in
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
		Value: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: p2ID,
		AssetId: "stocks", Symbol: "MSFT.US", Name: "Microsoft", Currency: "USD",
		Value: decimal.NewFromInt(200),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: p2ID,
		AssetId: "bonds", Symbol: "511010.SH", Name: "国债ETF", Currency: "CNY",
		Value: decimal.NewFromInt(100),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(50),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(200), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: p2ID,
		Type: "transfer_in", Amount: decimal.NewFromInt(100), Currency: "USD",
	}).Error; err != nil {
		t.Fatal(err)
	}

	fx := &countingFXSource{rate: decimal.NewFromInt(7)}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": fx})

	c := makeAuthedContext(testUserID, nil, "currency=CNY")
	GetSummary(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var resp SummaryResponse
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	// Total = (100+50)*7 + 200*7 + 100 = 1050 + 1400 + 100 = 2550
	// Principal = 200 + 100*7 = 900
	if !resp.Total.Equal(decimal.NewFromInt(2550)) {
		t.Fatalf("expected total 2550, got %s", resp.Total)
	}
	if !resp.Principal.Equal(decimal.NewFromInt(900)) {
		t.Fatalf("expected principal 900, got %s", resp.Principal)
	}
	if !resp.Assets["stocks"].Equal(decimal.NewFromInt(2100)) || !resp.Assets["bonds"].Equal(decimal.NewFromInt(100)) {
		t.Fatalf("unexpected assets breakdown: %+v", resp.Assets)
	}
	if fx.calls.Load() != 1 {
		t.Fatalf("expected USDCNY FX rate to be fetched once and cached, got %d calls", fx.calls.Load())
	}
}

func TestGetFundPrincipal_SQLAggregation(t *testing.T) {
	db := setupTestDB(t)
	txs := []models.FundTransaction{
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_out", Amount: decimal.NewFromInt(300), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "buy", Amount: decimal.NewFromInt(500), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(200), Currency: "USD"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_out", Amount: decimal.NewFromInt(200), Currency: "USD"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(50), Currency: "HKD"},
	}
	if err := db.Create(&txs).Error; err != nil {
		t.Fatal(err)
	}

	c := makeAuthedContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "")
	GetFundPrincipal(db)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var items []struct {
		Currency string          `json:"currency"`
		Amount   decimal.Decimal `json:"amount"`
	}
	if err := json.Unmarshal(c.Response.Body(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 non-zero currencies (CNY, HKD), got %+v", items)
	}
	if items[0].Currency != "CNY" || !items[0].Amount.Equal(decimal.NewFromInt(700)) {
		t.Fatalf("unexpected CNY principal: %+v", items[0])
	}
	if items[1].Currency != "HKD" || !items[1].Amount.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("unexpected HKD principal: %+v", items[1])
	}
}

func TestGetFundPrincipal_IncludesAPIManagedHoldings(t *testing.T) {
	db := setupTestDB(t)
	manualAcc := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "手工账户", ManagementType: models.AccountManagementManual,
	}
	apiAcc := models.Account{
		ID: uuid.New(), UserID: testUserID, Name: "同花顺爱基金", ManagementType: models.AccountManagementAPI,
	}
	if err := db.Create(&manualAcc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&apiAcc).Error; err != nil {
		t.Fatal(err)
	}

	// Manual deposit 1000 CNY + manual holding (should NOT be double-counted) + API holdings (800 CNY + 200 USD)
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}
	holdings := []models.Holding{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: manualAcc.ID,
			AssetId: "stocks", Symbol: "600519.SH", Currency: "CNY",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(1000), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(900),
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAcc.ID,
			AssetId: "stocks", Symbol: "001811.CNOF", Currency: "CNY",
			Shares: decimal.NewFromInt(400), Price: decimal.NewFromInt(2), Value: decimal.NewFromInt(800), Cost: decimal.NewFromInt(750),
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAcc.ID,
			AssetId: "stocks", Symbol: "AAPL.US", Currency: "USD",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(220), Value: decimal.NewFromInt(220), Cost: decimal.NewFromInt(200),
		},
	}
	if err := db.Create(&holdings).Error; err != nil {
		t.Fatal(err)
	}

	c := makeAuthedContext(testUserID, param.Params{{Key: "pid", Value: testPortfolioID.String()}}, "")
	GetFundPrincipal(db)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var items []struct {
		Currency string          `json:"currency"`
		Amount   decimal.Decimal `json:"amount"`
	}
	if err := json.Unmarshal(c.Response.Body(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 currencies (CNY, USD), got %+v", items)
	}
	if items[0].Currency != "CNY" || !items[0].Amount.Equal(decimal.NewFromInt(1750)) {
		t.Fatalf("expected CNY principal 1750 (1000 transfer_in + 750 API cost), got %+v", items[0])
	}
	if items[1].Currency != "USD" || !items[1].Amount.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected USD principal 200 (API cost), got %+v", items[1])
	}
}

func TestListRecordsAndFundTransactions_Pagination(t *testing.T) {
	db := setupTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 5 {
		if err := db.Create(&models.PortfolioRecord{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: base.Add(time.Duration(i) * time.Hour),
			Total:     decimal.NewFromInt(int64(100 + i)),
		}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.FundTransaction{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Type: "transfer_in", Amount: decimal.NewFromInt(int64(10 + i)), Currency: "CNY",
			CreatedAt: base.Add(time.Duration(i) * time.Hour),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	pidParam := param.Params{{Key: "pid", Value: testPortfolioID.String()}}

	// Invalid limit returns 400
	badRec := makeAuthedContext(testUserID, pidParam, "limit=0")
	ListRecords(db)(context.Background(), badRec)
	if badRec.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for limit=0, got %d", badRec.Response.StatusCode())
	}

	// Valid pagination returns slice and X-Total-Count
	recCtx := makeAuthedContext(testUserID, pidParam, "limit=2&offset=1")
	ListRecords(db)(context.Background(), recCtx)
	if recCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recCtx.Response.StatusCode(), recCtx.Response.Body())
	}
	if got := string(recCtx.Response.Header.Peek("X-Total-Count")); got != "5" {
		t.Fatalf("expected X-Total-Count=5, got %q", got)
	}
	var records []models.PortfolioRecord
	if err := json.Unmarshal(recCtx.Response.Body(), &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || !records[0].Total.Equal(decimal.NewFromInt(103)) {
		t.Fatalf("unexpected paginated records: %+v", records)
	}

	// Negative offset returns 400
	badTx := makeAuthedContext(testUserID, pidParam, "offset=-1")
	ListFundTransactions(db)(context.Background(), badTx)
	if badTx.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for offset=-1, got %d", badTx.Response.StatusCode())
	}

	txCtx := makeAuthedContext(testUserID, pidParam, fmt.Sprintf("limit=%d&offset=2", maxPageLimit+50))
	ListFundTransactions(db)(context.Background(), txCtx)
	if txCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", txCtx.Response.StatusCode(), txCtx.Response.Body())
	}
	if got := string(txCtx.Response.Header.Peek("X-Total-Count")); got != "5" {
		t.Fatalf("expected X-Total-Count=5, got %q", got)
	}
	var txs []models.FundTransaction
	if err := json.Unmarshal(txCtx.Response.Body(), &txs); err != nil {
		t.Fatal(err)
	}
	if len(txs) != 3 {
		t.Fatalf("expected 3 remaining fund transactions after offset=2, got %d", len(txs))
	}
}
