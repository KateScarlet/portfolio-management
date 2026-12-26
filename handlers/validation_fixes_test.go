package handlers

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

func TestFundTransactions_NormalizesCurrencyCaseAndWhitespace(t *testing.T) {
	db := setupTestDB(t)

	// TransferIn with " usd " and "USD" must land in the same single "USD" bucket.
	in1 := newUserCtx("POST", "/api/funds/transfer-in", map[string]any{
		"currency": " usd ",
		"amount":   "100",
	})
	TransferIn(db)(context.Background(), in1)
	if in1.Response.StatusCode() != 201 {
		t.Fatalf("first transfer-in failed: %d %s", in1.Response.StatusCode(), string(in1.Response.Body()))
	}

	in2 := newUserCtx("POST", "/api/funds/transfer-in", map[string]any{
		"currency": "USD",
		"amount":   "50",
	})
	TransferIn(db)(context.Background(), in2)
	if in2.Response.StatusCode() != 201 {
		t.Fatalf("second transfer-in failed: %d %s", in2.Response.StatusCode(), string(in2.Response.Body()))
	}

	// TransferOut with lowercase "usd" must deduct from the same "USD" bucket.
	out := newUserCtx("POST", "/api/funds/transfer-out", map[string]any{
		"currency": "usd",
		"amount":   "30",
	})
	TransferOut(db)(context.Background(), out)
	if out.Response.StatusCode() != 201 {
		t.Fatalf("transfer-out failed: %d %s", out.Response.StatusCode(), string(out.Response.Body()))
	}

	// ConvertCurrency with "usd" -> " USD " must be rejected as same currency.
	sameConv := newUserCtx("POST", "/api/funds/convert", map[string]any{
		"fromCurrency": "usd",
		"toCurrency":   " USD ",
		"fromAmount":   "10",
		"toAmount":     "10",
		"exchangeRate": "1",
	})
	ConvertCurrency(db)(context.Background(), sameConv)
	if sameConv.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 for same normalized currency convert, got %d", sameConv.Response.StatusCode())
	}

	var funds []models.AvailableFund
	if err := db.Where("portfolio_id = ?", testPortfolioID).Find(&funds).Error; err != nil {
		t.Fatal(err)
	}
	if len(funds) != 1 || funds[0].Currency != "USD" || !funds[0].Amount.Equal(decimal.NewFromInt(120)) {
		t.Fatalf("expected single USD bucket with 120, got %+v", funds)
	}
}

func TestValidateDividendInput_CountsNoteByRunes(t *testing.T) {
	base := dividendInput{
		GrossAmount: decimal.NewFromInt(100),
		TaxAmount:   decimal.Zero,
		Type:        DividendTypeCash,
		PaymentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}

	// 200 Chinese characters (600 UTF-8 bytes) must be accepted (<= 500 runes).
	okInput := base
	okInput.Note = strings.Repeat("分", 200)
	if _, err := validateDividendInput(okInput); err != nil {
		t.Fatalf("expected 200-rune Chinese note to be valid, got %v", err)
	}

	// 500 Chinese characters must be accepted.
	maxInput := base
	maxInput.Note = strings.Repeat("红", 500)
	if _, err := validateDividendInput(maxInput); err != nil {
		t.Fatalf("expected 500-rune Chinese note to be valid, got %v", err)
	}

	// 501 Chinese characters must be rejected.
	overInput := base
	overInput.Note = strings.Repeat("红", 501)
	if _, err := validateDividendInput(overInput); err == nil {
		t.Fatalf("expected 501-rune Chinese note to be rejected")
	}
}

func TestUpdateAndDeleteLot_RejectsOrphanDividendReinvestLot(t *testing.T) {
	db := setupHoldingsTestDB(t)
	holdingIDStr := createTestHolding(t, db, 10, 100, 1000)
	holdingID := uuid.MustParse(holdingIDStr)

	// Create an orphan dividend_reinvest lot (no matching dividend_events.holding_lot_id row).
	orphanLot := models.HoldingLot{
		ID:         uuid.New(),
		HoldingID:  holdingID,
		Type:       "buy",
		Date:       time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		Shares:     decimal.NewFromInt(2),
		CostPrice:  decimal.NewFromInt(100),
		Cost:       decimal.NewFromInt(200),
		ValueAdded: decimal.NewFromInt(200),
		Source:     "dividend_reinvest",
	}
	if err := models.CreateLot(db, &orphanLot); err != nil {
		t.Fatal(err)
	}

	// UpdateLot must reject with 409 Conflict.
	updCtx := newUserCtx("PATCH", "/api/holdings/"+holdingIDStr+"/lots/"+orphanLot.ID.String(), map[string]any{
		"shares": 3,
	})
	updCtx.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: holdingIDStr},
		{Key: "lid", Value: orphanLot.ID.String()},
	}
	UpdateLot(db)(context.Background(), updCtx)
	if updCtx.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 when updating orphan dividend_reinvest lot, got %d: %s", updCtx.Response.StatusCode(), string(updCtx.Response.Body()))
	}

	// DeleteLot must reject with 409 Conflict and must NOT refund available_funds.
	delCtx := newUserCtx("DELETE", "/api/holdings/"+holdingIDStr+"/lots/"+orphanLot.ID.String(), nil)
	delCtx.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: holdingIDStr},
		{Key: "lid", Value: orphanLot.ID.String()},
	}
	DeleteLot(db)(context.Background(), delCtx)
	if delCtx.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 when deleting orphan dividend_reinvest lot, got %d: %s", delCtx.Response.StatusCode(), string(delCtx.Response.Body()))
	}

	var fundCount int64
	db.Model(&models.AvailableFund{}).Where("portfolio_id = ?", testPortfolioID).Count(&fundCount)
	if fundCount != 0 {
		t.Fatalf("expected no available_funds created/refunded, got %d rows", fundCount)
	}
}

func TestCreateHolding_RejectsEmptyManualName(t *testing.T) {
	db := setupHoldingsTestDB(t)
	c := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings", map[string]any{
		"assetId":  "cash",
		"symbol":   "",
		"name":     "   ",
		"currency": "CNY",
		"shares":   "0",
		"cost":     "0",
		"value":    "0",
	})
	CreateHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 for manual holding with empty name, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}
}
