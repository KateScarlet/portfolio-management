package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

func (c *Client) FetchHoldings(ctx context.Context, portfolioID, currency string) ([]MergedHolding, error) {
	q := url.Values{}
	q.Set("merge", "true")
	if currency != "" {
		q.Set("currency", currency)
	}
	var resp []MergedHolding
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/holdings?%s", portfolioID, q.Encode()), nil, &resp)
	return resp, err
}

func (c *Client) CreateHolding(ctx context.Context, portfolioID string, h Holding) (Holding, error) {
	var resp Holding
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/holdings", portfolioID), h, &resp)
	return resp, err
}

func (c *Client) UpdateHolding(ctx context.Context, portfolioID, holdingID string, updates map[string]any) (Holding, error) {
	var resp Holding
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/api/portfolios/%s/holdings/%s", portfolioID, holdingID), updates, &resp)
	return resp, err
}

func (c *Client) DeleteHolding(ctx context.Context, portfolioID, holdingID string) error {
	var resp SuccessResponse
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/portfolios/%s/holdings/%s", portfolioID, holdingID), nil, &resp)
}

func (c *Client) SellHolding(ctx context.Context, portfolioID, holdingID string, req SellHoldingRequest) (SellHoldingResponse, error) {
	var resp SellHoldingResponse
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/holdings/%s/sell", portfolioID, holdingID), req, &resp)
	return resp, err
}

func (c *Client) DeleteLot(ctx context.Context, portfolioID, holdingID, lotID string) (Holding, error) {
	var resp Holding
	err := c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/portfolios/%s/holdings/%s/lots/%s", portfolioID, holdingID, lotID), nil, &resp)
	return resp, err
}

func (c *Client) RecordDividend(ctx context.Context, portfolioID string, req RecordDividendRequest) (Dividend, error) {
	var resp Dividend
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/dividends", portfolioID), req, &resp)
	return resp, err
}

func (c *Client) FetchAvailableFunds(ctx context.Context, portfolioID string) ([]AvailableFund, error) {
	var resp []AvailableFund
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/funds", portfolioID), nil, &resp)
	return resp, err
}

func (c *Client) FetchFundPrincipal(ctx context.Context, portfolioID string) ([]AvailableFund, error) {
	var resp []AvailableFund
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/funds/principal", portfolioID), nil, &resp)
	return resp, err
}

func (c *Client) TransferInFunds(ctx context.Context, portfolioID, currency, amount, note string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/funds/transfer-in", portfolioID), map[string]string{
		"currency": currency,
		"amount":   amount,
		"note":     note,
	}, nil)
}

func (c *Client) TransferOutFunds(ctx context.Context, portfolioID, currency, amount, note string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/funds/transfer-out", portfolioID), map[string]string{
		"currency": currency,
		"amount":   amount,
		"note":     note,
	}, nil)
}

func (c *Client) TransferBetweenFunds(ctx context.Context, portfolioID, currency, amount, targetPortfolioID, note string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/funds/transfer", portfolioID), map[string]string{
		"currency":          currency,
		"amount":            amount,
		"targetPortfolioId": targetPortfolioID,
		"note":              note,
	}, nil)
}

func (c *Client) ConvertCurrency(ctx context.Context, portfolioID, fromCur, toCur, fromAmt, toAmt, rate string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/funds/convert", portfolioID), map[string]string{
		"fromCurrency": fromCur,
		"toCurrency":   toCur,
		"fromAmount":   fromAmt,
		"toAmount":     toAmt,
		"exchangeRate": rate,
	}, nil)
}

func (c *Client) FetchPortfolioSettings(ctx context.Context, portfolioID string) (PortfolioSettings, error) {
	var raw map[string]string
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/settings", portfolioID), nil, &raw)
	if err != nil {
		return DefaultPortfolioSettings(), err
	}
	return ParsePortfolioSettings(raw), nil
}

func (c *Client) FetchCardLayout(ctx context.Context) (CardLayoutResponse, error) {
	var resp CardLayoutResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/settings/card-layout", nil, &resp)
	return resp, err
}

func (c *Client) UpdateCardLayout(ctx context.Context, layout []CardLayoutItem) (CardLayoutResponse, error) {
	var resp CardLayoutResponse
	err := c.doJSON(ctx, http.MethodPut, "/api/settings/card-layout", map[string]any{"layout": layout}, &resp)
	return resp, err
}

func (c *Client) FetchTags(ctx context.Context) ([]Tag, error) {
	var resp []Tag
	err := c.doJSON(ctx, http.MethodGet, "/api/tags", nil, &resp)
	return resp, err
}

func (c *Client) FetchPortfolioTagTargets(ctx context.Context, portfolioID string) ([]PortfolioTagTarget, error) {
	var resp []PortfolioTagTarget
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/portfolios/%s/tag-targets", portfolioID), nil, &resp)
	return resp, err
}

func (c *Client) TriggerSync(ctx context.Context, portfolioID string) error {
	return c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/portfolios/%s/sync/trigger", portfolioID), nil, nil)
}

func (c *Client) FetchPrice(ctx context.Context, symbol, market string) (PriceQuote, error) {
	path := fmt.Sprintf("/api/price/%s", url.PathEscape(symbol))
	if market != "" {
		path += "?market=" + url.QueryEscape(market)
	}
	var resp PriceQuote
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) FetchExchangeRate(ctx context.Context, pair string) (string, error) {
	var resp ExchangeRateResponse
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/exchange/%s", url.PathEscape(pair)), nil, &resp)
	return resp.Rate, err
}
