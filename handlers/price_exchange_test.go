package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
)

type priceExchangeStubSource struct {
	name       string
	markets    []string
	lastSymbol string
	lastMarket string
	lastPair   string
	quote      *marketsource.Quote
	rate       decimal.Decimal
	err        error
}

func (s *priceExchangeStubSource) Name() string               { return s.name }
func (s *priceExchangeStubSource) SupportedMarkets() []string { return s.markets }
func (s *priceExchangeStubSource) FetchQuote(symbol, market string) (*marketsource.Quote, error) {
	s.lastSymbol = symbol
	s.lastMarket = market
	if s.err != nil {
		return nil, s.err
	}
	return s.quote, nil
}
func (s *priceExchangeStubSource) FetchExchangeRate(pair string) (decimal.Decimal, error) {
	s.lastPair = pair
	if s.err != nil {
		return decimal.Zero, s.err
	}
	return s.rate, nil
}

func TestGetPrice(t *testing.T) {
	t.Run("empty symbol returns 400", func(t *testing.T) {
		router := marketsource.NewRouter(nil, nil)
		t.Cleanup(router.Close)

		c := app.NewContext(1)
		c.Request.SetRequestURI("/api/price/")
		GetPrice(router)(context.Background(), c)

		if c.Response.StatusCode() != 400 {
			t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		if !strings.Contains(string(c.Response.Body()), "股票代码不能为空") {
			t.Fatalf("unexpected error body: %s", c.Response.Body())
		}
	})

	t.Run("normalizes US symbol for unauthenticated and authenticated requests", func(t *testing.T) {
		for _, authed := range []bool{false, true} {
			name := "unauth"
			if authed {
				name = "auth"
			}
			t.Run(name, func(t *testing.T) {
				src := &priceExchangeStubSource{
					name:    "eastmoney",
					markets: []string{"US"},
					quote: &marketsource.Quote{
						Symbol:   "AAPL.US",
						Name:     "Apple Inc.",
						Price:    decimal.RequireFromString("210.25"),
						Currency: "USD",
					},
				}
				router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{"eastmoney": src})
				t.Cleanup(router.Close)

				c := app.NewContext(1)
				c.Params = param.Params{{Key: "symbol", Value: "aapl"}}
				c.Request.SetRequestURI("/api/price/aapl?market=US")
				if authed {
					c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
						UserID:   uuid.New(),
						Username: "tester",
						Role:     "user",
					})
				}

				GetPrice(router)(context.Background(), c)

				if c.Response.StatusCode() != 200 {
					t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
				}
				if src.lastSymbol != "AAPL.US" || src.lastMarket != "US" {
					t.Fatalf("expected normalized AAPL.US / US, got symbol=%q market=%q", src.lastSymbol, src.lastMarket)
				}
				var got marketsource.Quote
				if err := json.Unmarshal(c.Response.Body(), &got); err != nil {
					t.Fatal(err)
				}
				if got.Symbol != "AAPL.US" || !got.Price.Equal(decimal.RequireFromString("210.25")) {
					t.Fatalf("unexpected quote response: %+v", got)
				}
			})
		}
	})

	t.Run("router error returns sanitized 500", func(t *testing.T) {
		src := &priceExchangeStubSource{
			name:    "eastmoney",
			markets: []string{"US"},
			err:     errors.New("secret-upstream-token-leak"),
		}
		router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{"eastmoney": src})
		t.Cleanup(router.Close)

		c := app.NewContext(1)
		c.Params = param.Params{{Key: "symbol", Value: "AAPL.US"}}
		c.Request.SetRequestURI("/api/price/AAPL.US?market=US")

		GetPrice(router)(context.Background(), c)

		if c.Response.StatusCode() != 500 {
			t.Fatalf("expected 500, got %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		body := string(c.Response.Body())
		if strings.Contains(body, "secret-upstream-token-leak") || !strings.Contains(body, internalServerErrorMsg) {
			t.Fatalf("expected sanitized 500 error, got: %s", body)
		}
	})
}

func TestGetExchange(t *testing.T) {
	t.Run("empty pair returns 400", func(t *testing.T) {
		router := marketsource.NewRouter(nil, nil)
		t.Cleanup(router.Close)

		c := app.NewContext(1)
		c.Request.SetRequestURI("/api/exchange/")
		GetExchange(router)(context.Background(), c)

		if c.Response.StatusCode() != 400 {
			t.Fatalf("expected 400, got %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		if !strings.Contains(string(c.Response.Body()), "货币对不能为空") {
			t.Fatalf("unexpected error body: %s", c.Response.Body())
		}
	})

	t.Run("success returns rate", func(t *testing.T) {
		src := &priceExchangeStubSource{
			name:    "sina",
			markets: []string{"EXCHANGE"},
			rate:    decimal.RequireFromString("7.25"),
		}
		router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{"sina": src})
		t.Cleanup(router.Close)

		c := app.NewContext(1)
		c.Params = param.Params{{Key: "pair", Value: "USDCNY"}}
		c.Request.SetRequestURI("/api/exchange/USDCNY")
		c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
			UserID:   uuid.New(),
			Username: "tester",
			Role:     "user",
		})

		GetExchange(router)(context.Background(), c)

		if c.Response.StatusCode() != 200 {
			t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		if src.lastPair != "USDCNY" {
			t.Fatalf("expected pair USDCNY, got %q", src.lastPair)
		}
		var resp map[string]decimal.Decimal
		if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
			t.Fatal(err)
		}
		if !resp["rate"].Equal(decimal.RequireFromString("7.25")) {
			t.Fatalf("expected rate 7.25, got %s", resp["rate"])
		}
	})

	t.Run("router error returns sanitized 500", func(t *testing.T) {
		src := &priceExchangeStubSource{
			name:    "sina",
			markets: []string{"EXCHANGE"},
			err:     errors.New("secret-fx-credential-leak"),
		}
		router := marketsource.NewRouter(nil, map[string]marketsource.MarketSource{"sina": src})
		t.Cleanup(router.Close)

		c := app.NewContext(1)
		c.Params = param.Params{{Key: "pair", Value: "USDCNY"}}
		c.Request.SetRequestURI("/api/exchange/USDCNY")

		GetExchange(router)(context.Background(), c)

		if c.Response.StatusCode() != 500 {
			t.Fatalf("expected 500, got %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		body := string(c.Response.Body())
		if strings.Contains(body, "secret-fx-credential-leak") || !strings.Contains(body, internalServerErrorMsg) {
			t.Fatalf("expected sanitized 500 error, got: %s", body)
		}
	})
}
