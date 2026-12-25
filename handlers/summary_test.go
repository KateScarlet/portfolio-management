package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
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

	c := makeAuthedContext(otherUser, nil, "currency=CNY")
	GetSummary(db, testRouter())(context.Background(), c)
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
	t.Cleanup(router.Close)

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

func TestListRecords_Pagination(t *testing.T) {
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
}
