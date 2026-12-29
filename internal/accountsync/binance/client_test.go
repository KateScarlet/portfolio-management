package binance

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"portfolio-management/internal/accountsync"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestClient_ValidateAndSync_SpotAndUSStocksAndTokenized(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"

	quoteCalls := map[string]int{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			if r.Header.Get("X-MBX-APIKEY") != testKey {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":-2015,"msg":"Invalid API-key"}`))
				return
			}
			q := r.URL.Query()
			sig := q.Get("signature")
			q.Del("signature")
			if sig != signQuery(q.Encode(), testSecret) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":-1022,"msg":"Signature not valid"}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "BTC", "free": "0.5", "locked": "0.25"},
					{"asset": "USDT", "free": "1200.50", "locked": "0"},
					{"asset": "ETH", "free": "0", "locked": "0"},
					{"asset": "DUST", "free": "0.000001", "locked": "0"},
					{"asset": "EQ_AAPL", "free": "2.5", "locked": "0.5"},
					{"asset": "TSLAB", "free": "1.2", "locked": "0"},
					{"asset": "EQ_HK_00700", "free": "100", "locked": "0"}
				]
			}`))
		case "/sapi/v1/asset/get-funding-asset":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if r.Header.Get("X-MBX-APIKEY") != testKey {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			q := r.URL.Query()
			sig := q.Get("signature")
			q.Del("signature")
			if sig != signQuery(q.Encode(), testSecret) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`[
				{"asset": "AAPLB", "free": "1.5", "locked": "0", "freeze": "0.5"},
				{"asset": "USDT", "free": "99.50", "locked": "0", "freeze": "0"}
			]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			if r.Header.Get("X-MBX-APIKEY") != testKey {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`[
				{"assetCode": "AAPLB", "assetName": "Apple Inc. Tokenized Stock", "underlyingEquitySymbol": "AAPL", "multiplier": "1", "multiplierValid": true},
				{"assetCode": "TSLAB", "assetName": "Tesla Inc. Tokenized Stock", "underlyingEquitySymbol": "TSLA", "multiplier": "1", "multiplierValid": true}
			]`))
		case "/sapi/v1/equity/market/quote":
			sym := r.URL.Query().Get("symbol")
			quoteCalls[sym]++
			switch sym {
			case "AAPL":
				_, _ = w.Write([]byte(`{"symbol": "AAPL", "bidPrice": "180.40", "askPrice": "180.60", "bidSize": 100, "askSize": 200}`))
			case "TSLA":
				// Empty body simulates halted/unavailable quote; should fall back to Spot ticker TSLABUSDT.
				w.WriteHeader(http.StatusOK)
			default:
				w.WriteHeader(http.StatusOK)
			}
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[
				{"symbol": "BTCUSDT", "price": "90000.00"},
				{"symbol": "DUSTUSDT", "price": "1.00"},
				{"symbol": "TSLABUSDT", "price": "250.25"}
			]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{HTTPClient: srv.Client(), baseURL: srv.URL}
	creds := accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
	}

	if _, err := client.Validate(context.Background(), creds); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	payload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, creds, "")
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if len(payload.Positions) != 5 {
		t.Fatalf("expected 5 positions, got %d: %+v", len(payload.Positions), payload.Positions)
	}

	bySym := map[string]accountsync.SyncedPosition{}
	for _, p := range payload.Positions {
		bySym[p.Symbol] = p
	}

	btc := bySym["BTC.CC"]
	if btc.AssetId != models.AssetCrypto || !btc.Shares.Equal(decimal.RequireFromString("0.75")) || !btc.Price.Equal(decimal.RequireFromString("90000")) || btc.Market != "CRYPTO" {
		t.Fatalf("unexpected BTC position: %+v", btc)
	}

	usdt := bySym["USDT.CC"]
	if usdt.AssetId != "cash" || !usdt.Shares.Equal(decimal.RequireFromString("1300")) {
		t.Fatalf("unexpected USDT position: %+v", usdt)
	}

	aapl, ok := bySym["AAPL.US"]
	if !ok {
		t.Fatalf("expected AAPL.US position, got %+v", payload.Positions)
	}
	if aapl.Market != "US" || aapl.Currency != "USD" || aapl.AssetId != "stocks" {
		t.Fatalf("unexpected AAPL metadata: %+v", aapl)
	}
	if !aapl.Shares.Equal(decimal.RequireFromString("5")) {
		t.Fatalf("expected AAPL shares 5, got %s", aapl.Shares)
	}
	if !aapl.Price.Equal(decimal.RequireFromString("180.5")) {
		t.Fatalf("expected AAPL mid price 180.5, got %s", aapl.Price)
	}
	if quoteCalls["AAPL"] != 1 {
		t.Fatalf("expected AAPL quote to be cached (1 call), got %d", quoteCalls["AAPL"])
	}

	tsla, ok := bySym["TSLA.US"]
	if !ok {
		t.Fatalf("expected TSLA.US position, got %+v", payload.Positions)
	}
	if tsla.Market != "US" || tsla.Currency != "USD" || !tsla.Shares.Equal(decimal.RequireFromString("1.2")) {
		t.Fatalf("unexpected TSLA position: %+v", tsla)
	}
	if !tsla.Price.Equal(decimal.RequireFromString("250.25")) {
		t.Fatalf("expected TSLA fallback price 250.25, got %s", tsla.Price)
	}

	hk, ok := bySym["0700.HK"]
	if !ok || hk.Market != "HK" || hk.Currency != "HKD" || !hk.Shares.Equal(decimal.RequireFromString("100")) {
		t.Fatalf("unexpected HK position: %+v", hk)
	}
}

func TestClient_Sync_TransactionsMode_TradesAndCorpActionDividends(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"
	fixedNow := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "EQ_AAPL", "free": "2", "locked": "0"}
				]
			}`))
		case "/sapi/v1/asset/get-funding-asset":
			_, _ = w.Write([]byte(`[
				{"asset": "AAPLB", "free": "1", "locked": "0", "freeze": "0"}
			]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			_, _ = w.Write([]byte(`[
				{"assetCode": "AAPLB", "assetName": "Apple Inc. Tokenized Stock", "underlyingEquitySymbol": "AAPL", "multiplier": "1", "multiplierValid": true}
			]`))
		case "/sapi/v1/equity/market/quote":
			_, _ = w.Write([]byte(`{"symbol": "AAPL", "bidPrice": "210.00", "askPrice": "210.00"}`))
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/trade/history":
			// Return fills only in the latest chunk to simulate real windowing.
			_, _ = w.Write([]byte(`{
				"total": 2,
				"page": 1,
				"size": 100,
				"rows": [
					{
						"executionId": "exec-101",
						"orderId": "ord-1",
						"symbol": "AAPL",
						"quote": "USDC",
						"side": "BUY",
						"orderType": "LIMIT",
						"price": "190.00",
						"qty": "2",
						"total": "380.00",
						"executionAt": 1797000000000,
						"updatedAt": 1797000000100
					},
					{
						"executionId": "exec-102",
						"orderId": "ord-1",
						"symbol": "AAPL",
						"quote": "USDC",
						"side": "BUY",
						"orderType": "LIMIT",
						"price": "192.00",
						"qty": "1",
						"total": "192.00",
						"executionAt": 1797000005000,
						"updatedAt": 1797000005100
					}
				]
			}`))
		case "/sapi/v1/equity/order/history":
			_, _ = w.Write([]byte(`{
				"total": 1,
				"page": 1,
				"size": 100,
				"rows": [
					{"orderId": "ord-1", "filledQty": "3", "fee": "0.30"}
				]
			}`))
		case "/sapi/v1/equity/corp-action/history":
			_, _ = w.Write([]byte(`{
				"items": [
					{"id": 5001, "userId": 1, "assetCode": "EQ_AAPL", "eventType": "CASH_DIVIDEND", "amount": "1.25", "paymentDate": "2026-12-10", "dbModifyTime": 1797100000000},
					{"id": 5002, "userId": 1, "assetCode": "EQ_AAPL", "eventType": "FORWARD_SPLIT", "amount": "10.00", "dbModifyTime": 1797100005000}
				]
			}`))
		case "/sapi/v1/bstocks/corp-action/history":
			// Same numeric ID 5001 on bStocks must NOT collide with equity ID 5001.
			_, _ = w.Write([]byte(`{
				"items": [
					{"id": 5001, "userId": 1, "assetCode": "AAPLB", "eventType": "CASH_DIVIDEND", "amount": "0.50", "dbModifyTime": 1797150000000},
					{"id": 5003, "userId": 1, "assetCode": "AAPLB", "eventType": "CASH_DIVIDEND", "amount": "0.75", "dbModifyTime": 1797200000000}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return fixedNow },
		baseURL:    srv.URL,
	}
	creds := accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
		"scopes":    "us_stocks",
	}

	payload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, creds, "")
	if err != nil {
		t.Fatalf("Sync transactions mode failed: %v", err)
	}

	if len(payload.Positions) != 1 || payload.Positions[0].Symbol != "AAPL.US" {
		t.Fatalf("expected 1 AAPL.US position, got %+v", payload.Positions)
	}
	if len(payload.Trades) != 2 {
		t.Fatalf("expected 2 equity trades, got %d: %+v", len(payload.Trades), payload.Trades)
	}
	// Order fee 0.30 across filledQty 3 -> qty 2 gets 0.20, qty 1 gets 0.10.
	if payload.Trades[0].ExternalID != "binance:eq_trade:exec-101" || !payload.Trades[0].Fee.Equal(decimal.RequireFromString("0.2")) {
		t.Fatalf("unexpected first trade: %+v", payload.Trades[0])
	}
	if payload.Trades[1].ExternalID != "binance:eq_trade:exec-102" || !payload.Trades[1].Fee.Equal(decimal.RequireFromString("0.1")) {
		t.Fatalf("unexpected second trade: %+v", payload.Trades[1])
	}

	// Expect 3 cash dividends: equity:5001 (paymentDate=2026-12-10), bstocks:5001, bstocks:5003 (5002 split skipped).
	if len(payload.Dividends) != 3 {
		t.Fatalf("expected 3 cash dividends, got %d: %+v", len(payload.Dividends), payload.Dividends)
	}
	if payload.Dividends[0].ExternalID != "binance:corp_action:equity:5001" ||
		payload.Dividends[0].PaymentDate.Format("2006-01-02") != "2026-12-10" ||
		!payload.Dividends[0].GrossAmount.Equal(decimal.RequireFromString("1.25")) {
		t.Fatalf("unexpected first dividend: %+v", payload.Dividends[0])
	}
	if payload.Dividends[1].ExternalID != "binance:corp_action:bstocks:5001" ||
		!payload.Dividends[1].GrossAmount.Equal(decimal.RequireFromString("0.50")) {
		t.Fatalf("unexpected second dividend: %+v", payload.Dividends[1])
	}
	if payload.Dividends[2].ExternalID != "binance:corp_action:bstocks:5003" ||
		!payload.Dividends[2].GrossAmount.Equal(decimal.RequireFromString("0.75")) {
		t.Fatalf("unexpected third dividend: %+v", payload.Dividends[2])
	}

	if payload.NextCursor == "" {
		t.Fatalf("expected NextCursor to be populated")
	}
	cur := parseSyncCursor(payload.NextCursor)
	expectedNowMs := fixedNow.UnixMilli()
	if cur.EquityTradeLastMs != expectedNowMs ||
		cur.EquityCorpActionLastMs != expectedNowMs ||
		cur.BStocksCorpActionLastMs != expectedNowMs {
		t.Fatalf("expected all cursors to advance to scanned window end (%d), got: %+v", expectedNowMs, cur)
	}
}

func TestClient_Sync_PartialFailureMarksPartialSnapshotAndPreservesCursor(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"
	fixedNow := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "EQ_AAPL", "free": "2", "locked": "0"}
				]
			}`))
		case "/sapi/v1/asset/get-funding-asset":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":-1001,"msg":"funding unavailable"}`))
		case "/sapi/v1/equity/market/tokenized-assets":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/sapi/v1/equity/market/quote":
			w.WriteHeader(http.StatusInternalServerError)
		case "/api/v3/ticker/price":
			w.WriteHeader(http.StatusBadGateway)
		case "/sapi/v1/equity/trade/history":
			w.WriteHeader(http.StatusInternalServerError)
		case "/sapi/v1/equity/corp-action/history":
			_, _ = w.Write([]byte(`{
				"items": [
					{"id": 6001, "assetCode": "EQ_AAPL", "eventType": "CASH_DIVIDEND", "amount": "1.00", "dbModifyTime": 1797300000000}
				]
			}`))
		case "/sapi/v1/bstocks/corp-action/history":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return fixedNow },
		baseURL:    srv.URL,
	}
	creds := accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
	}
	initialCursor := encodeSyncCursor(syncCursor{
		EquityTradeLastMs:       1797000000000,
		EquityCorpActionLastMs:  1797100000000,
		BStocksCorpActionLastMs: 1797100000000,
	})

	payload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, creds, initialCursor)
	if err != nil {
		t.Fatalf("Sync should degrade gracefully on sub-endpoint failures, got error: %v", err)
	}
	if !payload.PartialSnapshot {
		t.Fatalf("expected PartialSnapshot=true when funding/tokenized/ticker endpoints fail")
	}
	if len(payload.Warnings) < 5 {
		t.Fatalf("expected warnings for failed sub-endpoints, got %d: %v", len(payload.Warnings), payload.Warnings)
	}
	cur := parseSyncCursor(payload.NextCursor)
	if cur.EquityTradeLastMs != 1797000000000 {
		t.Fatalf("expected EquityTradeLastMs to stay unchanged on failure, got %d", cur.EquityTradeLastMs)
	}
	// Equity corp-action succeeded -> advances to fixedNow; bStocks corp-action failed -> stays at 1797100000000.
	if cur.EquityCorpActionLastMs != fixedNow.UnixMilli() {
		t.Fatalf("expected EquityCorpActionLastMs to advance to %d, got %d", fixedNow.UnixMilli(), cur.EquityCorpActionLastMs)
	}
	if cur.BStocksCorpActionLastMs != 1797100000000 {
		t.Fatalf("expected BStocksCorpActionLastMs to stay unchanged on failure, got %d", cur.BStocksCorpActionLastMs)
	}
}

func TestClient_Sync_BackfillsLegacyCursorBeyond90Days(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"
	fixedNow := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	julyBuyTime := time.Date(2026, 7, 15, 14, 30, 0, 0, time.UTC)
	julyBuyMs := julyBuyTime.UnixMilli()

	tradeHistoryCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{"balances": [{"asset": "EQ_QQQM", "free": "4", "locked": "0"}]}`))
		case "/sapi/v1/asset/get-funding-asset":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/market/quote":
			_, _ = w.Write([]byte(`{"symbol": "QQQM", "bidPrice": "279.86", "askPrice": "279.87"}`))
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/trade/history":
			tradeHistoryCalls++
			startMs, _ := strconv.ParseInt(r.URL.Query().Get("startTime"), 10, 64)
			endMs, _ := strconv.ParseInt(r.URL.Query().Get("endTime"), 10, 64)
			if startMs <= julyBuyMs && julyBuyMs <= endMs {
				_, _ = fmt.Fprintf(w, `{
					"total": 1,
					"page": 1,
					"size": 100,
					"rows": [{
						"executionId": "exec-qqqm-july",
						"orderId": "ord-qqqm-1",
						"symbol": "QQQM",
						"quote": "USDC",
						"side": "BUY",
						"orderType": "LIMIT",
						"price": "240.00",
						"qty": "4",
						"total": "960.00",
						"executionAt": %d,
						"updatedAt": %d
					}]
				}`, julyBuyMs, julyBuyMs)
				return
			}
			_, _ = w.Write([]byte(`{"total": 0, "page": 1, "size": 100, "rows": []}`))
		case "/sapi/v1/equity/order/history":
			_, _ = w.Write([]byte(`{"total": 1, "page": 1, "size": 100, "rows": [{"orderId": "ord-qqqm-1", "filledQty": "4", "fee": "0.40"}]}`))
		case "/sapi/v1/equity/corp-action/history", "/sapi/v1/bstocks/corp-action/history":
			_, _ = w.Write([]byte(`{"items": []}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	now := fixedNow
	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return now },
		baseURL:    srv.URL,
	}
	creds := accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
		"scopes":    "us_stocks",
	}

	// Legacy cursor recorded only EquityTradeLastMs (no EquityTradeEarliestMs).
	legacyCursor := encodeSyncCursor(syncCursor{
		EquityTradeLastMs: fixedNow.Add(-time.Hour).UnixMilli(),
	})

	payload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, creds, legacyCursor)
	if err != nil {
		t.Fatalf("backfill sync failed: %v", err)
	}
	if len(payload.Trades) != 1 {
		t.Fatalf("expected 1 backfilled QQQM trade from July 15, got %d: %+v", len(payload.Trades), payload.Trades)
	}
	tr := payload.Trades[0]
	if tr.Symbol != "QQQM.US" || !tr.Price.Equal(decimal.RequireFromString("240")) || !tr.Shares.Equal(decimal.RequireFromString("4")) || !tr.Fee.Equal(decimal.RequireFromString("0.4")) {
		t.Fatalf("unexpected backfilled trade: %+v", tr)
	}
	cur := parseSyncCursor(payload.NextCursor)
	expectedEarliest := fixedNow.Add(-defaultEquityTradeLookback).UnixMilli()
	if cur.EquityTradeEarliestMs != expectedEarliest {
		t.Fatalf("expected EquityTradeEarliestMs=%d, got %d", expectedEarliest, cur.EquityTradeEarliestMs)
	}

	// Next sync 1 hour later must only scan the incremental window (1 request), not re-backfill 365 days.
	tradeHistoryCalls = 0
	now = fixedNow.Add(time.Hour)
	if _, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, creds, payload.NextCursor); err != nil {
		t.Fatalf("incremental sync failed: %v", err)
	}
	if tradeHistoryCalls != 1 {
		t.Fatalf("expected exactly 1 incremental trade history request after backfill, got %d", tradeHistoryCalls)
	}
}

func TestClient_Sync_ScopesAndWalletBalanceFields(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "BTC", "free": "1.0", "locked": "0.5"},
					{"asset": "EQ_QQQM", "free": "0", "locked": "0"}
				]
			}`))
		case "/sapi/v3/asset/getUserAsset":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			_, _ = w.Write([]byte(`[
				{"asset": "BTC", "free": "1.0", "locked": "0.5", "freeze": "0.25", "withdrawing": "0", "ipoable": "0"},
				{"asset": "EQ_QQQM", "free": "0", "locked": "0", "freeze": "4", "withdrawing": "0", "ipoable": "0"}
			]`))
		case "/sapi/v1/asset/get-funding-asset":
			_, _ = w.Write([]byte(`[
				{"asset": "USDT", "free": "100", "locked": "0", "freeze": "20", "withdrawing": "30"},
				{"asset": "BTC", "free": "0.25", "locked": "0", "freeze": "0", "withdrawing": "0"}
			]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/market/quote":
			_, _ = w.Write([]byte(`{"symbol": "QQQM", "bidPrice": "280.00", "askPrice": "280.00"}`))
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[{"symbol": "BTCUSDT", "price": "90000"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{HTTPClient: srv.Client(), baseURL: srv.URL}
	baseCreds := accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
	}

	// 1. scopes = "funding": must sync Funding wallet crypto/stablecoins (incl. withdrawing) and guard US/HK via SyncedMarkets=["CRYPTO"].
	fundingCreds := accountsync.Credentials{
		"apiKey": testKey, "apiSecret": testSecret, "scopes": "funding",
	}
	fundingPayload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, fundingCreds, "")
	if err != nil {
		t.Fatalf("funding sync failed: %v", err)
	}
	if len(fundingPayload.SyncedMarkets) != 1 || fundingPayload.SyncedMarkets[0] != "CRYPTO" {
		t.Fatalf("expected SyncedMarkets=[CRYPTO] for funding scope, got %v", fundingPayload.SyncedMarkets)
	}
	fundingBySym := map[string]accountsync.SyncedPosition{}
	for _, p := range fundingPayload.Positions {
		fundingBySym[p.Symbol] = p
	}
	if !fundingBySym["USDT.CC"].Shares.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("expected USDT 150 (100+20+30 withdrawing), got %s", fundingBySym["USDT.CC"].Shares)
	}
	if !fundingBySym["BTC.CC"].Shares.Equal(decimal.RequireFromString("0.25")) {
		t.Fatalf("expected Funding BTC 0.25 only, got %s", fundingBySym["BTC.CC"].Shares)
	}
	if _, hasQQQM := fundingBySym["QQQM.US"]; hasQQQM {
		t.Fatalf("did not expect QQQM.US under funding-only scope")
	}

	// 2. scopes = "spot": excludes EQ_*, uses getUserAsset max without double-counting BTC free+locked, sets SyncedMarkets=["CRYPTO"].
	spotCreds := accountsync.Credentials{
		"apiKey": testKey, "apiSecret": testSecret, "scopes": "spot",
	}
	spotPayload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, spotCreds, "")
	if err != nil {
		t.Fatalf("spot sync failed: %v", err)
	}
	if len(spotPayload.SyncedMarkets) != 1 || spotPayload.SyncedMarkets[0] != "CRYPTO" {
		t.Fatalf("expected SyncedMarkets=[CRYPTO] for spot scope, got %v", spotPayload.SyncedMarkets)
	}
	if len(spotPayload.Positions) != 1 || spotPayload.Positions[0].Symbol != "BTC.CC" ||
		!spotPayload.Positions[0].Shares.Equal(decimal.RequireFromString("1.75")) {
		t.Fatalf("expected Spot BTC 1.75 (max of 1.5 and 1.75, not 3.25), got %+v", spotPayload.Positions)
	}

	// 3. scopes = "us_stocks": captures frozen EQ_QQQM=4 from getUserAsset and sets SyncedMarkets=["US","HK"].
	stockCreds := accountsync.Credentials{
		"apiKey": testKey, "apiSecret": testSecret, "scopes": "us_stocks",
	}
	stockPayload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, stockCreds, "")
	if err != nil {
		t.Fatalf("us_stocks sync failed: %v", err)
	}
	if len(stockPayload.SyncedMarkets) != 2 || stockPayload.SyncedMarkets[0] != "US" || stockPayload.SyncedMarkets[1] != "HK" {
		t.Fatalf("expected SyncedMarkets=[US HK] for us_stocks scope, got %v", stockPayload.SyncedMarkets)
	}
	if len(stockPayload.Positions) != 1 || stockPayload.Positions[0].Symbol != "QQQM.US" ||
		!stockPayload.Positions[0].Shares.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected frozen EQ_QQQM 4 shares, got %+v", stockPayload.Positions)
	}

	// 4. Default (all scopes): SyncedMarkets is empty and includes BTC=2.0 (1.75 spot + 0.25 funding), USDT=150, QQQM=4.
	allPayload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, baseCreds, "")
	if err != nil {
		t.Fatalf("all-scopes sync failed: %v", err)
	}
	if len(allPayload.SyncedMarkets) != 0 {
		t.Fatalf("expected empty SyncedMarkets for all scopes, got %v", allPayload.SyncedMarkets)
	}
	allBySym := map[string]accountsync.SyncedPosition{}
	for _, p := range allPayload.Positions {
		allBySym[p.Symbol] = p
	}
	if !allBySym["BTC.CC"].Shares.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("expected BTC 2 (1.75+0.25), got %s", allBySym["BTC.CC"].Shares)
	}
	if !allBySym["QQQM.US"].Shares.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected QQQM 4, got %s", allBySym["QQQM.US"].Shares)
	}
}

func TestClient_Sync_TokenizedStocksNeverLeakIntoCryptoOrLoseBStocksDividends(t *testing.T) {
	const testKey = "binance-test-key"
	const testSecret = "binance-test-secret"
	fixedNow := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	failTokenizedCatalog := false
	bstocksCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "BTC", "free": "1.0", "locked": "0"},
					{"asset": "EQ_AAPL", "free": "2.0", "locked": "0"}
				]
			}`))
		case "/sapi/v1/asset/get-funding-asset":
			_, _ = w.Write([]byte(`[
				{"asset": "AAPLB", "free": "1.5", "locked": "0", "freeze": "0"},
				{"asset": "USDT", "free": "100", "locked": "0", "freeze": "0"}
			]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			if failTokenizedCatalog {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`[
				{"assetCode": "AAPLB", "assetName": "Apple Inc. Tokenized Stock", "underlyingEquitySymbol": "AAPL", "multiplier": "1", "multiplierValid": true}
			]`))
		case "/sapi/v1/equity/market/quote":
			_, _ = w.Write([]byte(`{"symbol": "AAPL", "bidPrice": "200.00", "askPrice": "200.00"}`))
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[
				{"symbol": "BTCUSDT", "price": "90000"},
				{"symbol": "AAPLBUSDT", "price": "200"}
			]`))
		case "/sapi/v1/equity/trade/history":
			_, _ = w.Write([]byte(`{"total": 0, "page": 1, "size": 100, "rows": []}`))
		case "/sapi/v1/equity/corp-action/history":
			_, _ = w.Write([]byte(`{"items": []}`))
		case "/sapi/v1/bstocks/corp-action/history":
			bstocksCalls++
			_, _ = w.Write([]byte(`{
				"items": [
					{"id": 7001, "assetCode": "AAPLB", "eventType": "CASH_DIVIDEND", "amount": "0.80", "dbModifyTime": 1797400000000}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return fixedNow },
		baseURL:    srv.URL,
	}

	// 1. Crypto-only scope (us_stocks unchecked): AAPLB in Funding must NOT become AAPLB.CC.
	cryptoOnlyPayload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
		"scopes":    "spot,funding",
	}, "")
	if err != nil {
		t.Fatalf("crypto-only sync failed: %v", err)
	}
	for _, p := range cryptoOnlyPayload.Positions {
		if p.Symbol == "AAPLB.CC" || p.Symbol == "AAPL.US" {
			t.Fatalf("unexpected equity/tokenized position under crypto-only scope: %+v", p)
		}
	}
	if len(cryptoOnlyPayload.Positions) != 2 {
		t.Fatalf("expected only BTC.CC and USDT.CC, got %+v", cryptoOnlyPayload.Positions)
	}

	// 2. Tokenized catalog failure: AAPLB must NOT become AAPLB.CC, and BStocksCorpActionLastMs must NOT advance.
	failTokenizedCatalog = true
	bstocksCalls = 0
	initialCursor := encodeSyncCursor(syncCursor{
		EquityCorpActionLastMs:  1797100000000,
		BStocksCorpActionLastMs: 1797100000000,
	})
	degradedPayload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, accountsync.Credentials{
		"apiKey":    testKey,
		"apiSecret": testSecret,
	}, initialCursor)
	if err != nil {
		t.Fatalf("degraded sync failed: %v", err)
	}
	if !degradedPayload.PartialSnapshot {
		t.Fatalf("expected PartialSnapshot=true when tokenized-assets catalog fails")
	}
	for _, p := range degradedPayload.Positions {
		if p.Symbol == "AAPLB.CC" {
			t.Fatalf("AAPLB must not leak into AAPLB.CC when tokenized catalog fails: %+v", degradedPayload.Positions)
		}
	}
	if bstocksCalls != 0 {
		t.Fatalf("expected bstocks corp-action endpoint to be skipped when tokenizedMap is nil, got %d calls", bstocksCalls)
	}
	cur := parseSyncCursor(degradedPayload.NextCursor)
	if cur.BStocksCorpActionLastMs != 1797100000000 {
		t.Fatalf("expected BStocksCorpActionLastMs preserved at 1797100000000, got %d", cur.BStocksCorpActionLastMs)
	}
}

func TestSync_BStocksFallbackPriceNormalizedByMultiplier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/account":
			_, _ = w.Write([]byte(`{
				"balances": [
					{"asset": "AAPLB", "free": "2", "locked": "0"},
					{"asset": "TSLAB", "free": "10", "locked": "0"},
					{"asset": "DUSTB", "free": "0.00001", "locked": "0"}
				]
			}`))
		case "/sapi/v1/asset/get-funding-asset":
			_, _ = w.Write([]byte(`[]`))
		case "/sapi/v1/equity/market/tokenized-assets":
			_, _ = w.Write([]byte(`[
				{"assetCode": "AAPLB", "assetName": "Apple Token", "underlyingEquitySymbol": "AAPL", "multiplier": "5", "multiplierValid": true},
				{"assetCode": "TSLAB", "assetName": "Tesla Token", "underlyingEquitySymbol": "TSLA", "multiplier": "0.5", "multiplierValid": true},
				{"assetCode": "DUSTB", "assetName": "Dust Token", "underlyingEquitySymbol": "DUST", "multiplier": "10", "multiplierValid": true}
			]`))
		case "/sapi/v1/equity/market/quote":
			// Simulate unavailable US equity quotes (e.g. market closed).
			w.WriteHeader(http.StatusOK)
		case "/api/v3/ticker/price":
			_, _ = w.Write([]byte(`[
				{"symbol": "AAPLBUSDT", "price": "1000"},
				{"symbol": "TSLABUSDT", "price": "100"},
				{"symbol": "DUSTBUSDT", "price": "500"}
			]`))
		case "/sapi/v1/equity/trade/history":
			_, _ = w.Write([]byte(`{"total": 0, "page": 1, "size": 100, "rows": []}`))
		case "/sapi/v1/equity/corp-action/history", "/sapi/v1/bstocks/corp-action/history":
			_, _ = w.Write([]byte(`{"items": []}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return time.UnixMilli(1797500000000) },
		baseURL:    srv.URL,
	}

	payload, err := client.Sync(context.Background(), "snapshot", accountsync.Credentials{
		"apiKey":    "k",
		"apiSecret": "s",
		"scopes":    "us_stocks",
	}, "")
	if err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	bySymbol := make(map[string]accountsync.SyncedPosition, len(payload.Positions))
	for _, p := range payload.Positions {
		bySymbol[p.Symbol] = p
	}

	// AAPLB: 2 tokens * mult 5 = 10 shares, tokenPrice 1000 / 5 = 200 per share (value = 2000).
	aapl, ok := bySymbol["AAPL.US"]
	if !ok {
		t.Fatalf("missing AAPL.US position: %+v", payload.Positions)
	}
	if !aapl.Shares.Equal(decimal.NewFromInt(10)) || !aapl.Price.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("AAPL.US mismatch: shares=%s price=%s, want shares=10 price=200", aapl.Shares, aapl.Price)
	}

	// TSLAB: 10 tokens * mult 0.5 = 5 shares, tokenPrice 100 / 0.5 = 200 per share (value = 1000).
	tsla, ok := bySymbol["TSLA.US"]
	if !ok {
		t.Fatalf("missing TSLA.US position: %+v", payload.Positions)
	}
	if !tsla.Shares.Equal(decimal.NewFromInt(5)) || !tsla.Price.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("TSLA.US mismatch: shares=%s price=%s, want shares=5 price=200", tsla.Shares, tsla.Price)
	}

	// DUSTB: 0.00001 tokens * 500 = $0.005 < $0.01 dust threshold -> filtered out (would be $0.05 if unscaled).
	if _, exists := bySymbol["DUST.US"]; exists {
		t.Fatalf("expected DUST.US to be filtered by dust threshold, got %+v", bySymbol["DUST.US"])
	}
}
