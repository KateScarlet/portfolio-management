package handlers

import (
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
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func newFundCtx(userID, portfolioID uuid.UUID, method, uri string, body any) *app.RequestContext {
	c := app.NewContext(1)
	c.Params = param.Params{{Key: "pid", Value: portfolioID.String()}}
	c.Request.SetRequestURI(uri)
	c.Request.Header.SetMethod(method)
	if body != nil {
		c.Request.Header.SetContentTypeBytes([]byte("application/json"))
		b, _ := json.Marshal(body)
		c.Request.SetBodyRaw(b)
	}
	if userID != uuid.Nil() {
		c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
			UserID:   userID,
			Username: "testuser",
			Role:     "user",
		})
	}
	return c
}

func getAvailableFundAmount(t *testing.T, db *gorm.DB, userID, portfolioID uuid.UUID, currency string) decimal.Decimal {
	t.Helper()
	var fund models.AvailableFund
	err := db.Where("user_id = ? AND portfolio_id = ? AND currency = ?", userID, portfolioID, currency).First(&fund).Error
	if err != nil {
		t.Fatalf("failed to load available fund %s: %v", currency, err)
	}
	return fund.Amount
}

func TestTransferIn_SuccessAndAccumulate(t *testing.T) {
	db := setupTestDB(t)

	c1 := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-in", map[string]any{
		"currency": "CNY",
		"amount":   "1000.50",
		"note":     "首笔转入",
	})
	TransferIn(db)(context.Background(), c1)
	if c1.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", c1.Response.StatusCode(), c1.Response.Body())
	}

	c2 := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-in", map[string]any{
		"currency": "CNY",
		"amount":   "500.25",
		"note":     "追加转入",
	})
	TransferIn(db)(context.Background(), c2)
	if c2.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", c2.Response.StatusCode(), c2.Response.Body())
	}

	got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "CNY")
	if !got.Equal(decimal.RequireFromString("1500.75")) {
		t.Fatalf("expected balance 1500.75, got %s", got)
	}

	var txs []models.FundTransaction
	if err := db.Where("portfolio_id = ?", testPortfolioID).Find(&txs).Error; err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected 2 fund transactions, got %d", len(txs))
	}
	for _, tx := range txs {
		if tx.Type != "transfer_in" || tx.Currency != "CNY" {
			t.Fatalf("unexpected transaction record: %+v", tx)
		}
	}
}

func TestTransferIn_ValidationAndAuth(t *testing.T) {
	db := setupTestDB(t)

	cases := []struct {
		name   string
		userID uuid.UUID
		body   any
		status int
	}{
		{
			name:   "unauthenticated",
			userID: uuid.Nil(),
			body:   map[string]any{"currency": "CNY", "amount": "100"},
			status: consts.StatusUnauthorized,
		},
		{
			name:   "empty currency",
			userID: testUserID,
			body:   map[string]any{"currency": "", "amount": "100"},
			status: consts.StatusBadRequest,
		},
		{
			name:   "zero amount",
			userID: testUserID,
			body:   map[string]any{"currency": "CNY", "amount": "0"},
			status: consts.StatusBadRequest,
		},
		{
			name:   "negative amount",
			userID: testUserID,
			body:   map[string]any{"currency": "CNY", "amount": "-50"},
			status: consts.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newFundCtx(tc.userID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-in", tc.body)
			TransferIn(db)(context.Background(), c)
			if c.Response.StatusCode() != tc.status {
				t.Fatalf("expected %d, got %d: %s", tc.status, c.Response.StatusCode(), c.Response.Body())
			}
		})
	}
}

func TestTransferOut_SuccessAndInsufficientFunds(t *testing.T) {
	db := setupTestDB(t)

	// Zero balance should fail with 400 and not record a transaction.
	cZero := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-out", map[string]any{
		"currency": "USD",
		"amount":   "10",
	})
	TransferOut(db)(context.Background(), cZero)
	if cZero.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 on zero balance, got %d: %s", cZero.Response.StatusCode(), cZero.Response.Body())
	}
	if !strings.Contains(string(cZero.Response.Body()), "余额为 0") {
		t.Fatalf("expected zero-balance message, got %s", cZero.Response.Body())
	}

	// Seed 100 USD via transfer_in.
	cIn := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-in", map[string]any{
		"currency": "USD",
		"amount":   "100",
	})
	TransferIn(db)(context.Background(), cIn)
	if cIn.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("seed transfer_in failed: %d", cIn.Response.StatusCode())
	}

	// Overdraw should fail and keep balance intact.
	cOver := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-out", map[string]any{
		"currency": "USD",
		"amount":   "120",
	})
	TransferOut(db)(context.Background(), cOver)
	if cOver.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 on overdraw, got %d: %s", cOver.Response.StatusCode(), cOver.Response.Body())
	}
	if !strings.Contains(string(cOver.Response.Body()), "可用资金不足") {
		t.Fatalf("expected insufficient-funds message, got %s", cOver.Response.Body())
	}

	// Valid transfer_out deducts balance and writes transaction.
	cOK := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-out", map[string]any{
		"currency": "USD",
		"amount":   "40.5",
		"note":     "提现",
	})
	TransferOut(db)(context.Background(), cOK)
	if cOK.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", cOK.Response.StatusCode(), cOK.Response.Body())
	}

	got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "USD")
	if !got.Equal(decimal.RequireFromString("59.5")) {
		t.Fatalf("expected remaining 59.5, got %s", got)
	}

	var outCount int64
	if err := db.Model(&models.FundTransaction{}).Where("portfolio_id = ? AND type = ?", testPortfolioID, "transfer_out").Count(&outCount).Error; err != nil {
		t.Fatal(err)
	}
	if outCount != 1 {
		t.Fatalf("expected 1 transfer_out transaction, got %d", outCount)
	}
}

func TestTransferBetween_SuccessAndEdgeCases(t *testing.T) {
	db := setupTestDB(t)

	targetPID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID:     targetPID,
		UserID: testUserID,
		Name:   "目标组合",
	}).Error; err != nil {
		t.Fatal(err)
	}

	otherUserPID := uuid.New()
	if err := db.Create(&models.Portfolio{
		ID:     otherUserPID,
		UserID: uuid.New(),
		Name:   "他人组合",
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Seed 500 CNY in source portfolio.
	if err := addAvailableFund(db, testUserID, testPortfolioID, "CNY", decimal.NewFromInt(500)); err != nil {
		t.Fatal(err)
	}

	// Missing target rejected.
	cMissing := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "100",
		"targetPortfolioId": "",
	})
	TransferBetween(db)(context.Background(), cMissing)
	if cMissing.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for missing target portfolio, got %d", cMissing.Response.StatusCode())
	}

	// Same portfolio rejected.
	cSame := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "100",
		"targetPortfolioId": testPortfolioID.String(),
	})
	TransferBetween(db)(context.Background(), cSame)
	if cSame.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for same portfolio, got %d", cSame.Response.StatusCode())
	}

	// Invalid UUID rejected.
	cBadID := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "100",
		"targetPortfolioId": "not-a-uuid",
	})
	TransferBetween(db)(context.Background(), cBadID)
	if cBadID.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for invalid target uuid, got %d", cBadID.Response.StatusCode())
	}

	// Foreign portfolio forbidden.
	cForbidden := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "100",
		"targetPortfolioId": otherUserPID.String(),
	})
	TransferBetween(db)(context.Background(), cForbidden)
	if cForbidden.Response.StatusCode() != consts.StatusForbidden {
		t.Fatalf("expected 403 for unowned target portfolio, got %d", cForbidden.Response.StatusCode())
	}

	// Insufficient balance rejected without touching target or writing transactions.
	cInsufficient := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "999",
		"targetPortfolioId": targetPID.String(),
	})
	TransferBetween(db)(context.Background(), cInsufficient)
	if cInsufficient.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for insufficient balance, got %d", cInsufficient.Response.StatusCode())
	}
	var targetFunds, transactionCount int64
	db.Model(&models.AvailableFund{}).Where("portfolio_id = ?", targetPID).Count(&targetFunds)
	db.Model(&models.FundTransaction{}).Where("portfolio_id IN ?", []uuid.UUID{testPortfolioID, targetPID}).Count(&transactionCount)
	if targetFunds != 0 || transactionCount != 0 {
		t.Fatalf("expected complete rollback, target funds=%d transactions=%d", targetFunds, transactionCount)
	}

	// Valid transfer between portfolios.
	cOK := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/transfer-between", map[string]any{
		"currency":          "CNY",
		"amount":            "200",
		"targetPortfolioId": targetPID.String(),
		"note":              "调仓划转",
	})
	TransferBetween(db)(context.Background(), cOK)
	if cOK.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", cOK.Response.StatusCode(), cOK.Response.Body())
	}

	srcBal := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "CNY")
	dstBal := getAvailableFundAmount(t, db, testUserID, targetPID, "CNY")
	if !srcBal.Equal(decimal.NewFromInt(300)) || !dstBal.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("unexpected balances after transfer: src=%s dst=%s", srcBal, dstBal)
	}

	var srcTx models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type = ?", testPortfolioID, "transfer_out").First(&srcTx).Error; err != nil {
		t.Fatal(err)
	}
	if srcTx.TargetPortfolioID == nil || *srcTx.TargetPortfolioID != targetPID || srcTx.Note != "调仓划转" {
		t.Fatalf("unexpected source transfer_out tx: %+v", srcTx)
	}

	var dstTx models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type = ?", targetPID, "transfer_in").First(&dstTx).Error; err != nil {
		t.Fatal(err)
	}
	if dstTx.TargetPortfolioID == nil || *dstTx.TargetPortfolioID != testPortfolioID {
		t.Fatalf("unexpected target transfer_in tx: %+v", dstTx)
	}
}

func TestConvertCurrency_SuccessAndValidation(t *testing.T) {
	db := setupTestDB(t)
	if err := addAvailableFund(db, testUserID, testPortfolioID, "USD", decimal.NewFromInt(100)); err != nil {
		t.Fatal(err)
	}

	// Same currency rejected.
	cSame := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/convert", map[string]any{
		"fromCurrency": "USD",
		"toCurrency":   "USD",
		"fromAmount":   "10",
		"toAmount":     "10",
		"exchangeRate": "1",
	})
	ConvertCurrency(db)(context.Background(), cSame)
	if cSame.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for same currency, got %d", cSame.Response.StatusCode())
	}

	// Rate mismatch exceeding 0.01 tolerance rejected.
	cMismatch := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/convert", map[string]any{
		"fromCurrency": "USD",
		"toCurrency":   "CNY",
		"fromAmount":   "10",
		"toAmount":     "75.00",
		"exchangeRate": "7.20",
	})
	ConvertCurrency(db)(context.Background(), cMismatch)
	if cMismatch.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for mismatched rate, got %d: %s", cMismatch.Response.StatusCode(), cMismatch.Response.Body())
	}

	// Within 0.01 rounding tolerance succeeds.
	cOK := newFundCtx(testUserID, testPortfolioID, "POST", "/api/portfolios/"+testPortfolioID.String()+"/funds/convert", map[string]any{
		"fromCurrency": "USD",
		"toCurrency":   "CNY",
		"fromAmount":   "50",
		"toAmount":     "360.01",
		"exchangeRate": "7.20",
	})
	ConvertCurrency(db)(context.Background(), cOK)
	if cOK.Response.StatusCode() != consts.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", cOK.Response.StatusCode(), cOK.Response.Body())
	}

	usdBal := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "USD")
	cnyBal := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "CNY")
	if !usdBal.Equal(decimal.NewFromInt(50)) || !cnyBal.Equal(decimal.RequireFromString("360.01")) {
		t.Fatalf("unexpected balances after convert: usd=%s cny=%s", usdBal, cnyBal)
	}

	var tx models.FundTransaction
	if err := db.Where("portfolio_id = ? AND type = ?", testPortfolioID, "convert").First(&tx).Error; err != nil {
		t.Fatal(err)
	}
	if tx.Currency != "USD" || tx.TargetCurrency != "CNY" || !tx.TargetAmount.Equal(decimal.RequireFromString("360.01")) {
		t.Fatalf("unexpected convert tx: %+v", tx)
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

	expectedRemainder := decimal.RequireFromString("0.00000001")
	if got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "USD"); !got.Equal(expectedRemainder) {
		t.Fatalf("expected tiny USD remainder %s, got %s", expectedRemainder, got)
	}
	if got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "CNY"); !got.Equal(toAmount) {
		t.Fatalf("expected CNY amount %s, got %s", toAmount, got)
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

	if got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "USD"); !got.Equal(decimal.NewFromInt(workers)) {
		t.Fatalf("expected all %d credits to be retained, got %s", workers, got)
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

	if got := getAvailableFundAmount(t, db, testUserID, testPortfolioID, "USD"); !got.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected 10 USD remaining, got %s", got)
	}
}

func TestListFundTransactions_FilterAndPagination(t *testing.T) {
	db := setupTestDB(t)
	base := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

	seed := []models.FundTransaction{
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(100), Currency: "CNY", Note: "tx1", CreatedAt: base},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_out", Amount: decimal.NewFromInt(30), Currency: "CNY", Note: "tx2", CreatedAt: base.Add(time.Minute)},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(200), Currency: "USD", Note: "tx3", CreatedAt: base.Add(2 * time.Minute)},
	}
	for i := range seed {
		if err := db.Create(&seed[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Paginated list ordered by created_at DESC.
	cPage := newFundCtx(testUserID, testPortfolioID, "GET", "/api/portfolios/"+testPortfolioID.String()+"/funds/transactions?limit=2&offset=1", nil)
	ListFundTransactions(db)(context.Background(), cPage)
	if cPage.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d", cPage.Response.StatusCode())
	}
	if got := string(cPage.Response.Header.Peek("X-Total-Count")); got != "3" {
		t.Fatalf("expected X-Total-Count=3, got %q", got)
	}
	var pageItems []models.FundTransaction
	if err := json.Unmarshal(cPage.Response.Body(), &pageItems); err != nil {
		t.Fatal(err)
	}
	if len(pageItems) != 2 || pageItems[0].Note != "tx2" || pageItems[1].Note != "tx1" {
		t.Fatalf("unexpected paginated transactions: %+v", pageItems)
	}

	// Clamped maxPageLimit still returns remaining items with accurate X-Total-Count.
	cClamped := newFundCtx(testUserID, testPortfolioID, "GET", fmt.Sprintf("/api/portfolios/%s/funds/transactions?limit=%d&offset=1", testPortfolioID, maxPageLimit+50), nil)
	ListFundTransactions(db)(context.Background(), cClamped)
	if cClamped.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200 for clamped limit, got %d", cClamped.Response.StatusCode())
	}
	if got := string(cClamped.Response.Header.Peek("X-Total-Count")); got != "3" {
		t.Fatalf("expected X-Total-Count=3 for clamped limit, got %q", got)
	}
	var clampedItems []models.FundTransaction
	if err := json.Unmarshal(cClamped.Response.Body(), &clampedItems); err != nil {
		t.Fatal(err)
	}
	if len(clampedItems) != 2 {
		t.Fatalf("expected 2 remaining transactions after offset=1, got %d", len(clampedItems))
	}

	// Filter by type.
	cFilter := newFundCtx(testUserID, testPortfolioID, "GET", "/api/portfolios/"+testPortfolioID.String()+"/funds/transactions?type=transfer_in", nil)
	ListFundTransactions(db)(context.Background(), cFilter)
	if cFilter.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d", cFilter.Response.StatusCode())
	}
	if got := string(cFilter.Response.Header.Peek("X-Total-Count")); got != "2" {
		t.Fatalf("expected X-Total-Count=2 for filtered type, got %q", got)
	}

	// Invalid pagination parameters return 400.
	cBadLimit := newFundCtx(testUserID, testPortfolioID, "GET", "/api/portfolios/"+testPortfolioID.String()+"/funds/transactions?limit=0", nil)
	ListFundTransactions(db)(context.Background(), cBadLimit)
	if cBadLimit.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for invalid limit, got %d", cBadLimit.Response.StatusCode())
	}
	cBadOffset := newFundCtx(testUserID, testPortfolioID, "GET", "/api/portfolios/"+testPortfolioID.String()+"/funds/transactions?offset=-1", nil)
	ListFundTransactions(db)(context.Background(), cBadOffset)
	if cBadOffset.Response.StatusCode() != consts.StatusBadRequest {
		t.Fatalf("expected 400 for negative offset, got %d", cBadOffset.Response.StatusCode())
	}
}

func TestFundPrincipal_IncludesAPIHoldingsAndExcludesManualHoldings(t *testing.T) {
	db := setupTestDB(t)

	manualAccID := ensureTestDefaultAccount(t, db)
	apiAccID := uuid.New()
	if err := db.Create(&models.Account{
		ID:             apiAccID,
		UserID:         testUserID,
		Name:           "API 账户",
		ManagementType: models.AccountManagementAPI,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Net CNY transfer: 1000 - 250 = 750 ("buy" and "convert" must be ignored).
	// Net HKD transfer: 100 - 100 = 0 (omitted from GetFundPrincipal).
	txs := []models.FundTransaction{
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(1000), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_out", Amount: decimal.NewFromInt(250), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "buy", Amount: decimal.NewFromInt(500), Currency: "CNY"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_in", Amount: decimal.NewFromInt(100), Currency: "HKD"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "transfer_out", Amount: decimal.NewFromInt(100), Currency: "HKD"},
		{ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, Type: "convert", Amount: decimal.NewFromInt(999), Currency: "CNY"},
	}
	for i := range txs {
		if err := db.Create(&txs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	// API holding costs (100 USD + 300 CNY) count toward principal; manual holding cost (500 USD) does not.
	holdings := []models.Holding{
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAccID,
			AssetId: "stocks", Symbol: "AAPL.US", Name: "Apple", Currency: "USD",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(120), Value: decimal.NewFromInt(120), Cost: decimal.NewFromInt(100),
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: apiAccID,
			AssetId: "stocks", Symbol: "001811.CNOF", Name: "基金", Currency: "CNY",
			Shares: decimal.NewFromInt(150), Price: decimal.NewFromInt(2), Value: decimal.NewFromInt(300), Cost: decimal.NewFromInt(300),
		},
		{
			ID: uuid.New(), UserID: testUserID, PortfolioID: testPortfolioID, AccountID: manualAccID,
			AssetId: "stocks", Symbol: "MSFT.US", Name: "Microsoft", Currency: "USD",
			Shares: decimal.NewFromInt(1), Price: decimal.NewFromInt(550), Value: decimal.NewFromInt(550), Cost: decimal.NewFromInt(500),
		},
	}
	for i := range holdings {
		if err := db.Create(&holdings[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	c := newFundCtx(testUserID, testPortfolioID, "GET", "/api/portfolios/"+testPortfolioID.String()+"/funds/principal", nil)
	GetFundPrincipal(db)(context.Background(), c)
	if c.Response.StatusCode() != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
	}

	var rows []struct {
		Currency string          `json:"currency"`
		Amount   decimal.Decimal `json:"amount"`
	}
	if err := json.Unmarshal(c.Response.Body(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 non-zero currencies (CNY, USD), got %+v", rows)
	}
	if rows[0].Currency != "CNY" || !rows[0].Amount.Equal(decimal.NewFromInt(1050)) {
		t.Fatalf("expected CNY=1050 (750 transfer + 300 API cost), got %+v", rows[0])
	}
	if rows[1].Currency != "USD" || !rows[1].Amount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected USD=100, got %+v", rows[1])
	}

	// Verify CalcPrincipal and CalcPrincipalByUser with mocked FX rate (1 USD = 7 CNY).
	fx := &countingFXSource{rate: decimal.NewFromInt(7)}
	router := marketsource.NewRouter(db, map[string]marketsource.MarketSource{"sina": fx})
	t.Cleanup(router.Close)

	totalPortfolio, err := CalcPrincipal(db, testUserID, testPortfolioID, "CNY", router)
	if err != nil {
		t.Fatalf("CalcPrincipal failed: %v", err)
	}
	// 1050 CNY + 100 USD * 7 = 1750 CNY
	if !totalPortfolio.Equal(decimal.NewFromInt(1750)) {
		t.Fatalf("expected portfolio principal 1750, got %s", totalPortfolio)
	}

	totalUser, err := CalcPrincipalByUser(db, testUserID, "CNY", router)
	if err != nil {
		t.Fatalf("CalcPrincipalByUser failed: %v", err)
	}
	if !totalUser.Equal(decimal.NewFromInt(1750)) {
		t.Fatalf("expected user principal 1750, got %s", totalUser)
	}
}
