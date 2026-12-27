package handlers

import (
	"context"
	"encoding/json/v2"
	"sync"
	"testing"
	"time"
	"uuid"

	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	testUserID      = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testPortfolioID = uuid.MustParse("00000000-0000-0000-0000-000000000002")
)

func ensureTestDefaultAccount(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	var acc models.Account
	if err := db.Where("user_id = ? AND is_default = ?", testUserID, true).Find(&acc).Error; err != nil {
		t.Fatal(err)
	}
	if acc.ID != uuid.Nil() {
		return acc.ID
	}
	acc = models.Account{
		ID:             uuid.New(),
		UserID:         testUserID,
		Name:           "默认账户",
		ManagementType: models.AccountManagementManual,
		IsDefault:      true,
	}
	if err := db.Create(&acc).Error; err != nil {
		t.Fatal(err)
	}
	return acc.ID
}

func createTestHolding(t *testing.T, db *gorm.DB, shares, price, cost float64) string {
	t.Helper()
	dShares := decimal.NewFromFloat(shares)
	dPrice := decimal.NewFromFloat(price)
	dCost := decimal.NewFromFloat(cost)
	id := uuid.New()
	h := models.Holding{
		ID:          id,
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		AssetId:     "stocks",
		Symbol:      "TEST",
		Name:        "Test Stock",
		Shares:      dShares,
		Price:       dPrice,
		Value:       dShares.Mul(dPrice),
		Cost:        dCost,
	}
	h.AccountID = ensureTestDefaultAccount(t, db)
	if shares > 0 {
		h.CostPrice = dCost.Div(dShares)
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}

	lot := models.HoldingLot{
		ID:        uuid.New(),
		HoldingID: id,
		Date:      time.UnixMilli(1000000),
		Shares:    dShares,
		Cost:      dCost,
		Fee:       decimal.Zero,
	}
	if shares > 0 {
		lot.CostPrice = dCost.Div(dShares)
		lot.ValueAdded = dShares.Mul(dPrice)
	} else {
		lot.ValueAdded = dPrice
	}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func newCtx(id string, body any) *app.RequestContext {
	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: testPortfolioID.String()}, {Key: "id", Value: id}}
	c.Request.SetRequestURI("/api/portfolios/" + testPortfolioID.String() + "/holdings/" + id + "/sell")
	c.Request.Header.SetMethod("POST")
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	b, _ := json.Marshal(body)
	c.Request.SetBodyRaw(b)
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   testUserID,
		Username: "testuser",
		Role:     "user",
	})
	return c
}

func TestSell_FeeValidation(t *testing.T) {
	db := setupTestDB(t)
	shareID := createTestHolding(t, db, 10, 100, 900)
	if err := db.Model(&models.Holding{}).Where("id = ?", shareID).Updates(map[string]any{
		"symbol": "TEST_SHARE", "name": "Test Share",
	}).Error; err != nil {
		t.Fatal(err)
	}
	valueID := createTestHolding(t, db, 0, 0, 400)
	if err := db.Model(&models.Holding{}).Where("id = ?", valueID).Updates(map[string]any{
		"value": decimal.NewFromInt(500), "shares": decimal.Zero, "price": decimal.Zero,
	}).Error; err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		id      string
		req     SellRequest
		want    int
		wantErr string
	}{
		{
			name:    "fee exceeds proceeds share-based",
			id:      shareID,
			req:     SellRequest{Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Fee: decimal.NewFromInt(600)},
			want:    400,
			wantErr: "手续费不能超过卖出收入",
		},
		{
			name: "fee exceeds proceeds value-based",
			id:   valueID,
			req:  SellRequest{Value: decimal.NewFromInt(300), Fee: decimal.NewFromInt(300)},
			want: 400,
		},
		{
			name: "fee equals proceeds fails",
			id:   shareID,
			req:  SellRequest{Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Fee: decimal.NewFromInt(500)},
			want: 400,
		},
		{
			name: "fee just under proceeds passes",
			id:   shareID,
			req:  SellRequest{Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Fee: decimal.NewFromInt(499)},
			want: 200,
		},
		{
			name: "zero fee passes",
			id:   shareID,
			req:  SellRequest{Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(100), Fee: decimal.Zero},
			want: 200,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newCtx(tc.id, tc.req)
			SellHolding(db)(context.Background(), c)
			if c.Response.StatusCode() != tc.want {
				t.Errorf("expected %d, got %d: %s", tc.want, c.Response.StatusCode(), string(c.Response.Body()))
			}
			if tc.wantErr != "" {
				var resp map[string]string
				if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
					t.Fatal(err)
				}
				if resp["error"] != tc.wantErr {
					t.Errorf("unexpected error: %q", resp["error"])
				}
			}
		})
	}
}

func TestSell_ProceedsCurrencyRouting(t *testing.T) {
	cases := []struct {
		name         string
		currency     string
		initialFund  int64
		price        int64
		fee          int64
		wantAmount   int64
		forbidCNYRow bool
	}{
		{name: "credits existing USD fund without creating CNY", currency: "USD", initialFund: 1000, price: 100, fee: 0, wantAmount: 1500, forbidCNYRow: true},
		{name: "credits CNY fund with fee deducted", currency: "CNY", initialFund: 0, price: 100, fee: 10, wantAmount: 490},
		{name: "creates new HKD fund on sell", currency: "HKD", initialFund: 0, price: 200, fee: 0, wantAmount: 1000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			id := createTestHoldingWithCurrency(t, db, tc.currency, 10, float64(tc.price), float64(tc.price*9))
			if tc.initialFund > 0 {
				db.Create(&models.AvailableFund{
					ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID,
					Currency: tc.currency, Amount: decimal.NewFromInt(tc.initialFund),
				})
			}

			c := newCtx(id, SellRequest{Shares: decimal.NewFromInt(5), Price: decimal.NewFromInt(tc.price), Fee: decimal.NewFromInt(tc.fee)})
			SellHolding(db)(context.Background(), c)
			if c.Response.StatusCode() != 200 {
				t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
			}

			var af models.AvailableFund
			if err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, tc.currency).First(&af).Error; err != nil {
				t.Fatal(err)
			}
			if !af.Amount.Equal(decimal.NewFromInt(tc.wantAmount)) {
				t.Errorf("expected %s funds %d, got %s", tc.currency, tc.wantAmount, af.Amount)
			}
			if tc.forbidCNYRow {
				var cnCount int64
				db.Model(&models.AvailableFund{}).Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "CNY").Count(&cnCount)
				if cnCount != 0 {
					t.Errorf("expected no CNY fund created, but found %d", cnCount)
				}
			}
		})
	}
}

func TestSell_ConcurrentRequestsCannotOversell(t *testing.T) {
	db := setupTestDB(t)
	id := createTestHoldingWithCurrency(t, db, "USD", 10, 100, 900)

	start := make(chan struct{})
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			c := newCtx(id, SellRequest{
				Shares: decimal.NewFromInt(8),
				Price:  decimal.NewFromInt(100),
			})
			SellHolding(db)(context.Background(), c)
			statuses <- c.Response.StatusCode()
		})
	}
	close(start)
	wg.Wait()
	close(statuses)

	successes := 0
	rejections := 0
	for status := range statuses {
		switch status {
		case 200:
			successes++
		case 400:
			rejections++
		default:
			t.Fatalf("unexpected response status: %d", status)
		}
	}
	if successes != 1 || rejections != 1 {
		t.Fatalf("expected one successful sale and one rejection, got successes=%d rejections=%d", successes, rejections)
	}

	var holding models.Holding
	if err := db.First(&holding, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if !holding.Shares.Equal(decimal.NewFromInt(2)) {
		t.Errorf("expected 2 remaining shares, got %s", holding.Shares)
	}

	var lots []models.HoldingLot
	if err := db.Where("holding_id = ?", id).Find(&lots).Error; err != nil {
		t.Fatal(err)
	}
	if len(lots) != 2 {
		t.Errorf("expected one buy lot and one sell lot, got %d lots", len(lots))
	}

	var fund models.AvailableFund
	if err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(800)) {
		t.Errorf("expected sale proceeds of 800, got %s", fund.Amount)
	}
}

func createTestHoldingWithCurrency(t *testing.T, db *gorm.DB, currency string, shares, price, cost float64) string {
	t.Helper()
	dShares := decimal.NewFromFloat(shares)
	dPrice := decimal.NewFromFloat(price)
	dCost := decimal.NewFromFloat(cost)
	id := uuid.New()
	h := models.Holding{
		ID:          id,
		UserID:      testUserID,
		PortfolioID: testPortfolioID,
		AccountID:   ensureTestDefaultAccount(t, db),
		AssetId:     "stocks",
		Symbol:      "TEST",
		Name:        "Test Stock",
		Currency:    currency,
		Shares:      dShares,
		Price:       dPrice,
		Value:       dShares.Mul(dPrice),
		Cost:        dCost,
		CostPrice:   dCost.Div(dShares),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}

	lot := models.HoldingLot{
		ID:         uuid.New(),
		HoldingID:  id,
		Date:       time.UnixMilli(1000000),
		Shares:     dShares,
		CostPrice:  dCost.Div(dShares),
		Cost:       dCost,
		ValueAdded: dShares.Mul(dPrice),
		Fee:        decimal.Zero,
	}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func TestSellHolding_ManualHoldingByShares(t *testing.T) {
	db := setupTestDB(t)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: ensureTestDefaultAccount(t, db),
		AssetId: "cash", Symbol: "", Name: "Manual", Currency: "CNY",
		Shares: decimal.NewFromInt(10), Value: decimal.NewFromInt(1000), Cost: decimal.NewFromInt(1000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Selling 2 shares at 100 succeeds
	c := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "2",
		"price":  "100",
		"fee":    "5",
	})
	c.Params = append(c.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for share-based sell on manual holding, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var updated models.Holding
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(8)) {
		t.Errorf("expected 8 remaining shares, got %s", updated.Shares)
	}
	if !updated.Value.Equal(decimal.NewFromInt(800)) {
		t.Errorf("expected 800 remaining value, got %s", updated.Value)
	}

	// Partial sell at a higher price (120) revalues remaining shares to 5 * 120 = 600
	cPartialHigher := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "3",
		"price":  "120",
	})
	cPartialHigher.Params = append(cPartialHigher.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), cPartialHigher)
	if cPartialHigher.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 when partial share sell uses higher price, got %d: %s", cPartialHigher.Response.StatusCode(), cPartialHigher.Response.Body())
	}
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(5)) {
		t.Errorf("expected 5 remaining shares, got %s", updated.Shares)
	}
	if !updated.Value.Equal(decimal.NewFromInt(600)) {
		t.Errorf("expected 600 remaining value (5 * 120), got %s", updated.Value)
	}

	// Full liquidation of remaining 5 shares at a lower price (80) clears both shares and value to 0
	cClear := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "5",
		"price":  "80",
	})
	cClear.Params = append(cClear.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), cClear)
	if cClear.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 when fully liquidating manual holding by shares at lower price, got %d: %s", cClear.Response.StatusCode(), cClear.Response.Body())
	}
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.IsZero() {
		t.Errorf("expected 0 remaining shares after full sell, got %s", updated.Shares)
	}
	if !updated.Value.IsZero() {
		t.Errorf("expected 0 remaining value after full sell, got %s", updated.Value)
	}
}

func TestSellHolding_SymbolHoldingByAmount(t *testing.T) {
	db := setupTestDB(t)
	id := createTestHoldingWithCurrency(t, db, "USD", 10, 100, 900)

	// Missing price -> 400
	cNoPrice := newCtx(id, SellRequest{Value: decimal.NewFromInt(250)})
	SellHolding(db)(context.Background(), cNoPrice)
	if cNoPrice.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when price missing for symbol amount sell, got %d: %s", cNoPrice.Response.StatusCode(), cNoPrice.Response.Body())
	}

	// Exceeding max proceeds -> 400
	cOver := newCtx(id, SellRequest{Value: decimal.NewFromInt(1001), Price: decimal.NewFromInt(100)})
	SellHolding(db)(context.Background(), cOver)
	if cOver.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when amount exceeds holding proceeds, got %d: %s", cOver.Response.StatusCode(), cOver.Response.Body())
	}

	// Valid partial amount sell: 250 USD at 100 USD/share = 2.5 shares, fee 5 USD -> proceeds 245 USD
	c := newCtx(id, SellRequest{Value: decimal.NewFromInt(250), Price: decimal.NewFromInt(100), Fee: decimal.NewFromInt(5)})
	SellHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for symbol amount sell, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var holding models.Holding
	if err := db.First(&holding, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if !holding.Shares.Equal(decimal.RequireFromString("7.5")) {
		t.Errorf("expected 7.5 remaining shares, got %s", holding.Shares)
	}

	var fund models.AvailableFund
	if err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", testUserID, testPortfolioID, "USD").First(&fund).Error; err != nil {
		t.Fatal(err)
	}
	if !fund.Amount.Equal(decimal.NewFromInt(245)) {
		t.Errorf("expected 245 available USD, got %s", fund.Amount)
	}

	// Sell remaining full amount cleanly (7.5 * 100 = 750)
	cFull := newCtx(id, SellRequest{Value: decimal.NewFromInt(750), Price: decimal.NewFromInt(100)})
	SellHolding(db)(context.Background(), cFull)
	if cFull.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for full symbol amount sell, got %d: %s", cFull.Response.StatusCode(), cFull.Response.Body())
	}
	if err := db.First(&holding, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if !holding.Shares.IsZero() {
		t.Errorf("expected 0 remaining shares after full sell, got %s", holding.Shares)
	}
}

func TestSellHolding_ManualBackdatedShareSellWithSubsequentBuy(t *testing.T) {
	db := setupTestDB(t)
	h := models.Holding{
		ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: ensureTestDefaultAccount(t, db),
		AssetId: "cash", Symbol: "", Name: "Manual Backdated", Currency: "CNY",
		Shares: decimal.NewFromInt(20), Value: decimal.NewFromInt(2000), Cost: decimal.NewFromInt(2000),
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

	// D1 buy 10 shares / 1000, D3 buy 10 shares / 1000.
	if err := models.CreateLot(db, &models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: d1,
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}); err != nil {
		t.Fatal(err)
	}
	if err := models.CreateLot(db, &models.HoldingLot{
		ID: uuid.New(), HoldingID: h.ID, Type: "buy", Date: d3,
		Shares: decimal.NewFromInt(10), Cost: decimal.NewFromInt(1000), ValueAdded: decimal.NewFromInt(1000),
	}); err != nil {
		t.Fatal(err)
	}

	// Backdated D2 sell 5 shares @50 should only revalue D1's 10 shares (-500), not D3's 10 shares.
	c := newUserCtx("POST", "/api/portfolios/"+testPortfolioID.String()+"/holdings/"+h.ID.String()+"/sell", map[string]any{
		"shares": "5",
		"price":  "50",
		"date":   d2.Format(time.RFC3339),
	})
	c.Params = append(c.Params, param.Param{Key: "id", Value: h.ID.String()})
	SellHolding(db)(context.Background(), c)
	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200 for backdated manual share sell, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var updated models.Holding
	if err := db.First(&updated, "id = ?", h.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !updated.Shares.Equal(decimal.NewFromInt(15)) {
		t.Errorf("expected 15 remaining shares, got %s", updated.Shares)
	}
	if !updated.Value.Equal(decimal.NewFromInt(1250)) {
		t.Errorf("expected 1250 remaining value (5*50 + 1000), got %s", updated.Value)
	}
	if !updated.Cost.Equal(decimal.NewFromInt(1750)) {
		t.Errorf("expected 1750 net investment cost (2000 - 250), got %s", updated.Cost)
	}

	var sellLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "sell").First(&sellLot).Error; err != nil {
		t.Fatal(err)
	}
	if !sellLot.Cost.Equal(decimal.NewFromInt(500)) {
		t.Errorf("expected 500 sell lot cost basis, got %s", sellLot.Cost)
	}
	var valLot models.HoldingLot
	if err := db.Where("holding_id = ? AND type = ?", h.ID, "valuation").First(&valLot).Error; err != nil {
		t.Fatal(err)
	}
	if valLot.ExternalID != sellValuationExternalID(sellLot.ID) {
		t.Errorf("expected valuation ExternalID=%q, got %q", sellValuationExternalID(sellLot.ID), valLot.ExternalID)
	}
	if !valLot.ValueAdded.Equal(decimal.NewFromInt(-500)) {
		t.Errorf("expected valuation ValueAdded=-500, got %s", valLot.ValueAdded)
	}
}
