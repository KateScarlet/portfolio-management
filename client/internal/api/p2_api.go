package api

import (
	"context"
	"fmt"
	"net/http"
)

type FundTransaction struct {
	ID                string `json:"id"`
	Type              string `json:"type"`
	Amount            string `json:"amount"`
	Currency          string `json:"currency"`
	TargetPortfolioID string `json:"targetPortfolioId,omitempty"`
	TargetAmount      string `json:"targetAmount,omitempty"`
	TargetCurrency    string `json:"targetCurrency,omitempty"`
	ExchangeRate      string `json:"exchangeRate,omitempty"`
	Note              string `json:"note,omitempty"`
	CreatedAt         string `json:"createdAt"`
}

type TagSummaryItem struct {
	TagID     string  `json:"tagId"`
	Name      string  `json:"name"`
	GroupName string  `json:"groupName,omitempty"`
	Color     string  `json:"color,omitempty"`
	Value     string  `json:"value"`
	Pct       float64 `json:"pct"`
}

func (c *Client) FetchDividends(ctx context.Context, portfolioID, holdingID string) ([]Dividend, error) {
	path := fmt.Sprintf("/api/portfolios/%s/dividends", portfolioID)
	if holdingID != "" {
		path += "?holdingId=" + holdingID
	}
	var resp []Dividend
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) DeleteDividend(ctx context.Context, portfolioID, dividendID string) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/api/portfolios/%s/dividends/%s", portfolioID, dividendID), nil, nil)
}

func (c *Client) FetchFundTransactions(ctx context.Context, portfolioID string, limit int) ([]FundTransaction, error) {
	path := fmt.Sprintf("/api/portfolios/%s/fund-transactions", portfolioID)
	if limit > 0 {
		path += fmt.Sprintf("?limit=%d", limit)
	}
	var resp []FundTransaction
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

func (c *Client) UpdateAccount(ctx context.Context, id string, updates map[string]any) (Account, error) {
	var resp Account
	err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/api/accounts/%s", id), updates, &resp)
	return resp, err
}

func (c *Client) TestAccountSync(ctx context.Context, accountID string) (ProviderTestResponse, error) {
	var resp ProviderTestResponse
	err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/accounts/%s/sync/test", accountID), nil, &resp)
	return resp, err
}

func (c *Client) FetchAccountHoldings(ctx context.Context, accountID string, includeHidden bool) ([]Holding, error) {
	path := fmt.Sprintf("/api/accounts/%s/holdings", accountID)
	if includeHidden {
		path += "?includeHidden=true"
	}
	var resp []Holding
	err := c.doJSON(ctx, http.MethodGet, path, nil, &resp)
	return resp, err
}

