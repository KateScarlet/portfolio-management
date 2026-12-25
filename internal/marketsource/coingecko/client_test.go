package coingecko

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shopspring/decimal"
	"resty.dev/v3"

	"portfolio-management/internal/marketsource"
)

type rewriteRoundTripper struct {
	target *url.URL
	rt     http.RoundTripper
}

func (r rewriteRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = r.target.Scheme
	clone.URL.Host = r.target.Host
	return r.rt.RoundTrip(clone)
}

func setTestHTTPClient(t *testing.T, srv *httptest.Server) {
	t.Helper()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	prev := httpClient
	httpClient = resty.New().
		SetRetryCount(0).
		SetTransport(rewriteRoundTripper{target: target, rt: srv.Client().Transport})
	t.Cleanup(func() { httpClient = prev })
}

func TestClient_MetadataAndUnsupportedExchangeRate(t *testing.T) {
	c := &Client{}
	if c.Name() != "CoinGecko" {
		t.Fatalf("expected name CoinGecko, got %q", c.Name())
	}
	markets := c.SupportedMarkets()
	if len(markets) != 1 || markets[0] != "CRYPTO" {
		t.Fatalf("expected supported markets [CRYPTO], got %v", markets)
	}
	rate, err := c.FetchExchangeRate("USDCNY")
	if !errors.Is(err, marketsource.ErrNotSupported) {
		t.Fatalf("expected ErrNotSupported, got %v", err)
	}
	if !rate.IsZero() {
		t.Fatalf("expected zero rate, got %s", rate)
	}
}

func TestClient_FetchQuote_NotInitialized(t *testing.T) {
	prev := httpClient
	httpClient = nil
	t.Cleanup(func() { httpClient = prev })

	c := &Client{}
	_, err := c.FetchQuote("BTC.CC", "CRYPTO")
	if err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("expected not initialized error, got %v", err)
	}
}

func TestClient_FetchQuote_Success(t *testing.T) {
	var gotPath, gotIDs, gotVS string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotIDs = r.URL.Query().Get("ids")
		gotVS = r.URL.Query().Get("vs_currencies")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"bitcoin":{"usd":65432.5}}`))
	}))
	defer srv.Close()
	setTestHTTPClient(t, srv)

	c := &Client{}
	q, err := c.FetchQuote("btc.CC", "CRYPTO")
	if err != nil {
		t.Fatalf("FetchQuote failed: %v", err)
	}
	if gotPath != "/api/v3/simple/price" || gotIDs != "bitcoin" || gotVS != "usd" {
		t.Fatalf("unexpected request: path=%q ids=%q vs_currencies=%q", gotPath, gotIDs, gotVS)
	}
	wantPrice := decimal.RequireFromString("65432.5")
	if q.Symbol != "btc.CC" || q.Name != "BTC" {
		t.Fatalf("unexpected symbol/name: symbol=%q name=%q", q.Symbol, q.Name)
	}
	if !q.Price.Equal(wantPrice) || !q.OriginalPrice.Equal(wantPrice) {
		t.Fatalf("unexpected price: price=%s orig=%s", q.Price, q.OriginalPrice)
	}
	if q.Currency != "USD" || q.OriginalCurrency != "USD" {
		t.Fatalf("unexpected currency: cur=%q orig=%q", q.Currency, q.OriginalCurrency)
	}
}

func TestClient_FetchQuote_Errors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{name: "rate limited 429", status: http.StatusTooManyRequests, body: `{}`, wantErr: "status 429"},
		{name: "server error 500", status: http.StatusInternalServerError, body: `{}`, wantErr: "status 500"},
		{name: "missing coin id", status: http.StatusOK, body: `{"ethereum":{"usd":3000}}`, wantErr: "no data"},
		{name: "missing usd key", status: http.StatusOK, body: `{"bitcoin":{"eur":60000}}`, wantErr: "invalid price"},
		{name: "zero price", status: http.StatusOK, body: `{"bitcoin":{"usd":0}}`, wantErr: "invalid price"},
		{name: "negative price", status: http.StatusOK, body: `{"bitcoin":{"usd":-10}}`, wantErr: "invalid price"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			setTestHTTPClient(t, srv)

			c := &Client{}
			_, err := c.FetchQuote("BTC.CC", "CRYPTO")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

type trackingBody struct {
	io.ReadCloser
	closed *atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return b.ReadCloser.Close()
}

type bodyTrackingRoundTripper struct {
	target *url.URL
	rt     http.RoundTripper
	closed *atomic.Bool
}

func (r bodyTrackingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = r.target.Scheme
	clone.URL.Host = r.target.Host
	resp, err := r.rt.RoundTrip(clone)
	if err == nil && resp != nil && resp.Body != nil {
		resp.Body = &trackingBody{ReadCloser: resp.Body, closed: r.closed}
	}
	return resp, err
}

func TestClient_FetchQuote_ClosesBodyOnJSONErrorAndNoContent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{name: "429 json error", status: http.StatusTooManyRequests, body: `{"status":{"error_code":429}}`},
		{name: "500 json error", status: http.StatusInternalServerError, body: `{"error":"internal"}`},
		{name: "204 no content", status: http.StatusNoContent, body: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.body != "" {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(tc.status)
				if tc.body != "" {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer srv.Close()

			target, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			var closed atomic.Bool
			prev := httpClient
			httpClient = resty.New().
				SetRetryCount(0).
				SetTransport(bodyTrackingRoundTripper{target: target, rt: srv.Client().Transport, closed: &closed})
			t.Cleanup(func() { httpClient = prev })

			c := &Client{}
			if _, err := c.FetchQuote("BTC.CC", "CRYPTO"); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !closed.Load() {
				t.Fatalf("expected response body to be closed on %s", tc.name)
			}
		})
	}
}
