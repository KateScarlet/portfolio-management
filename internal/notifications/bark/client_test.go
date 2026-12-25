package bark

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"portfolio-management/internal/notifications"
)

func TestNewClient_ValidationAndNormalization(t *testing.T) {
	if _, err := NewClient("", ""); err == nil || !strings.Contains(err.Error(), "device key") {
		t.Fatalf("expected device key error, got %v", err)
	}

	cDefault, err := NewClient("key-1", "")
	if err != nil {
		t.Fatalf("NewClient default URL failed: %v", err)
	}
	if cDefault.serverURL != defaultServerURL {
		t.Fatalf("expected default serverURL %q, got %q", defaultServerURL, cDefault.serverURL)
	}

	cTrimmed, err := NewClient("key-2", "https://bark.example.com///")
	if err != nil {
		t.Fatalf("NewClient custom URL failed: %v", err)
	}
	if cTrimmed.serverURL != "https://bark.example.com" {
		t.Fatalf("expected trimmed serverURL, got %q", cTrimmed.serverURL)
	}
}

func TestClient_SendNotificationAndTestConnection(t *testing.T) {
	allowUnsafeTargetsForTest = true
	t.Cleanup(func() { allowUnsafeTargetsForTest = false })

	t.Run("success payload", func(t *testing.T) {
		var gotMethod, gotPath, gotContentType string
		var gotPayload pushRequest
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotContentType = r.Header.Get("Content-Type")
			if err := json.UnmarshalRead(r.Body, &gotPayload); err != nil {
				t.Errorf("failed to decode request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		}))
		defer srv.Close()

		c, err := NewClient("dev-key", srv.URL+"/")
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SendNotification("提醒", "内容", "组名"); err != nil {
			t.Fatalf("SendNotification failed: %v", err)
		}
		if gotMethod != http.MethodPost || gotPath != "/push" || gotContentType != "application/json" {
			t.Fatalf("unexpected request: method=%s path=%s content-type=%s", gotMethod, gotPath, gotContentType)
		}
		if gotPayload.DeviceKey != "dev-key" || gotPayload.Title != "提醒" || gotPayload.Body != "内容" || gotPayload.Group != "组名" {
			t.Fatalf("unexpected payload: %+v", gotPayload)
		}

		if err := TestConnection("dev-key", srv.URL); err != nil {
			t.Fatalf("TestConnection failed: %v", err)
		}
		if gotPayload.Title != "连接测试" || gotPayload.Body != "Bark 通知已连接成功！" || gotPayload.Group != "portfolio" {
			t.Fatalf("unexpected TestConnection payload: %+v", gotPayload)
		}
	})

	t.Run("api error code", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"code":400,"message":"bad device key"}`))
		}))
		defer srv.Close()

		c, err := NewClient("bad-key", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SendNotification("t", "b", ""); err == nil || !strings.Contains(err.Error(), "bad device key") {
			t.Fatalf("expected API error containing bad device key, got %v", err)
		}
	})

	t.Run("malformed json response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer srv.Close()

		c, err := NewClient("dev-key", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SendNotification("t", "b", ""); err == nil || !strings.Contains(err.Error(), "failed to parse response") {
			t.Fatalf("expected parse error, got %v", err)
		}
	})

	t.Run("test connection empty key", func(t *testing.T) {
		if err := TestConnection("", "https://example.com"); err == nil {
			t.Fatal("expected error for empty device key")
		}
	})

	t.Run("blocks 302 redirect", func(t *testing.T) {
		redirected := false
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			redirected = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		}))
		defer target.Close()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL+"/secret", http.StatusFound)
		}))
		defer srv.Close()

		c, err := NewClient("dev-key", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SendNotification("t", "b", ""); err == nil || !errors.Is(err, errRedirectBlocked) {
			t.Fatalf("expected redirect blocked error, got %v", err)
		}
		if redirected {
			t.Fatal("redirect target must never be requested")
		}
	})

	t.Run("rejects oversized response body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(bytes.Repeat([]byte("a"), maxResponseBodyBytes+1024))
		}))
		defer srv.Close()

		c, err := NewClient("dev-key", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SendNotification("t", "b", ""); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
			t.Fatalf("expected response size limit error, got %v", err)
		}
	})
}

func TestValidateServerURL_BlocksSSRFAndPathTricks(t *testing.T) {
	cases := []struct {
		scheme string
		host   string
		suffix string
	}{
		{"ftp", "bark.example.com", ""},
		{"http", "127.0.0.1:8080", ""},
		{"http", "localhost:8080", ""},
		{"http", "sub.localhost", ""},
		{"http", "169.254.169.254", ""},
		{"http", "10.0.0.1", ""},
		{"http", "172.16.0.1", ""},
		{"http", "192.168.1.1", ""},
		{"http", "100.64.0.1", ""},
		{"http", "[::1]:8080", ""},
		{"http", "[::ffff:127.0.0.1]:8080", ""},
		{"https", "user:pass@bark.example.com", ""},
		{"https", "bark.example.com", "/admin?x=1"},
		{"https", "bark.example.com", "/admin?"},
		{"https", "bark.example.com", "/admin#frag"},
		{"https", "bark.example.com", "/admin#"},
		{"https", "bark.example.com", "/../secret"},
	}
	for _, tc := range cases {
		raw := tc.scheme + "://" + tc.host + tc.suffix
		if _, err := NewClient("dev-key", raw); err == nil || !errors.Is(err, ErrInvalidServerURL) {
			t.Errorf("expected ErrInvalidServerURL for %q, got %v", raw, err)
		}
	}
}

func TestFormatBodies(t *testing.T) {
	priceBody := FormatPriceAlertBody([]notifications.PriceAlert{
		{Arrow: "📈", Name: "苹果", Symbol: "AAPL.US", Price: "200.50", ChangePct: "+5.2"},
		{Arrow: "📉", Name: "腾讯", Symbol: "0700.HK", Price: "400.00", ChangePct: "-3.1"},
	})
	wantPrice := "📈 苹果 (AAPL.US)\n当前价: 200.50 | 涨跌: +5.2%\n\n📉 腾讯 (0700.HK)\n当前价: 400.00 | 涨跌: -3.1%"
	if priceBody != wantPrice {
		t.Fatalf("unexpected price alert body:\ngot:  %q\nwant: %q", priceBody, wantPrice)
	}

	driftBody := FormatDriftAlertBody([]notifications.DriftAlert{
		{AssetName: "股票", Pct: "65.0", Target: "60.0", Diff: "+5.0"},
		{AssetName: "债券", Pct: "35.0", Target: "40.0", Diff: "-5.0"},
	})
	wantDrift := "当前资产配置:\n股票: 65.0% (目标 60.0%, 偏离 +5.0%)\n债券: 35.0% (目标 40.0%, 偏离 -5.0%)"
	if driftBody != wantDrift {
		t.Fatalf("unexpected drift alert body:\ngot:  %q\nwant: %q", driftBody, wantDrift)
	}

	defaultSymSummary := FormatSummaryBody("", notifications.SummaryData{
		Date:      "2026-12-25",
		Total:     "10000",
		Principal: "9000",
		Assets: []notifications.SummaryAsset{
			{
				Name:  "股票",
				Pct:   "100.0",
				Value: "10000",
				Holdings: []notifications.SummaryHolding{
					{Name: "沪深300ETF", Pct: "100.0", Value: "10000"},
				},
			},
		},
	})
	for _, want := range []string{"📊 投资组合摘要 — 2026-12-25", "总资产: ¥10000", "累计投入: ¥9000", "股票  100.0%  ¥10000", "  · 沪深300ETF  100.0%  ¥10000"} {
		if !strings.Contains(defaultSymSummary, want) {
			t.Fatalf("expected summary to contain %q, got:\n%s", want, defaultSymSummary)
		}
	}
	if strings.Contains(defaultSymSummary, "累计收益:") {
		t.Fatalf("expected empty PnL to be omitted, got:\n%s", defaultSymSummary)
	}

	richSummary := FormatSummaryBody("主组合", notifications.SummaryData{
		Date:           "2026-12-25",
		CurrencySymbol: "$",
		Total:          "12000",
		Principal:      "10000",
		PnL:            "+20.0",
		Assets: []notifications.SummaryAsset{
			{
				Name:  "股票",
				Pct:   "100.0",
				Value: "12000",
				Holdings: []notifications.SummaryHolding{
					{Name: "AAPL", Pct: "100.0", Value: "12000", PnL: "+20.0"},
				},
			},
		},
	})
	for _, want := range []string{"📊 投资组合摘要 — 主组合 — 2026-12-25", "总资产: $12000", "累计收益: +20.0%", "  · AAPL  100.0%  $12000  +20.0%"} {
		if !strings.Contains(richSummary, want) {
			t.Fatalf("expected rich summary to contain %q, got:\n%s", want, richSummary)
		}
	}
}

func TestChannel_PureHelpers(t *testing.T) {
	ch := NewChannel(nil)
	if ch.Name() != "bark" {
		t.Fatalf("expected channel name bark, got %q", ch.Name())
	}
	if !ch.IsPriceAlertEnabled(map[string]string{}) || ch.IsPriceAlertEnabled(map[string]string{"barkPriceAlert": "false"}) || !ch.IsPriceAlertEnabled(map[string]string{"barkPriceAlert": "true"}) {
		t.Fatal("unexpected IsPriceAlertEnabled behavior")
	}
	if !ch.IsDriftAlertEnabled(map[string]string{}) || ch.IsDriftAlertEnabled(map[string]string{"barkDriftAlert": "false"}) || !ch.IsDriftAlertEnabled(map[string]string{"barkDriftAlert": "true"}) {
		t.Fatal("unexpected IsDriftAlertEnabled behavior")
	}
	if got := ch.PriceThreshold(map[string]string{}); !got.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected default threshold 5, got %s", got)
	}
	if got := ch.PriceThreshold(map[string]string{"barkPriceThreshold": "3.5"}); !got.Equal(decimal.RequireFromString("3.5")) {
		t.Fatalf("expected threshold 3.5, got %s", got)
	}
}
