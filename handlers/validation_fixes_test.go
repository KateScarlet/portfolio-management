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

func TestCreateHolding_NormalizesCurrency(t *testing.T) {
	db := setupHoldingsTestDB(t)
	if err := db.Create(&models.AvailableFund{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Currency: "USD", Amount: decimal.NewFromInt(2000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	c1 := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings", map[string]any{
		"assetId":   "stocks",
		"symbol":    "AAPL",
		"market":    "US",
		"name":      "Apple",
		"currency":  " usd ",
		"shares":    "5",
		"price":     "100",
		"costPrice": "100",
		"cost":      "500",
		"value":     "500",
	})
	CreateHolding(db)(context.Background(), c1)
	if c1.Response.StatusCode() != 201 {
		t.Fatalf("expected 201 for create with lowercase currency, got %d: %s", c1.Response.StatusCode(), string(c1.Response.Body()))
	}

	// Merging with lowercase "usd" must succeed without currency mismatch error.
	c2 := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings", map[string]any{
		"assetId":   "stocks",
		"symbol":    "AAPL",
		"market":    "US",
		"name":      "Apple",
		"currency":  "usd",
		"shares":    "5",
		"price":     "100",
		"costPrice": "100",
		"cost":      "500",
		"value":     "500",
	})
	CreateHolding(db)(context.Background(), c2)
	if c2.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for merge with lowercase currency, got %d: %s", c2.Response.StatusCode(), string(c2.Response.Body()))
	}

	var holding models.Holding
	if err := db.Where("portfolio_id = ? AND symbol = ?", testPortfolioID, "AAPL.US").First(&holding).Error; err != nil {
		t.Fatal(err)
	}
	if holding.Currency != "USD" {
		t.Fatalf("expected normalized holding currency USD, got %q", holding.Currency)
	}

	var txs []models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type = ?", testPortfolioID, "buy").Find(&txs).Error; err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected 2 buy fund transactions, got %d", len(txs))
	}
	for _, tx := range txs {
		if tx.Currency != "USD" {
			t.Fatalf("expected normalized fund transaction currency USD, got %q", tx.Currency)
		}
	}
}

func TestUpdateLot_RejectsValuationLot(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Manual Bond", Currency: "CNY",
		Shares: decimal.Zero, Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	valLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "valuation", Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		ValueAdded: decimal.NewFromInt(200), Source: "valuation",
	}
	if err := models.CreateLot(db, &valLot); err != nil {
		t.Fatal(err)
	}

	updCtx := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+valLot.ID.String(), map[string]any{
		"cost": "100",
		"fee":  "5",
	})
	updCtx.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: valLot.ID.String()},
	}
	UpdateLot(db)(context.Background(), updCtx)
	if updCtx.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 when updating valuation lot, got %d: %s", updCtx.Response.StatusCode(), string(updCtx.Response.Body()))
	}

	var fundCount int64
	db.Model(&models.AvailableFund{}).Where("portfolio_id = ?", testPortfolioID).Count(&fundCount)
	if fundCount != 0 {
		t.Fatalf("expected no available_funds changes, got %d rows", fundCount)
	}
}

func TestUpdateHolding_RejectsSymbolModeSwitchAndSameAccountDuplicate(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)

	h1 := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Cash A", Currency: "CNY",
	}
	h2 := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Cash B", Currency: "CNY",
	}
	if err := db.Create(&h1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&h2).Error; err != nil {
		t.Fatal(err)
	}

	// Switching manual holding (symbol="") to symbol-based ("AAPL") must be rejected.
	switchCtx := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h1.ID.String(), map[string]any{
		"symbol": "AAPL",
	})
	switchCtx.Params = append(switchCtx.Params, param.Param{Key: "id", Value: h1.ID.String()})
	UpdateHolding(db)(context.Background(), switchCtx)
	if switchCtx.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 for manual->symbol switch, got %d: %s", switchCtx.Response.StatusCode(), string(switchCtx.Response.Body()))
	}

	// Renaming manual holding to collide with another manual holding in the same portfolio/account must return 409.
	dupCtx := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h1.ID.String(), map[string]any{
		"name": "Cash B",
	})
	dupCtx.Params = append(dupCtx.Params, param.Param{Key: "id", Value: h1.ID.String()})
	UpdateHolding(db)(context.Background(), dupCtx)
	if dupCtx.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 for same-account duplicate rename, got %d: %s", dupCtx.Response.StatusCode(), string(dupCtx.Response.Body()))
	}
}

func TestDividend_CrossPortfolioMoveDeleteRebalancesPrincipal(t *testing.T) {
	db := setupHoldingsTestDB(t)
	portfolioB := models.Portfolio{ID: uuid.New(), UserID: testUserID, Name: "Portfolio B"}
	if err := db.Create(&portfolioB).Error; err != nil {
		t.Fatal(err)
	}

	// Portfolio A starts with 1000 CNY principal and buys a holding for 1000 CNY.
	if err := db.Create(&models.FundTransaction{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
		Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "CNY",
	}).Error; err != nil {
		t.Fatal(err)
	}
	holdingIDStr := createTestHoldingWithCurrency(t, db, "CNY", 10, 100, 1000)
	holdingID := uuid.MustParse(holdingIDStr)

	// Record 200 CNY cash dividend in Portfolio A -> cash A = 200, holding.Cost = 800.
	divCtx := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/dividends", CreateDividendRequest{
		HoldingID:   holdingID,
		GrossAmount: decimal.NewFromInt(200),
		TaxAmount:   decimal.Zero,
		Type:        DividendTypeCash,
		PaymentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	})
	RecordDividend(db)(context.Background(), divCtx)
	if divCtx.Response.StatusCode() != 201 {
		t.Fatalf("record dividend failed: %d %s", divCtx.Response.StatusCode(), string(divCtx.Response.Body()))
	}
	var div models.Dividend
	if err := db.Where("holding_id = ?", holdingID).First(&div).Error; err != nil {
		t.Fatal(err)
	}

	// Move holding from Portfolio A to Portfolio B -> transfers 800 principal to B.
	moveCtx := newUserCtx("PUT", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+holdingIDStr, map[string]any{
		"portfolioId": portfolioB.ID.String(),
	})
	moveCtx.Params = append(moveCtx.Params, param.Param{Key: "id", Value: holdingIDStr})
	UpdateHolding(db)(context.Background(), moveCtx)
	if moveCtx.Response.StatusCode() != 200 {
		t.Fatalf("move holding failed: %d %s", moveCtx.Response.StatusCode(), string(moveCtx.Response.Body()))
	}

	// Delete the dividend in Portfolio B -> deducts 200 cash from A and rebalances 200 principal from A to B.
	delCtx := newUserCtx("DELETE", "/api/portfolios/"+portfolioB.ID.String()+"/dividends/"+div.ID.String(), nil)
	delCtx.Params = param.Params{
		{Key: "pid", Value: portfolioB.ID.String()},
		{Key: "id", Value: div.ID.String()},
	}
	DeleteDividend(db)(context.Background(), delCtx)
	if delCtx.Response.StatusCode() != 204 {
		t.Fatalf("delete dividend failed: %d %s", delCtx.Response.StatusCode(), string(delCtx.Response.Body()))
	}

	principalOf := func(pid uuid.UUID) decimal.Decimal {
		var txs []models.FundTransaction
		if err := db.Where("portfolio_id = ? AND type IN ?", pid, []string{"transfer_in", "transfer_out"}).Find(&txs).Error; err != nil {
			t.Fatal(err)
		}
		sum := decimal.Zero
		for _, tx := range txs {
			if tx.Type == "transfer_in" {
				sum = sum.Add(tx.Amount)
			} else {
				sum = sum.Sub(tx.Amount)
			}
		}
		return sum
	}

	if got := principalOf(testPortfolioID); !got.IsZero() {
		t.Fatalf("expected Portfolio A principal to be 0 after cross-portfolio dividend delete, got %s", got)
	}
	if got := principalOf(portfolioB.ID); !got.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("expected Portfolio B principal to be 1000 after cross-portfolio dividend delete, got %s", got)
	}
}

func TestDeleteLot_RejectsValuationLot(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Manual Bond", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	buyLot := models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}
	if err := models.CreateLot(db, &buyLot); err != nil {
		t.Fatal(err)
	}

	// Full sell at 40 generates valuation -600 and sell 400 -> shares=0, value=0.
	sellCtx := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "10",
		"price":  "40",
	})
	sellCtx.Params = append(sellCtx.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sellCtx)
	if sellCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 on full share sell, got %d: %s", sellCtx.Response.StatusCode(), string(sellCtx.Response.Body()))
	}

	var valLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "valuation").First(&valLot).Error; err != nil {
		t.Fatalf("expected companion valuation lot: %v", err)
	}

	delCtx := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+valLot.ID.String(), nil)
	delCtx.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: valLot.ID.String()},
	}
	DeleteLot(db)(context.Background(), delCtx)
	if delCtx.Response.StatusCode() != 409 {
		t.Fatalf("expected 409 when deleting valuation lot, got %d: %s", delCtx.Response.StatusCode(), string(delCtx.Response.Body()))
	}

	var after models.Holding
	if err := db.First(&after, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !after.Shares.IsZero() || !after.Value.IsZero() {
		t.Fatalf("expected holding to remain 0 shares / 0 value, got shares=%s value=%s", after.Shares, after.Value)
	}
}

func TestManualSellCompanionValuation_SyncsOnUpdateAndDelete(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Manual Equity", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := models.CreateLot(db, &models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Sell 3 shares @120 -> valuation +200, sell 360 -> remaining 7 shares, Value=840.
	sellDate := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	sellCtx := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "3",
		"price":  "120",
		"date":   sellDate.Format(time.RFC3339),
	})
	sellCtx.Params = append(sellCtx.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sellCtx)
	if sellCtx.Response.StatusCode() != 200 {
		t.Fatalf("sell failed: %d %s", sellCtx.Response.StatusCode(), string(sellCtx.Response.Body()))
	}

	var sellLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "sell").First(&sellLot).Error; err != nil {
		t.Fatal(err)
	}
	var valLot models.HoldingLot
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(sellLot.ID)).First(&valLot).Error; err != nil {
		t.Fatalf("expected linked valuation lot: %v", err)
	}
	if !valLot.ValueAdded.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected valuation +200, got %s", valLot.ValueAdded)
	}

	// 2. Edit sell lot to 3 @110 (valueAdded=330) -> companion valuation updates to +100, remaining 7 shares Value=770.
	upd1 := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+sellLot.ID.String(), map[string]any{
		"shares":     "3",
		"valueAdded": "330",
	})
	upd1.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: sellLot.ID.String()},
	}
	UpdateLot(db)(context.Background(), upd1)
	if upd1.Response.StatusCode() != 200 {
		t.Fatalf("update sell lot to 330 failed: %d %s", upd1.Response.StatusCode(), string(upd1.Response.Body()))
	}
	var updated models.Holding
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(7)) || !updated.Value.Equal(decimal.NewFromInt(770)) {
		t.Fatalf("expected 7 shares / 770 value after editing sell to 330, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	if err := db.First(&valLot, "id = ?", valLot.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !valLot.ValueAdded.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected companion valuation updated to +100, got %s", valLot.ValueAdded)
	}

	// 3. Edit sell lot to 3 @100 (valueAdded=300) -> companion valuation becomes 0 and is deleted, remaining 7 shares Value=700.
	upd2 := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+sellLot.ID.String(), map[string]any{
		"shares":     "3",
		"valueAdded": "300",
	})
	upd2.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: sellLot.ID.String()},
	}
	UpdateLot(db)(context.Background(), upd2)
	if upd2.Response.StatusCode() != 200 {
		t.Fatalf("update sell lot to 300 failed: %d %s", upd2.Response.StatusCode(), string(upd2.Response.Body()))
	}
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(7)) || !updated.Value.Equal(decimal.NewFromInt(700)) {
		t.Fatalf("expected 7 shares / 700 value after editing sell to 300, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	var valCount int64
	db.Model(&models.HoldingLot{}).Where("holding_id = ? AND type = ?", h.ID, "valuation").Count(&valCount)
	if valCount != 0 {
		t.Fatalf("expected companion valuation lot deleted when diff=0, found %d", valCount)
	}

	// 4. Sell 2 shares @150 (from 7 shares / 700) -> valuation +350, sell 300 -> delete sell lot -> back to 7 shares / 700 and 0 valuation lots.
	sell2Ctx := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "2",
		"price":  "150",
		"date":   time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
	})
	sell2Ctx.Params = append(sell2Ctx.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sell2Ctx)
	if sell2Ctx.Response.StatusCode() != 200 {
		t.Fatalf("second sell failed: %d %s", sell2Ctx.Response.StatusCode(), string(sell2Ctx.Response.Body()))
	}
	var sellLot2 models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ? AND id != ?", h.ID, "sell", sellLot.ID).First(&sellLot2).Error; err != nil {
		t.Fatal(err)
	}

	delSellCtx := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+sellLot2.ID.String(), nil)
	delSellCtx.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: sellLot2.ID.String()},
	}
	DeleteLot(db)(context.Background(), delSellCtx)
	if delSellCtx.Response.StatusCode() != 200 {
		t.Fatalf("delete sell lot failed: %d %s", delSellCtx.Response.StatusCode(), string(delSellCtx.Response.Body()))
	}
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(7)) || !updated.Value.Equal(decimal.NewFromInt(700)) {
		t.Fatalf("expected 7 shares / 700 value after deleting sell lot, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	db.Model(&models.HoldingLot{}).Where("holding_id = ? AND type = ?", h.ID, "valuation").Count(&valCount)
	if valCount != 0 {
		t.Fatalf("expected companion valuation lot deleted with sell lot, found %d", valCount)
	}
}

func TestManualSellCompanionValuation_RebuildsWhenMissingOrAfterZeroDiff(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Manual Rebuild", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := models.CreateLot(db, &models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}); err != nil {
		t.Fatal(err)
	}

	// D2 sell 3 shares @100 -> 10*100 == 1000, so no companion valuation lot is created initially.
	sellCtx := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "3",
		"price":  "100",
		"date":   time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
	})
	sellCtx.Params = append(sellCtx.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sellCtx)
	if sellCtx.Response.StatusCode() != 200 {
		t.Fatalf("sell failed: %d %s", sellCtx.Response.StatusCode(), string(sellCtx.Response.Body()))
	}

	var sellLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "sell").First(&sellLot).Error; err != nil {
		t.Fatal(err)
	}
	var valCount int64
	db.Model(&models.HoldingLot{}).Where("holding_id = ? AND type = ?", h.ID, "valuation").Count(&valCount)
	if valCount != 0 {
		t.Fatalf("expected 0 valuation lots when selling at book price, got %d", valCount)
	}

	// 1. Edit sell valueAdded to 360 (3 @120) -> must create companion +200, remaining 7 shares Value=840.
	patchSell := func(valueAdded string) {
		t.Helper()
		upd := newUserCtx("PATCH", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+sellLot.ID.String(), map[string]any{
			"shares":     "3",
			"valueAdded": valueAdded,
		})
		upd.Params = param.Params{
			{Key: "pid", Value: testPortfolioID.String()},
			{Key: "hid", Value: h.ID.String()},
			{Key: "lid", Value: sellLot.ID.String()},
		}
		UpdateLot(db)(context.Background(), upd)
		if upd.Response.StatusCode() != 200 {
			t.Fatalf("update sell lot to %s failed: %d %s", valueAdded, upd.Response.StatusCode(), string(upd.Response.Body()))
		}
	}

	patchSell("360")
	var updated models.Holding
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(7)) || !updated.Value.Equal(decimal.NewFromInt(840)) {
		t.Fatalf("expected 7 shares / 840 value after editing to 360, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	var comp models.HoldingLot
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(sellLot.ID)).First(&comp).Error; err != nil {
		t.Fatalf("expected companion valuation lot created: %v", err)
	}
	if !comp.ValueAdded.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected companion valuation +200, got %s", comp.ValueAdded)
	}

	// 2. Edit back to 300 (diff=0 -> deletes companion), then edit again to 330 (3 @110 -> must recreate companion +100).
	patchSell("300")
	db.Model(&models.HoldingLot{}).Where("holding_id = ? AND type = ?", h.ID, "valuation").Count(&valCount)
	if valCount != 0 {
		t.Fatalf("expected companion deleted at 300, found %d", valCount)
	}

	patchSell("330")
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(7)) || !updated.Value.Equal(decimal.NewFromInt(770)) {
		t.Fatalf("expected 7 shares / 770 value after editing 300->330, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	var recreated models.HoldingLot
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(sellLot.ID)).First(&recreated).Error; err != nil {
		t.Fatalf("expected companion valuation lot recreated: %v", err)
	}
	if !recreated.ValueAdded.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected companion valuation +100, got %s", recreated.ValueAdded)
	}
}

func TestManualSellCompanionValuation_RecalculatesLaterSellsOnBackdatedInsertAndDelete(t *testing.T) {
	db := setupHoldingsTestDB(t)
	accID := ensureTestDefaultAccount(t, db)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: accID,
		AssetId: "cash", Symbol: "", Name: "Manual Backdated Chain", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	d5 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	if err := models.CreateLot(db, &models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: d1,
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}); err != nil {
		t.Fatal(err)
	}

	// D5 sell 5 shares @120 -> companion D5 = +200, remaining 5 shares Value=600.
	sellD5 := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "5",
		"price":  "120",
		"date":   d5.Format(time.RFC3339),
	})
	sellD5.Params = append(sellD5.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sellD5)
	if sellD5.Response.StatusCode() != 200 {
		t.Fatalf("D5 sell failed: %d %s", sellD5.Response.StatusCode(), string(sellD5.Response.Body()))
	}
	var d5SellLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "sell").First(&d5SellLot).Error; err != nil {
		t.Fatal(err)
	}

	// Backdated D2 sell 2 shares @110 -> companion D2 = +100, companion D5 recalculated from +200 to +80, remaining 3 shares Value=360 (120/share).
	sellD2 := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "2",
		"price":  "110",
		"date":   d2.Format(time.RFC3339),
	})
	sellD2.Params = append(sellD2.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), sellD2)
	if sellD2.Response.StatusCode() != 200 {
		t.Fatalf("D2 backdated sell failed: %d %s", sellD2.Response.StatusCode(), string(sellD2.Response.Body()))
	}
	var d2SellLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ? AND id != ?", h.ID, "sell", d5SellLot.ID).First(&d2SellLot).Error; err != nil {
		t.Fatal(err)
	}

	var updated models.Holding
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(3)) || !updated.Value.Equal(decimal.NewFromInt(360)) {
		t.Fatalf("expected 3 shares / 360 value (120/share) after backdated D2 sell, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	var compD2, compD5 models.HoldingLot
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(d2SellLot.ID)).First(&compD2).Error; err != nil {
		t.Fatal(err)
	}
	if !compD2.ValueAdded.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected D2 companion +100, got %s", compD2.ValueAdded)
	}
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(d5SellLot.ID)).First(&compD5).Error; err != nil {
		t.Fatal(err)
	}
	if !compD5.ValueAdded.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("expected D5 companion recalculated to +80, got %s", compD5.ValueAdded)
	}

	// Delete backdated D2 sell -> D2 companion removed, D5 companion restored to +200, remaining 5 shares Value=600.
	delD2 := newUserCtx("DELETE", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/lots/"+d2SellLot.ID.String(), nil)
	delD2.Params = param.Params{
		{Key: "pid", Value: testPortfolioID.String()},
		{Key: "hid", Value: h.ID.String()},
		{Key: "lid", Value: d2SellLot.ID.String()},
	}
	DeleteLot(db)(context.Background(), delD2)
	if delD2.Response.StatusCode() != 200 {
		t.Fatalf("delete D2 sell failed: %d %s", delD2.Response.StatusCode(), string(delD2.Response.Body()))
	}
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(5)) || !updated.Value.Equal(decimal.NewFromInt(600)) {
		t.Fatalf("expected 5 shares / 600 value after deleting D2 sell, got shares=%s value=%s", updated.Shares, updated.Value)
	}
	if err := db.Where("holding_id = ? AND external_id = ?", h.ID, sellValuationExternalID(d5SellLot.ID)).First(&compD5).Error; err != nil {
		t.Fatal(err)
	}
	if !compD5.ValueAdded.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected D5 companion restored to +200, got %s", compD5.ValueAdded)
	}
}
