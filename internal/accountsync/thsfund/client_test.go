package thsfund

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"portfolio-management/internal/accountsync"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestScanLoginPKCEFlow(t *testing.T) {
	var capturedChallenge string
	var capturedDeviceInfo string
	pollCount := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.UnmarshalRead(r.Body, &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case scanCreatePath:
			capturedChallenge = stringField(body, "codeChallenge")
			capturedDeviceInfo = stringField(body, "deviceInfo")
			if stringField(body, "codeChallengeMethod") != "S256" {
				t.Fatalf("expected S256, got %v", body["codeChallengeMethod"])
			}
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"sessionId":           "sess-123",
					"browserUrl":          "https://example.invalid/scan?s=sess-123",
					"sdkPollToken":        "poll-tok-xyz",
					"expiresIn":           300,
					"pollIntervalSeconds": 2,
				},
			})

		case scanPollPath:
			pollCount++
			if stringField(body, "sessionId") != "sess-123" || stringField(body, "sdkPollToken") != "poll-tok-xyz" {
				t.Fatalf("unexpected poll body: %+v", body)
			}
			switch pollCount {
			case 1:
				_ = json.MarshalWrite(w, map[string]any{
					"code": 0,
					"data": map[string]any{"status": "CREATED"},
				})
			case 2:
				_ = json.MarshalWrite(w, map[string]any{
					"code": 0,
					"data": map[string]any{"status": "SCANNED"},
				})
			default:
				_ = json.MarshalWrite(w, map[string]any{
					"code": 0,
					"data": map[string]any{
						"status":            "APPROVED",
						"authorizationCode": "auth-code-999",
					},
				})
			}

		case scanExchangePath:
			if stringField(body, "authorizationCode") != "auth-code-999" {
				t.Fatalf("unexpected authorizationCode: %v", body["authorizationCode"])
			}
			verifier := stringField(body, "codeVerifier")
			sum := sha256.Sum256([]byte(verifier))
			gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
			if gotChallenge != capturedChallenge {
				t.Fatalf("PKCE mismatch: verifier challenge %q != %q", gotChallenge, capturedChallenge)
			}
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"accessKey":    "ak-1",
					"secretKey":    "sk-1",
					"refreshToken": "rt-initial",
					"deviceHash":   "dh-abc",
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New()
	client.gatewayURL = srv.URL
	client.apiBaseURL = srv.URL

	ownerID := uuid.New()
	otherUserID := uuid.New()
	authURL, sessionID, err := client.StartScanSession(context.Background(), ownerID, accountsync.Credentials{
		"deviceName": "my-mac",
	})
	if err != nil {
		t.Fatalf("StartScanSession failed: %v", err)
	}
	if authURL != "https://example.invalid/scan?s=sess-123" || sessionID != "sess-123" {
		t.Fatalf("unexpected session result: authURL=%q sessionID=%q", authURL, sessionID)
	}

	// Unscoped ExchangeCode must be rejected to prevent bypassing ownership checks
	if _, err := client.ExchangeCode(context.Background(), nil, sessionID); err == nil {
		t.Fatalf("expected unscoped ExchangeCode to be rejected")
	}
	// Another user must not be able to exchange or inspect the owner's session
	if _, err := client.ExchangeScanSession(context.Background(), otherUserID, nil, sessionID); err == nil || !strings.Contains(err.Error(), "不存在或已过期") {
		t.Fatalf("expected cross-user ExchangeScanSession to be rejected, got %v", err)
	}

	// First poll: CREATED -> waiting error
	if _, err := client.ExchangeScanSession(context.Background(), ownerID, nil, sessionID); err == nil || !strings.Contains(err.Error(), "尚未扫码") {
		t.Fatalf("expected CREATED waiting error, got %v", err)
	}
	// Second poll: SCANNED -> waiting error
	if _, err := client.ExchangeScanSession(context.Background(), ownerID, nil, sessionID); err == nil || !strings.Contains(err.Error(), "已扫码") {
		t.Fatalf("expected SCANNED waiting error, got %v", err)
	}
	// Third poll: APPROVED -> exchanges and returns credentials
	creds, err := client.ExchangeScanSession(context.Background(), ownerID, accountsync.Credentials{"deviceName": "my-mac"}, sessionID)
	if err != nil {
		t.Fatalf("ExchangeScanSession failed: %v", err)
	}
	if creds["refreshToken"] != "rt-initial" || creds["deviceHash"] != "dh-abc" || creds["deviceInfo"] != capturedDeviceInfo {
		t.Fatalf("unexpected exchanged creds: %+v", creds)
	}
	// Reusing sessionID after completion should fail
	if _, err := client.ExchangeScanSession(context.Background(), ownerID, nil, sessionID); err == nil {
		t.Fatalf("expected consumed sessionID to fail")
	}
}

func TestStartScanSession_PerUserQuotaAndNoCrossUserEviction(t *testing.T) {
	var seq int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != scanCreatePath {
			http.NotFound(w, r)
			return
		}
		seq++
		sid := "sess-" + strconv.Itoa(seq)
		_ = json.MarshalWrite(w, map[string]any{
			"code": 0,
			"data": map[string]any{
				"sessionId":    sid,
				"browserUrl":   "https://example.invalid/scan?s=" + sid,
				"sdkPollToken": "pt-" + sid,
				"expiresIn":    300,
			},
		})
	}))
	defer srv.Close()

	client := New()
	client.gatewayURL = srv.URL
	client.apiBaseURL = srv.URL

	victim := uuid.New()
	attacker := uuid.New()

	_, victimSID, err := client.StartScanSession(context.Background(), victim, nil)
	if err != nil {
		t.Fatalf("victim StartScanSession failed: %v", err)
	}

	// Attacker starts more than maxPendingScanSessionsPerUser sessions; only attacker's oldest are evicted.
	for i := range maxPendingScanSessionsPerUser + 3 {
		if _, _, err := client.StartScanSession(context.Background(), attacker, nil); err != nil {
			t.Fatalf("attacker StartScanSession %d failed: %v", i, err)
		}
	}

	client.mu.Lock()
	_, victimStillPresent := client.scanSessions[victimSID]
	attackerCount := 0
	for _, s := range client.scanSessions {
		if s.UserID == attacker {
			attackerCount++
		}
	}
	client.mu.Unlock()

	if !victimStillPresent {
		t.Fatalf("expected victim scan session %q to remain intact", victimSID)
	}
	if attackerCount != maxPendingScanSessionsPerUser {
		t.Fatalf("expected attacker sessions capped at %d, got %d", maxPendingScanSessionsPerUser, attackerCount)
	}

	// Even when the global map is full, another user's new session must fail rather than evict victim's session.
	client.mu.Lock()
	for i := len(client.scanSessions); i < maxPendingScanSessions; i++ {
		id := "filler-" + strconv.Itoa(i)
		client.scanSessions[id] = pendingScanSession{
			UserID:    uuid.New(),
			SessionID: id,
			ExpiresAt: time.Now().Add(5 * time.Minute),
		}
	}
	client.mu.Unlock()

	if _, _, err := client.StartScanSession(context.Background(), uuid.New(), nil); err == nil || !strings.Contains(err.Error(), "已满") {
		t.Fatalf("expected global capacity error without cross-user eviction, got %v", err)
	}

	client.mu.Lock()
	_, victimStillPresent = client.scanSessions[victimSID]
	client.mu.Unlock()
	if !victimStillPresent {
		t.Fatalf("expected victim scan session %q to survive global cap pressure", victimSID)
	}
}

func TestValidateRotatesRefreshToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case workTokenPath:
			_ = json.MarshalWrite(w, map[string]any{
				"data": map[string]any{
					"code": 0,
					"data": map[string]any{
						"workToken":       "wt-1",
						"newRefreshToken": "rt-rotated",
					},
				},
			})
		case walletHomePath:
			if r.Header.Get("Authorization") != "Bearer wt-1" {
				t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
			}
			_ = json.MarshalWrite(w, map[string]any{
				"status_code": "0000",
				"data":        map[string]any{"bankAccountShareList": []any{}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New()
	client.gatewayURL = srv.URL
	client.apiBaseURL = srv.URL

	updated, err := client.Validate(context.Background(), accountsync.Credentials{
		"refreshToken": "rt-old",
		"deviceInfo":   `{"device_type":"portfolio_management","uid":"u1"}`,
		"deviceHash":   "dh-1",
	})
	if err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	if updated == nil || updated["refreshToken"] != "rt-rotated" {
		t.Fatalf("expected rotated refreshToken, got %+v", updated)
	}
}

func TestSyncSnapshotAndTransactions(t *testing.T) {
	workTokenCalls := 0
	walletCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case workTokenPath:
			workTokenCalls++
			if workTokenCalls == 1 {
				_ = json.MarshalWrite(w, map[string]any{
					"code": 0,
					"data": map[string]any{
						"workToken":       "wt-expired",
						"newRefreshToken": "rt-2",
					},
				})
			} else {
				_ = json.MarshalWrite(w, map[string]any{
					"code": 0,
					"data": map[string]any{
						"workToken":       "wt-fresh",
						"newRefreshToken": "rt-3",
					},
				})
			}

		case walletHomePath:
			walletCalls++
			// Simulate 401 on first call to test automatic work-token replay
			if r.Header.Get("Authorization") == "Bearer wt-expired" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.MarshalWrite(w, map[string]any{
				"status_code": "0000",
				"data": map[string]any{
					"bankAccountShareList": []map[string]any{
						{"totalShare": "1200.50"},
						{"totalShare": "300.25"},
					},
				},
			})

		case holdingListPath:
			var body map[string]any
			_ = json.UnmarshalRead(r.Body, &body)
			cat := stringField(body, "shareCategory")
			switch cat {
			case "01":
				// Duplicate fundCode with non-combined record; combined record in cat 02 should win
				_ = json.MarshalWrite(w, map[string]any{
					"status_code": "0000",
					"data": map[string]any{
						"fundPositonCombinedList": []map[string]any{
							{
								"fundCode":    "001811",
								"fundName":    "中欧明睿新常态混合A",
								"combineFlag": "0",
								"totalAmount": "5000.00",
								"holdIncome":  "100.00",
								"holdVol":     "2500.00",
							},
						},
					},
				})
			case "02":
				_ = json.MarshalWrite(w, map[string]any{
					"status_code": "0000",
					"data": map[string]any{
						"fundPositonCombinedList": []map[string]any{
							{
								"fundCode":    "001811",
								"fundName":    "中欧明睿新常态混合A",
								"combineFlag": "1",
								"totalAmount": "12000.00",
								"holdIncome":  "2000.00",
								"holdVol":     "6000.00",
							},
							{
								"fundCode":    "000171",
								"fundName":    "易方达裕丰回报债券",
								"combineFlag": "1",
								"totalAmount": "5000.00",
								"holdIncome":  "500.00",
								"holdVol":     "2500.00",
							},
						},
					},
				})
			default:
				_ = json.MarshalWrite(w, map[string]any{
					"status_code": "0000",
					"data":        map[string]any{"fundPositonCombinedList": []any{}},
				})
			}

		case orderListPath:
			_ = json.MarshalWrite(w, map[string]any{
				"status_code": "0000",
				"data": map[string]any{
					"data": []map[string]any{
						{
							"appSheetSerialNo":  "ORD-1",
							"fundCode":          "001811",
							"fundName":          "中欧明睿新常态混合A",
							"confirmFlag":       2,
							"firstBusinessType": "buy",
							"subBusinessType":   "subscribe",
							"ndConfirmedvol":    "1000",
							"ndConfirmedamount": "2000",
							"fee":               "3.00",
							"confirmDate":       "20261220",
							"acceptTime":        "2026-12-19 14:30:00",
						},
						{
							"appSheetSerialNo":  "ORD-2",
							"fundCode":          "000171",
							"fundName":          "易方达裕丰回报债券",
							"confirmFlag":       2,
							"firstBusinessType": "dividend",
							"subBusinessType":   "cash_dividend",
							"ndConfirmedamount": "88.50",
							"confirmDate":       "20261221",
							"acceptTime":        "2026-12-21 09:00:00",
						},
						{
							"appSheetSerialNo":  "ORD-REINV-1",
							"fundCode":          "001811",
							"fundName":          "中欧明睿新常态混合A",
							"confirmFlag":       2,
							"firstBusinessType": "dividend",
							"subBusinessType":   "dividend_reinvestment",
							"ndConfirmedvol":    "50",
							"ndConfirmedamount": "100",
							"confirmDate":       "20261222",
							"acceptTime":        "2026-12-22 09:00:00",
						},
						{
							"appSheetSerialNo":  "ORD-3",
							"fundCode":          "001811",
							"fundName":          "中欧明睿新常态混合A",
							"confirmFlag":       1, // unconfirmed, must be skipped
							"firstBusinessType": "buy",
							"ndConfirmedvol":    "500",
							"ndConfirmedamount": "1000",
						},
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fixedNow := time.Date(2026, 12, 23, 15, 0, 0, 0, cstZone)
	client := New()
	client.gatewayURL = srv.URL
	client.apiBaseURL = srv.URL
	client.NowFunc = func() time.Time { return fixedNow }

	payload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, accountsync.Credentials{
		"refreshToken": "rt-1",
		"deviceInfo":   `{"device_type":"portfolio_management","uid":"u1"}`,
		"deviceHash":   "dh-1",
	}, "")
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if payload.PartialSnapshot {
		t.Fatalf("expected full snapshot, got warnings: %v", payload.Warnings)
	}
	if payload.UpdatedCredentials == nil || payload.UpdatedCredentials["refreshToken"] != "rt-3" {
		t.Fatalf("expected latest rotated refreshToken rt-3, got %+v", payload.UpdatedCredentials)
	}
	if walletCalls != 2 {
		t.Fatalf("expected 401 retry on wallet call (2 calls), got %d", walletCalls)
	}
	if len(payload.Positions) != 3 {
		t.Fatalf("expected 3 positions (wallet + 2 funds), got %d: %+v", len(payload.Positions), payload.Positions)
	}

	bySymbol := map[string]accountsync.SyncedPosition{}
	for _, p := range payload.Positions {
		key := p.Symbol
		if key == "" {
			key = p.Name
		}
		bySymbol[key] = p
	}

	walletPos := bySymbol["同花顺钱包"]
	if walletPos.AssetId != "cash" || !walletPos.Shares.Equal(decimal.RequireFromString("1500.75")) {
		t.Fatalf("unexpected wallet position: %+v", walletPos)
	}
	eqPos := bySymbol["001811.CNOF"]
	if eqPos.AssetId != "stocks" || !eqPos.Shares.Equal(decimal.RequireFromString("6000")) || !eqPos.Price.Equal(decimal.RequireFromString("2")) {
		t.Fatalf("unexpected equity fund position: %+v", eqPos)
	}
	bondPos := bySymbol["000171.CNOF"]
	if bondPos.AssetId != "bonds" || !bondPos.CostPrice.Equal(decimal.RequireFromString("1.8")) {
		t.Fatalf("unexpected bond fund position: %+v", bondPos)
	}

	if len(payload.Trades) != 2 {
		t.Fatalf("expected 2 trades (buy + dividend_reinvest), got %d: %+v", len(payload.Trades), payload.Trades)
	}
	if payload.Trades[0].ExternalID != "thsfund:order:ORD-1" || payload.Trades[0].Symbol != "001811.CNOF" || payload.Trades[0].Source != "" {
		t.Fatalf("unexpected buy trade: %+v", payload.Trades[0])
	}
	if payload.Trades[1].ExternalID != "thsfund:reinvest:ORD-REINV-1" || payload.Trades[1].Source != "dividend_reinvest" || !payload.Trades[1].Shares.Equal(decimal.NewFromInt(50)) || !payload.Trades[1].Price.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("unexpected reinvest trade: %+v", payload.Trades[1])
	}
	if len(payload.Dividends) != 2 {
		t.Fatalf("expected 2 dividends (cash + reinvest), got %d: %+v", len(payload.Dividends), payload.Dividends)
	}
	if payload.Dividends[0].ExternalID != "thsfund:div:ORD-2" || payload.Dividends[0].Type != "cash" || !payload.Dividends[0].GrossAmount.Equal(decimal.RequireFromString("88.50")) {
		t.Fatalf("unexpected cash dividend: %+v", payload.Dividends[0])
	}
	if payload.Dividends[1].ExternalID != "thsfund:div:reinvest:ORD-REINV-1" || payload.Dividends[1].Type != "reinvest" || !payload.Dividends[1].GrossAmount.Equal(decimal.NewFromInt(100)) || !payload.Dividends[1].ReinvestmentPrice.Equal(decimal.NewFromInt(2)) || !payload.Dividends[1].ReinvestedShares.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("unexpected reinvest dividend: %+v", payload.Dividends[1])
	}
	if !strings.Contains(payload.NextCursor, "20261223") {
		t.Fatalf("expected cursor to advance to 20261223, got %q", payload.NextCursor)
	}
}

func TestSyncPartialSnapshotOnCategoryFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case workTokenPath:
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{"workToken": "wt-ok"},
			})
		case walletHomePath:
			_ = json.MarshalWrite(w, map[string]any{
				"status_code": "0000",
				"data":        map[string]any{"bankAccountShareList": []any{}},
			})
		case holdingListPath:
			var body map[string]any
			_ = json.UnmarshalRead(r.Body, &body)
			if stringField(body, "shareCategory") == "03" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("upstream error"))
				return
			}
			_ = json.MarshalWrite(w, map[string]any{
				"status_code": "0000",
				"data":        map[string]any{"fundPositonCombinedList": []any{}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := New()
	client.gatewayURL = srv.URL
	client.apiBaseURL = srv.URL

	payload, err := client.Sync(context.Background(), models.AccountSyncModeSnapshot, accountsync.Credentials{
		"refreshToken": "rt-1",
		"deviceInfo":   `{"device_type":"portfolio_management","uid":"u1"}`,
		"deviceHash":   "dh-1",
	}, "")
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if !payload.PartialSnapshot || len(payload.Warnings) == 0 {
		t.Fatalf("expected PartialSnapshot=true with warning, got %+v", payload)
	}
}

func TestClassifyFundAssetID(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"易方达货币A", models.AssetCash},
		{"华宝现金添益货币", models.AssetCash},
		{"天弘余额宝货币", models.AssetCash},
		{"嘉实活期宝", models.AssetCash},
		{"华安黄金ETF联接A", models.AssetCommodities},
		{"华宝黄金ETF联接A", models.AssetCommodities},
		{"易方达纯债债券A", models.AssetBonds},
		{"宝盈盈泰纯债债券A", models.AssetBonds},
		{"华夏越秀高速REIT", models.AssetRealEstate},
		{"中金普洛斯不动产基金", models.AssetRealEstate},
		{"沪深300ETF联接A", models.AssetStocks},
		{"华宝中证医疗ETF联接A", models.AssetStocks},
		{"宝盈人工智能主题股票A", models.AssetStocks},
		{"华夏国证自由现金流ETF联接A", models.AssetStocks},
		{"易方达中证现金流指数A", models.AssetStocks},
	}
	for _, tc := range cases {
		if got := classifyFundAssetID(tc.name); got != tc.want {
			t.Errorf("classifyFundAssetID(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBuildFundPosition_PendingSubscriptionHasNoMarketSymbol(t *testing.T) {
	pos, ok := buildFundPosition("110011", map[string]any{
		"fundName":    "易方达中小盘混合",
		"totalAmount": "1000.00",
		"holdVol":     "0",
	})
	if !ok {
		t.Fatal("expected pending subscription position")
	}
	if pos.Symbol != "" || pos.Market != "" {
		t.Fatalf("expected empty Symbol/Market for pending subscription to prevent NAV multiplication, got symbol=%q market=%q", pos.Symbol, pos.Market)
	}
	if !pos.Shares.Equal(decimal.NewFromInt(1000)) || !pos.Price.Equal(decimal.NewFromInt(1)) || !pos.CostPrice.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("unexpected pending subscription amounts: %+v", pos)
	}

	confirmed, ok := buildFundPosition("110011", map[string]any{
		"fundName":    "易方达中小盘混合",
		"totalAmount": "4400.00",
		"holdVol":     "1000",
		"holdIncome":  "400.00",
	})
	if !ok {
		t.Fatal("expected confirmed position")
	}
	if confirmed.Symbol != "110011.CNOF" || confirmed.Market != "FUND" {
		t.Fatalf("unexpected confirmed symbol/market: %+v", confirmed)
	}
	if !confirmed.Price.Equal(decimal.RequireFromString("4.4")) || !confirmed.CostPrice.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("unexpected confirmed price/costPrice: %+v", confirmed)
	}
}

func TestPostGatewayJSON_EnvelopeHandling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/msg-in-data":
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"status":  "WAITING",
					"message": "请使用手机扫码",
				},
			})
		case "/outer-error-masked":
			_ = json.MarshalWrite(w, map[string]any{
				"code":    500,
				"message": "outer failure",
				"data": map[string]any{
					"code": 0,
					"data": map[string]any{"ok": true},
				},
			})
		case "/nested-ok":
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"code": 0,
					"data": map[string]any{"workToken": "wt-nested"},
				},
			})
		case "/nested-err":
			_ = json.MarshalWrite(w, map[string]any{
				"code": 0,
				"data": map[string]any{
					"code":    1001,
					"message": "inner failure",
				},
			})
		}
	}))
	defer srv.Close()

	c := New()
	c.gatewayURL = srv.URL

	data, err := c.postGatewayJSON(context.Background(), "/msg-in-data", map[string]any{})
	if err != nil {
		t.Fatalf("expected /msg-in-data to succeed without false unwrap, got %v", err)
	}
	if stringField(data, "status") != "WAITING" || stringField(data, "message") != "请使用手机扫码" {
		t.Fatalf("unexpected /msg-in-data payload: %+v", data)
	}

	if _, err := c.postGatewayJSON(context.Background(), "/outer-error-masked", map[string]any{}); err == nil || !strings.Contains(err.Error(), "outer failure") {
		t.Fatalf("expected outer error preserved, got %v", err)
	}

	nestedData, err := c.postGatewayJSON(context.Background(), "/nested-ok", map[string]any{})
	if err != nil || stringField(nestedData, "workToken") != "wt-nested" {
		t.Fatalf("expected nested envelope unwrapped, got data=%+v err=%v", nestedData, err)
	}

	if _, err := c.postGatewayJSON(context.Background(), "/nested-err", map[string]any{}); err == nil || !strings.Contains(err.Error(), "inner failure") {
		t.Fatalf("expected inner error returned, got %v", err)
	}
}
