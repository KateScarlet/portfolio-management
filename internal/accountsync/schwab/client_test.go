package schwab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"portfolio-management/internal/accountsync"
	"portfolio-management/models"

	"github.com/shopspring/decimal"
)

func TestClient_OAuthAndSync(t *testing.T) {
	const (
		appKey       = "schwab-app-key"
		appSecret    = "schwab-app-secret"
		accountHash  = "HASH_ACCOUNT_1"
		initialRT    = "rt-initial-1"
		rotatedRT    = "rt-rotated-2"
		freshAccessT = "at-fresh-2"
	)

	fixedNow := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var redirectURI string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/oauth/token":
			if r.Header.Get("Authorization") != basicAuthHeader(appKey, appSecret) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
				return
			}
			_ = r.ParseForm()
			switch r.Form.Get("grant_type") {
			case "authorization_code":
				if r.Form.Get("code") != "C0.testcode123" || r.Form.Get("redirect_uri") != redirectURI {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
					return
				}
				_, _ = w.Write([]byte(`{"access_token":"at-initial","refresh_token":"` + initialRT + `","expires_in":1800}`))
			case "refresh_token":
				if r.Form.Get("refresh_token") != initialRT {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token expired"}`))
					return
				}
				_, _ = w.Write([]byte(`{"access_token":"` + freshAccessT + `","refresh_token":"` + rotatedRT + `","expires_in":1800}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		case "/trader/v1/accounts/accountNumbers":
			if r.Header.Get("Authorization") != "Bearer "+freshAccessT {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`[
				{"accountNumber":"11112222","hashValue":"OTHER_HASH"},
				{"accountNumber":"88885678","hashValue":"` + accountHash + `"}
			]`))
		case "/trader/v1/accounts/" + accountHash:
			_, _ = w.Write([]byte(`{
				"securitiesAccount": {
					"accountNumber": "88885678",
					"currentBalances": {"cashBalance": 1500.25},
					"positions": [
						{
							"longQuantity": 10,
							"shortQuantity": 0,
							"averagePrice": 450.5,
							"marketValue": 5000,
							"instrument": {"assetType": "ETF", "symbol": "VOO", "description": "Vanguard S&P 500 ETF"}
						}
					]
				}
			}`))
		case "/trader/v1/accounts/" + accountHash + "/transactions":
			switch r.URL.Query().Get("types") {
			case "TRADE":
				_, _ = w.Write([]byte(`[
					{
						"activityId": 90001,
						"time": "2026-12-01T15:30:00Z",
						"type": "TRADE",
						"netAmount": -4505.50,
						"transferItems": [
							{"instrument": {"assetType": "ETF", "symbol": "VOO", "description": "Vanguard S&P 500 ETF"}, "amount": 10, "price": 450.5, "cost": 4505},
							{"instrument": {"assetType": "CURRENCY", "symbol": "CURRENCY_USD"}, "feeType": "COMMISSION", "cost": -0.50}
						]
					}
				]`))
			case "DIVIDEND_OR_INTEREST":
				_, _ = w.Write([]byte(`[
					{
						"activityId": 90002,
						"time": "2026-12-15T12:00:00Z",
						"type": "DIVIDEND_OR_INTEREST",
						"description": "QUALIFIED DIVIDEND VOO",
						"netAmount": 16.40,
						"transferItems": [
							{"instrument": {"assetType": "ETF", "symbol": "VOO"}}
						]
					}
				]`))
			default:
				_, _ = w.Write([]byte(`[]`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	redirectURI = srv.URL + "/callback"

	client := &Client{
		HTTPClient: srv.Client(),
		NowFunc:    func() time.Time { return fixedNow },
		baseURL:    srv.URL,
	}

	baseCreds := accountsync.Credentials{
		"appKey":        appKey,
		"appSecret":     appSecret,
		"redirectUri":   redirectURI,
		"accountNumber": "5678",
	}

	authURL, err := client.BuildAuthURL(baseCreds)
	if err != nil {
		t.Fatalf("BuildAuthURL failed: %v", err)
	}
	if !strings.Contains(authURL, "client_id="+appKey) || !strings.Contains(authURL, "redirect_uri=") {
		t.Fatalf("unexpected authURL: %s", authURL)
	}

	callbackSample := redirectURI + "?code=C0.testcode123&session=xyz"
	exchanged, err := client.ExchangeCode(context.Background(), baseCreds, callbackSample)
	if err != nil {
		t.Fatalf("ExchangeCode failed: %v", err)
	}
	if exchanged["refreshToken"] != initialRT || exchanged["accessToken"] != "at-initial" {
		t.Fatalf("unexpected exchanged creds: %+v", exchanged)
	}

	// Expire accessToken to verify automatic refresh + token rotation write-back.
	exchanged["accessTokenExpiresAt"] = fixedNow.Add(-time.Minute).Format(time.RFC3339)

	payload, err := client.Sync(context.Background(), models.AccountSyncModeTransactions, exchanged, "")
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	if payload.UpdatedCredentials == nil || payload.UpdatedCredentials["refreshToken"] != rotatedRT || payload.UpdatedCredentials["accessToken"] != freshAccessT {
		t.Fatalf("expected rotated OAuth credentials to be returned, got: %+v", payload.UpdatedCredentials)
	}

	// Positions: VOO.US + USD 现金
	if len(payload.Positions) != 2 {
		t.Fatalf("expected 2 positions (VOO + cash), got %d: %+v", len(payload.Positions), payload.Positions)
	}
	var voo, cash accountsync.SyncedPosition
	for _, p := range payload.Positions {
		if p.Symbol == "VOO.US" {
			voo = p
		} else if p.AssetId == "cash" {
			cash = p
		}
	}
	if !voo.Shares.Equal(decimal.RequireFromString("10")) || !voo.Price.Equal(decimal.RequireFromString("500")) || !voo.CostPrice.Equal(decimal.RequireFromString("450.5")) {
		t.Fatalf("unexpected VOO position: %+v", voo)
	}
	if !cash.Shares.Equal(decimal.RequireFromString("1500.25")) || cash.Currency != "USD" {
		t.Fatalf("unexpected cash position: %+v", cash)
	}

	// Trades & Dividends
	if len(payload.Trades) != 1 || payload.Trades[0].ExternalID != "schwab:tx:90001" || !payload.Trades[0].Fee.Equal(decimal.RequireFromString("0.5")) {
		t.Fatalf("unexpected trades: %+v", payload.Trades)
	}
	if len(payload.Dividends) != 1 || payload.Dividends[0].ExternalID != "schwab:div:90002" || !payload.Dividends[0].GrossAmount.Equal(decimal.RequireFromString("16.4")) {
		t.Fatalf("unexpected dividends: %+v", payload.Dividends)
	}
	if payload.NextCursor == "" {
		t.Fatalf("expected NextCursor to be set")
	}
	if cur := parseSyncCursor(payload.NextCursor); cur.TxLastMs < fixedNow.UnixMilli() {
		t.Fatalf("expected NextCursor TxLastMs >= %d, got %d", fixedNow.UnixMilli(), cur.TxLastMs)
	}
}
