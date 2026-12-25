package handlers

import (
	"context"
	"encoding/json/v2"
	"math"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/analytics"
	"portfolio-management/internal/marketsource"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

func TestGetPortfolioAnalytics_FullFlow(t *testing.T) {
	db := setupTestDB(t)
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})

	now := time.Now().UTC()
	t0 := now.AddDate(0, -3, 0)
	t1 := now.AddDate(0, -2, 0)
	t2 := now.AddDate(0, -1, 0)

	// External deposit of 100k at t0, then additional 50k right after t1.
	txs := []models.FundTransaction{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Type: "transfer_in", Amount: decimal.NewFromInt(100000), Currency: "CNY",
			CreatedAt: t0,
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Type: "transfer_in", Amount: decimal.NewFromInt(50000), Currency: "CNY",
			CreatedAt: t1.Add(time.Minute),
		},
	}
	for i := range txs {
		if err := db.Create(&txs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	records := []models.PortfolioRecord{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t0, Total: decimal.NewFromInt(100000), Principal: decimal.NewFromInt(100000),
			Currency: "CNY", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(100000)},
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t1, Total: decimal.NewFromInt(110000), Principal: decimal.NewFromInt(100000),
			Currency: "CNY", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(110000)},
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t2, Total: decimal.NewFromInt(152000), Principal: decimal.NewFromInt(150000),
			Currency: "CNY", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(152000)},
		},
	}
	for i := range records {
		if err := db.Create(&records[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Live valuation: 165k holdings + 10k available funds = 175k.
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: "stocks", Symbol: "510300", Name: "沪深300ETF", Currency: "CNY",
		Shares: decimal.NewFromInt(1000), Price: decimal.NewFromInt(165), Value: decimal.NewFromInt(165000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(10000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	params := param.Params{{Key: "pid", Value: testPortfolioID.String()}}
	c := makeAuthedContext(testUserID, params, "range=ALL&currency=CNY")
	GetPortfolioAnalytics(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var resp analytics.Result
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.SnapshotCount != 3 || resp.PointCount != 4 {
		t.Fatalf("expected SnapshotCount=3 PointCount=4, got %d / %d", resp.SnapshotCount, resp.PointCount)
	}
	if !resp.Series[len(resp.Series)-1].IsLive || !resp.Metrics.CurrentTotal.Equal(decimal.NewFromInt(175000)) {
		t.Fatalf("expected live terminal point 175000, got %+v", resp.Series[len(resp.Series)-1])
	}
	if resp.Metrics.TWR == nil || *resp.Metrics.TWR <= 0 {
		t.Fatalf("expected positive TWR, got %v", resp.Metrics.TWR)
	}
	if resp.Metrics.XIRR == nil {
		t.Fatalf("expected non-nil XIRR, got %+v", resp.Metrics)
	}
	if resp.Metrics.MaxDrawdown == nil || *resp.Metrics.MaxDrawdown >= 0 {
		t.Fatalf("expected negative MaxDrawdown from t1->t2 drop, got %v", resp.Metrics.MaxDrawdown)
	}
}

func TestGetPortfolioAnalytics_InvalidRangeAndForbidden(t *testing.T) {
	db := setupTestDB(t)
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})
	params := param.Params{{Key: "pid", Value: testPortfolioID.String()}}

	bad := makeAuthedContext(testUserID, params, "range=5Y")
	GetPortfolioAnalytics(db, router)(context.Background(), bad)
	if bad.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for invalid range, got %d", bad.Response.StatusCode())
	}

	otherUser := uuid.New()
	forbidden := makeAuthedContext(otherUser, params, "range=ALL")
	GetPortfolioAnalytics(db, router)(context.Background(), forbidden)
	if forbidden.Response.StatusCode() != consts.StatusForbidden {
		t.Fatalf("expected 403 for non-owner, got %d", forbidden.Response.StatusCode())
	}
}

func TestGetPortfolioAnalytics_MultiCurrencyCachesFX(t *testing.T) {
	db := setupTestDB(t)
	fx := &countingFXSource{rate: decimal.RequireFromString("7.2")}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": fx})

	now := time.Now().UTC()
	t0 := now.AddDate(0, -1, 0)

	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "USD",
		CreatedAt: t0,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PortfolioRecord{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Timestamp: t0, Total: decimal.NewFromInt(1000), Principal: decimal.NewFromInt(1000),
		Currency: "USD", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(1000)},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: "stocks", Symbol: "VTI", Name: "VTI", Currency: "USD",
		Shares: decimal.NewFromInt(10), Price: decimal.NewFromInt(110), Value: decimal.NewFromInt(1100),
	}).Error; err != nil {
		t.Fatal(err)
	}

	params := param.Params{{Key: "pid", Value: testPortfolioID.String()}}
	c := makeAuthedContext(testUserID, params, "range=ALL&currency=CNY")
	GetPortfolioAnalytics(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	if gotCalls := fx.calls.Load(); gotCalls != 1 {
		t.Fatalf("expected single cached FX lookup for USDCNY, got %d", gotCalls)
	}

	var resp analytics.Result
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	wantTotal := decimal.RequireFromString("7920") // 1100 * 7.2
	if !resp.Metrics.CurrentTotal.Equal(wantTotal) {
		t.Fatalf("expected converted CurrentTotal %s, got %s", wantTotal, resp.Metrics.CurrentTotal)
	}
	if resp.Metrics.TWR == nil || math.Abs(*resp.Metrics.TWR-0.1) > 1e-6 {
		t.Fatalf("expected TWR ~0.1, got %v", resp.Metrics.TWR)
	}
}

type stubHistorySource struct {
	points []marketsource.HistoricalPoint
	err    error
}

func (s *stubHistorySource) Name() string               { return "yahoo" }
func (s *stubHistorySource) SupportedMarkets() []string { return []string{"US", "CN", "HK"} }
func (s *stubHistorySource) FetchQuote(string, string) (*marketsource.Quote, error) {
	return nil, marketsource.ErrNotSupported
}
func (s *stubHistorySource) FetchExchangeRate(string) (decimal.Decimal, error) {
	return decimal.Zero, marketsource.ErrNotSupported
}
func (s *stubHistorySource) FetchHistory(string, string, time.Time, time.Time) ([]marketsource.HistoricalPoint, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.points, nil
}

func TestGetPortfolioAnalytics_WithBenchmarkAndGracefulError(t *testing.T) {
	db := setupTestDB(t)

	now := time.Now().UTC().Truncate(24 * time.Hour)
	t0 := now.AddDate(0, -2, 0)
	t1 := now.AddDate(0, -1, 0)

	for _, r := range []models.PortfolioRecord{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t0, Total: decimal.NewFromInt(100000), Principal: decimal.NewFromInt(100000),
			Currency: "CNY", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(100000)},
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t1, Total: decimal.NewFromInt(110000), Principal: decimal.NewFromInt(100000),
			Currency: "CNY", Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(110000)},
		},
	} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: models.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY",
		Shares: decimal.NewFromInt(1000), Price: decimal.NewFromInt(120), Value: decimal.NewFromInt(120000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	params := param.Params{{Key: "pid", Value: testPortfolioID.String()}}

	// 1. Invalid benchmark returns 400
	badRouter := marketsource.NewRouter(db, map[string]marketsource.MarketSource{})
	t.Cleanup(badRouter.Close)
	badCtx := makeAuthedContext(testUserID, params, "range=ALL&benchmark=INVALID")
	GetPortfolioAnalytics(db, badRouter)(context.Background(), badCtx)
	if badCtx.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for invalid benchmark, got %d", badCtx.Response.StatusCode())
	}

	// 2. Valid benchmark with working historical source populates metrics and series
	okSrc := &stubHistorySource{
		points: []marketsource.HistoricalPoint{
			{Date: t0.Format("2006-01-02"), Close: decimal.NewFromInt(5000)},
			{Date: t1.Format("2006-01-02"), Close: decimal.NewFromInt(5250)},
			{Date: now.Format("2006-01-02"), Close: decimal.NewFromInt(5500)},
		},
	}
	okRouter := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"yahoo": okSrc})
	t.Cleanup(okRouter.Close)
	okCtx := makeAuthedContext(testUserID, params, "range=ALL&currency=CNY&benchmark=SP500")
	GetPortfolioAnalytics(db, okRouter)(context.Background(), okCtx)
	if okCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", okCtx.Response.StatusCode(), okCtx.Response.Body())
	}
	var resp analytics.Result
	if err := json.Unmarshal(okCtx.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Benchmark == nil || resp.Benchmark.ID != "SP500" || resp.Benchmark.Error != "" {
		t.Fatalf("expected populated SP500 benchmark, got %+v", resp.Benchmark)
	}
	if resp.Benchmark.Return == nil || math.Abs(*resp.Benchmark.Return-0.1) > 1e-6 {
		t.Fatalf("expected benchmark return ~0.1, got %v", resp.Benchmark.Return)
	}
	if resp.Series[len(resp.Series)-1].BenchmarkNAV == nil {
		t.Fatalf("expected BenchmarkNAV on series points, got %+v", resp.Series[len(resp.Series)-1])
	}

	// 3. Failing historical source degrades gracefully with HTTP 200 and Error message
	errSrc := &stubHistorySource{err: context.DeadlineExceeded}
	errRouter := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"yahoo": errSrc})
	t.Cleanup(errRouter.Close)
	errCtx := makeAuthedContext(testUserID, params, "range=ALL&currency=CNY&benchmark=SP500")
	GetPortfolioAnalytics(db, errRouter)(context.Background(), errCtx)
	if errCtx.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 on graceful benchmark failure, got %d", errCtx.Response.StatusCode())
	}
	var errResp analytics.Result
	if err := json.Unmarshal(errCtx.Response.Body(), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Benchmark == nil || errResp.Benchmark.Error == "" {
		t.Fatalf("expected benchmark error note, got %+v", errResp.Benchmark)
	}
}

func TestGetSummaryAnalytics_MultiPortfolioLOCFAndInternalTransferExclusion(t *testing.T) {
	db := setupTestDB(t)
	secondPortfolioID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID: secondPortfolioID, UserID: testUserID, Name: "债券组合",
	}).Error; err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(24 * time.Hour)
	t0 := now.AddDate(0, -2, 0)
	t1 := now.AddDate(0, -1, 0)
	t2 := now.AddDate(0, 0, -10)

	// External deposit 100k into portfolio 1 at t0; internal transfer 40k from p1 -> p2 at t1.
	for _, tx := range []models.FundTransaction{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Type: "transfer_in", Amount: decimal.NewFromInt(100000), Currency: "CNY",
			CreatedAt: t0,
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Type: "transfer_out", Amount: decimal.NewFromInt(40000), Currency: "CNY",
			TargetPortfolioID: &secondPortfolioID,
			CreatedAt:         t1,
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: secondPortfolioID,
			Type: "transfer_in", Amount: decimal.NewFromInt(40000), Currency: "CNY",
			TargetPortfolioID: &testPortfolioID,
			CreatedAt:         t1,
		},
	} {
		if err := db.Create(&tx).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Staggered snapshot dates across the two portfolios.
	for _, r := range []models.PortfolioRecord{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t0, Total: decimal.NewFromInt(100000), Principal: decimal.NewFromInt(100000),
			Currency: "CNY", Assets: models.AssetMapColumn{models.AssetStocks: decimal.NewFromInt(100000)},
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
			Timestamp: t1, Total: decimal.NewFromInt(66000), Principal: decimal.NewFromInt(60000),
			Currency: "CNY", Assets: models.AssetMapColumn{models.AssetStocks: decimal.NewFromInt(66000)},
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: secondPortfolioID,
			Timestamp: t2, Total: decimal.NewFromInt(44000), Principal: decimal.NewFromInt(40000),
			Currency: "CNY", Assets: models.AssetMapColumn{models.AssetBonds: decimal.NewFromInt(44000)},
		},
	} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Live: p1 holding 70k + p2 holding 45k + p2 cash 5k = 120k total, principal = 100k.
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		AssetId: models.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY",
		Shares: decimal.NewFromInt(700), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(70000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: secondPortfolioID,
		AssetId: models.AssetBonds, Symbol: "511010", Name: "国债ETF", Currency: "CNY",
		Shares: decimal.NewFromInt(450), Price: decimal.NewFromInt(100), Value: decimal.NewFromInt(45000),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: secondPortfolioID,
		Currency: "CNY", Amount: decimal.NewFromInt(5000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	src := &stubHistorySource{
		points: []marketsource.HistoricalPoint{
			{Date: t0.Format("2006-01-02"), Close: decimal.NewFromInt(4000)},
			{Date: t1.Format("2006-01-02"), Close: decimal.NewFromInt(4100)},
			{Date: t2.Format("2006-01-02"), Close: decimal.NewFromInt(4200)},
			{Date: now.Format("2006-01-02"), Close: decimal.NewFromInt(4400)},
		},
	}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"yahoo": src})
	t.Cleanup(router.Close)

	c := makeAuthedContext(testUserID, nil, "range=ALL&currency=CNY&benchmark=CSI300")
	GetSummaryAnalytics(db, router)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var resp analytics.Result
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Metrics.CurrentTotal.Equal(decimal.NewFromInt(120000)) {
		t.Fatalf("expected aggregate live total 120000, got %s", resp.Metrics.CurrentTotal)
	}
	if !resp.Metrics.CurrentPrincipal.Equal(decimal.NewFromInt(100000)) {
		t.Fatalf("expected aggregate principal 100000 (internal transfer canceled), got %s", resp.Metrics.CurrentPrincipal)
	}
	if resp.Benchmark == nil || resp.Benchmark.ID != "CSI300" || resp.Benchmark.Error != "" {
		t.Fatalf("expected CSI300 benchmark comparison, got %+v", resp.Benchmark)
	}
	if resp.Benchmark.Return == nil || math.Abs(*resp.Benchmark.Return-0.1) > 1e-6 {
		t.Fatalf("expected CSI300 return ~0.1, got %v", resp.Benchmark.Return)
	}
	if resp.Metrics.TWR == nil || resp.Benchmark.ExcessReturn == nil {
		t.Fatalf("expected non-nil TWR and ExcessReturn, got metrics=%+v bench=%+v", resp.Metrics, resp.Benchmark)
	}
}
