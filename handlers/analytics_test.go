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
